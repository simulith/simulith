package sigv4

import (
	"encoding/hex"
	"fmt"
	"net/http"
	"sort"
	"time"
)

// SignRequest adds SigV4 headers to r for testing and tooling.
func SignRequest(r *http.Request, body []byte, accessKey, secretKey, region, service string, amzDate time.Time) error {
	return SignRequestWithPayloadHash(r, body, accessKey, secretKey, region, service, amzDate, sha256Hex(body))
}

// SignRequestWithPayloadHash signs using an explicit payload hash (e.g. UNSIGNED-PAYLOAD).
func SignRequestWithPayloadHash(r *http.Request, body []byte, accessKey, secretKey, region, service string, amzDate time.Time, payloadHash string) error {
	if region == "" {
		region = "us-east-1"
	}
	date := amzDate.UTC().Format("20060102")
	amzDateStr := amzDate.UTC().Format("20060102T150405Z")

	r.Header.Set("X-Amz-Date", amzDateStr)
	r.Header.Set("X-Amz-Content-Sha256", payloadHash)

	host := r.Header.Get("Host")
	if host == "" {
		host = r.Host
	}
	if host == "" {
		return fmt.Errorf("host required for signing")
	}
	r.Header.Set("Host", host)

	signedHeaderNames := []string{"content-type", "host", "x-amz-content-sha256", "x-amz-date", "x-amz-target"}
	sort.Strings(signedHeaderNames)

	canonical, signedHeaders, err := buildCanonicalRequest(r, signedHeaderNames, payloadHash)
	if err != nil {
		return err
	}

	credentialScope := fmt.Sprintf("%s/%s/%s/aws4_request", date, region, service)
	stringToSign := buildStringToSign(amzDateStr, credentialScope, canonical)
	signingKey := deriveSigningKey(secretKey, date, region, service)
	signature := hex.EncodeToString(hmacSHA256(signingKey, stringToSign))

	credential := fmt.Sprintf("%s/%s", accessKey, credentialScope)
	auth := fmt.Sprintf("%s Credential=%s, SignedHeaders=%s, Signature=%s",
		algorithm, credential, signedHeaders, signature)
	r.Header.Set("Authorization", auth)
	return nil
}
