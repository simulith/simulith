package sigv4

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestVerifier_disabledAcceptsUnsigned(t *testing.T) {
	t.Parallel()

	v := NewVerifier(Config{ValidateSignatures: false})
	req := httptest.NewRequest(http.MethodPost, "/", bytes.NewReader([]byte(`{}`)))

	if err := v.Verify(req, []byte(`{}`), "dynamodb"); err != nil {
		t.Fatalf("expected no error when disabled, got %v", err)
	}
}

func TestVerifier_enabledRejectsUnsigned(t *testing.T) {
	t.Parallel()

	v := NewVerifier(Config{
		ValidateSignatures: true,
		AccessKeyID:        "test",
		SecretAccessKey:    "secret",
		Region:             "us-east-1",
	})
	req := httptest.NewRequest(http.MethodPost, "/", bytes.NewReader([]byte(`{}`)))

	if err := v.Verify(req, []byte(`{}`), "dynamodb"); err == nil {
		t.Fatal("expected error for unsigned request")
	}
}

func TestVerifier_validSignature(t *testing.T) {
	t.Parallel()

	const (
		accessKey = "test"
		secretKey = "secret"
		region    = "us-east-1"
		service   = "dynamodb"
	)

	body := []byte(`{"TableName":"demo"}`)
	req := httptest.NewRequest(http.MethodPost, "/", bytes.NewReader(body))
	req.Host = "127.0.0.1:4566"
	req.Header.Set("Host", "127.0.0.1:4566")
	req.Header.Set("Content-Type", "application/x-amz-json-1.0")
	req.Header.Set("X-Amz-Target", "DynamoDB_20120810.DescribeTable")

	fixed := time.Now().UTC().Truncate(time.Second)
	if err := SignRequest(req, body, accessKey, secretKey, region, service, fixed); err != nil {
		t.Fatalf("SignRequest: %v", err)
	}

	v := NewVerifier(Config{
		ValidateSignatures: true,
		AccessKeyID:        accessKey,
		SecretAccessKey:    secretKey,
		Region:             region,
		ClockSkew:          24 * time.Hour,
	})

	if err := v.Verify(req, body, service); err != nil {
		t.Fatalf("Verify: %v", err)
	}
}

func TestVerifier_tamperedBodyRejected(t *testing.T) {
	t.Parallel()

	const (
		accessKey = "test"
		secretKey = "secret"
	)

	body := []byte(`{"TableName":"demo"}`)
	req := httptest.NewRequest(http.MethodPost, "/", bytes.NewReader(body))
	req.Host = "127.0.0.1:4566"
	req.Header.Set("Host", "127.0.0.1:4566")
	req.Header.Set("Content-Type", "application/x-amz-json-1.0")
	req.Header.Set("X-Amz-Target", "DynamoDB_20120810.DescribeTable")

	fixed := time.Now().UTC().Truncate(time.Second)
	if err := SignRequest(req, body, accessKey, secretKey, "us-east-1", "dynamodb", fixed); err != nil {
		t.Fatalf("SignRequest: %v", err)
	}

	v := NewVerifier(Config{
		ValidateSignatures: true,
		AccessKeyID:        accessKey,
		SecretAccessKey:    secretKey,
		ClockSkew:          24 * time.Hour,
	})

	tampered := []byte(`{"TableName":"other"}`)
	if err := v.Verify(req, tampered, "dynamodb"); err == nil {
		t.Fatal("expected payload hash mismatch")
	}
}

func TestVerifier_wrongSecretRejected(t *testing.T) {
	t.Parallel()

	body := []byte(`{}`)
	req := httptest.NewRequest(http.MethodPost, "/", bytes.NewReader(body))
	req.Host = "127.0.0.1:4566"
	req.Header.Set("Host", "127.0.0.1:4566")
	req.Header.Set("Content-Type", "application/x-amz-json-1.0")
	req.Header.Set("X-Amz-Target", "DynamoDB_20120810.PutItem")

	fixed := time.Now().UTC().Truncate(time.Second)
	if err := SignRequest(req, body, "test", "secret", "us-east-1", "dynamodb", fixed); err != nil {
		t.Fatalf("SignRequest: %v", err)
	}

	v := NewVerifier(Config{
		ValidateSignatures: true,
		AccessKeyID:        "test",
		SecretAccessKey:    "wrong",
		ClockSkew:          24 * time.Hour,
	})

	if err := v.Verify(req, body, "dynamodb"); err == nil {
		t.Fatal("expected signature mismatch")
	}
}

func TestVerifier_serviceMismatch(t *testing.T) {
	t.Parallel()

	body := []byte(`{}`)
	req := httptest.NewRequest(http.MethodPost, "/", bytes.NewReader(body))
	req.Host = "127.0.0.1:4566"
	req.Header.Set("Host", "127.0.0.1:4566")
	req.Header.Set("Content-Type", "application/x-amz-json-1.1")
	req.Header.Set("X-Amz-Target", "AmazonSSM.GetParameter")

	fixed := time.Now().UTC().Truncate(time.Second)
	if err := SignRequest(req, body, "test", "secret", "us-east-1", "ssm", fixed); err != nil {
		t.Fatalf("SignRequest: %v", err)
	}

	v := NewVerifier(Config{
		ValidateSignatures: true,
		AccessKeyID:        "test",
		SecretAccessKey:    "secret",
		ClockSkew:          24 * time.Hour,
	})

	if err := v.Verify(req, body, "dynamodb"); err == nil {
		t.Fatal("expected service mismatch")
	}
}

func TestVerifier_unsignedPayload(t *testing.T) {
	t.Parallel()

	const (
		accessKey = "test"
		secretKey = "secret"
	)

	body := []byte(`{"TableName":"demo"}`)
	req := httptest.NewRequest(http.MethodPost, "/", bytes.NewReader(body))
	req.Host = "127.0.0.1:4566"
	req.Header.Set("Host", "127.0.0.1:4566")
	req.Header.Set("Content-Type", "application/x-amz-json-1.0")
	req.Header.Set("X-Amz-Target", "DynamoDB_20120810.DescribeTable")

	fixed := time.Now().UTC().Truncate(time.Second)
	if err := SignRequestWithPayloadHash(req, body, accessKey, secretKey, "us-east-1", "dynamodb", fixed, unsignedPayload); err != nil {
		t.Fatalf("SignRequestWithPayloadHash: %v", err)
	}

	v := NewVerifier(Config{
		ValidateSignatures: true,
		AccessKeyID:        accessKey,
		SecretAccessKey:    secretKey,
		ClockSkew:          24 * time.Hour,
	})

	if err := v.Verify(req, body, "dynamodb"); err != nil {
		t.Fatalf("Verify: %v", err)
	}
}
