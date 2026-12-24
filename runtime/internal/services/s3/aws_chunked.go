package s3

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
)

var (
	ErrMalformedAWSChunked = errors.New("malformed aws-chunked body")
)

func requestUsesAWSChunked(r *http.Request) bool {
	if r == nil {
		return false
	}
	for _, part := range strings.Split(r.Header.Get("Content-Encoding"), ",") {
		if strings.EqualFold(strings.TrimSpace(part), "aws-chunked") {
			return true
		}
	}
	sha := strings.TrimSpace(r.Header.Get("x-amz-content-sha256"))
	return strings.HasPrefix(sha, "STREAMING-")
}

func decodeObjectRequestBody(r *http.Request, raw []byte) ([]byte, error) {
	if !requestUsesAWSChunked(r) {
		return raw, nil
	}
	wantLen := int64(-1)
	if v := strings.TrimSpace(r.Header.Get("x-amz-decoded-content-length")); v != "" {
		n, err := strconv.ParseInt(v, 10, 64)
		if err != nil || n < 0 {
			return nil, fmt.Errorf("%w: invalid x-amz-decoded-content-length", ErrMalformedAWSChunked)
		}
		wantLen = n
	}
	decoded, err := decodeAWSChunked(raw, wantLen)
	if err != nil {
		return nil, err
	}
	if wantLen >= 0 && int64(len(decoded)) != wantLen {
		return nil, fmt.Errorf("%w: decoded length %d != x-amz-decoded-content-length %d", ErrMalformedAWSChunked, len(decoded), wantLen)
	}
	return decoded, nil
}

func decodeAWSChunked(raw []byte, wantLen int64) ([]byte, error) {
	var out bytes.Buffer
	rest := raw
	for {
		lineEnd := bytes.Index(rest, []byte("\r\n"))
		if lineEnd < 0 {
			return nil, fmt.Errorf("%w: missing chunk header line", ErrMalformedAWSChunked)
		}
		line := string(rest[:lineEnd])
		rest = rest[lineEnd+2:]

		sizeHex := line
		if i := strings.IndexByte(line, ';'); i >= 0 {
			sizeHex = line[:i]
		}
		sizeHex = strings.TrimSpace(sizeHex)
		if sizeHex == "" {
			return nil, fmt.Errorf("%w: empty chunk size", ErrMalformedAWSChunked)
		}
		size, err := strconv.ParseInt(sizeHex, 16, 64)
		if err != nil || size < 0 {
			return nil, fmt.Errorf("%w: invalid chunk size %q", ErrMalformedAWSChunked, sizeHex)
		}
		if size == 0 {
			_ = consumeAWSChunkedTrailers(rest)
			break
		}
		if int64(len(rest)) < size+2 {
			return nil, fmt.Errorf("%w: short chunk data", ErrMalformedAWSChunked)
		}
		if _, err := io.CopyN(&out, bytes.NewReader(rest), size); err != nil {
			return nil, fmt.Errorf("%w: %v", ErrMalformedAWSChunked, err)
		}
		rest = rest[size:]
		if !bytes.HasPrefix(rest, []byte("\r\n")) {
			return nil, fmt.Errorf("%w: missing chunk CRLF", ErrMalformedAWSChunked)
		}
		rest = rest[2:]
	}
	if wantLen >= 0 && int64(out.Len()) != wantLen {
		return nil, fmt.Errorf("%w: decoded length %d != expected %d", ErrMalformedAWSChunked, out.Len(), wantLen)
	}
	return out.Bytes(), nil
}

func consumeAWSChunkedTrailers(rest []byte) []byte {
	for {
		lineEnd := bytes.Index(rest, []byte("\r\n"))
		if lineEnd < 0 {
			return nil
		}
		if lineEnd == 0 {
			return rest[2:]
		}
		rest = rest[lineEnd+2:]
	}
}