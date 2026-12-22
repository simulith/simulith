package contracts

import (
	"fmt"
	"strings"
	"sync"
)

const SQSAPIVersion = "2012-11-05"
const SESAPIVersion = "2010-12-01"
const EC2APIVersion = "2016-11-15"
const AutoScalingAPIVersion = "2011-01-01"
const IAMAPIVersion = "2010-05-08"
const STSAPIVersion = "2011-06-15"
const RDSAPIVersion = "2014-10-31"
const CFNAPIVersion = "2010-05-15"

// MonitoringAPIVersion is the CloudWatch Metrics Query API version.
const MonitoringAPIVersion = "2010-08-01"

// SNSAPIVersion is the Amazon SNS Query API version.
const SNSAPIVersion = "2010-03-31"

// QueryRegistry maps AWS Query Action names to Smithy-derived operations.
type QueryRegistry struct {
	byAction map[string]QueryOperation
}

var (
	defaultQueryRegistry *QueryRegistry
	queryRegistryOnce    sync.Once
	queryRegistryErr     error
)

// DefaultQueryRegistry loads embedded Query-compatible Smithy models once.
func DefaultQueryRegistry() (*QueryRegistry, error) {
	queryRegistryOnce.Do(func() {
		defaultQueryRegistry, queryRegistryErr = LoadQueryRegistry(
			[]ModelSource{{Name: "sqs-2012-11-05", Data: sqsModel}},
		)
		if queryRegistryErr != nil {
			return
		}
		for _, op := range sesQueryOperations() {
			if _, dup := defaultQueryRegistry.byAction[op.Name]; dup {
				queryRegistryErr = fmt.Errorf("duplicate Query action %q registering SES", op.Name)
				return
			}
			defaultQueryRegistry.byAction[op.Name] = op
		}
		for _, op := range ec2QueryOperations() {
			if _, dup := defaultQueryRegistry.byAction[op.Name]; dup {
				queryRegistryErr = fmt.Errorf("duplicate Query action %q registering EC2", op.Name)
				return
			}
			defaultQueryRegistry.byAction[op.Name] = op
		}
		for _, op := range iamQueryOperations() {
			if _, dup := defaultQueryRegistry.byAction[op.Name]; dup {
				queryRegistryErr = fmt.Errorf("duplicate Query action %q registering IAM", op.Name)
				return
			}
			defaultQueryRegistry.byAction[op.Name] = op
		}
		for _, op := range stsQueryOperations() {
			if _, dup := defaultQueryRegistry.byAction[op.Name]; dup {
				queryRegistryErr = fmt.Errorf("duplicate Query action %q registering STS", op.Name)
				return
			}
			defaultQueryRegistry.byAction[op.Name] = op
		}
		for _, op := range rdsQueryOperations() {
			if _, dup := defaultQueryRegistry.byAction[op.Name]; dup {
				queryRegistryErr = fmt.Errorf("duplicate Query action %q registering RDS", op.Name)
				return
			}
			defaultQueryRegistry.byAction[op.Name] = op
		}
		for _, op := range cfnQueryOperations() {
			if _, dup := defaultQueryRegistry.byAction[op.Name]; dup {
				queryRegistryErr = fmt.Errorf("duplicate Query action %q registering CloudFormation", op.Name)
				return
			}
			defaultQueryRegistry.byAction[op.Name] = op
		}
		for _, op := range monitoringQueryOperations() {
			if _, dup := defaultQueryRegistry.byAction[op.Name]; dup {
				queryRegistryErr = fmt.Errorf("duplicate Query action %q registering CloudWatch Metrics", op.Name)
				return
			}
			defaultQueryRegistry.byAction[op.Name] = op
		}
		for _, op := range snsQueryOperations() {
			if _, dup := defaultQueryRegistry.byAction[op.Name]; dup {
				queryRegistryErr = fmt.Errorf("duplicate Query action %q registering SNS", op.Name)
				return
			}
			defaultQueryRegistry.byAction[op.Name] = op
		}
		for _, op := range autoscalingQueryOperations() {
			if _, dup := defaultQueryRegistry.byAction[op.Name]; dup {
				queryRegistryErr = fmt.Errorf("duplicate Query action %q registering Auto Scaling", op.Name)
				return
			}
			defaultQueryRegistry.byAction[op.Name] = op
		}
	})
	return defaultQueryRegistry, queryRegistryErr
}

func snsQueryOperations() []QueryOperation {
	names := []string{
		"CreateTopic",
		"DeleteTopic",
		"ListTopics",
		"GetTopicAttributes",
		"SetTopicAttributes",
		"Publish",
		"Subscribe",
		"GetSubscriptionAttributes",
		"Unsubscribe",
		"ListSubscriptionsByTopic",
	}
	out := make([]QueryOperation, 0, len(names))
	for _, name := range names {
		out = append(out, QueryOperation{
			Name:           name,
			ServiceID:      "SNS",
			EndpointPrefix: "sns",
			APIVersion:     SNSAPIVersion,
		})
	}
	return out
}

func monitoringQueryOperations() []QueryOperation {
	names := []string{
		"PutMetricData",
		"ListMetrics",
		"GetMetricStatistics",
		"GetMetricData",
		"PutMetricAlarm",
		"DescribeAlarms",
		"DeleteAlarms",
		"SetAlarmState",
		"PutDashboard",
		"GetDashboard",
		"ListDashboards",
		"DeleteDashboards",
	}
	out := make([]QueryOperation, 0, len(names))
	for _, name := range names {
		out = append(out, QueryOperation{
			Name:           name,
			ServiceID:      "CloudWatch",
			EndpointPrefix: "monitoring",
			APIVersion:     MonitoringAPIVersion,
		})
	}
	return out
}

func sesQueryOperations() []QueryOperation {
	names := []string{
		"VerifyEmailIdentity",
		"DeleteIdentity",
		"ListIdentities",
		"GetIdentityVerificationAttributes",
		"CreateTemplate",
		"GetTemplate",
		"DeleteTemplate",
		"UpdateTemplate",
		"ListTemplates",
		"SendEmail",
		"SendTemplatedEmail",
		"SendRawEmail",
	}
	out := make([]QueryOperation, 0, len(names))
	for _, name := range names {
		out = append(out, QueryOperation{
			Name:           name,
			ServiceID:      "SES",
			EndpointPrefix: "ses",
			APIVersion:     SESAPIVersion,
		})
	}
	return out
}

func ec2QueryOperations() []QueryOperation {
	names := []string{
		"CreateVpc",
		"DeleteVpc",
		"DescribeVpcs",
		"ModifyVpcAttribute",
		"DescribeVpcAttribute",
		"CreateSubnet",
		"DeleteSubnet",
		"DescribeSubnets",
		"CreateSecurityGroup",
		"DeleteSecurityGroup",
		"DescribeSecurityGroups",
		"AuthorizeSecurityGroupIngress",
		"RevokeSecurityGroupIngress",
		"AuthorizeSecurityGroupEgress",
		"RevokeSecurityGroupEgress",
		"CreateInternetGateway",
		"DeleteInternetGateway",
		"AttachInternetGateway",
		"DetachInternetGateway",
		"DescribeInternetGateways",
		"CreateRouteTable",
		"DeleteRouteTable",
		"DescribeRouteTables",
		"CreateRoute",
		"DeleteRoute",
		"AssociateRouteTable",
		"DisassociateRouteTable",
		"CreateVpcEndpoint",
		"DeleteVpcEndpoints",
		"DescribeVpcEndpoints",
		"ModifyVpcEndpoint",
		"CreateTags",
		"DescribeTags",
		"DescribeNetworkInterfaces",
		"DescribePrefixLists",
		"AllocateAddress",
		"DescribeAddresses",
		"DisassociateAddress",
		"ReleaseAddress",
		"CreateNatGateway",
		"DescribeNatGateways",
		"DeleteNatGateway",
		"DescribeAddressesAttribute",
		"CreateNetworkAcl",
		"DescribeNetworkAcls",
		"DeleteNetworkAcl",
		"CreateNetworkAclEntry",
		"DeleteNetworkAclEntry",
		"ReplaceNetworkAclAssociation",
		"ReplaceNetworkAclEntry",
		"DescribeAvailabilityZones",
		"DescribeImages",
		"DescribeInstances",
		"RunInstances",
		"TerminateInstances",
		"CreateVolume",
		"DescribeVolumes",
		"DeleteVolume",
		"AttachVolume",
		"DetachVolume",
		"ImportKeyPair",
		"DescribeKeyPairs",
		"DeleteKeyPair",
		"CreateLaunchTemplate",
		"DescribeLaunchTemplates",
		"DeleteLaunchTemplate",
	}
	out := make([]QueryOperation, 0, len(names))
	for _, name := range names {
		out = append(out, QueryOperation{
			Name:           name,
			ServiceID:      "EC2",
			EndpointPrefix: "ec2",
			APIVersion:     EC2APIVersion,
		})
	}
	return out
}

func iamQueryOperations() []QueryOperation {
	names := []string{
		"CreateRole",
		"GetRole",
		"UpdateRole",
		"DeleteRole",
		"CreatePolicy",
		"GetPolicy",
		"GetPolicyVersion",
		"ListPolicyVersions",
		"DeletePolicy",
		"AttachRolePolicy",
		"DetachRolePolicy",
		"ListAttachedRolePolicies",
		"PutRolePolicy",
		"GetRolePolicy",
		"DeleteRolePolicy",
		"ListRolePolicies",
		"ListRoles",
		"ListInstanceProfilesForRole",
		"TagRole",
		"ListRoleTags",
		"UntagRole",
		"TagPolicy",
		"ListPolicyTags",
		"UntagPolicy",
	}
	out := make([]QueryOperation, 0, len(names))
	for _, name := range names {
		out = append(out, QueryOperation{
			Name:           name,
			ServiceID:      "IAM",
			EndpointPrefix: "iam",
			APIVersion:     IAMAPIVersion,
		})
	}
	return out
}

func stsQueryOperations() []QueryOperation {
	names := []string{"GetCallerIdentity"}
	out := make([]QueryOperation, 0, len(names))
	for _, name := range names {
		out = append(out, QueryOperation{
			Name:           name,
			ServiceID:      "STS",
			EndpointPrefix: "sts",
			APIVersion:     STSAPIVersion,
		})
	}
	return out
}

func rdsQueryOperations() []QueryOperation {
	names := []string{
		"CreateDBSubnetGroup",
		"DescribeDBSubnetGroups",
		"ModifyDBSubnetGroup",
		"DeleteDBSubnetGroup",
		"CreateDBParameterGroup",
		"DescribeDBParameterGroups",
		"DeleteDBParameterGroup",
		"ModifyDBParameterGroup",
		"DescribeDBParameters",
		"CreateDBInstance",
		"ModifyDBInstance",
		"DescribeDBInstances",
		"DeleteDBInstance",
		"CreateDBProxy",
		"ModifyDBProxy",
		"DescribeDBProxies",
		"DeleteDBProxy",
		"RegisterDBProxyTargets",
		"DescribeDBProxyTargets",
		"DeregisterDBProxyTargets",
		"ModifyDBProxyTargetGroup",
		"DescribeDBProxyTargetGroups",
		"ListTagsForResource",
		"AddTagsToResource",
		"RemoveTagsFromResource",
	}
	out := make([]QueryOperation, 0, len(names))
	for _, name := range names {
		out = append(out, QueryOperation{
			Name:           name,
			ServiceID:      "RDS",
			EndpointPrefix: "rds",
			APIVersion:     RDSAPIVersion,
		})
	}
	return out
}

func cfnQueryOperations() []QueryOperation {
	names := []string{
		"CreateStack",
		"UpdateStack",
		"DeleteStack",
		"DescribeStacks",
		"DescribeStackEvents",
		"DescribeStackResources",
		"DescribeStackResource",
		"ListStackResources",
		"ValidateTemplate",
	}
	out := make([]QueryOperation, 0, len(names))
	for _, name := range names {
		out = append(out, QueryOperation{
			Name:           name,
			ServiceID:      "CloudFormation",
			EndpointPrefix: "cloudformation",
			APIVersion:     CFNAPIVersion,
		})
	}
	return out
}

func autoscalingQueryOperations() []QueryOperation {
	names := []string{
		"CreateAutoScalingGroup",
		"UpdateAutoScalingGroup",
		"DeleteAutoScalingGroup",
		"DescribeAutoScalingGroups",
		"SetDesiredCapacity",
		"DescribeScalingActivities",
		"DescribeAutoScalingInstances",
	}
	out := make([]QueryOperation, 0, len(names))
	for _, name := range names {
		out = append(out, QueryOperation{
			Name:           name,
			ServiceID:      "AutoScaling",
			EndpointPrefix: "autoscaling",
			APIVersion:     AutoScalingAPIVersion,
		})
	}
	return out
}

// LoadQueryRegistry builds an Action index from Query-compatible Smithy models.
func LoadQueryRegistry(sources []ModelSource) (*QueryRegistry, error) {
	byAction := make(map[string]QueryOperation)

	for _, src := range sources {
		ops, version, err := parseSmithyQueryModel(src.Data)
		if err != nil {
			return nil, fmt.Errorf("parse query model %q: %w", src.Name, err)
		}
		for _, op := range ops {
			op.APIVersion = version
			if existing, dup := byAction[op.Name]; dup {
				return nil, fmt.Errorf("duplicate Query action %q in models %q and %q", op.Name, existing.ServiceID, op.ServiceID)
			}
			byAction[op.Name] = op
		}
	}

	return &QueryRegistry{byAction: byAction}, nil
}

// Lookup returns the operation for an Action parameter value.
// Accepts bare operation names (CreateQueue) and SDK-style prefixed names (AmazonSQS.CreateQueue).
func (r *QueryRegistry) Lookup(action string) (QueryOperation, bool) {
	if op, ok := r.byAction[action]; ok {
		return op, true
	}
	if i := strings.LastIndex(action, "."); i >= 0 && i < len(action)-1 {
		op, ok := r.byAction[action[i+1:]]
		return op, ok
	}
	return QueryOperation{}, false
}

// OperationCount returns the number of indexed operations (for tests).
func (r *QueryRegistry) OperationCount() int {
	return len(r.byAction)
}
