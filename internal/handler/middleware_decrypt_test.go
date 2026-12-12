package handler

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

var (
	privateKeyCorrectFilename = "private.key"
	errNoKey                  = errors.New("no key is provided")
	testPEMData               = "not a pem data"
	testBody                  = "some test message"
	testRubbishPayload        = bytes.Repeat([]byte("rubbish"), 40)
	testShortBytes            = []byte("rubbish")
)

func prepareRSAKeys(t *testing.T, filename string) (keyPath string, want *rsa.PrivateKey) {
	t.Helper()

	pk, err := rsa.GenerateKey(rand.Reader, 1024)
	require.NoError(t, err)
	der, err := x509.MarshalPKCS8PrivateKey(pk)
	require.NoError(t, err)

	pemBytes := pem.EncodeToMemory(&pem.Block{
		Type:  "PRIVATE KEY",
		Bytes: der,
	})

	path := filepath.Join(t.TempDir(), filename)
	err = os.WriteFile(path, pemBytes, 0644)
	require.NoError(t, err)
	return path, pk
}

func prepareECDSAKeys(t *testing.T, filename string) (keyPath string, want *ecdsa.PrivateKey) {
	t.Helper()

	pk, err := ecdsa.GenerateKey(elliptic.P224(), rand.Reader)
	require.NoError(t, err)
	der, err := x509.MarshalPKCS8PrivateKey(pk)
	require.NoError(t, err)

	pemBytes := pem.EncodeToMemory(&pem.Block{
		Type:  "PUBLIC KEY",
		Bytes: der,
	})

	path := filepath.Join(t.TempDir(), filename)
	err = os.WriteFile(path, pemBytes, 0644)
	require.NoError(t, err)
	return path, pk
}

func generateRandom(size int) ([]byte, error) {
	// Generate cryptographically strong random bytes.
	b := make([]byte, size)
	_, err := rand.Read(b)
	if err != nil {
		return nil, err
	}
	return b, nil
}

func encrypt(publicKey *rsa.PublicKey, body []byte) ([]byte, error) {
	if publicKey == nil {
		return nil, errNoKey
	}

	// Generate a random session key (hybrid encryption: AES encrypts the body,
	// RSA encrypts only the session key).
	key, err := generateRandom(2 * aes.BlockSize)
	if err != nil {
		return nil, err
	}

	// AES block cipher from the session key.
	aesblock, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}

	// Wrap AES in GCM: authenticated encryption (integrity + confidentiality).
	aesgcm, err := cipher.NewGCM(aesblock)
	if err != nil {
		return nil, err
	}

	// Nonce must be unique per message.
	nonce, err := generateRandom(aesgcm.NonceSize())
	if err != nil {
		return nil, err
	}

	// Encrypt the body; the returned ciphertext is appended with the auth tag.
	encryptedBody := aesgcm.Seal(nil, nonce, body, nil)

	// Encrypt the session key with RSA-OAEP; the key is small, so it always fits.
	encryptedSessionKey, err := rsa.EncryptOAEP(sha256.New(), rand.Reader, publicKey, key, nil)
	if err != nil {
		return nil, err
	}

	// Wire format: encryptedSessionKey | nonce | encryptedBody.
	encryptedMessage := append(encryptedSessionKey, nonce...)     // key | nonce
	encryptedMessage = append(encryptedMessage, encryptedBody...) // key | nonce | body

	return encryptedMessage, nil
}

func TestLoadPrivateKey(t *testing.T) {
	t.Run("RSA-ok", func(t *testing.T) {
		path, wantRSA := prepareRSAKeys(t, privateKeyCorrectFilename)
		got, err := LoadPrivateKey(path)
		require.NoError(t, err)
		require.Equal(t, wantRSA, got)
	})
	t.Run("no-file", func(t *testing.T) {
		_, err := LoadPrivateKey("")
		require.ErrorIs(t, err, os.ErrNotExist)

	})
	t.Run("ECDSA-wrong-type", func(t *testing.T) {
		path, _ := prepareECDSAKeys(t, privateKeyCorrectFilename)
		_, err := LoadPrivateKey(path)
		require.ErrorIs(t, err, errWrongKeyType)
	})

	t.Run("rubbish-in-file", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), privateKeyCorrectFilename)
		err := os.WriteFile(path, []byte(testPEMData), 0644)
		require.NoError(t, err)
		_, err = LoadPrivateKey(path)
		require.EqualError(t, err, errDecodePEM.Error())
	})
}

func TestMetricsHandler_decryptMiddleware(t *testing.T) {
	t.Run("round-trip-success", func(t *testing.T) {
		path, wantRSA := prepareRSAKeys(t, privateKeyCorrectFilename)
		gotPrivateKey, err := LoadPrivateKey(path)
		require.NoError(t, err)
		require.Equal(t, wantRSA, gotPrivateKey)

		encryptedBytes, err := encrypt(&gotPrivateKey.PublicKey, []byte(testBody))
		require.NoError(t, err)

		h := &MetricsHandler{
			hashKey:    "",
			service:    nil,
			logger:     zap.NewNop(),
			auditor:    nil,
			privateKey: gotPrivateKey,
		}

		rr := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/updates", bytes.NewReader(encryptedBytes))

		var gotBody []byte
		next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			gotBody, _ = io.ReadAll(r.Body)
		})
		h.decryptMiddleware(next).ServeHTTP(rr, req)
		require.Equal(t, http.StatusOK, rr.Code)
		require.Equal(t, []byte(testBody), gotBody)
	})
	t.Run("rubbish-in-body", func(t *testing.T) {
		path, _ := prepareRSAKeys(t, privateKeyCorrectFilename)
		gotPrivateKey, err := LoadPrivateKey(path)
		require.NoError(t, err)

		h := &MetricsHandler{
			hashKey:    "",
			service:    nil,
			logger:     zap.NewNop(),
			auditor:    nil,
			privateKey: gotPrivateKey,
		}

		rr := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/updates", bytes.NewReader(testRubbishPayload))

		next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		})
		h.decryptMiddleware(next).ServeHTTP(rr, req)
		require.Equal(t, http.StatusBadRequest, rr.Code)
	})
	t.Run("short-body", func(t *testing.T) {
		path, _ := prepareRSAKeys(t, privateKeyCorrectFilename)
		gotPrivateKey, err := LoadPrivateKey(path)
		require.NoError(t, err)

		h := &MetricsHandler{
			hashKey:    "",
			service:    nil,
			logger:     zap.NewNop(),
			auditor:    nil,
			privateKey: gotPrivateKey,
		}

		rr := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/updates", bytes.NewReader(testShortBytes))

		next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		})
		h.decryptMiddleware(next).ServeHTTP(rr, req)
		require.Equal(t, http.StatusBadRequest, rr.Code)
	})
}
