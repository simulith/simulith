package state

import (
	"context"
	"errors"
)

// ErrCognitoPoolNotFound indicates the user pool does not exist.
var ErrCognitoPoolNotFound = errors.New("cognito user pool not found")

// ErrCognitoClientNotFound indicates the app client does not exist.
var ErrCognitoClientNotFound = errors.New("cognito user pool client not found")

// ErrCognitoGroupNotFound indicates the group does not exist.
var ErrCognitoGroupNotFound = errors.New("cognito group not found")

// ErrCognitoDomainNotFound indicates the domain does not exist.
var ErrCognitoDomainNotFound = errors.New("cognito user pool domain not found")

// ErrCognitoUserNotFound indicates the user does not exist.
var ErrCognitoUserNotFound = errors.New("cognito user not found")

// ErrCognitoUserExists indicates the username is already taken.
var ErrCognitoUserExists = errors.New("cognito user already exists")

// StoredCognitoUserPool is a Cognito user pool row.
type StoredCognitoUserPool struct {
	ID            string
	Name          string
	ARN           string
	ConfigJSON    string
	JWKSJSON      string
	PrivateKeyPEM string
	TagsJSON      string
	CreatedAt     string
}

// StoredCognitoUserPoolClient is an app client row.
type StoredCognitoUserPoolClient struct {
	ClientID   string
	UserPoolID string
	ClientName string
	ConfigJSON string
	CreatedAt  string
}

// StoredCognitoGroup is a user pool group row.
type StoredCognitoGroup struct {
	UserPoolID  string
	GroupName   string
	Description string
	Precedence  *int64
	CreatedAt   string
}

// StoredCognitoDomain is a hosted UI domain row (metadata only).
type StoredCognitoDomain struct {
	Domain     string
	UserPoolID string
	CreatedAt  string
}

// StoredCognitoUser is a user pool user (Admin* APIs).
type StoredCognitoUser struct {
	UserPoolID     string
	Username       string
	Sub            string
	Enabled        bool
	UserStatus     string
	Password       string // local-only plaintext
	AttributesJSON string // AWS AttributeType array JSON
	CreatedAt      string
	UpdatedAt      string
}

// CognitoStore persists Cognito Identity Provider resources.
type CognitoStore interface {
	CreateUserPool(ctx context.Context, pool StoredCognitoUserPool) error
	GetUserPool(ctx context.Context, id string) (*StoredCognitoUserPool, error)
	ListUserPools(ctx context.Context) ([]StoredCognitoUserPool, error)
	DeleteUserPool(ctx context.Context, id string) (bool, error)
	UpdateUserPoolConfig(ctx context.Context, id, configJSON string) error
	UpdateUserPoolTags(ctx context.Context, id, tagsJSON string) error

	CreateUserPoolClient(ctx context.Context, client StoredCognitoUserPoolClient) error
	GetUserPoolClient(ctx context.Context, userPoolID, clientID string) (*StoredCognitoUserPoolClient, error)
	ListUserPoolClients(ctx context.Context, userPoolID string) ([]StoredCognitoUserPoolClient, error)
	DeleteUserPoolClient(ctx context.Context, userPoolID, clientID string) (bool, error)
	UpdateUserPoolClient(ctx context.Context, client StoredCognitoUserPoolClient) error

	CreateGroup(ctx context.Context, group StoredCognitoGroup) error
	GetGroup(ctx context.Context, userPoolID, groupName string) (*StoredCognitoGroup, error)
	ListGroups(ctx context.Context, userPoolID string) ([]StoredCognitoGroup, error)
	DeleteGroup(ctx context.Context, userPoolID, groupName string) (bool, error)

	CreateUserPoolDomain(ctx context.Context, domain StoredCognitoDomain) error
	GetUserPoolDomain(ctx context.Context, domain string) (*StoredCognitoDomain, error)
	DeleteUserPoolDomain(ctx context.Context, domain string) (bool, error)

	CreateUser(ctx context.Context, user StoredCognitoUser) error
	GetUser(ctx context.Context, userPoolID, username string) (*StoredCognitoUser, error)
	UpdateUser(ctx context.Context, user StoredCognitoUser) error
	ListUsers(ctx context.Context, userPoolID string, limit, offset int) ([]StoredCognitoUser, error)

	ClearCognito(ctx context.Context) error
}
