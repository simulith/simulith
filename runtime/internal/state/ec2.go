package state

import (
	"context"
	"errors"
)

// ErrEC2VPCNotFound indicates the VPC does not exist.
var ErrEC2VPCNotFound = errors.New("ec2 vpc not found")

// ErrEC2SubnetNotFound indicates the subnet does not exist.
var ErrEC2SubnetNotFound = errors.New("ec2 subnet not found")

// ErrEC2SecurityGroupNotFound indicates the security group does not exist.
var ErrEC2SecurityGroupNotFound = errors.New("ec2 security group not found")

// ErrEC2InternetGatewayNotFound indicates the internet gateway does not exist.
var ErrEC2InternetGatewayNotFound = errors.New("ec2 internet gateway not found")

// ErrEC2RouteTableNotFound indicates the route table does not exist.
var ErrEC2RouteTableNotFound = errors.New("ec2 route table not found")

// ErrEC2VpcEndpointNotFound indicates the VPC endpoint does not exist.
var ErrEC2VpcEndpointNotFound = errors.New("ec2 vpc endpoint not found")

// ErrEC2AddressNotFound indicates the Elastic IP allocation does not exist.
var ErrEC2AddressNotFound = errors.New("ec2 address not found")

// ErrEC2NatGatewayNotFound indicates the NAT gateway does not exist.
var ErrEC2NatGatewayNotFound = errors.New("ec2 nat gateway not found")

// ErrEC2NetworkAclNotFound indicates the network ACL does not exist.
var ErrEC2NetworkAclNotFound = errors.New("ec2 network acl not found")

// ErrEC2DependencyViolation indicates a resource is still in use.
var ErrEC2DependencyViolation = errors.New("ec2 dependency violation")

// ErrEC2InvalidParameter indicates invalid input.
var ErrEC2InvalidParameter = errors.New("ec2 invalid parameter")

// ErrEC2InstanceNotFound indicates the EC2 instance does not exist.
var ErrEC2InstanceNotFound = errors.New("ec2 instance not found")

// ErrEC2VolumeNotFound indicates the EBS volume does not exist.
var ErrEC2VolumeNotFound = errors.New("ec2 volume not found")

// ErrEC2VolumeInUse indicates the volume is attached.
var ErrEC2VolumeInUse = errors.New("ec2 volume in use")

// ErrEC2VolumeAlreadyAttached indicates the volume is already attached.
var ErrEC2VolumeAlreadyAttached = errors.New("ec2 volume already attached")

// ErrEC2VolumeNotAttached indicates the volume has no attachment.
var ErrEC2VolumeNotAttached = errors.New("ec2 volume not attached")

// StoredEC2VPC is a VPC resource.
type StoredEC2VPC struct {
	VPCID              string
	CIDRBlock          string
	State              string
	EnableDNSSupport   bool
	EnableDNSHostnames bool
	DefaultRouteTable  string
	DefaultNetworkAcl  string
	OwnerID            string
	Tags               map[string]string
	CreatedAt          string
}

// StoredEC2Subnet is a subnet resource.
type StoredEC2Subnet struct {
	SubnetID                string
	VPCID                   string
	CIDRBlock               string
	AvailabilityZone        string
	MapPublicIPOnLaunch     bool
	State                   string
	AvailableIPAddressCount int
	Tags                    map[string]string
	CreatedAt               string
}

// StoredEC2SecurityGroupRule is an ingress or egress rule.
type StoredEC2SecurityGroupRule struct {
	RuleID        string
	GroupID       string
	IsEgress      bool
	IPProtocol    string
	FromPort      int
	ToPort        int
	CIDRIPv4      string
	SourceGroupID string
	Description   string
}

// StoredEC2SecurityGroup is a security group.
type StoredEC2SecurityGroup struct {
	GroupID     string
	VPCID       string
	GroupName   string
	Description string
	Tags        map[string]string
	Rules       []StoredEC2SecurityGroupRule
	CreatedAt   string
}

// StoredEC2InternetGateway is an internet gateway.
type StoredEC2InternetGateway struct {
	IGWID     string
	VPCID     string
	State     string
	Tags      map[string]string
	CreatedAt string
}

// StoredEC2Route is a route table entry.
type StoredEC2Route struct {
	RouteTableID    string
	DestinationCIDR string
	GatewayID       string
	NatGatewayID    string
	State           string
}

// StoredEC2Address is a VPC Elastic IP allocation.
type StoredEC2Address struct {
	AllocationID       string
	PublicIP           string
	Domain             string
	AssociationID      string
	NetworkInterfaceID string
	PrivateIP          string
	NatGatewayID       string
	Tags               map[string]string
	CreatedAt          string
}

// StoredEC2NatGateway is a NAT gateway (metadata only).
type StoredEC2NatGateway struct {
	NatGatewayID       string
	SubnetID           string
	VPCID              string
	State              string
	AllocationID       string
	NetworkInterfaceID string
	PrivateIP          string
	PublicIP           string
	ConnectivityType   string
	Tags               map[string]string
	CreatedAt          string
}

// StoredEC2RouteTableAssociation links a subnet or main VPC to a route table.
type StoredEC2RouteTableAssociation struct {
	AssociationID string
	RouteTableID  string
	SubnetID      string
	Main          bool
}

// StoredEC2RouteTable is a VPC route table.
type StoredEC2RouteTable struct {
	RouteTableID string
	VPCID        string
	Main         bool
	Routes       []StoredEC2Route
	Associations []StoredEC2RouteTableAssociation
	Tags         map[string]string
	CreatedAt    string
}

// StoredEC2NetworkAclEntry is an ingress or egress NACL rule (metadata only).
type StoredEC2NetworkAclEntry struct {
	NetworkAclID  string
	RuleNumber    int
	Protocol      string
	RuleAction    string
	Egress        bool
	CidrBlock     string
	Ipv6CidrBlock string
	FromPort      int
	ToPort        int
}

// StoredEC2NetworkAclAssociation links a subnet to a network ACL.
type StoredEC2NetworkAclAssociation struct {
	AssociationID string
	NetworkAclID  string
	SubnetID      string
}

// StoredEC2NetworkAcl is a VPC network ACL (metadata only; no packet filter).
type StoredEC2NetworkAcl struct {
	NetworkAclID string
	VPCID        string
	IsDefault    bool
	OwnerID      string
	Entries      []StoredEC2NetworkAclEntry
	Associations []StoredEC2NetworkAclAssociation
	Tags         map[string]string
	CreatedAt    string
}

// StoredEC2Volume is a metadata-only EBS volume (no block device).
type StoredEC2Volume struct {
	VolumeID         string
	SizeGiB          int
	AvailabilityZone string
	VolumeType       string
	State            string
	SnapshotID       string
	Encrypted        bool
	InstanceID       string
	DeviceName       string
	Tags             map[string]string
	CreatedAt        string
}

// StoredEC2Instance is an EC2 instance record; with a Docker sidecar, SSH is on 127.0.0.1:SSHHostPort.
type StoredEC2Instance struct {
	InstanceID        string
	ReservationID     string
	ImageID           string
	InstanceType      string
	State             string
	SubnetID          string
	VPCID             string
	SecurityGroupIDs  []string
	PrivateIPAddress  string
	PublicIPAddress   string
	AvailabilityZone  string
	KeyName           string
	SidecarContainer  string
	SSHHostPort       int
	Tags              map[string]string
	CreatedAt         string
}

// StoredEC2VpcEndpoint is a gateway or interface VPC endpoint.
type StoredEC2VpcEndpoint struct {
	VPCEndpointID       string
	VPCID               string
	ServiceName         string
	EndpointType        string
	State               string
	RouteTableIDs       []string
	SubnetIDs           []string
	SecurityGroupIDs    []string
	NetworkInterfaceIDs []string
	PrivateDNSEnabled   bool
	Tags                map[string]string
	CreatedAt           string
}

// EC2Store persists EC2 VPC networking resources.
type EC2Store interface {
	CreateVPC(ctx context.Context, vpc StoredEC2VPC, mainRouteTable StoredEC2RouteTable) error
	GetVPC(ctx context.Context, vpcID string) (*StoredEC2VPC, error)
	ListVPCs(ctx context.Context, vpcIDs []string) ([]StoredEC2VPC, error)
	UpdateVPCAttributes(ctx context.Context, vpcID string, enableDNSSupport, enableDNSHostnames *bool) error
	DeleteVPC(ctx context.Context, vpcID string) error

	CreateSubnet(ctx context.Context, subnet StoredEC2Subnet) error
	GetSubnet(ctx context.Context, subnetID string) (*StoredEC2Subnet, error)
	ListSubnets(ctx context.Context, subnetIDs, vpcIDs []string) ([]StoredEC2Subnet, error)
	DeleteSubnet(ctx context.Context, subnetID string) error

	CreateSecurityGroup(ctx context.Context, sg StoredEC2SecurityGroup) error
	GetSecurityGroup(ctx context.Context, groupID string) (*StoredEC2SecurityGroup, error)
	ListSecurityGroups(ctx context.Context, groupIDs, vpcIDs, groupNames []string) ([]StoredEC2SecurityGroup, error)
	AddSecurityGroupRules(ctx context.Context, groupID string, rules []StoredEC2SecurityGroupRule) error
	RemoveSecurityGroupRules(ctx context.Context, groupID string, rules []StoredEC2SecurityGroupRule) error
	DeleteSecurityGroup(ctx context.Context, groupID string) error

	CreateInternetGateway(ctx context.Context, igw StoredEC2InternetGateway) error
	GetInternetGateway(ctx context.Context, igwID string) (*StoredEC2InternetGateway, error)
	ListInternetGateways(ctx context.Context, igwIDs, vpcIDs []string) ([]StoredEC2InternetGateway, error)
	AttachInternetGateway(ctx context.Context, igwID, vpcID string) error
	DetachInternetGateway(ctx context.Context, igwID, vpcID string) error
	DeleteInternetGateway(ctx context.Context, igwID string) error

	CreateRouteTable(ctx context.Context, rt StoredEC2RouteTable) error
	GetRouteTable(ctx context.Context, routeTableID string) (*StoredEC2RouteTable, error)
	ListRouteTables(ctx context.Context, routeTableIDs, vpcIDs []string) ([]StoredEC2RouteTable, error)
	DeleteRouteTable(ctx context.Context, routeTableID string) error
	PutRoute(ctx context.Context, route StoredEC2Route) error
	DeleteRoute(ctx context.Context, routeTableID, destinationCIDR string) error
	AssociateRouteTable(ctx context.Context, assoc StoredEC2RouteTableAssociation) error
	DisassociateRouteTable(ctx context.Context, associationID string) error

	CreateVpcEndpoint(ctx context.Context, ep StoredEC2VpcEndpoint) error
	GetVpcEndpoint(ctx context.Context, vpcEndpointID string) (*StoredEC2VpcEndpoint, error)
	ListVpcEndpoints(ctx context.Context, vpcEndpointIDs, vpcIDs []string) ([]StoredEC2VpcEndpoint, error)
	UpdateVpcEndpointRouteTables(ctx context.Context, vpcEndpointID string, routeTableIDs []string) error
	UpdateVpcEndpoint(ctx context.Context, ep StoredEC2VpcEndpoint) error
	DeleteVpcEndpoint(ctx context.Context, vpcEndpointID string) error

	CreateAddress(ctx context.Context, addr StoredEC2Address) error
	GetAddress(ctx context.Context, allocationID string) (*StoredEC2Address, error)
	ListAddresses(ctx context.Context, allocationIDs, publicIPs []string) ([]StoredEC2Address, error)
	UpdateAddress(ctx context.Context, addr StoredEC2Address) error
	DeleteAddress(ctx context.Context, allocationID string) error

	CreateNatGateway(ctx context.Context, nat StoredEC2NatGateway) error
	GetNatGateway(ctx context.Context, natGatewayID string) (*StoredEC2NatGateway, error)
	ListNatGateways(ctx context.Context, natGatewayIDs, vpcIDs, subnetIDs []string) ([]StoredEC2NatGateway, error)
	DeleteNatGateway(ctx context.Context, natGatewayID string) error

	CreateNetworkAcl(ctx context.Context, acl StoredEC2NetworkAcl) error
	GetNetworkAcl(ctx context.Context, networkAclID string) (*StoredEC2NetworkAcl, error)
	ListNetworkAcls(ctx context.Context, networkAclIDs, vpcIDs []string) ([]StoredEC2NetworkAcl, error)
	DeleteNetworkAcl(ctx context.Context, networkAclID string) error
	PutNetworkAclEntry(ctx context.Context, entry StoredEC2NetworkAclEntry) error
	DeleteNetworkAclEntry(ctx context.Context, networkAclID string, ruleNumber int, egress bool) error
	ReplaceNetworkAclAssociation(ctx context.Context, associationID, networkAclID string) (string, error)

	PutResourceTags(ctx context.Context, resourceID string, tags map[string]string) error
	ListResourceTags(ctx context.Context, resourceIDs []string) (map[string]map[string]string, error)

	CreateEC2Instance(ctx context.Context, inst StoredEC2Instance) error
	GetEC2Instance(ctx context.Context, instanceID string) (*StoredEC2Instance, error)
	ListEC2Instances(ctx context.Context, instanceIDs, subnetIDs, vpcIDs []string) ([]StoredEC2Instance, error)
	DeleteEC2Instances(ctx context.Context, instanceIDs []string) ([]StoredEC2Instance, error)

	PutEC2KeyPair(ctx context.Context, kp StoredEC2KeyPair) error
	GetEC2KeyPair(ctx context.Context, keyName string) (*StoredEC2KeyPair, error)
	ListEC2KeyPairs(ctx context.Context, names []string) ([]StoredEC2KeyPair, error)
	DeleteEC2KeyPair(ctx context.Context, keyName string) error

	CreateEC2Volume(ctx context.Context, vol StoredEC2Volume) error
	GetEC2Volume(ctx context.Context, volumeID string) (*StoredEC2Volume, error)
	ListEC2Volumes(ctx context.Context, volumeIDs []string) ([]StoredEC2Volume, error)
	DeleteEC2Volume(ctx context.Context, volumeID string) error
	AttachEC2Volume(ctx context.Context, volumeID, instanceID, deviceName string) (*StoredEC2Volume, error)
	DetachEC2Volume(ctx context.Context, volumeID, instanceID string) (*StoredEC2Volume, error)

	CreateEC2LaunchTemplate(ctx context.Context, lt StoredEC2LaunchTemplate) error
	GetEC2LaunchTemplate(ctx context.Context, id, name string) (*StoredEC2LaunchTemplate, error)
	ListEC2LaunchTemplates(ctx context.Context, ids, names []string) ([]StoredEC2LaunchTemplate, error)
	DeleteEC2LaunchTemplate(ctx context.Context, id, name string) error

	CreateAutoScalingGroup(ctx context.Context, g StoredAutoScalingGroup) error
	GetAutoScalingGroup(ctx context.Context, name string) (*StoredAutoScalingGroup, error)
	ListAutoScalingGroups(ctx context.Context, names []string) ([]StoredAutoScalingGroup, error)
	UpdateAutoScalingGroup(ctx context.Context, g StoredAutoScalingGroup) error
	DeleteAutoScalingGroup(ctx context.Context, name string) error
	SetAutoScalingGroupInstances(ctx context.Context, name string, instanceIDs []string) error

	ClearEC2(ctx context.Context) error
}
