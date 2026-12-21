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

// Config holds the metrics server settings sourced from the JSON config file, environment variables, and command-line flags.
type Config struct {
	// serverHTTPAddr holds the HTTP listen address.
	serverHTTPAddr string

	// logLevel holds the server log level.
	logLevel string

	// storeInterval is the interval between periodic metric saves to disk; zero enables synchronous writes.
	storeInterval time.Duration

	// fileStoragePath is the file path where metric values are persisted.
	fileStoragePath string

	// restore determines whether previously saved metrics are loaded from file on server startup.
	restore bool

	// databaseDSN holds the PostgreSQL connection string (DSN).
	databaseDSN string

	// migrationPath is the directory containing database migration files.
	migrationPath string

	// hashKey is the secret key used for HMAC-SHA256 request and response signing.
	hashKey string

	// auditFile is the path to the audit log file.
	auditFile string

	// auditURL is the endpoint that receives audit events.
	auditURL string

	// pprofHTTPAddr holds the HTTP listen address for profiling data at endpoints under /debug/pprof. An empty address disables the profiling server.
	pprofHTTPAddr string

	// cryptoKey is the path to the PEM file with the private key used to decrypt agent requests.
	cryptoKey string

	// trustedSubnet is the CIDR subnet that agent requests are accepted from; empty disables the filter.
	trustedSubnet string

	// grpcAddr holds the gRPC listen address; empty disables the gRPC server.
	grpcAddr string
}

// fileConfig holds config-file settings; a nil pointer means the field is absent from the file.
type fileConfig struct {
	ServerHTTPAddr  *string          `json:"address"`
	LogLevel        *string          `json:"log_level"`
	StoreInterval   *config.Duration `json:"store_interval"`
	FileStoragePath *string          `json:"store_file"`
	Restore         *bool            `json:"restore"`
	DatabaseDSN     *string          `json:"database_dsn"`
	MigrationPath   *string          `json:"migration_path"`
	HashKey         *string          `json:"key"`
	AuditFile       *string          `json:"audit_file"`
	AuditURL        *string          `json:"audit_url"`
	PprofHTTPAddr   *string          `json:"profiler_addr"`
	CryptoKey       *string          `json:"crypto_key"`
	TrustedSubnet   *string          `json:"trusted_subnet"`
	GRPCAddr        *string          `json:"grpc_address"`
}

// LoadConfig loads server settings: defaults first, then the JSON config file, then environment variables, then flags; the result is validated before returning.
func LoadConfig() (Config, error) {
	cfg := Config{
		serverHTTPAddr:  "127.0.0.1:8080",
		logLevel:        "INFO",
		storeInterval:   300 * time.Second,
		fileStoragePath: "",
		restore:         true,
		databaseDSN:     "",
		migrationPath:   "migrations",
		hashKey:         "",
		auditFile:       "",
		auditURL:        "",
		pprofHTTPAddr:   "127.0.0.1:6060",
		cryptoKey:       "",
		trustedSubnet:   "",
		grpcAddr:        "",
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
		cfg.serverHTTPAddr = envAddress
	}

	envLogLevel, found := os.LookupEnv("LOG_LEVEL")
	if found {
		cfg.logLevel = envLogLevel
	}

	envStoreInterval, found := os.LookupEnv("STORE_INTERVAL")
	if found {
		intervalSeconds, err := strconv.Atoi(envStoreInterval)

		if err != nil {
			return cfg, fmt.Errorf("failed to parse STORE_INTERVAL: %w", err)
		}
		cfg.storeInterval = time.Duration(intervalSeconds) * time.Second
	}

	envFileStoragePath, found := os.LookupEnv("STORE_FILE")
	if found {
		cfg.fileStoragePath = envFileStoragePath
	}

	envRestore, found := os.LookupEnv("RESTORE")
	if found {
		shouldRestore, err := strconv.ParseBool(envRestore)

		if err != nil {
			return cfg, fmt.Errorf("failed to parse RESTORE: %w", err)
		}
		cfg.restore = shouldRestore
	}

	envDatabaseDSN, found := os.LookupEnv("DATABASE_DSN")
	if found {
		cfg.databaseDSN = envDatabaseDSN
	}

	envMigrationPath, found := os.LookupEnv("MIGRATION_PATH")
	if found {
		cfg.migrationPath = envMigrationPath
	}

	envHashKey, found := os.LookupEnv("KEY")
	if found {
		cfg.hashKey = envHashKey
	}

	envAuditFile, found := os.LookupEnv("AUDIT_FILE")
	if found {
		cfg.auditFile = envAuditFile
	}

	envAuditURL, found := os.LookupEnv("AUDIT_URL")
	if found {
		cfg.auditURL = envAuditURL
	}

	envProfilerAddr, found := os.LookupEnv("PROFILER_ADDR")
	if found {
		cfg.pprofHTTPAddr = envProfilerAddr
	}

	envCryptoKey, found := os.LookupEnv("CRYPTO_KEY")
	if found {
		cfg.cryptoKey = envCryptoKey
	}

	envTrustedSubnet, found := os.LookupEnv("TRUSTED_SUBNET")
	if found {
		cfg.trustedSubnet = envTrustedSubnet
	}

	envGRPCAddress, found := os.LookupEnv("GRPC_ADDRESS")
	if found {
		cfg.grpcAddr = envGRPCAddress
	}

	var configFlagPlaceholder string
	flag.StringVar(&cfg.serverHTTPAddr, "a", cfg.serverHTTPAddr, "HTTP server endpoint address")
	flag.StringVar(&cfg.logLevel, "l", cfg.logLevel, "HTTP server log level")
	flag.Var(config.NewSecondsFlag(&cfg.storeInterval), "i", "interval between periodic saves to disk; zero makes writes synchronous")
	flag.StringVar(&cfg.fileStoragePath, "f", cfg.fileStoragePath, "file path for persisting current metric values")
	flag.BoolVar(&cfg.restore, "r", cfg.restore, "load previously saved metric values from file on startup")
	flag.StringVar(&cfg.databaseDSN, "d", cfg.databaseDSN, "PostgreSQL connection DSN")
	flag.StringVar(&cfg.migrationPath, "m", cfg.migrationPath, "directory containing database migration files")
	flag.StringVar(&cfg.hashKey, "k", cfg.hashKey, "secret key for HMAC-SHA256 body signing")
	flag.StringVar(&cfg.auditFile, "audit-file", cfg.auditFile, "path to the audit log file")
	flag.StringVar(&cfg.auditURL, "audit-url", cfg.auditURL, "endpoint that receives audit events")
	flag.StringVar(&cfg.pprofHTTPAddr, "profiler-addr", cfg.pprofHTTPAddr, "HTTP listen address for pprof endpoints (/debug/pprof)")
	flag.StringVar(&cfg.cryptoKey, "crypto-key", cfg.cryptoKey, "path to the PEM file with the private key used to decrypt incoming requests")
	flag.StringVar(&configFlagPlaceholder, "c", "", "path to the JSON config file (the value is scanned before flag registration)")
	flag.StringVar(&configFlagPlaceholder, "config", "", "path to the JSON config file (the value is scanned before flag registration)")
	flag.StringVar(&cfg.trustedSubnet, "t", cfg.trustedSubnet, "CIDR subnet trusted for incoming agent requests (empty disables filtering)")
	flag.StringVar(&cfg.grpcAddr, "g", cfg.grpcAddr, "gRPC server listen address (empty disables the gRPC server)")
	flag.Parse()

	err := cfg.validateConfig()
	if err != nil {
		return cfg, fmt.Errorf("validate config values: %w", err)
	}

	return cfg, nil
}

// validateConfig reports invalid or missing settings before the server starts.
func (cfg Config) validateConfig() error {
	if cfg.storeInterval < 0 {
		return fmt.Errorf("store interval must not be negative: %s", cfg.storeInterval)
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

	if fileCfg.ServerHTTPAddr != nil {
		cfg.serverHTTPAddr = *fileCfg.ServerHTTPAddr
	}
	if fileCfg.LogLevel != nil {
		cfg.logLevel = *fileCfg.LogLevel
	}
	if fileCfg.StoreInterval != nil {
		cfg.storeInterval = time.Duration(*fileCfg.StoreInterval)
	}
	if fileCfg.FileStoragePath != nil {
		cfg.fileStoragePath = *fileCfg.FileStoragePath
	}
	if fileCfg.Restore != nil {
		cfg.restore = *fileCfg.Restore
	}
	if fileCfg.DatabaseDSN != nil {
		cfg.databaseDSN = *fileCfg.DatabaseDSN
	}
	if fileCfg.HashKey != nil {
		cfg.hashKey = *fileCfg.HashKey
	}
	if fileCfg.AuditFile != nil {
		cfg.auditFile = *fileCfg.AuditFile
	}
	if fileCfg.AuditURL != nil {
		cfg.auditURL = *fileCfg.AuditURL
	}
	if fileCfg.MigrationPath != nil {
		cfg.migrationPath = *fileCfg.MigrationPath
	}
	if fileCfg.PprofHTTPAddr != nil {
		cfg.pprofHTTPAddr = *fileCfg.PprofHTTPAddr
	}
	if fileCfg.CryptoKey != nil {
		cfg.cryptoKey = *fileCfg.CryptoKey
	}
	if fileCfg.TrustedSubnet != nil {
		cfg.trustedSubnet = *fileCfg.TrustedSubnet
	}
	if fileCfg.GRPCAddr != nil {
		cfg.grpcAddr = *fileCfg.GRPCAddr
	}

	return nil
}
