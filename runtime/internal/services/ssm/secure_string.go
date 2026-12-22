package ssm

import (
	"encoding/base64"
	"fmt"
	"strings"

	"github.com/simulith/simulith/runtime/internal/state"
)

const secureValuePrefix = "simulith-secure:v1:"

// EncryptSecureString stores a mock-encrypted representation for SQLite persistence.
func EncryptSecureString(plaintext string) string {
	return secureValuePrefix + base64.StdEncoding.EncodeToString([]byte(plaintext))
}

// DecryptSecureString returns plaintext from a stored SecureString value.
// Legacy rows stored as plaintext in earlier versions are returned unchanged.
func DecryptSecureString(stored string) (string, error) {
	if !strings.HasPrefix(stored, secureValuePrefix) {
		return stored, nil
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(stored, secureValuePrefix))
	if err != nil {
		return "", fmt.Errorf("invalid SecureString value")
	}
	return string(raw), nil
}

// ParameterAPIValue returns the Value field for API responses.
func ParameterAPIValue(p *state.StoredParameter, withDecryption bool) string {
	if p == nil {
		return ""
	}
	if p.Type != paramTypeSecureString {
		return p.Value
	}
	if withDecryption {
		plain, err := DecryptSecureString(p.Value)
		if err != nil {
			return p.Value
		}
		return plain
	}
	return p.Value
}
