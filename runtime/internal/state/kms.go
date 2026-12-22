package state

import (
	"context"
	"errors"
)

var (
	ErrKMSKeyNotFound        = errors.New("kms key not found")
	ErrKMSAliasNotFound      = errors.New("kms alias not found")
	ErrKMSAliasAlreadyExists = errors.New("kms alias already exists")
	ErrKMSKeyHasAliases      = errors.New("kms key has aliases")
)

// StoredKMSKey is a customer master key row.
type StoredKMSKey struct {
	KeyID           string
	ARN             string
	Description     string
	Enabled         bool
	KeyUsage        string
	KeySpec         string
	RotationEnabled bool
	TagsJSON        string
	CreatedAt       string
}

// StoredKMSAlias maps alias/name to a target key ID.
type StoredKMSAlias struct {
	AliasName   string
	TargetKeyID string
	ARN         string
	CreatedAt   string
}

// KMSStore persists KMS keys and aliases in SQLite.
type KMSStore interface {
	CreateKey(ctx context.Context, key StoredKMSKey) error
	GetKey(ctx context.Context, keyIDOrARN string) (*StoredKMSKey, error)
	SetKeyRotation(ctx context.Context, keyIDOrARN string, enabled bool) error
	UpdateKeyTags(ctx context.Context, keyIDOrARN, tagsJSON string) error
	DeleteKey(ctx context.Context, keyIDOrARN string) error
	CreateAlias(ctx context.Context, alias StoredKMSAlias) error
	UpdateAlias(ctx context.Context, aliasName, targetKeyID string) error
	GetAlias(ctx context.Context, aliasName string) (*StoredKMSAlias, error)
	DeleteAlias(ctx context.Context, aliasName string) error
	ListAliases(ctx context.Context, keyID string) ([]StoredKMSAlias, error)
	ClearKMS(ctx context.Context) error
}
