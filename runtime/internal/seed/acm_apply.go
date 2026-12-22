package seed

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/simulith/simulith/runtime/internal/state"
)

const demoCertificateID = "22222222-2222-4222-8222-222222222222"

func applyACM(ctx context.Context, store *state.SQLiteStore, fixture ACMFixture, opts ApplyOptions) error {
	if len(fixture.Certificates) == 0 {
		return nil
	}

	region := opts.Region
	if region == "" {
		region = "us-east-1"
	}
	accountID := opts.AccountID
	if accountID == "" {
		accountID = defaultAccountID
	}

	for i, certFix := range fixture.Certificates {
		certID := strings.TrimSpace(certFix.CertificateID)
		if certID == "" {
			return fmt.Errorf("acm.certificates[%d].certificateId is required for seed stability", i)
		}
		domainName := seedNormalizeACMDomainName(certFix.DomainName)
		if domainName == "" {
			return fmt.Errorf("acm.certificates[%d].domainName is required", i)
		}
		clientToken := strings.TrimSpace(certFix.ClientToken)
		if clientToken == "" {
			return fmt.Errorf("acm.certificates[%d].clientToken is required", i)
		}

		arn := seedACMCertificateARN(region, accountID, certID)
		if _, err := store.GetCertificate(ctx, arn); err == nil {
			return fmt.Errorf("acm.certificates[%d] %q already exists", i, arn)
		} else if !errors.Is(err, state.ErrACMCertificateNotFound) {
			return fmt.Errorf("acm.certificates[%d] %q: %w", i, arn, err)
		}
		if _, err := store.GetCertificateByClientToken(ctx, clientToken); err == nil {
			return fmt.Errorf("acm.certificates[%d] clientToken %q already exists", i, clientToken)
		} else if !errors.Is(err, state.ErrACMCertificateNotFound) {
			return fmt.Errorf("acm.certificates[%d] clientToken %q: %w", i, clientToken, err)
		}

		sans := seedNormalizeACMSANs(certFix.SubjectAlternativeNames, domainName)
		sansJSON, err := json.Marshal(sans)
		if err != nil {
			return fmt.Errorf("acm.certificates[%d]: marshal sans: %w", i, err)
		}
		optionsJSON, err := seedACMValidationOptionsJSON(domainName, sans)
		if err != nil {
			return fmt.Errorf("acm.certificates[%d]: marshal validation options: %w", i, err)
		}

		status := strings.ToUpper(strings.TrimSpace(certFix.Status))
		if status == "" {
			status = "ISSUED"
		}
		validationMethod := strings.ToUpper(strings.TrimSpace(certFix.ValidationMethod))
		if validationMethod == "" {
			validationMethod = "DNS"
		}

		now := time.Now().UTC().Format(time.RFC3339)
		issuedAt := strings.TrimSpace(certFix.IssuedAt)
		if issuedAt == "" && status == "ISSUED" {
			issuedAt = now
		}

		cert := state.StoredACMCertificate{
			CertificateARN:              arn,
			CertificateID:               certID,
			DomainName:                  domainName,
			SubjectAlternativeNamesJSON: string(sansJSON),
			ValidationMethod:            validationMethod,
			Status:                      status,
			ClientToken:                 clientToken,
			ValidationOptionsJSON:       optionsJSON,
			CreatedAt:                   now,
			IssuedAt:                    issuedAt,
		}
		if err := store.CreateCertificate(ctx, cert); err != nil {
			return fmt.Errorf("acm.certificates[%d] %q: %w", i, arn, err)
		}
	}

	return nil
}

func seedACMCertificateARN(region, accountID, certificateID string) string {
	return fmt.Sprintf("arn:aws:acm:%s:%s:certificate/%s", region, accountID, certificateID)
}

func seedNormalizeACMDomainName(name string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return ""
	}
	return strings.TrimSuffix(name, ".")
}

func seedNormalizeACMSANs(sans []string, primary string) []string {
	seen := map[string]struct{}{primary: {}}
	out := make([]string, 0, len(sans))
	for _, name := range sans {
		name = seedNormalizeACMDomainName(name)
		if name == "" || name == primary {
			continue
		}
		if _, ok := seen[name]; ok {
			continue
		}
		seen[name] = struct{}{}
		out = append(out, name)
	}
	return out
}

func seedACMValidationOptionsJSON(primary string, sans []string) (string, error) {
	domains := append([]string{primary}, sans...)
	options := make([]map[string]any, 0, len(domains))
	for _, domain := range domains {
		options = append(options, map[string]any{
			"DomainName":       domain,
			"ValidationDomain": domain,
			"ValidationStatus": "SUCCESS",
			"ResourceRecord": map[string]any{
				"Name":  seedACMValidationRecordName(domain),
				"Type":  "CNAME",
				"Value": seedACMValidationRecordValue(domain),
			},
		})
	}
	raw, err := json.Marshal(options)
	if err != nil {
		return "", err
	}
	return string(raw), nil
}

func seedACMValidationRecordName(domain string) string {
	domain = seedNormalizeACMDomainName(domain)
	if domain == "" {
		return ""
	}
	return fmt.Sprintf("_simulith-validation.%s.", domain)
}

func seedACMValidationRecordValue(domain string) string {
	domain = seedNormalizeACMDomainName(domain)
	if domain == "" {
		return ""
	}
	return fmt.Sprintf("_simulith.%s.acm-validations.local.", domain)
}
