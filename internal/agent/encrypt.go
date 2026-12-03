package agent

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"os"
)

var (
	errWrongKeyType = errors.New("the public key is not RSA")
	errNoKey        = errors.New("no key is provided")
	errDecodePEM    = errors.New("failed to decode PEM block")
	gcmNonceSize    = 12
)

func LoadPublicKey(keyPath string) (*rsa.PublicKey, error) {
	file, err := os.ReadFile(keyPath)
	if err != nil {
		return nil, err
	}
	block, _ := pem.Decode(file)
	if block == nil {
		return nil, errDecodePEM
	}

	pub, err := x509.ParsePKIXPublicKey(block.Bytes)
	if err != nil {
		return nil, err
	}
	pubPKCS, ok := pub.(*rsa.PublicKey)
	if !ok {
		return nil, errWrongKeyType
	}

	return pubPKCS, nil
}

func generateRandom(size int) ([]byte, error) {
	// Generate cryptographically strong random bytes in b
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

	// generating number used once for gcm
	// Nonce must be unique per message.
	nonce, err := generateRandom(aesgcm.NonceSize())
	if err != nil {
		return nil, err
	}

	// Encrypt the body; the returned ciphertext is appended with the auth tag.
	encryptedBody := aesgcm.Seal(nil, nonce, body, nil)

	// Encrypt the session key with RSA-OAEP: body stays small, no RSA size limit.
	encryptedSessionKey, err := rsa.EncryptOAEP(sha256.New(), rand.Reader, publicKey, key, nil)
	if err != nil {
		return nil, err
	}

	//  Wire format: encryptedSessionKey | nonce | encryptedBody.
	encryptedMessage := append(encryptedSessionKey, nonce...)     // key | nonce
	encryptedMessage = append(encryptedMessage, encryptedBody...) // key | nonce | body

	return encryptedMessage, nil
}
