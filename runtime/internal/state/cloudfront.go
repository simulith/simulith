package state

import (
	"context"
	"errors"
)

var (
	ErrCloudFrontOACNotFound          = errors.New("cloudfront origin access control not found")
	ErrCloudFrontDistributionNotFound = errors.New("cloudfront distribution not found")
)

// StoredCloudFrontOAC is an Origin Access Control row.
type StoredCloudFrontOAC struct {
	ID              string
	Name            string
	Description     string
	OriginType      string
	SigningBehavior string
	SigningProtocol string
	CreatedAt       string
}

// StoredCloudFrontDistribution is a distribution row.
type StoredCloudFrontDistribution struct {
	ID               string
	ARN              string
	DomainName       string
	Status           string
	CallerReference  string
	ConfigJSON       string
	ETag             string
	CreatedAt        string
	LastModifiedTime string
	TagsJSON         string
}

// CloudFrontStore persists CloudFront OACs and distributions.
type CloudFrontStore interface {
	CreateOAC(ctx context.Context, oac StoredCloudFrontOAC) error
	GetOAC(ctx context.Context, id string) (*StoredCloudFrontOAC, error)
	CreateDistribution(ctx context.Context, dist StoredCloudFrontDistribution) error
	UpdateDistribution(ctx context.Context, dist StoredCloudFrontDistribution) error
	GetDistribution(ctx context.Context, id string) (*StoredCloudFrontDistribution, error)
	ListDistributions(ctx context.Context) ([]StoredCloudFrontDistribution, error)
	DeleteDistribution(ctx context.Context, id string) error
	DeleteOAC(ctx context.Context, id string) error
	ClearCloudFront(ctx context.Context) error
}
