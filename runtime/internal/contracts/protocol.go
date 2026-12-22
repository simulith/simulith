package contracts

import (
	"mime"
	"strings"
)

// JSONProtocol identifies an AWS JSON wire protocol variant.
type JSONProtocol int

const (
	JSONProtocolUnknown JSONProtocol = iota
	JSONProtocol10                 // awsJson1_0 — application/x-amz-json-1.0
	JSONProtocol11                 // awsJson1_1 — application/x-amz-json-1.1
)

const (
	MediaTypeJSON10 = "application/x-amz-json-1.0"
	MediaTypeJSON11 = "application/x-amz-json-1.1"
)

// MediaType returns the response Content-Type for the protocol.
func (p JSONProtocol) MediaType() string {
	switch p {
	case JSONProtocol10:
		return MediaTypeJSON10
	case JSONProtocol11:
		return MediaTypeJSON11
	default:
		return ""
	}
}

// ParseMediaType maps an AWS JSON Content-Type header to a protocol variant.
// Parameters such as charset are ignored (e.g. application/x-amz-json-1.0; charset=utf-8).
func ParseMediaType(contentType string) JSONProtocol {
	contentType = strings.TrimSpace(contentType)
	if contentType == "" {
		return JSONProtocolUnknown
	}

	mediaType, _, err := mime.ParseMediaType(contentType)
	if err != nil {
		return JSONProtocolUnknown
	}

	switch mediaType {
	case MediaTypeJSON10:
		return JSONProtocol10
	case MediaTypeJSON11:
		return JSONProtocol11
	default:
		return JSONProtocolUnknown
	}
}
