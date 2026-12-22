package cognito

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"strings"
	"time"
)

func parsePrivateKeyPEM(pemStr string) (*rsa.PrivateKey, error) {
	block, _ := pem.Decode([]byte(pemStr))
	if block == nil {
		return nil, fmt.Errorf("invalid PEM")
	}
	key, err := x509.ParsePKCS1PrivateKey(block.Bytes)
	if err != nil {
		return nil, err
	}
	return key, nil
}

func jwksKid(jwksJSON string) string {
	var set jwkSet
	if err := json.Unmarshal([]byte(jwksJSON), &set); err != nil || len(set.Keys) == 0 {
		return "simulith-1"
	}
	return set.Keys[0].Kid
}

func signRS256JWT(privatePEM, kid string, claims map[string]any) (string, error) {
	key, err := parsePrivateKeyPEM(privatePEM)
	if err != nil {
		return "", err
	}
	header := map[string]any{"alg": "RS256", "kid": kid, "typ": "JWT"}
	hb, err := json.Marshal(header)
	if err != nil {
		return "", err
	}
	cb, err := json.Marshal(claims)
	if err != nil {
		return "", err
	}
	enc := base64.RawURLEncoding
	signingInput := enc.EncodeToString(hb) + "." + enc.EncodeToString(cb)
	sum := sha256.Sum256([]byte(signingInput))
	sig, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, sum[:])
	if err != nil {
		return "", err
	}
	return signingInput + "." + enc.EncodeToString(sig), nil
}

func verifyRS256JWT(token, jwksJSON, privatePEM string) (map[string]any, error) {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return nil, fmt.Errorf("invalid token")
	}
	key, err := parsePrivateKeyPEM(privatePEM)
	if err != nil {
		return nil, err
	}
	sig, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	if err := rsa.VerifyPKCS1v15(&key.PublicKey, crypto.SHA256, sum[:], sig); err != nil {
		return nil, err
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return nil, err
	}
	var claims map[string]any
	if err := json.Unmarshal(payload, &claims); err != nil {
		return nil, err
	}
	_ = jwksJSON
	return claims, nil
}

func (h *Handler) mintTokens(poolID, privatePEM, jwksJSON, clientID, username, sub string, attrs []map[string]string) (access, id, refresh string, err error) {
	now := time.Now().UTC()
	exp := now.Add(time.Hour)
	kid := jwksKid(jwksJSON)
	iss := fmt.Sprintf("https://cognito-idp.%s.amazonaws.com/%s", h.Region, poolID)

	accessClaims := map[string]any{
		"sub":       sub,
		"iss":       iss,
		"client_id": clientID,
		"token_use": "access",
		"scope":     "openid",
		"auth_time": now.Unix(),
		"iat":       now.Unix(),
		"exp":       exp.Unix(),
		"username":  username,
		"version":   2,
	}
	idClaims := map[string]any{
		"sub":              sub,
		"iss":              iss,
		"aud":              clientID,
		"token_use":        "id",
		"auth_time":        now.Unix(),
		"iat":              now.Unix(),
		"exp":              exp.Unix(),
		"cognito:username": username,
	}
	applyAttributesToIDClaims(idClaims, attrs, sub)
	access, err = signRS256JWT(privatePEM, kid, accessClaims)
	if err != nil {
		return "", "", "", err
	}
	id, err = signRS256JWT(privatePEM, kid, idClaims)
	if err != nil {
		return "", "", "", err
	}
	refresh, err = randomAlnum(32)
	if err != nil {
		return "", "", "", err
	}
	return access, id, refresh, nil
}

func attrValue(attrs []map[string]string, name string) string {
	for _, a := range attrs {
		if a["Name"] == name {
			return a["Value"]
		}
	}
	return ""
}

func applyAttributesToIDClaims(claims map[string]any, attrs []map[string]string, sub string) {
	if _, ok := claims["sub"]; !ok || claims["sub"] == "" {
		claims["sub"] = sub
	}
	for _, a := range attrs {
		name := a["Name"]
		if name == "" {
			continue
		}
		claims[name] = a["Value"]
	}
}
