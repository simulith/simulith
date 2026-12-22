package acm

import (
	"fmt"
	"strings"

	"github.com/google/uuid"
)

func newCertificateID() string {
	return uuid.NewString()
}

func certificateARN(region, accountID, certificateID string) string {
	return fmt.Sprintf("arn:aws:acm:%s:%s:certificate/%s", region, accountID, certificateID)
}

func normalizeDomainName(name string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return ""
	}
	return strings.TrimSuffix(name, ".")
}

func validationRecordName(domain string) string {
	domain = normalizeDomainName(domain)
	if domain == "" {
		return ""
	}
	return fmt.Sprintf("_simulith-validation.%s.", domain)
}

func validationRecordValue(domain string) string {
	domain = normalizeDomainName(domain)
	if domain == "" {
		return ""
	}
	return fmt.Sprintf("_simulith.%s.acm-validations.local.", domain)
}
