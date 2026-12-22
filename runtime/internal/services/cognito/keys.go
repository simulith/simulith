package cognito

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"math/big"
)

type jwkSet struct {
	Keys []jwk `json:"keys"`
}

type jwk struct {
	Kty string `json:"kty"`
	Kid string `json:"kid"`
	Use string `json:"use"`
	Alg string `json:"alg"`
	N   string `json:"n"`
	E   string `json:"e"`
}

// GeneratePoolKeys creates an RSA JWKS + PEM pair for a local user pool (used by seed).
func GeneratePoolKeys(kid string) (jwksJSON, privatePEM string, err error) {
	return generatePoolKeys(kid)
}

// PoolARN builds a cognito-idp user pool ARN.
func PoolARN(region, accountID, id string) string {
	return poolARN(region, accountID, id)
}

func generatePoolKeys(kid string) (jwksJSON, privatePEM string, err error) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return "", "", err
	}
	if kid == "" {
		kid = "simulith-1"
	}
	n := base64.RawURLEncoding.EncodeToString(key.N.Bytes())
	e := base64.RawURLEncoding.EncodeToString(big.NewInt(int64(key.E)).Bytes())
	set := jwkSet{Keys: []jwk{{
		Kty: "RSA",
		Kid: kid,
		Use: "sig",
		Alg: "RS256",
		N:   n,
		E:   e,
	}}}
	raw, err := json.Marshal(set)
	if err != nil {
		return "", "", err
	}
	der := x509.MarshalPKCS1PrivateKey(key)
	block := &pem.Block{Type: "RSA PRIVATE KEY", Bytes: der}
	return string(raw), string(pem.EncodeToMemory(block)), nil
}

func randomAlnum(n int) (string, error) {
	const chars = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789"
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	for i := range b {
		b[i] = chars[int(b[i])%len(chars)]
	}
	return string(b), nil
}

func poolID(region string) (string, error) {
	suffix, err := randomAlnum(9)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%s_%s", region, suffix), nil
}

func clientID() (string, error) {
	return randomAlnum(26)
}

func poolARN(region, accountID, id string) string {
	return fmt.Sprintf("arn:aws:cognito-idp:%s:%s:userpool/%s", region, accountID, id)
}
