package state

import (
	"context"
	"errors"
)

var (
	ErrIAMRoleNotFound            = errors.New("iam role not found")
	ErrIAMRoleAlreadyExists       = errors.New("iam role already exists")
	ErrIAMPolicyNotFound          = errors.New("iam policy not found")
	ErrIAMPolicyAlreadyExists     = errors.New("iam policy already exists")
	ErrIAMAttachmentNotFound      = errors.New("iam role policy attachment not found")
	ErrIAMAttachmentAlreadyExists = errors.New("iam role policy attachment already exists")
	ErrIAMInlinePolicyNotFound    = errors.New("iam inline policy not found")
	ErrIAMDeleteConflict          = errors.New("iam delete conflict")
)

const DefaultIAMMaxSessionDuration = 3600

// StoredIAMRole is an IAM role.
type StoredIAMRole struct {
	Name                string
	Path                string
	RoleID              string
	ARN                 string
	AssumeRolePolicyDoc string
	Description         string
	MaxSessionDuration    int
	CreatedAt           string
}

// IAMRoleUpdates holds optional fields for UpdateRole.
type IAMRoleUpdates struct {
	MaxSessionDuration    *int
	Description           *string
	AssumeRolePolicyDoc *string
}

// StoredIAMPolicy is a customer managed IAM policy.
type StoredIAMPolicy struct {
	Name             string
	Path             string
	PolicyID         string
	ARN              string
	Document         string
	Description      string
	DefaultVersionID string
	CreatedAt        string
	UpdatedAt        string
}

// StoredIAMRolePolicyAttachment links a role to a managed policy ARN.
type StoredIAMRolePolicyAttachment struct {
	RoleName  string
	PolicyARN string
}

// StoredIAMRoleInlinePolicy is an inline (role-embedded) policy document.
type StoredIAMRoleInlinePolicy struct {
	RoleName   string
	PolicyName string
	Document   string
}

// IAMStore persists IAM metadata.
type IAMStore interface {
	CreateRole(ctx context.Context, role StoredIAMRole) error
	GetRole(ctx context.Context, name string) (*StoredIAMRole, error)
	UpdateRole(ctx context.Context, name string, updates IAMRoleUpdates) (*StoredIAMRole, error)
	ListRoles(ctx context.Context, names []string) ([]StoredIAMRole, error)
	DeleteRole(ctx context.Context, name string) error

	CreatePolicy(ctx context.Context, policy StoredIAMPolicy) error
	GetPolicyByARN(ctx context.Context, arn string) (*StoredIAMPolicy, error)
	GetPolicyByName(ctx context.Context, name string) (*StoredIAMPolicy, error)
	DeletePolicy(ctx context.Context, name string) error

	AttachRolePolicy(ctx context.Context, att StoredIAMRolePolicyAttachment) error
	DetachRolePolicy(ctx context.Context, roleName, policyARN string) error
	ListAttachedRolePolicies(ctx context.Context, roleName string) ([]StoredIAMRolePolicyAttachment, error)
	CountRoleAttachments(ctx context.Context, roleName string) (int, error)
	CountPolicyAttachments(ctx context.Context, policyARN string) (int, error)

	PutRolePolicy(ctx context.Context, policy StoredIAMRoleInlinePolicy) error
	GetRolePolicy(ctx context.Context, roleName, policyName string) (*StoredIAMRoleInlinePolicy, error)
	DeleteRolePolicy(ctx context.Context, roleName, policyName string) error
	ListRolePolicies(ctx context.Context, roleName string) ([]string, error)
	CountRoleInlinePolicies(ctx context.Context, roleName string) (int, error)

	TagRole(ctx context.Context, roleName string, tags map[string]string) error
	ListRoleTags(ctx context.Context, roleName string) (map[string]string, error)
	UntagRole(ctx context.Context, roleName string, tagKeys []string) error

	TagPolicy(ctx context.Context, policyARN string, tags map[string]string) error
	ListPolicyTags(ctx context.Context, policyARN string) (map[string]string, error)
	UntagPolicy(ctx context.Context, policyARN string, tagKeys []string) error

	ClearIAM(ctx context.Context) error
}
