package sigv4

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"
)

const (
	algorithm       = "AWS4-HMAC-SHA256"
	unsignedPayload = "UNSIGNED-PAYLOAD"
	defaultSkew     = 5 * time.Minute
)

// Config controls optional SigV4 verification.
type Config struct {
	ValidateSignatures bool
	AccessKeyID        string
	SecretAccessKey    string
	Region             string
	ClockSkew          time.Duration
}

// Verifier optionally validates incoming AWS SigV4 requests.
type Verifier struct {
	cfg Config
}

// NewVerifier builds a SigV4 verifier from config.
func NewVerifier(cfg Config) *Verifier {
	if cfg.ClockSkew == 0 {
		cfg.ClockSkew = defaultSkew
	}
	if cfg.Region == "" {
		cfg.Region = "us-east-1"
	}
	return &Verifier{cfg: cfg}
}

// Enabled reports whether signature validation is active.
func (v *Verifier) Enabled() bool {
	return v != nil && v.cfg.ValidateSignatures
}

// Verify checks the request signature when validation is enabled.
// serviceName is the Smithy endpoint prefix (e.g. dynamodb, ssm).
func (v *Verifier) Verify(r *http.Request, body []byte, serviceName string) error {
	if v == nil || !v.cfg.ValidateSignatures {
		return nil
	}
	if strings.TrimSpace(v.cfg.AccessKeyID) == "" || strings.TrimSpace(v.cfg.SecretAccessKey) == "" {
		return fmt.Errorf("signature validation enabled but credentials are not configured")
	}

	authHeader := strings.TrimSpace(r.Header.Get("Authorization"))
	if authHeader == "" {
		return fmt.Errorf("missing Authorization header")
	}

	parsed, err := parseAuthorization(authHeader)
	if err != nil {
		return err
	}

	if parsed.AccessKeyID != v.cfg.AccessKeyID {
		return fmt.Errorf("access key mismatch")
	}

	amzDate := strings.TrimSpace(r.Header.Get("X-Amz-Date"))
	if amzDate == "" {
		return fmt.Errorf("missing X-Amz-Date header")
	}
	if err := validateAmzDate(amzDate, time.Now().UTC(), v.cfg.ClockSkew); err != nil {
		return err
	}

	payloadHash, err := resolvePayloadHash(r, body)
	if err != nil {
		return err
	}

	if serviceName != "" && parsed.Service != serviceName {
		return fmt.Errorf("service mismatch: expected %q, got %q", serviceName, parsed.Service)
	}

	canonical, signedHeaders, err := buildCanonicalRequest(r, parsed.SignedHeaders, payloadHash)
	if err != nil {
		return err
	}

	credentialScope := fmt.Sprintf("%s/%s/%s/aws4_request", parsed.Date, parsed.Region, parsed.Service)
	stringToSign := buildStringToSign(amzDate, credentialScope, canonical)

	signingKey := deriveSigningKey(v.cfg.SecretAccessKey, parsed.Date, parsed.Region, parsed.Service)
	expectedSig := hex.EncodeToString(hmacSHA256(signingKey, stringToSign))

	if !hmac.Equal([]byte(expectedSig), []byte(parsed.Signature)) {
		return fmt.Errorf("signature mismatch")
	}

	_ = signedHeaders // used inside buildCanonicalRequest
	return nil
}

func resolvePayloadHash(r *http.Request, body []byte) (string, error) {
	headerHash := strings.TrimSpace(r.Header.Get("X-Amz-Content-Sha256"))
	computed := sha256Hex(body)

	if headerHash == unsignedPayload {
		return unsignedPayload, nil
	}
	if headerHash == "" {
		return computed, nil
	}
	if headerHash != computed {
		return "", fmt.Errorf("X-Amz-Content-Sha256 does not match request body")
	}
	return headerHash, nil
}

func buildCanonicalRequest(r *http.Request, signedHeaderNames []string, payloadHash string) (string, string, error) {
	method := r.Method
	path := r.URL.Path
	if path == "" {
		path = "/"
	}

	query := r.URL.Query()
	var queryParts []string
	for key := range query {
		queryParts = append(queryParts, fmt.Sprintf("%s=%s", uriEncode(key), uriEncode(query.Get(key))))
	}
	sort.Strings(queryParts)
	canonicalQuery := strings.Join(queryParts, "&")

	names := make([]string, len(signedHeaderNames))
	copy(names, signedHeaderNames)
	sort.Strings(names)

	var canonicalHeaderLines []string
	for _, name := range names {
		value := headerValue(r, name)
		canonicalHeaderLines = append(canonicalHeaderLines, name+":"+strings.TrimSpace(value))
	}
	canonicalHeaders := strings.Join(canonicalHeaderLines, "\n") + "\n"
	signedHeaders := strings.Join(names, ";")

	canonical := strings.Join([]string{
		method,
		path,
		canonicalQuery,
		canonicalHeaders,
		signedHeaders,
		payloadHash,
	}, "\n")

	return canonical, signedHeaders, nil
}

func headerValue(r *http.Request, name string) string {
	lower := strings.ToLower(name)
	if lower == "host" {
		if host := r.Header.Get("Host"); host != "" {
			return host
		}
		return r.Host
	}
	return r.Header.Get(http.CanonicalHeaderKey(name))
}

func buildStringToSign(amzDate, credentialScope, canonicalRequest string) string {
	return strings.Join([]string{
		algorithm,
		amzDate,
		credentialScope,
		sha256Hex([]byte(canonicalRequest)),
	}, "\n")
}

func deriveSigningKey(secret, date, region, service string) []byte {
	kDate := hmacSHA256([]byte("AWS4"+secret), date)
	kRegion := hmacSHA256(kDate, region)
	kService := hmacSHA256(kRegion, service)
	return hmacSHA256(kService, "aws4_request")
}

func hmacSHA256(key []byte, data string) []byte {
	mac := hmac.New(sha256.New, key)
	_, _ = mac.Write([]byte(data))
	return mac.Sum(nil)
}

func sha256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// uriEncode applies AWS SigV4 URI encoding (distinct from PathEscape).
func uriEncode(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '-' || c == '_' || c == '.' || c == '~' {
			b.WriteByte(c)
		} else {
			fmt.Fprintf(&b, "%%%02X", c)
		}
	}
	return b.String()
}
