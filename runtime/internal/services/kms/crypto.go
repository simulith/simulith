package kms

import (
	"encoding/base64"
	"fmt"
	"strings"
)

const ciphertextPrefix = "simulith-kms:v1:"

// EncryptPlaintext wraps plaintext for a CMK (mock symmetric envelope).
func EncryptPlaintext(keyID string, plaintext []byte) []byte {
	payload := ciphertextPrefix + keyID + ":" + base64.StdEncoding.EncodeToString(plaintext)
	return []byte(payload)
}

// DecryptCiphertext extracts plaintext from a mock ciphertext blob.
func DecryptCiphertext(blob []byte) (keyID string, plaintext []byte, err error) {
	text := string(blob)
	if !strings.HasPrefix(text, ciphertextPrefix) {
		return "", nil, fmt.Errorf("invalid ciphertext")
	}
	rest := strings.TrimPrefix(text, ciphertextPrefix)
	i := strings.Index(rest, ":")
	if i <= 0 {
		return "", nil, fmt.Errorf("invalid ciphertext")
	}
	keyID = rest[:i]
	encoded := rest[i+1:]
	plain, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return "", nil, fmt.Errorf("invalid ciphertext")
	}
	return keyID, plain, nil
}
