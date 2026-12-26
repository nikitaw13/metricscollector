package agent

import (
	"bytes"
	"context"
	"crypto/rsa"
	"encoding/json"
	"fmt"
	"io"
	"net/http"

	"github.com/nikitaw13/metricscollector/internal/model"
	"github.com/nikitaw13/metricscollector/internal/sign"
	"go.uber.org/zap"
)

type httpClient interface {
	Do(req *http.Request) (*http.Response, error)
}

// SenderHTTP is responsible for sending collected metrics to the server
// as a single batched HTTP POST request.
type SenderHTTP struct {
	baseURL   string
	client    httpClient
	hashKey   string
	publicKey *rsa.PublicKey
	logger    *zap.Logger
}

// NewSenderHTTP creates a SenderHTTP with the given base URL, HTTP client, and signing key.
func NewSenderHTTP(baseURL string, client httpClient, hashKey string, publicKey *rsa.PublicKey, logger *zap.Logger) *SenderHTTP {
	return &SenderHTTP{
		baseURL:   baseURL,
		client:    client,
		hashKey:   hashKey,
		publicKey: publicKey,
		logger:    logger,
	}
}

// SendBatch sends the given metric batch to the server as a single HTTP POST request.
func (s *SenderHTTP) SendBatch(ctx context.Context, metrics []model.Metric) {
	if len(metrics) == 0 {
		s.logger.Debug("empty metrics batch, skipping send")
		return
	}

	updatesURL := fmt.Sprintf("%s/updates", s.baseURL)

	jsonBody, err := json.Marshal(&metrics)
	if err != nil {
		s.logger.Debug("failed to marshal the metrics batch", zap.Error(err))
		return
	}

	compressedBody, err := Compress(jsonBody)
	if err != nil {
		s.logger.Debug("failed to compress a json body", zap.Error(err))
		return
	}

	if s.publicKey != nil {
		compressedBody, err = encrypt(s.publicKey, compressedBody)
		if err != nil {
			s.logger.Debug("failed to encrypt a compressed json body", zap.Error(err))
			return
		}
	}

	localIP, err := getLocalIP(s.baseURL)
	if err != nil {
		s.logger.Error("failed to get local ip", zap.Error(err))
		return
	}

	req, err := http.NewRequestWithContext(
		ctx,
		http.MethodPost,
		updatesURL,
		bytes.NewReader(compressedBody),
	)
	if err != nil {
		s.logger.Error("failed to prepare a HTTP request", zap.Error(err))
		return
	}

	if s.hashKey != "" {
		req.Header.Set("HashSHA256", sign.HMAC(s.hashKey, jsonBody))
	}
	req.Header.Set(trustedIP, localIP.String())
	req.Header.Set("Content-Type", "application/json; charset=utf-8")
	req.Header.Set("Content-Encoding", "gzip")

	resp, err := s.client.Do(req)
	if err != nil {
		s.logger.Error("failed to send a HTTP request", zap.Error(err))
		return
	}
	if resp.StatusCode == http.StatusForbidden {
		s.logger.Error("server rejected the request: agent IP is outside the trusted subnet",
			zap.Int("status", resp.StatusCode), zap.String("server", updatesURL), zap.String("source_ip", localIP.String()))
		drainAndCloseResponse(resp)
		return
	}

	logRequest(s.logger, resp, updatesURL)
	drainAndCloseResponse(resp)
}

// logRequest logs the outcome of sending a metrics batch.
func logRequest(logger *zap.Logger, resp *http.Response, url string) {
	if resp.StatusCode < 300 {
		logger.Debug("metrics sent", zap.String("url", url))
	} else {
		logger.Error("metrics failed to send", zap.String("url", url), zap.Int("status", resp.StatusCode))
	}
}

// drainAndCloseResponse drains and closes the response body to allow TCP connection reuse.
func drainAndCloseResponse(resp *http.Response) {
	io.Copy(io.Discard, resp.Body)
	resp.Body.Close()
}
