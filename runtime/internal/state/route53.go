package state

import (
	"context"
	"errors"
)

var (
	ErrRoute53ZoneNotFound      = errors.New("route53 hosted zone not found")
	ErrRoute53RecordNotFound    = errors.New("route53 record not found")
	ErrRoute53ZoneAlreadyExists = errors.New("route53 hosted zone already exists")
	ErrRoute53ZoneNotEmpty      = errors.New("route53 hosted zone not empty")
)

// StoredRoute53HostedZone is a public hosted zone row.
type StoredRoute53HostedZone struct {
	ZoneID          string
	Name            string
	CallerReference string
	PrivateZone     bool
	Comment         string
	CreatedAt       string
}

// Route53AliasTarget is an alias record target (CloudFront, ELB, etc.).
type Route53AliasTarget struct {
	HostedZoneId         string `json:"HostedZoneId"`
	DNSName              string `json:"DNSName"`
	EvaluateTargetHealth bool   `json:"EvaluateTargetHealth"`
}

// Route53RecordData is stored in RecordsJSON — plain values or alias target.
type Route53RecordData struct {
	Values []string            `json:"values,omitempty"`
	Alias  *Route53AliasTarget `json:"alias,omitempty"`
}

// StoredRoute53RecordSet is a resource record set row (A/CNAME/alias subset).
type StoredRoute53RecordSet struct {
	ZoneID      string
	Name        string
	Type        string
	TTL         int64
	RecordsJSON string
}

// Route53Store persists Route 53 hosted zones and record sets in SQLite.
type Route53Store interface {
	CreateHostedZone(ctx context.Context, zone StoredRoute53HostedZone) error
	GetHostedZoneByCallerReference(ctx context.Context, callerReference string) (*StoredRoute53HostedZone, error)
	GetHostedZone(ctx context.Context, zoneID string) (*StoredRoute53HostedZone, error)
	ListHostedZones(ctx context.Context) ([]StoredRoute53HostedZone, error)
	UpsertRecordSet(ctx context.Context, record StoredRoute53RecordSet) error
	DeleteRecordSet(ctx context.Context, zoneID, name, recordType string) error
	GetRecordSet(ctx context.Context, zoneID, name, recordType string) (*StoredRoute53RecordSet, error)
	ListRecordSets(ctx context.Context, zoneID string) ([]StoredRoute53RecordSet, error)
	DeleteHostedZone(ctx context.Context, zoneID string) error
	ClearRoute53(ctx context.Context) error
}
