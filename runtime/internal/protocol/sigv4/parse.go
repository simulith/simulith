package sigv4

import (
	"fmt"
	"strings"
	"time"
)

type parsedAuth struct {
	AccessKeyID   string
	Date          string // YYYYMMDD from credential scope
	Region        string
	Service       string
	SignedHeaders []string
	Signature     string
}

func parseAuthorization(header string) (parsedAuth, error) {
	if !strings.HasPrefix(header, algorithm+" ") {
		return parsedAuth{}, fmt.Errorf("unsupported authorization algorithm")
	}

	parts := strings.Split(header[len(algorithm)+1:], ", ")
	fields := make(map[string]string, len(parts))
	for _, part := range parts {
		eq := strings.Index(part, "=")
		if eq <= 0 {
			continue
		}
		fields[strings.TrimSpace(part[:eq])] = strings.TrimSpace(part[eq+1:])
	}

	credential, ok := fields["Credential"]
	if !ok {
		return parsedAuth{}, fmt.Errorf("missing Credential in Authorization")
	}
	signedHeaders, ok := fields["SignedHeaders"]
	if !ok {
		return parsedAuth{}, fmt.Errorf("missing SignedHeaders in Authorization")
	}
	signature, ok := fields["Signature"]
	if !ok {
		return parsedAuth{}, fmt.Errorf("missing Signature in Authorization")
	}

	slash := strings.Index(credential, "/")
	if slash <= 0 {
		return parsedAuth{}, fmt.Errorf("invalid Credential format")
	}
	accessKey := credential[:slash]
	scope := credential[slash+1:]
	scopeParts := strings.Split(scope, "/")
	if len(scopeParts) != 4 || scopeParts[3] != "aws4_request" {
		return parsedAuth{}, fmt.Errorf("invalid credential scope")
	}

	return parsedAuth{
		AccessKeyID:   accessKey,
		Date:          scopeParts[0],
		Region:        scopeParts[1],
		Service:       scopeParts[2],
		SignedHeaders: strings.Split(signedHeaders, ";"),
		Signature:     signature,
	}, nil
}

func validateAmzDate(amzDate string, now time.Time, skew time.Duration) error {
	if len(amzDate) != 16 || amzDate[8] != 'T' || !strings.HasSuffix(amzDate, "Z") {
		return fmt.Errorf("invalid X-Amz-Date format")
	}
	parsed, err := time.Parse("20060102T150405Z", amzDate)
	if err != nil {
		return fmt.Errorf("invalid X-Amz-Date: %w", err)
	}
	diff := now.Sub(parsed)
	if diff < 0 {
		diff = -diff
	}
	if diff > skew {
		return fmt.Errorf("request timestamp outside allowed skew")
	}
	return nil
}
