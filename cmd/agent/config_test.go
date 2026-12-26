package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// defaultTestConfig mirrors the defaults set in LoadConfig.
func defaultTestConfig() Config {
	return Config{
		serverAddr:     "localhost:8080",
		logLevel:       "INFO",
		reportInterval: 10 * time.Second,
		pollInterval:   2 * time.Second,
		hashKey:        "",
		rateLimit:      20,
		cryptoKey:      "",
		grpcAddr:       "",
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
				"report_interval": "15s",
				"poll_interval": "3s",
				"key": "secret",
				"rate_limit": 5,
				"crypto_key": "certs/public.pem",
				"grpc_address": "localhost:50051"
			}`,
			check: func(t *testing.T, cfg Config) {
				want := defaultTestConfig()
				want.serverAddr = "localhost:9090"
				want.logLevel = "DEBUG"
				want.reportInterval = 15 * time.Second
				want.pollInterval = 3 * time.Second
				want.hashKey = "secret"
				want.rateLimit = 5
				want.cryptoKey = "certs/public.pem"
				want.grpcAddr = "localhost:50051"
				assert.Equal(t, want, cfg, "parseConfigFile result")
			},
		},
		{
			name:    "nil fields keep defaults",
			content: `{"address": "localhost:7070"}`,
			check: func(t *testing.T, cfg Config) {
				want := defaultTestConfig()
				want.serverAddr = "localhost:7070"
				assert.Equal(t, want, cfg, "parseConfigFile result")
			},
		},
		{
			name:    "duration as a string",
			content: `{"report_interval": "7s"}`,
			check: func(t *testing.T, cfg Config) {
				assert.Equal(t, 7*time.Second, cfg.reportInterval, "reportInterval")
			},
		},
		{
			name:    "invalid duration string",
			content: `{"report_interval": "abc"}`,
			wantErr: true,
		},
		{
			name:    "duration as a number is rejected",
			content: `{"report_interval": 7000000000}`,
			wantErr: true,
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
		name           string
		reportInterval time.Duration
		pollInterval   time.Duration
		rateLimit      int
		wantErr        bool
	}{
		{"zero report interval is invalid", 0, 2 * time.Second, 20, true},
		{"negative report interval is invalid", -time.Second, 2 * time.Second, 20, true},
		{"zero poll interval is invalid", 10 * time.Second, 0, 20, true},
		{"negative poll interval is invalid", 10 * time.Second, -time.Second, 20, true},
		{"zero rate limit is invalid", 10 * time.Second, 2 * time.Second, 0, true},
		{"negative rate limit is invalid", 10 * time.Second, 2 * time.Second, -5, true},
		{"valid config passes", 10 * time.Second, 2 * time.Second, 20, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			cfg := defaultTestConfig()
			cfg.reportInterval = tt.reportInterval
			cfg.pollInterval = tt.pollInterval
			cfg.rateLimit = tt.rateLimit

			err := cfg.validateConfig()
			assert.Equal(t, tt.wantErr, err != nil, "validateConfig() error = %v", err)
		})
	}
}
