package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"strconv"
	"time"

	"github.com/nikitaw13/metricscollector/internal/config"
)

const drainTimeout = 10 * time.Second

// Config holds the metrics agent settings sourced from environment variables and command-line flags.
type Config struct {
	// serverAddr holds the HTTP address of the metrics server (-a).
	serverAddr string

	// logLevel holds the agent log level.
	logLevel string

	// reportInterval is the interval between metric reports; the -r flag accepts a number of seconds.
	reportInterval time.Duration

	// pollInterval is the interval between metric collection cycles; the -p flag accepts a number of seconds.
	pollInterval time.Duration

	// hashKey is the secret key used for HMAC-SHA256 request signing.
	hashKey string

	// rateLimit is the maximum number of concurrent outgoing requests to the server.
	rateLimit int

	// cryptoKey is the path to the PEM file with the public key used to encrypt agent requests.
	cryptoKey string

	// grpcAddr holds the gRPC server address; empty disables sending.
	grpcAddr string
}

// fileConfig holds config-file settings; a nil pointer means the field is absent from the file.
type fileConfig struct {
	ServerAddr     *string          `json:"address"`
	LogLevel       *string          `json:"log_level"`
	ReportInterval *config.Duration `json:"report_interval"`
	PollInterval   *config.Duration `json:"poll_interval"`
	HashKey        *string          `json:"key"`
	RateLimit      *int             `json:"rate_limit"`
	CryptoKey      *string          `json:"crypto_key"`
	GRPCAddr       *string          `json:"grpc_address"`
}

// LoadConfig loads agent settings: defaults first, then the JSON config file, then environment variables, then flags; the result is validated before returning.
func LoadConfig() (Config, error) {
	cfg := Config{
		serverAddr:     "127.0.0.1:8080",
		logLevel:       "INFO",
		reportInterval: 10 * time.Second,
		pollInterval:   2 * time.Second,
		hashKey:        "",
		rateLimit:      20,
		cryptoKey:      "",
		grpcAddr:       "",
	}

	envConfigPath, found := os.LookupEnv("CONFIG")
	if found {
		err := parseConfigFile(envConfigPath, &cfg)
		if err != nil {
			return cfg, fmt.Errorf("failed to parse config file: %w", err)
		}
	}

	configFilePath := config.FindConfigArg(os.Args[1:])

	if !found && configFilePath != "" {
		err := parseConfigFile(configFilePath, &cfg)
		if err != nil {
			return cfg, fmt.Errorf("failed to parse config file: %w", err)
		}
	}

	envAddress, found := os.LookupEnv("ADDRESS")
	if found {
		cfg.serverAddr = envAddress
	}

	envLogLevel, found := os.LookupEnv("LOG_LEVEL")
	if found {
		cfg.logLevel = envLogLevel
	}

	envReportInterval, found := os.LookupEnv("REPORT_INTERVAL")
	if found {
		intervalSeconds, err := strconv.Atoi(envReportInterval)

		if err != nil {
			return cfg, fmt.Errorf("failed to parse REPORT_INTERVAL: %w", err)
		}
		cfg.reportInterval = time.Duration(intervalSeconds) * time.Second
	}

	envPollInterval, found := os.LookupEnv("POLL_INTERVAL")
	if found {
		intervalSeconds, err := strconv.Atoi(envPollInterval)

		if err != nil {
			return cfg, fmt.Errorf("failed to parse POLL_INTERVAL: %w", err)
		}

		cfg.pollInterval = time.Duration(intervalSeconds) * time.Second
	}

	envHashKey, found := os.LookupEnv("KEY")
	if found {
		cfg.hashKey = envHashKey
	}

	envRateLimit, found := os.LookupEnv("RATE_LIMIT")
	if found {
		rateLimit, err := strconv.Atoi(envRateLimit)

		if err != nil {
			return cfg, fmt.Errorf("failed to parse RATE_LIMIT: %w", err)
		}

		cfg.rateLimit = rateLimit
	}

	envCryptoKey, found := os.LookupEnv("CRYPTO_KEY")
	if found {
		cfg.cryptoKey = envCryptoKey
	}

	envGRPCAddress, found := os.LookupEnv("GRPC_ADDRESS")
	if found {
		cfg.grpcAddr = envGRPCAddress
	}

	var configFlagPlaceholder string
	flag.StringVar(&cfg.serverAddr, "a", cfg.serverAddr, "HTTP server endpoint address")
	flag.StringVar(&cfg.logLevel, "log", cfg.logLevel, "agent log level")
	flag.Var(config.NewSecondsFlag(&cfg.reportInterval), "r", "Metrics report interval in seconds")
	flag.Var(config.NewSecondsFlag(&cfg.pollInterval), "p", "Metrics poll interval in seconds")
	flag.StringVar(&cfg.hashKey, "k", cfg.hashKey, "secret key for HMAC-SHA256 body signing")
	flag.IntVar(&cfg.rateLimit, "l", cfg.rateLimit, "maximum number of concurrent outgoing requests")
	flag.StringVar(&cfg.cryptoKey, "crypto-key", cfg.cryptoKey, "path to the PEM file with the public key used to encrypt outgoing requests")
	flag.StringVar(&configFlagPlaceholder, "c", "", "path to the JSON config file (the value is scanned before flag registration)")
	flag.StringVar(&configFlagPlaceholder, "config", "", "path to the JSON config file (the value is scanned before flag registration)")
	flag.StringVar(&cfg.grpcAddr, "g", cfg.grpcAddr, "address of the gRPC server (empty disables)")
	flag.Parse()

	err := cfg.validateConfig()
	if err != nil {
		return cfg, fmt.Errorf("validate config values: %w", err)
	}

	return cfg, nil
}

// validateConfig reports invalid settings, such as a non-positive interval.
func (cfg Config) validateConfig() error {
	if cfg.reportInterval <= 0 {
		return fmt.Errorf("metrics report interval must be positive: %v", cfg.reportInterval)
	}

	if cfg.pollInterval <= 0 {
		return fmt.Errorf("metrics poll interval must be positive: %v", cfg.pollInterval)
	}

	if cfg.rateLimit <= 0 {
		return fmt.Errorf("maximum number of concurrent outgoing requests must be positive: %d", cfg.rateLimit)
	}
	return nil
}

// parseConfigFile reads JSON settings from the file and overrides non-nil values in cfg.
func parseConfigFile(filename string, cfg *Config) error {
	file, err := os.OpenFile(filename, os.O_RDONLY, 0644)
	if err != nil {
		return err
	}
	defer file.Close()

	fileContent, err := io.ReadAll(file)
	if err != nil {
		return err
	}

	var fileCfg fileConfig

	err = json.Unmarshal(fileContent, &fileCfg)
	if err != nil {
		return err
	}

	if fileCfg.ServerAddr != nil {
		cfg.serverAddr = *fileCfg.ServerAddr
	}
	if fileCfg.LogLevel != nil {
		cfg.logLevel = *fileCfg.LogLevel
	}
	if fileCfg.ReportInterval != nil {
		cfg.reportInterval = time.Duration(*fileCfg.ReportInterval)
	}
	if fileCfg.PollInterval != nil {
		cfg.pollInterval = time.Duration(*fileCfg.PollInterval)
	}
	if fileCfg.HashKey != nil {
		cfg.hashKey = *fileCfg.HashKey
	}
	if fileCfg.RateLimit != nil {
		cfg.rateLimit = *fileCfg.RateLimit
	}
	if fileCfg.CryptoKey != nil {
		cfg.cryptoKey = *fileCfg.CryptoKey
	}
	if fileCfg.GRPCAddr != nil {
		cfg.grpcAddr = *fileCfg.GRPCAddr
	}

	return nil
}
