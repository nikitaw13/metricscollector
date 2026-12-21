package main

import (
	"context"
	"crypto/rsa"
	"errors"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	_ "net/http/pprof"

	"github.com/nikitaw13/metricscollector/internal/audit"
	"github.com/nikitaw13/metricscollector/internal/grpcserver"
	"github.com/nikitaw13/metricscollector/internal/handler"
	"github.com/nikitaw13/metricscollector/internal/logger"
	"github.com/nikitaw13/metricscollector/internal/proto"
	"github.com/nikitaw13/metricscollector/internal/repository"
	"github.com/nikitaw13/metricscollector/internal/retry"
	"github.com/nikitaw13/metricscollector/internal/service"
	"go.uber.org/zap"
	"google.golang.org/grpc"
)

func main() {
	printBuildInfo()
	cfg, err := LoadConfig()
	if err != nil {
		log.Fatal(err)
	}

	if err := run(cfg); err != nil {
		log.Fatal(err)
	}
}

// run initializes storage, audit, handlers, and both HTTP and gRPC servers, then blocks until shutdown.
func run(cfg Config) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM, syscall.SIGQUIT)
	defer stop()

	zapLogger, err := logger.NewLogger(cfg.logLevel)
	if err != nil {
		return err
	}

	var storage service.Repository
	var dbPinger service.DBPinger
	var dbRetryDelays = []time.Duration{1 * time.Second, 3 * time.Second, 5 * time.Second}

	isSyncWrite := cfg.storeInterval == 0

	switch {
	// Database storage
	case cfg.databaseDSN != "":
		postgresStorage, pgErr := repository.NewPostgresStorageFromDSN(cfg.databaseDSN, cfg.migrationPath, dbRetryDelays, zapLogger)

		if pgErr != nil {
			zapLogger.Error("failed to initialize postgres storage", zap.Error(pgErr))
			return pgErr
		}
		defer postgresStorage.Close()

		storage = postgresStorage
		dbPinger = postgresStorage

	// Persistent storage
	case cfg.fileStoragePath != "":
		memStorage := repository.NewMemStorage()
		persistentStorage := repository.NewPersistentMemStorage(memStorage, cfg.fileStoragePath, isSyncWrite)

		if cfg.restore {
			restoreErr := persistentStorage.Restore()

			if errors.Is(restoreErr, os.ErrNotExist) {
				zapLogger.Warn("file does not exist", zap.Error(restoreErr))
			} else if restoreErr != nil {
				zapLogger.Error("failed to restore metrics from file", zap.Error(restoreErr))
			}
		}

		storage = persistentStorage
		dbPinger = persistentStorage

	// In-memory storage
	default:
		memStorage := repository.NewMemStorage()
		storage = memStorage
		dbPinger = memStorage
	}

	var (
		retryDelays = []time.Duration{1 * time.Second, 3 * time.Second, 5 * time.Second}
		httpClient  = &http.Client{Timeout: 5 * time.Second}
		retryClient = retry.New(retryDelays, httpClient, zapLogger)
		svc         = service.New(storage, dbPinger, zapLogger)
	)

	auditor, err := audit.New(cfg.auditFile, cfg.auditURL, retryClient)
	if err != nil {
		zapLogger.Fatal("failed to initialize auditor", zap.Error(err))
	}
	defer func() {
		if err := auditor.Close(); err != nil {
			zapLogger.Error("error closing auditor on shutdown", zap.Error(err))
		}
	}()

	var privateKey *rsa.PrivateKey
	if cfg.cryptoKey != "" {
		privateKey, err = handler.LoadPrivateKey(cfg.cryptoKey)
		if err != nil {
			zapLogger.Fatal("failed to parse private key", zap.Error(err))
		}
		zapLogger.Debug("asymmetric cryptography is enabled", zap.String("filepath", cfg.cryptoKey))
	} else {
		zapLogger.Debug("asymmetric cryptography is disabled")
	}

	var trustedSubnet *net.IPNet
	if cfg.trustedSubnet != "" {
		_, trustedSubnet, err = net.ParseCIDR(cfg.trustedSubnet)
		if err != nil {
			zapLogger.Fatal("failed to parse trusted subnet", zap.Error(err))
		}
		zapLogger.Debug("trusted subnet filtering is enabled", zap.String("trusted_subnet", trustedSubnet.String()))
	} else {
		zapLogger.Debug("trusted subnet filtering is disabled")
	}

	metricsHandler := handler.NewMetricsHandler(cfg.hashKey, svc, zapLogger, auditor, privateKey, trustedSubnet)

	var (
		router = metricsHandler.Router()

		srv = &http.Server{
			Addr:         cfg.serverHTTPAddr,
			ReadTimeout:  5 * time.Second,
			WriteTimeout: 10 * time.Second,
			IdleTimeout:  120 * time.Second,
			Handler:      router,
		}
	)

	if persistentStorage, ok := storage.(*repository.PersistentMemStorage); ok {
		if !isSyncWrite {
			go persistentStorage.PeriodicSave(ctx, cfg.storeInterval)
		}
	}

	serverErr := make(chan error, 1)
	go func() {
		zapLogger.Info("HTTP server is running", zap.String("address", cfg.serverHTTPAddr), zap.String("log_level", cfg.logLevel))
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			serverErr <- err
		}
	}()

	if cfg.pprofHTTPAddr != "" {
		go func() {
			if err := http.ListenAndServe(cfg.pprofHTTPAddr, nil); err != nil && !errors.Is(err, http.ErrServerClosed) {
				zapLogger.Warn("failed to start pprof server", zap.Error(err))
			}
		}()
	}

	grpcErr := make(chan error, 1)
	var grpcServer *grpc.Server

	if trustedSubnet != nil {
		grpcServer = grpc.NewServer(grpc.UnaryInterceptor(
			func(ctx context.Context, req any, info *grpc.UnaryServerInfo, grpcHandler grpc.UnaryHandler) (any, error) {
				return grpcserver.TrustedSubnetInterceptor(ctx, req, info, trustedSubnet, grpcHandler)
			},
		))
	} else {
		grpcServer = grpc.NewServer()
	}

	if cfg.grpcAddr != "" {
		go func() {
			zapLogger.Info("gRPC server is running", zap.String("address", cfg.grpcAddr), zap.String("log_level", cfg.logLevel))
			grpcListener, err := net.Listen("tcp", cfg.grpcAddr)
			if err != nil {
				grpcErr <- err
				return
			}
			proto.RegisterMetricsServer(grpcServer, grpcserver.NewServer(svc, zapLogger))

			if err := grpcServer.Serve(grpcListener); err != nil {
				grpcErr <- err
			}
		}()
	}

	select {
	case err := <-serverErr:
		return err
	case err := <-grpcErr:
		return err
	case <-ctx.Done():
	}

	defer func() {
		if persistentStorage, ok := storage.(*repository.PersistentMemStorage); ok {
			if err := persistentStorage.Save(); err != nil {
				zapLogger.Error("error saving metrics on shutdown", zap.Error(err))
			}
		}
	}()

	// gracefull shutdown for gRPC server
	defer func() {
		done := make(chan struct{})
		go func() {
			grpcServer.GracefulStop()
			close(done)
		}()
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			grpcServer.Stop()
		}
	}()

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return srv.Shutdown(shutdownCtx)
}
