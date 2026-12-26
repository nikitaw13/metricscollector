package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func defaultTestConfig() Config {
	return Config{
		serverHTTPAddr:  "localhost:8080",
		logLevel:        "INFO",
		storeInterval:   300 * time.Second,
		fileStoragePath: "",
		restore:         true,
		databaseDSN:     "",
		migrationPath:   "migrations",
		hashKey:         "",
		auditFile:       "",
		auditURL:        "",
		pprofHTTPAddr:   "localhost:6060",
		cryptoKey:       "",
		grpcAddr:        "",
	}
}

// writeConfigFile writes content to a temp JSON file and returns its path.
func writeConfigFile(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.json")
	require.NoError(t, os.WriteFile(path, []byte(content), 0o600), "write config file")
	return path
}

func TestParseConfigFile(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		content     string
		missingFile bool
		wantErr     bool
		check       func(t *testing.T, cfg Config)
	}{
		{
			name: "all fields override defaults",
			content: `{
				"address": "localhost:9090",
				"log_level": "DEBUG",
				"store_interval": "7s",
				"store_file": "/tmp/mem.db",
				"restore": false,
				"database_dsn": "postgres://localhost/db",
				"migration_path": "pgmigrations",
				"key": "secret",
				"audit_file": "audit.log",
				"audit_url": "http://localhost/audit",
				"profiler_addr": "localhost:6061",
				"crypto_key": "certs/private.pem",
				"grpc_address": "localhost:50051"
			}`,
			check: func(t *testing.T, cfg Config) {
				want := defaultTestConfig()
				want.serverHTTPAddr = "localhost:9090"
				want.logLevel = "DEBUG"
				want.storeInterval = 7 * time.Second
				want.fileStoragePath = "/tmp/mem.db"
				want.restore = false
				want.databaseDSN = "postgres://localhost/db"
				want.migrationPath = "pgmigrations"
				want.hashKey = "secret"
				want.auditFile = "audit.log"
				want.auditURL = "http://localhost/audit"
				want.pprofHTTPAddr = "localhost:6061"
				want.cryptoKey = "certs/private.pem"
				want.grpcAddr = "localhost:50051"
				assert.Equal(t, want, cfg, "parseConfigFile result")
			},
		},
		{
			name:    "nil fields keep defaults",
			content: `{"address": "localhost:7070"}`,
			check: func(t *testing.T, cfg Config) {
				want := defaultTestConfig()
				want.serverHTTPAddr = "localhost:7070"
				assert.Equal(t, want, cfg, "parseConfigFile result")
			},
		},
		{
			name:    "duration as a string",
			content: `{"store_interval": "7s"}`,
			check: func(t *testing.T, cfg Config) {
				assert.Equal(t, 7*time.Second, cfg.storeInterval, "storeInterval")
			},
		},
		{
			name:    "invalid duration string",
			content: `{"store_interval": "abc"}`,
			wantErr: true,
		},
		{
			name:    "duration as a number is rejected",
			content: `{"store_interval": 7000000000}`,
			wantErr: true,
		},
		{
			name:    "explicit restore false overrides default true",
			content: `{"restore": false}`,
			check: func(t *testing.T, cfg Config) {
				assert.False(t, cfg.restore, "restore")
			},
		},
		{
			name:    "empty object keeps all defaults",
			content: `{}`,
			check: func(t *testing.T, cfg Config) {
				assert.Equal(t, defaultTestConfig(), cfg, "parseConfigFile result")
			},
		},
		{
			name:    "unknown key keeps all defaults",
			content: `{"unknown_key": 1}`,
			check: func(t *testing.T, cfg Config) {
				assert.Equal(t, defaultTestConfig(), cfg, "parseConfigFile result")
			},
		},
		{
			name:    "malformed JSON",
			content: `{"address": `,
			wantErr: true,
		},
		{
			name:        "missing file",
			missingFile: true,
			wantErr:     true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			cfg := defaultTestConfig()

			var path string
			if tt.missingFile {
				path = filepath.Join(t.TempDir(), "missing.json")
			} else {
				path = writeConfigFile(t, tt.content)
			}

			err := parseConfigFile(path, &cfg)
			if tt.wantErr {
				require.Error(t, err, "parseConfigFile(%q)", path)
				return
			}
			require.NoError(t, err, "parseConfigFile(%q)", path)
			tt.check(t, cfg)
		})
	}
}

func TestValidateConfig(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name          string
		storeInterval time.Duration
		wantErr       bool
	}{
		{"zero interval is valid", 0, false},
		{"positive interval is valid", 300 * time.Second, false},
		{"negative interval is invalid", -time.Second, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			cfg := defaultTestConfig()
			cfg.storeInterval = tt.storeInterval

			err := cfg.validateConfig()
			assert.Equal(t, tt.wantErr, err != nil, "validateConfig() error = %v", err)
		})
	}
}
