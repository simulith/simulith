package awserrors

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/simulith/simulith/runtime/internal/contracts"
)

func TestWrite_awsJson10Validation(t *testing.T) {
	t.Parallel()

	rec := httptest.NewRecorder()
	Write(rec, contracts.JSONProtocol10, "com.amazonaws.dynamodb", Validation("missing field"))

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status: got %d", rec.Code)
	}
	if got := rec.Header().Get("Content-Type"); got != contracts.MediaTypeJSON10 {
		t.Fatalf("content-type: got %q", got)
	}
	if got := rec.Header().Get(headerErrorType); got != ShapeValidationException {
		t.Fatalf("x-amzn-errortype: got %q", got)
	}

	var body map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if body["__type"] != "com.amazonaws.dynamodb#ValidationException" {
		t.Fatalf("__type: got %q", body["__type"])
	}
	if body["message"] != "missing field" {
		t.Fatalf("message: got %q", body["message"])
	}
}

func TestWrite_awsJson11Validation(t *testing.T) {
	t.Parallel()

	rec := httptest.NewRecorder()
	Write(rec, contracts.JSONProtocol11, "com.amazonaws.ssm", Validation("bad input"))

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status: got %d", rec.Code)
	}
	if got := rec.Header().Get("Content-Type"); got != contracts.MediaTypeJSON11 {
		t.Fatalf("content-type: got %q", got)
	}

	var body map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if body["__type"] != ShapeValidationException {
		t.Fatalf("__type: got %q", body["__type"])
	}
}

func TestWrite_signatureDoesNotMatch(t *testing.T) {
	t.Parallel()

	rec := httptest.NewRecorder()
	Write(rec, contracts.JSONProtocol10, "com.amazonaws.dynamodb", SignatureDoesNotMatch())

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status: got %d", rec.Code)
	}
	if got := rec.Header().Get(headerErrorType); got != ShapeSignatureDoesNotMatch {
		t.Fatalf("x-amzn-errortype: got %q", got)
	}

	var body map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if body["__type"] != "com.amazonaws.dynamodb#SignatureDoesNotMatch" {
		t.Fatalf("__type: got %q", body["__type"])
	}
	if body["message"] == "" {
		t.Fatal("expected non-empty message")
	}
}

func TestServiceNamespaceFromTarget(t *testing.T) {
	t.Parallel()

	cases := []struct {
		target string
		want   string
	}{
		{"DynamoDB_20120810.PutItem", "com.amazonaws.dynamodb"},
		{"DynamoDBStreams_20120810.GetRecords", "com.amazonaws.dynamodbstreams"},
		{"AmazonSSM.GetParameter", "com.amazonaws.ssm"},
		{"", "com.amazonaws.dynamodb"},
	}
	for _, tc := range cases {
		if got := ServiceNamespaceFromTarget(tc.target); got != tc.want {
			t.Fatalf("target %q: got %q want %q", tc.target, got, tc.want)
		}
	}
}

func TestServiceNamespace(t *testing.T) {
	t.Parallel()

	if got := ServiceNamespace("ssm"); got != "com.amazonaws.ssm" {
		t.Fatalf("got %q", got)
	}
}
