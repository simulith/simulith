package s3

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func Test_decodeAWSChunked_unsigned(t *testing.T) {
	t.Parallel()
	raw := []byte("3\r\nabc\r\n0\r\n\r\n")
	got, err := decodeAWSChunked(raw, 3)
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	if string(got) != "abc" {
		t.Fatalf("got %q", got)
	}
}

func Test_decodeObjectRequestBody_signedChunkLine(t *testing.T) {
	t.Parallel()
	sig := strings.Repeat("a", 64)
	raw := []byte("3;chunk-signature=" + sig + "\r\nabc\r\n0\r\n\r\n")
	req := httptest.NewRequest("PUT", "/bucket/key", nil)
	req.Header.Set("Content-Encoding", "aws-chunked")
	req.Header.Set("x-amz-decoded-content-length", "3")
	req.Header.Set("x-amz-content-sha256", "STREAMING-AWS4-HMAC-SHA256-PAYLOAD")
	got, err := decodeObjectRequestBody(req, raw)
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	if string(got) != "abc" {
		t.Fatalf("got %q", got)
	}
}

func Test_decodeObjectRequestBody_plainPassthrough(t *testing.T) {
	t.Parallel()
	raw := []byte("plain")
	req := httptest.NewRequest("PUT", "/bucket/key", nil)
	got, err := decodeObjectRequestBody(req, raw)
	if err != nil || string(got) != "plain" {
		t.Fatalf("got %q err %v", got, err)
	}
}