package state

import (
	"context"
	"errors"
)

var ErrACMCertificateNotFound = errors.New("acm certificate not found")

// StoredACMCertificate is a certificate row.
type StoredACMCertificate struct {
	CertificateARN            string
	CertificateID             string
	DomainName                string
	SubjectAlternativeNamesJSON string
	ValidationMethod          string
	Status                    string
	ClientToken               string
	ValidationOptionsJSON     string
	CreatedAt                 string
	IssuedAt                  string
}

// ACMStore persists ACM certificates in SQLite.
type ACMStore interface {
	CreateCertificate(ctx context.Context, cert StoredACMCertificate) error
	GetCertificate(ctx context.Context, certificateARN string) (*StoredACMCertificate, error)
	GetCertificateByClientToken(ctx context.Context, clientToken string) (*StoredACMCertificate, error)
	ListCertificates(ctx context.Context) ([]StoredACMCertificate, error)
	UpdateCertificateStatus(ctx context.Context, certificateARN, status, issuedAt string) error
	DeleteCertificate(ctx context.Context, certificateARN string) error
	ClearACM(ctx context.Context) error
}
