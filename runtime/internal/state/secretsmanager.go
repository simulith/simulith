package state

import (
	"context"
	"errors"
)

// ErrSecretNotFound indicates the secret does not exist.
var ErrSecretNotFound = errors.New("secret not found")

// StoredSecret is a Secrets Manager secret row.
type StoredSecret struct {
	ARN          string
	Name         string
	SecretString string
	Description  string
	VersionID    string
	KmsKeyId     string
	TagsJSON     string
	CreatedAt    string
}

// SecretsManagerStore persists Secrets Manager secrets in SQLite.
type SecretsManagerStore interface {
	CreateSecret(ctx context.Context, secret StoredSecret) error
	GetSecretByName(ctx context.Context, name string) (*StoredSecret, error)
	GetSecretByARN(ctx context.Context, arn string) (*StoredSecret, error)
	ListSecrets(ctx context.Context) ([]StoredSecret, error)
	UpdateSecretValue(ctx context.Context, nameOrARN, secretString, versionID, changedAt string) error
	UpdateSecretTags(ctx context.Context, arn, tagsJSON string) error
	DeleteSecret(ctx context.Context, nameOrARN string) (bool, error)
	ClearSecretsManager(ctx context.Context) error
}
