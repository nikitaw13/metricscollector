package handler

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"io"
	"net/http"
	"os"

	"go.uber.org/zap"
)

var (
	errWrongKeyType = errors.New("the key is not RSA")
	errDecodePEM    = errors.New("failed to decode PEM block")
)

func LoadPrivateKey(keyPath string) (*rsa.PrivateKey, error) {
	file, err := os.ReadFile(keyPath)
	if err != nil {
		return nil, err
	}
	block, _ := pem.Decode(file)
	if block == nil {
		return nil, errDecodePEM
	}
	// PKCS8 can hold any key type; the assert below enforces RSA.
	pk, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return nil, err
	}
	pkRSA, ok := pk.(*rsa.PrivateKey)
	if !ok {
		return nil, errWrongKeyType
	}
	return pkRSA, nil
}

func (h *MetricsHandler) decryptMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			next.ServeHTTP(w, r)
			return
		}

		body, err := io.ReadAll(r.Body)
		if err != nil {
			h.logger.Error("error reading body", zap.Int("status", http.StatusInternalServerError), zap.Error(err))
			http.Error(w, internalErrorMessage, http.StatusInternalServerError)
			return
		}

		if len(body) < h.privateKey.Size() {
			h.logger.Debug("payload is truncated below the RSA block", zap.Int("status", http.StatusBadRequest))
			http.Error(w, "bad encryption body provided", http.StatusBadRequest)
			return
		}

		// Unwrap the RSA envelope to recover the session key.
		sessionKey, err := rsa.DecryptOAEP(sha256.New(), rand.Reader, h.privateKey, body[:h.privateKey.Size()], nil)
		if err != nil {
			h.logger.Debug("error decrypting a session key", zap.Int("status", http.StatusBadRequest), zap.Error(err))
			http.Error(w, "bad encryption body provided", http.StatusBadRequest)
			return
		}

		// AES block cipher from the session key.
		aesBlock, err := aes.NewCipher(sessionKey)
		if err != nil {
			h.logger.Debug("error creating aes block from a session key", zap.Int("status", http.StatusBadRequest), zap.Error(err))
			http.Error(w, "bad encryption body provided", http.StatusBadRequest)
			return
		}

		// Wrap AES in GCM: authenticated encryption (integrity + confidentiality).
		aesgcm, err := cipher.NewGCM(aesBlock)
		if err != nil {
			h.logger.Debug("error creating aes gcm from a aes block", zap.Int("status", http.StatusBadRequest), zap.Error(err))
			http.Error(w, "bad encryption body provided", http.StatusBadRequest)
			return
		}

		nonceSize := aesgcm.NonceSize()
		if len(body) < h.privateKey.Size()+nonceSize {
			h.logger.Debug("payload is truncated below the RSA block and nonce size", zap.Int("status", http.StatusBadRequest))
			http.Error(w, "bad encryption body provided", http.StatusBadRequest)
			return
		}

		nonce := body[h.privateKey.Size() : h.privateKey.Size()+nonceSize]

		// Decrypt the body; the auth tag is verified and stripped.
		decodedBytes, err := aesgcm.Open(nil, nonce, body[h.privateKey.Size()+nonceSize:], nil)
		if err != nil {
			h.logger.Debug("error decoding a body", zap.Int("status", http.StatusBadRequest), zap.Error(err))
			http.Error(w, "bad encryption body provided", http.StatusBadRequest)
			return
		}

		bodyReader := bytes.NewReader(decodedBytes)
		r.Header.Del("Content-Encoding")
		r.Header.Del("Content-Length")
		r.ContentLength = -1
		r.Body = io.NopCloser(bodyReader)
		next.ServeHTTP(w, r)
	})
}
