package s3

import (
	"errors"
	"io"
	"net/http"
)

func readDecodedObjectBody(r *http.Request) ([]byte, error) {
	raw, err := io.ReadAll(r.Body)
	if err != nil {
		return nil, err
	}
	decoded, err := decodeObjectRequestBody(r, raw)
	if err != nil {
		if errors.Is(err, ErrMalformedAWSChunked) {
			return nil, err
		}
		return nil, err
	}
	return decoded, nil
}