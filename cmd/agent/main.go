package main

import (
	"context"
	"crypto/rsa"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/nikitaw13/metricscollector/internal/agent"
	"github.com/nikitaw13/metricscollector/internal/logger"
	"github.com/nikitaw13/metricscollector/internal/model"
	pb "github.com/nikitaw13/metricscollector/internal/proto"
	"github.com/nikitaw13/metricscollector/internal/retry"
	"go.uber.org/zap"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

func main() {
	printBuildInfo()
	cfg, err := LoadConfig()

	if err != nil {
		log.Fatal(err)
	}

	run(cfg)
}

// worker consumes metric batches from the jobs channel and sends them to the server.
func worker(ctx context.Context, sender agent.Sender, jobs <-chan []model.Metric) {
	for batch := range jobs {
		// stop taking new batches once the context is cancelled
		if ctx.Err() != nil {
			return
		}
		sender.SendBatch(ctx, batch)
	}
}

// dispatchSnapshots forwards the latest snapshot to the jobs channel once per report interval until ctx is cancelled.
func dispatchSnapshots(ctx context.Context, snapshot <-chan []model.Metric, jobs chan<- []model.Metric, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		// Wait for the next tick or cancellation.
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			// Check whether a fresh snapshot is available.
			select {
			case batch := <-snapshot:
				// Send the batch or bail out on cancellation.
				select {
				case jobs <- batch:
				case <-ctx.Done():
					return
				}
			default:
			}
		}
	}
}

// collectMetrics gathers a fresh snapshot of metrics every poll interval,
// keeping only the latest one in the snapshot channel until ctx is cancelled.
func collectMetrics(ctx context.Context, snapshot chan []model.Metric, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		// Wait for the next tick or cancellation.
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			batch := append(agent.CollectRuntimeMetrics(), agent.CollectSystemMetrics()...)
			select {
			case snapshot <- batch: // The slot is free: offer the fresh batch.
			default: // The slot is taken.
				select {
				case <-snapshot: // Dropped a stale batch.
				default: // The dispatch goroutine just drained it: the slot is already empty.
				}
				snapshot <- batch // The slot is now free.
			}
		}
	}
}

// run starts the metric pipeline and blocks until SIGINT or SIGTERM is received.
func run(cfg Config) {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM, syscall.SIGQUIT)
	defer stop()

	zapLogger, err := logger.NewLogger(cfg.logLevel)
	if err != nil {
		log.Fatal(err)
	}

	var producersWg, workersWg sync.WaitGroup

	var publicKey *rsa.PublicKey
	if cfg.cryptoKey != "" {
		publicKey, err = agent.LoadPublicKey(cfg.cryptoKey)
		if err != nil {
			zapLogger.Fatal("failed to parse public key", zap.Error(err))
		}
		zapLogger.Debug("asymmetric cryptography is enabled", zap.String("filepath", cfg.cryptoKey))
	} else {
		zapLogger.Debug("asymmetric cryptography is disabled")
	}

	var (
		baseURL     = fmt.Sprintf("http://%s", cfg.serverAddr)
		retryDelays = []time.Duration{1 * time.Second, 3 * time.Second, 5 * time.Second}
		httpClient  = &http.Client{Timeout: 5 * time.Second}
		retryClient = retry.New(retryDelays, httpClient, zapLogger)
	)
	var sender agent.Sender
	if cfg.grpcAddr != "" {
		conn, err := grpc.NewClient(cfg.grpcAddr, grpc.WithTransportCredentials(insecure.NewCredentials()))
		if err != nil {
			zapLogger.Fatal("failed to create a gRPC channel", zap.Error(err))
		}
		defer conn.Close()

		client := pb.NewMetricsClient(conn)
		sender = agent.NewSenderGRPC(client, cfg.grpcAddr, zapLogger)
	} else {
		sender = agent.NewSenderHTTP(baseURL, retryClient, cfg.hashKey, publicKey, zapLogger)

	}

	jobs := make(chan []model.Metric, cfg.rateLimit)
	ctxWorkers, cancelWorkers := context.WithCancel(context.Background())
	defer cancelWorkers()

	for workerNum := 1; workerNum <= cfg.rateLimit; workerNum++ {
		workersWg.Go(func() {
			worker(ctxWorkers, sender, jobs)
		})
	}

	snapshot := make(chan []model.Metric, 1)

	producersWg.Go(func() {
		dispatchSnapshots(ctx, snapshot, jobs, cfg.reportInterval)
	})

	producersWg.Go(func() {
		collectMetrics(ctx, snapshot, cfg.pollInterval)
	})

	// The address of the transport actually in use: gRPC when configured, HTTP otherwise.
	serverAddr := cfg.grpcAddr
	if serverAddr == "" {
		serverAddr = cfg.serverAddr
	}

	zapLogger.Info("agent is running", zap.String("address", serverAddr), zap.String("log_level", cfg.logLevel))

	<-ctx.Done()

	// Wait for the producers, then close jobs so the workers drain the remaining batches and exit.
	producersWg.Wait()
	close(jobs)

	workersDone := make(chan struct{})
	go func() {
		workersWg.Wait()
		close(workersDone)
	}()

	select {
	case <-workersDone:
	case <-time.After(drainTimeout):
		cancelWorkers()
	}
	workersWg.Wait()
}
