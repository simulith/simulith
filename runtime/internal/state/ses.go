package state

import (
	"context"
	"errors"
)

// ErrSESIdentityNotFound indicates the identity does not exist.
var ErrSESIdentityNotFound = errors.New("ses identity not found")

// ErrSESTemplateNotFound indicates the template does not exist.
var ErrSESTemplateNotFound = errors.New("ses template not found")

// ErrSESTemplateExists indicates the template name is taken.
var ErrSESTemplateExists = errors.New("ses template already exists")

// StoredSESIdentity is a verified email (or domain) identity.
type StoredSESIdentity struct {
	Identity           string
	VerificationStatus string // Success locally
	CreatedAt          string
}

// StoredSESTemplate is an email template.
type StoredSESTemplate struct {
	Name       string
	Subject    string
	HTML       string
	Text       string
	CreatedAt  string
	UpdatedAt  string
}

// StoredSESOutboxMessage is a captured Send* message (no SMTP).
type StoredSESOutboxMessage struct {
	MessageID    string
	Source       string
	Destinations string // JSON array
	Subject      string
	HTMLBody     string
	TextBody     string
	RawData      string
	TemplateName string
	TemplateData string
	CreatedAt    string
}

// SESStore persists SES Classic resources and outbox.
type SESStore interface {
	PutIdentity(ctx context.Context, id StoredSESIdentity) error
	GetIdentity(ctx context.Context, identity string) (*StoredSESIdentity, error)
	ListIdentities(ctx context.Context) ([]StoredSESIdentity, error)
	DeleteIdentity(ctx context.Context, identity string) (bool, error)

	CreateTemplate(ctx context.Context, t StoredSESTemplate) error
	GetTemplate(ctx context.Context, name string) (*StoredSESTemplate, error)
	UpdateTemplate(ctx context.Context, t StoredSESTemplate) error
	DeleteTemplate(ctx context.Context, name string) (bool, error)
	ListTemplates(ctx context.Context) ([]StoredSESTemplate, error)

	PutOutboxMessage(ctx context.Context, msg StoredSESOutboxMessage) error
	ListOutboxMessages(ctx context.Context, limit int) ([]StoredSESOutboxMessage, error)
	DeleteOutboxMessage(ctx context.Context, messageID string) (bool, error)

	ClearSES(ctx context.Context) error
}
