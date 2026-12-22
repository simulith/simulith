package state

import (
	"context"
	"errors"
)

var (
	ErrRDSSubnetGroupNotFound    = errors.New("rds db subnet group not found")
	ErrRDSParameterGroupNotFound = errors.New("rds db parameter group not found")
	ErrRDSInstanceNotFound       = errors.New("rds db instance not found")
	ErrRDSInstanceAlreadyExists  = errors.New("rds db instance already exists")
	ErrRDSSubnetGroupExists      = errors.New("rds db subnet group already exists")
	ErrRDSParameterGroupExists   = errors.New("rds db parameter group already exists")
	ErrRDSProxyNotFound          = errors.New("rds db proxy not found")
	ErrRDSProxyAlreadyExists     = errors.New("rds db proxy already exists")
	ErrRDSProxyTargetNotFound    = errors.New("rds db proxy target not found")
	ErrRDSProxyTargetExists      = errors.New("rds db proxy target already exists")
)

// StoredRDSSubnetGroup is a DB subnet group.
type StoredRDSSubnetGroup struct {
	Name        string
	Description string
	SubnetIDs   []string
	ARN         string
	CreatedAt   string
}

// StoredRDSParameter is a user-set DB parameter (ModifyDBParameterGroup).
type StoredRDSParameter struct {
	ParameterName  string `json:"ParameterName"`
	ParameterValue string `json:"ParameterValue"`
	ApplyMethod    string `json:"ApplyMethod"`
}

// StoredRDSParameterGroup is a DB parameter group.
type StoredRDSParameterGroup struct {
	Name        string
	Family      string
	Description string
	ARN         string
	CreatedAt   string
	Parameters  []StoredRDSParameter
}

// StoredRDSInstance is a Postgres DB instance with sidecar metadata.
type StoredRDSInstance struct {
	Identifier          string
	ResourceID          string
	ARN                 string
	Engine              string
	EngineVersion       string
	InstanceClass       string
	AllocatedStorage    int
	StorageType         string
	StorageEncrypted    bool
	DBName              string
	MasterUsername      string
	MasterPassword      string
	Port                int
	SubnetGroupName     string
	VpcSecurityGroupIDs []string
	ParameterGroupName  string
	PubliclyAccessible  bool
	Status              string
	EndpointAddress     string
	EndpointPort        int
	ContainerName       string
	HostPort            int
	SkipFinalSnapshot   bool
	CreatedAt           string

	MaxAllocatedStorage          int
	BackupRetentionPeriod        int
	PreferredBackupWindow        string
	PreferredMaintenanceWindow   string
	CopyTagsToSnapshot           bool
	AutoMinorVersionUpgrade      bool
	AllowMajorVersionUpgrade     bool
	DeletionProtection           bool
	MonitoringInterval           int
	EnabledCloudwatchLogsExports []string
	PerformanceInsightsEnabled   bool
}

// StoredRDSProxyAuth is proxy authentication metadata.
type StoredRDSProxyAuth struct {
	AuthScheme string
	SecretArn  string
	IAMAuth    string
}

// StoredRDSProxyPoolConfig is default target-group connection pool metadata.
type StoredRDSProxyPoolConfig struct {
	MaxConnectionsPercent     int
	MaxIdleConnectionsPercent int
	ConnectionBorrowTimeout   int
	InitQuery                 string
	SessionPinningFilters     []string
}

// StoredRDSProxy is an RDS Proxy with local TCP relay metadata.
type StoredRDSProxy struct {
	Name                string
	ARN                 string
	EngineFamily        string
	RoleArn             string
	VpcSubnetIDs        []string
	VpcSecurityGroupIDs []string
	RequireTLS          bool
	Auths               []StoredRDSProxyAuth
	Status              string
	EndpointAddress     string
	EndpointPort        int
	TargetGroupName     string
	CreatedAt           string

	IdleClientTimeout    int
	DebugLogging         bool
	ConnectionPoolConfig StoredRDSProxyPoolConfig
}

// StoredRDSProxyTarget links a proxy to a DB instance target.
type StoredRDSProxyTarget struct {
	ProxyName            string
	TargetGroupName      string
	DBInstanceIdentifier string
	Port                 int
	TargetType           string
	RegisteredAt         string
}

// RDSStore persists RDS metadata.
type RDSStore interface {
	CreateSubnetGroup(ctx context.Context, g StoredRDSSubnetGroup) error
	GetSubnetGroup(ctx context.Context, name string) (*StoredRDSSubnetGroup, error)
	ListSubnetGroups(ctx context.Context, names []string) ([]StoredRDSSubnetGroup, error)
	UpdateSubnetGroup(ctx context.Context, name string, description string, subnetIDs []string, updateDescription, updateSubnets bool) error
	DeleteSubnetGroup(ctx context.Context, name string) error

	CreateParameterGroup(ctx context.Context, g StoredRDSParameterGroup) error
	GetParameterGroup(ctx context.Context, name string) (*StoredRDSParameterGroup, error)
	ListParameterGroups(ctx context.Context, names []string) ([]StoredRDSParameterGroup, error)
	UpdateParameterGroupParameters(ctx context.Context, name string, params []StoredRDSParameter) error
	DeleteParameterGroup(ctx context.Context, name string) error

	CreateInstance(ctx context.Context, inst StoredRDSInstance) error
	GetInstance(ctx context.Context, identifier string) (*StoredRDSInstance, error)
	ListInstances(ctx context.Context, identifiers []string) ([]StoredRDSInstance, error)
	UpdateInstance(ctx context.Context, inst StoredRDSInstance) error
	DeleteInstance(ctx context.Context, identifier string) error

	CreateProxy(ctx context.Context, proxy StoredRDSProxy) error
	GetProxy(ctx context.Context, name string) (*StoredRDSProxy, error)
	ListProxies(ctx context.Context, names []string) ([]StoredRDSProxy, error)
	UpdateProxy(ctx context.Context, proxy StoredRDSProxy) error
	DeleteProxy(ctx context.Context, name string) error

	RegisterProxyTarget(ctx context.Context, target StoredRDSProxyTarget) error
	ListProxyTargets(ctx context.Context, proxyName, targetGroupName string) ([]StoredRDSProxyTarget, error)
	DeregisterProxyTarget(ctx context.Context, proxyName, targetGroupName, dbInstanceIdentifier string) error

	ClearRDS(ctx context.Context) error
}
