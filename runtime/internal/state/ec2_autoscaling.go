package state

import (
	"context"
	"errors"
)

// ErrAutoScalingGroupNotFound indicates the Auto Scaling group does not exist.
var ErrAutoScalingGroupNotFound = errors.New("autoscaling group not found")

// ErrAutoScalingGroupAlreadyExists indicates a duplicate group name.
var ErrAutoScalingGroupAlreadyExists = errors.New("autoscaling group already exists")

// StoredAutoScalingGroup tracks an EC2 Auto Scaling group in metadata.
type StoredAutoScalingGroup struct {
	AutoScalingGroupName      string
	MinSize                   int
	MaxSize                   int
	DesiredCapacity           int
	LaunchTemplateID          string
	LaunchTemplateName        string
	LaunchTemplateVersion     string
	VPCZoneIdentifier         string
	SubnetIDs                 []string
	AvailabilityZones         []string
	InstanceIDs               []string
	HealthCheckType           string
	HealthCheckGracePeriod    int
	DefaultCooldown           int
	EnabledMetrics            []string
	Tags                      map[string]string
	CreatedAt                 string
}

// AutoScalingStore persists Auto Scaling groups.
type AutoScalingStore interface {
	CreateAutoScalingGroup(ctx context.Context, g StoredAutoScalingGroup) error
	GetAutoScalingGroup(ctx context.Context, name string) (*StoredAutoScalingGroup, error)
	ListAutoScalingGroups(ctx context.Context, names []string) ([]StoredAutoScalingGroup, error)
	UpdateAutoScalingGroup(ctx context.Context, g StoredAutoScalingGroup) error
	DeleteAutoScalingGroup(ctx context.Context, name string) error
	SetAutoScalingGroupInstances(ctx context.Context, name string, instanceIDs []string) error
}