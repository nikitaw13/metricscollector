package agent

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/pem"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

var (
	publicKeyCorrectFilename = "public.key"
	testPEMData              = "not a pem data"
	testComparableData       = "data to compare"
)

func prepareRSAKeys(t *testing.T, filename string) (keyPath string, want *rsa.PrivateKey) {
	t.Helper()

	pk, err := rsa.GenerateKey(rand.Reader, 1024)
	require.NoError(t, err)
	der, err := x509.MarshalPKIXPublicKey(&pk.PublicKey)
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

func prepareECDSAKeys(t *testing.T, filename string) (keyPath string, want *ecdsa.PrivateKey) {
	t.Helper()

	pk, err := ecdsa.GenerateKey(elliptic.P224(), rand.Reader)
	require.NoError(t, err)
	der, err := x509.MarshalPKIXPublicKey(&pk.PublicKey)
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

func TestLoadPublicKey(t *testing.T) {
	t.Run("RSA-ok", func(t *testing.T) {
		path, wantRSA := prepareRSAKeys(t, publicKeyCorrectFilename)
		got, err := LoadPublicKey(path)
		require.NoError(t, err)
		require.Equal(t, &wantRSA.PublicKey, got)
	})
	t.Run("no-file", func(t *testing.T) {
		_, err := LoadPublicKey("")
		require.ErrorIs(t, err, os.ErrNotExist)

	})
	t.Run("ECDSA-wrong-type", func(t *testing.T) {
		path, _ := prepareECDSAKeys(t, publicKeyCorrectFilename)
		_, err := LoadPublicKey(path)
		require.ErrorIs(t, err, errWrongKeyType)
	})

	t.Run("rubbish-in-file", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), publicKeyCorrectFilename)
		err := os.WriteFile(path, []byte(testPEMData), 0644)
		require.NoError(t, err)
		_, err = LoadPublicKey(path)
		require.EqualError(t, err, errDecodePEM.Error())
	})

}

func Test_encrypt(t *testing.T) {
	_, privateKeyRSA := prepareRSAKeys(t, publicKeyCorrectFilename)

	t.Run("round-trip-success", func(t *testing.T) {
		gotBytes, err := encrypt(&privateKeyRSA.PublicKey, []byte(testComparableData))
		require.NoError(t, err)

		sessionKey, err := rsa.DecryptOAEP(sha256.New(), rand.Reader, privateKeyRSA, gotBytes[:privateKeyRSA.Size()], nil)
		require.NoError(t, err)

		nonce := gotBytes[privateKeyRSA.Size() : privateKeyRSA.Size()+gcmNonceSize]

		aesblock, err := aes.NewCipher(sessionKey)
		require.NoError(t, err)

		aesgcm, err := cipher.NewGCM(aesblock)
		require.NoError(t, err)

		decodedBytes, err := aesgcm.Open(nil, nonce, gotBytes[privateKeyRSA.Size()+gcmNonceSize:], nil)
		require.NoError(t, err)

		require.Equal(t, []byte(testComparableData), decodedBytes)
	})

	t.Run("no-key-provided", func(t *testing.T) {
		_, err := encrypt(nil, []byte(testComparableData))
		require.ErrorIs(t, err, errNoKey)
	})
}
