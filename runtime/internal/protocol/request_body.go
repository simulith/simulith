package protocol

import (
	"io"
	"net/http"
)

// ReadRequestBody reads and bounds the request body for AWS protocol handlers.
func ReadRequestBody(r *http.Request) ([]byte, error) {
	if r.Body == nil {
		return []byte{}, nil
	}
	defer r.Body.Close()

	limited := io.LimitReader(r.Body, maxRequestBodyBytes+1)
	data, err := io.ReadAll(limited)
	if err != nil {
		return nil, err
	}
	if len(data) > maxRequestBodyBytes {
		return nil, errRequestTooLarge
	}
	return data, nil
}

// CloneRequestWithBody returns a shallow copy of r with a replayable body.
func CloneRequestWithBody(r *http.Request, body []byte) *http.Request {
	r2 := r.Clone(r.Context())
	r2.Body = io.NopCloser(bytesNewReader(body))
	r2.ContentLength = int64(len(body))
	return r2
}

func bytesNewReader(b []byte) io.ReadCloser {
	return io.NopCloser(newBytesReader(b))
}

type bytesReader struct {
	data []byte
	off  int
}

func newBytesReader(b []byte) *bytesReader {
	return &bytesReader{data: b}
}

func (r *bytesReader) Read(p []byte) (int, error) {
	if r.off >= len(r.data) {
		return 0, io.EOF
	}
	n := copy(p, r.data[r.off:])
	r.off += n
	return n, nil
}
