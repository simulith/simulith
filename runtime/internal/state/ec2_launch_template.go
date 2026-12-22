package state

import (
	"context"
	"errors"
)

// ErrEC2LaunchTemplateNotFound indicates the launch template does not exist.
var ErrEC2LaunchTemplateNotFound = errors.New("ec2 launch template not found")

// StoredEC2LaunchTemplate is a minimal launch template for ASG / RunInstances parity.
type StoredEC2LaunchTemplate struct {
	LaunchTemplateID   string
	LaunchTemplateName string
	DefaultVersion     int
	LatestVersion      int
	ImageID            string
	InstanceType       string
	KeyName            string
	SecurityGroupIDs   []string
	UserData           string
	Tags               map[string]string
	CreatedAt          string
}

// EC2LaunchTemplateStore persists launch templates.
type EC2LaunchTemplateStore interface {
	CreateEC2LaunchTemplate(ctx context.Context, lt StoredEC2LaunchTemplate) error
	GetEC2LaunchTemplate(ctx context.Context, id, name string) (*StoredEC2LaunchTemplate, error)
	ListEC2LaunchTemplates(ctx context.Context, ids, names []string) ([]StoredEC2LaunchTemplate, error)
	DeleteEC2LaunchTemplate(ctx context.Context, id, name string) error
}