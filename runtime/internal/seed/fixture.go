package seed

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"os"
	"strings"
)

//go:embed default.json
var defaultFixtureJSON []byte

const fixtureVersion = 1

// Fixture is a v1 seed document.
type Fixture struct {
	Version  int              `json:"version"`
	DynamoDB DynamoDBFixture  `json:"dynamodb"`
	SQS      SQSFixture       `json:"sqs"`
	SSM      SSMFixture       `json:"ssm"`
	S3       S3Fixture        `json:"s3"`
	Lambda         LambdaFixture         `json:"lambda"`
	APIGateway     APIGatewayFixture     `json:"apigateway"`
	SecretsManager SecretsManagerFixture `json:"secretsmanager"`
	EventBridge    EventBridgeFixture    `json:"eventbridge"`
	CloudWatchLogs CloudWatchLogsFixture `json:"cloudwatchLogs"`
	Cognito        CognitoFixture        `json:"cognito"`
	SES            SESFixture            `json:"ses"`
	SNS            SNSFixture            `json:"sns"`
	RDS            RDSFixture            `json:"rds"`
	VPC            VPCFixture            `json:"vpc"`
	IAM            IAMFixture            `json:"iam"`
	KMS            KMSFixture            `json:"kms"`
	Route53        Route53Fixture        `json:"route53"`
	ACM            ACMFixture            `json:"acm"`
	CloudFront     CloudFrontFixture     `json:"cloudfront"`
}

// DynamoDBFixture holds table and item seed data.
type DynamoDBFixture struct {
	Tables []DynamoDBTableFixture `json:"tables"`
}

// DynamoDBTableFixture is one seeded table.
type DynamoDBTableFixture struct {
	Name       string                     `json:"name"`
	Definition json.RawMessage            `json:"definition"`
	Items      []map[string]json.RawMessage `json:"items"`
}

// SQSFixture holds queue and message seed data.
type SQSFixture struct {
	Queues []SQSQueueFixture `json:"queues"`
}

// SQSQueueFixture is one seeded queue.
type SQSQueueFixture struct {
	Name       string              `json:"name"`
	QueueURL   string              `json:"queueUrl"`
	Attributes map[string]string   `json:"attributes"`
	Messages   []SQSMessageFixture `json:"messages"`
}

// SQSMessageFixture is one seeded message.
type SQSMessageFixture struct {
	Body         string `json:"body"`
	DelaySeconds int    `json:"delaySeconds"`
}

// SSMFixture holds parameter seed data.
type SSMFixture struct {
	Parameters []SSMParameterFixture `json:"parameters"`
}

// SSMParameterFixture is one seeded SSM parameter.
type SSMParameterFixture struct {
	Name         string            `json:"name"`
	Type         string            `json:"type"`
	Value        string            `json:"value"`
	Version      int               `json:"version"`
	LastModified string            `json:"lastModified"`
	DataType     string            `json:"dataType"`
	Tags         map[string]string `json:"tags"`
}

// S3Fixture holds bucket and object seed data.
type S3Fixture struct {
	Buckets []S3BucketFixture `json:"buckets"`
}

// S3BucketFixture is one seeded bucket with optional objects and notification config.
type S3BucketFixture struct {
	Name         string                  `json:"name"`
	Objects      []S3ObjectFixture       `json:"objects"`
	Notification *S3NotificationFixture  `json:"notification"`
}

// S3NotificationFixture seeds PutBucketNotificationConfiguration (Lambda targets).
type S3NotificationFixture struct {
	LambdaFunctionConfigurations []S3LambdaNotificationFixture `json:"lambdaFunctionConfigurations"`
}

// S3LambdaNotificationFixture maps S3 events to a Lambda function.
type S3LambdaNotificationFixture struct {
	ID                string   `json:"id"`
	LambdaFunctionArn string   `json:"lambdaFunctionArn"`
	FunctionName      string   `json:"functionName"`
	Events            []string `json:"events"`
	FilterPrefix      string   `json:"filterPrefix"`
	FilterSuffix      string   `json:"filterSuffix"`
}

// S3ObjectFixture is one seeded object (body stored on local filesystem at apply time).
type S3ObjectFixture struct {
	Key         string `json:"key"`
	Body        string `json:"body"`
	ContentType string `json:"contentType"`
}

// LambdaFixture holds Lambda function and event source mapping seed data.
type LambdaFixture struct {
	Functions            []LambdaFunctionFixture    `json:"functions"`
	EventSourceMappings  []LambdaESMFixture         `json:"eventSourceMappings"`
}

// LambdaFunctionFixture is one seeded Lambda function (zip built from handlerSource at apply time).
type LambdaFunctionFixture struct {
	Name           string            `json:"name"`
	Runtime        string            `json:"runtime"`
	Handler        string            `json:"handler"`
	Role           string            `json:"role"`
	Description    string            `json:"description"`
	HandlerSource  string            `json:"handlerSource"`
	Timeout        int               `json:"timeout"`
	MemorySize     int               `json:"memorySize"`
	Environment    map[string]string `json:"environment"`
}

// LambdaESMFixture is one seeded event source mapping (SQS only).
type LambdaESMFixture struct {
	UUID           string `json:"uuid"`
	FunctionName   string `json:"functionName"`
	EventSourceArn string `json:"eventSourceArn"`
	BatchSize      int    `json:"batchSize"`
	Enabled        *bool  `json:"enabled"`
}

// APIGatewayFixture holds REST API seed data.
type APIGatewayFixture struct {
	RestAPIs []APIGatewayRestAPIFixture `json:"restApis"`
}

// APIGatewayRestAPIFixture seeds one REST API with {proxy+} → Lambda and a dev stage.
type APIGatewayRestAPIFixture struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	Description   string `json:"description"`
	ProxyFunction string `json:"proxyFunction"`
	StageName     string `json:"stageName"`
}

// SecretsManagerFixture holds secret seed data.
type SecretsManagerFixture struct {
	Secrets []SecretsManagerSecretFixture `json:"secrets"`
}

// SecretsManagerSecretFixture is one seeded secret (plain SecretString).
type SecretsManagerSecretFixture struct {
	Name         string `json:"name"`
	SecretString string `json:"secretString"`
	Description  string `json:"description"`
	CreatedAt    string `json:"createdAt"`
}

// EventBridgeFixture holds schedule rule seed data.
type EventBridgeFixture struct {
	Rules []EventBridgeRuleFixture `json:"rules"`
}

// EventBridgeRuleFixture is one seeded schedule rule with Lambda targets.
type EventBridgeRuleFixture struct {
	Name               string                      `json:"name"`
	ScheduleExpression string                      `json:"scheduleExpression"`
	State              string                      `json:"state"`
	Description        string                      `json:"description"`
	EventBusName       string                      `json:"eventBusName"`
	CreatedAt          string                      `json:"createdAt"`
	Targets            []EventBridgeTargetFixture  `json:"targets"`
}

// EventBridgeTargetFixture is one seeded rule target (typically Lambda).
type EventBridgeTargetFixture struct {
	ID           string `json:"id"`
	ARN          string `json:"arn"`
	FunctionName string `json:"functionName"`
	InputJSON    string `json:"input"`
}

// CloudWatchLogsFixture holds log group seed data.
type CloudWatchLogsFixture struct {
	LogGroups []CloudWatchLogGroupFixture `json:"logGroups"`
}

// CloudWatchLogGroupFixture is one seeded log group with streams and events.
type CloudWatchLogGroupFixture struct {
	Name           string                        `json:"name"`
	CreationTimeMs int64                         `json:"creationTimeMs"`
	Streams        []CloudWatchLogStreamFixture  `json:"streams"`
}

// CloudWatchLogStreamFixture is one seeded log stream with optional events.
type CloudWatchLogStreamFixture struct {
	Name           string                      `json:"name"`
	CreationTimeMs int64                       `json:"creationTimeMs"`
	Events         []CloudWatchLogEventFixture `json:"events"`
}

// CloudWatchLogEventFixture is one seeded log event.
type CloudWatchLogEventFixture struct {
	Message         string `json:"message"`
	TimestampMs     int64  `json:"timestampMs"`
	IngestionTimeMs int64  `json:"ingestionTimeMs"`
}

// CognitoFixture holds Cognito User Pool seed data.
type CognitoFixture struct {
	UserPools []CognitoUserPoolFixture `json:"userPools"`
}

// CognitoUserPoolFixture is one seeded user pool with optional clients and groups.
type CognitoUserPoolFixture struct {
	ID        string                       `json:"id"`
	Name      string                       `json:"name"`
	CreatedAt string                       `json:"createdAt"`
	Clients   []CognitoUserPoolClientFixture `json:"clients"`
	Groups    []CognitoGroupFixture          `json:"groups"`
}

// CognitoUserPoolClientFixture is one seeded app client.
type CognitoUserPoolClientFixture struct {
	ClientID   string `json:"clientId"`
	ClientName string `json:"clientName"`
}

// CognitoGroupFixture is one seeded group.
type CognitoGroupFixture struct {
	GroupName   string `json:"groupName"`
	Description string `json:"description"`
}

// SNSFixture holds SNS topic seed data.
type SNSFixture struct {
	Topics []SNSTopicFixture `json:"topics"`
}

// SNSTopicFixture is one seeded SNS topic.
type SNSTopicFixture struct {
	Name string `json:"name"`
}

// SESFixture holds SES identity, template, and optional outbox seed data.
type SESFixture struct {
	Identities     []SESIdentityFixture     `json:"identities"`
	Templates      []SESTemplateFixture     `json:"templates"`
	OutboxMessages []SESOutboxMessageFixture `json:"outboxMessages"`
}

// SESIdentityFixture is one seeded verified email identity.
type SESIdentityFixture struct {
	Email     string `json:"email"`
	CreatedAt string `json:"createdAt"`
}

// SESTemplateFixture is one seeded email template.
type SESTemplateFixture struct {
	Name      string `json:"name"`
	Subject   string `json:"subject"`
	HTMLPart  string `json:"htmlPart"`
	TextPart  string `json:"textPart"`
	CreatedAt string `json:"createdAt"`
	UpdatedAt string `json:"updatedAt"`
}

// SESOutboxMessageFixture is one seeded captured Send* message.
type SESOutboxMessageFixture struct {
	MessageID    string   `json:"messageId"`
	Source       string   `json:"source"`
	ToAddresses  []string `json:"toAddresses"`
	Subject      string   `json:"subject"`
	HTMLBody     string   `json:"htmlBody"`
	TextBody     string   `json:"textBody"`
	RawData      string   `json:"rawData"`
	TemplateName string   `json:"templateName"`
	TemplateData string   `json:"templateData"`
	CreatedAt    string   `json:"createdAt"`
}

// VPCFixture holds EC2 VPC networking seed data.
type VPCFixture struct {
	VPCs           []VPCResourceFixture       `json:"vpcs"`
	Subnets        []VPCSubnetFixture         `json:"subnets"`
	SecurityGroups []VPCSecurityGroupFixture  `json:"securityGroups"`
}

// VPCResourceFixture is one seeded VPC.
type VPCResourceFixture struct {
	ID                 string            `json:"id"`
	CIDRBlock          string            `json:"cidrBlock"`
	EnableDNSSupport   *bool             `json:"enableDnsSupport"`
	EnableDNSHostnames *bool             `json:"enableDnsHostnames"`
	Tags               map[string]string `json:"tags"`
}

// VPCSubnetFixture is one seeded subnet.
type VPCSubnetFixture struct {
	ID                  string            `json:"id"`
	VPCID               string            `json:"vpcId"`
	CIDRBlock           string            `json:"cidrBlock"`
	AvailabilityZone    string            `json:"availabilityZone"`
	MapPublicIPOnLaunch *bool             `json:"mapPublicIpOnLaunch"`
	Tags                map[string]string `json:"tags"`
}

// VPCSecurityGroupFixture is one seeded security group with optional rules.
type VPCSecurityGroupFixture struct {
	ID           string                         `json:"id"`
	VPCID        string                         `json:"vpcId"`
	GroupName    string                         `json:"groupName"`
	Description  string                         `json:"description"`
	Tags         map[string]string              `json:"tags"`
	IngressRules []VPCSecurityGroupRuleFixture  `json:"ingressRules"`
	EgressRules  []VPCSecurityGroupRuleFixture  `json:"egressRules"`
}

// VPCSecurityGroupRuleFixture is one ingress or egress rule.
type VPCSecurityGroupRuleFixture struct {
	IPProtocol    string `json:"ipProtocol"`
	FromPort      int    `json:"fromPort"`
	ToPort        int    `json:"toPort"`
	CIDRIPv4      string `json:"cidrIpv4"`
	SourceGroupID string `json:"sourceGroupId"`
	Description   string `json:"description"`
}

// RDSFixture holds RDS subnet groups, parameter groups, and Postgres instances.
type RDSFixture struct {
	SubnetGroups    []RDSSubnetGroupFixture    `json:"subnetGroups"`
	ParameterGroups []RDSParameterGroupFixture `json:"parameterGroups"`
	Instances       []RDSInstanceFixture       `json:"instances"`
}

// RDSSubnetGroupFixture is one seeded DB subnet group.
type RDSSubnetGroupFixture struct {
	Name        string   `json:"name"`
	Description string   `json:"description"`
	SubnetIDs   []string `json:"subnetIds"`
}

// RDSParameterGroupFixture is one seeded DB parameter group.
type RDSParameterGroupFixture struct {
	Name        string `json:"name"`
	Family      string `json:"family"`
	Description string `json:"description"`
}

// RDSInstanceFixture is one seeded Postgres sidecar instance.
type RDSInstanceFixture struct {
	Identifier           string `json:"identifier"`
	Engine               string `json:"engine"`
	EngineVersion        string `json:"engineVersion"`
	DBInstanceClass      string `json:"dbInstanceClass"`
	DBName               string `json:"dbName"`
	MasterUsername       string `json:"masterUsername"`
	MasterUserPassword   string `json:"masterUserPassword"`
	Port                 int    `json:"port"`
	DBSubnetGroupName    string `json:"dbSubnetGroupName"`
	DBParameterGroupName string `json:"dbParameterGroupName"`
}

// IAMFixture holds IAM role and managed policy seed data.
type IAMFixture struct {
	Roles []IAMRoleFixture `json:"roles"`
}

// IAMRoleFixture is one seeded role with optional attached managed policies.
type IAMRoleFixture struct {
	Name                     string              `json:"name"`
	Path                     string              `json:"path"`
	Description              string              `json:"description"`
	AssumeRolePolicyDocument string              `json:"assumeRolePolicyDocument"`
	Policies                 []IAMPolicyFixture  `json:"policies"`
}

// IAMPolicyFixture is one managed policy created and attached to the parent role.
type IAMPolicyFixture struct {
	Name     string `json:"name"`
	Path     string `json:"path"`
	Document string `json:"document"`
}

// KMSFixture holds CMK and alias seed data.
type KMSFixture struct {
	Keys []KMSKeyFixture `json:"keys"`
}

// KMSKeyFixture is one seeded symmetric CMK with optional aliases.
type KMSKeyFixture struct {
	KeyID       string   `json:"keyId"`
	Description string   `json:"description"`
	Aliases     []string `json:"aliases"`
}

// Route53Fixture holds hosted zone and record set seed data.
type Route53Fixture struct {
	HostedZones []Route53HostedZoneFixture `json:"hostedZones"`
}

// Route53HostedZoneFixture is one seeded public hosted zone with optional record sets.
type Route53HostedZoneFixture struct {
	ZoneID           string                      `json:"zoneId"`
	Name             string                      `json:"name"`
	CallerReference  string                      `json:"callerReference"`
	Comment          string                      `json:"comment"`
	RecordSets       []Route53RecordSetFixture   `json:"recordSets"`
}

// Route53RecordSetFixture is one A or CNAME record in a seeded zone.
type Route53RecordSetFixture struct {
	Name    string   `json:"name"`
	Type    string   `json:"type"`
	TTL     int64    `json:"ttl"`
	Records []string `json:"records"`
}

// ACMFixture holds certificate seed data.
type ACMFixture struct {
	Certificates []ACMCertificateFixture `json:"certificates"`
}

// ACMCertificateFixture is one seeded DNS-validated certificate.
type ACMCertificateFixture struct {
	CertificateID           string   `json:"certificateId"`
	DomainName              string   `json:"domainName"`
	SubjectAlternativeNames []string `json:"subjectAlternativeNames"`
	ValidationMethod        string   `json:"validationMethod"`
	Status                  string   `json:"status"`
	ClientToken             string   `json:"clientToken"`
	IssuedAt                string   `json:"issuedAt"`
}

// CloudFrontFixture holds OAC and distribution seed data.
type CloudFrontFixture struct {
	OriginAccessControls []CloudFrontOACFixture         `json:"originAccessControls"`
	Distributions      []CloudFrontDistributionFixture `json:"distributions"`
}

// CloudFrontOACFixture is one seeded Origin Access Control.
type CloudFrontOACFixture struct {
	ID              string `json:"id"`
	Name            string `json:"name"`
	Description     string `json:"description"`
	OriginType      string `json:"originType"`
	SigningBehavior string `json:"signingBehavior"`
	SigningProtocol string `json:"signingProtocol"`
}

// CloudFrontDistributionFixture is one seeded distribution.
type CloudFrontDistributionFixture struct {
	ID                    string `json:"id"`
	DomainName            string `json:"domainName"`
	CallerReference       string `json:"callerReference"`
	Comment               string `json:"comment"`
	DefaultRootObject     string `json:"defaultRootObject"`
	Enabled               *bool  `json:"enabled"`
	OriginID              string `json:"originId"`
	OriginDomainName      string `json:"originDomainName"`
	OriginAccessControlID string `json:"originAccessControlId"`
	TargetOriginID        string `json:"targetOriginId"`
	ViewerProtocolPolicy  string `json:"viewerProtocolPolicy"`
}

// Validate checks fixture shape.
func (f *Fixture) Validate() error {
	if f.Version != fixtureVersion {
		return fmt.Errorf("unsupported fixture version %d (expected %d)", f.Version, fixtureVersion)
	}
	for i, table := range f.DynamoDB.Tables {
		if table.Name == "" {
			return fmt.Errorf("dynamodb.tables[%d].name is required", i)
		}
		if len(table.Definition) == 0 {
			return fmt.Errorf("dynamodb.tables[%d].definition is required", i)
		}
	}
	for i, queue := range f.SQS.Queues {
		if queue.Name == "" {
			return fmt.Errorf("sqs.queues[%d].name is required", i)
		}
		for j, msg := range queue.Messages {
			if msg.Body == "" {
				return fmt.Errorf("sqs.queues[%d].messages[%d].body is required", i, j)
			}
			if msg.DelaySeconds < 0 || msg.DelaySeconds > 900 {
				return fmt.Errorf("sqs.queues[%d].messages[%d].delaySeconds must be 0-900", i, j)
			}
		}
	}
	for i, param := range f.SSM.Parameters {
		if param.Name == "" {
			return fmt.Errorf("ssm.parameters[%d].name is required", i)
		}
		if param.Type == "" {
			return fmt.Errorf("ssm.parameters[%d].type is required", i)
		}
		if param.Value == "" {
			return fmt.Errorf("ssm.parameters[%d].value is required", i)
		}
		if param.Version < 0 {
			return fmt.Errorf("ssm.parameters[%d].version must be >= 0", i)
		}
	}
	for i, bucket := range f.S3.Buckets {
		if bucket.Name == "" {
			return fmt.Errorf("s3.buckets[%d].name is required", i)
		}
		for j, obj := range bucket.Objects {
			if obj.Key == "" {
				return fmt.Errorf("s3.buckets[%d].objects[%d].key is required", i, j)
			}
		}
		if bucket.Notification != nil {
			for j, lc := range bucket.Notification.LambdaFunctionConfigurations {
				if lc.LambdaFunctionArn == "" && lc.FunctionName == "" {
					return fmt.Errorf("s3.buckets[%d].notification.lambdaFunctionConfigurations[%d]: lambdaFunctionArn or functionName required", i, j)
				}
			}
		}
	}
	for i, fn := range f.Lambda.Functions {
		if fn.Name == "" {
			return fmt.Errorf("lambda.functions[%d].name is required", i)
		}
		if fn.HandlerSource == "" {
			return fmt.Errorf("lambda.functions[%d].handlerSource is required", i)
		}
	}
	for i, esm := range f.Lambda.EventSourceMappings {
		if esm.UUID == "" {
			return fmt.Errorf("lambda.eventSourceMappings[%d].uuid is required", i)
		}
		if esm.FunctionName == "" {
			return fmt.Errorf("lambda.eventSourceMappings[%d].functionName is required", i)
		}
		if esm.EventSourceArn == "" {
			return fmt.Errorf("lambda.eventSourceMappings[%d].eventSourceArn is required", i)
		}
	}
	for i, api := range f.APIGateway.RestAPIs {
		if api.ID == "" {
			return fmt.Errorf("apigateway.restApis[%d].id is required", i)
		}
		if api.Name == "" {
			return fmt.Errorf("apigateway.restApis[%d].name is required", i)
		}
	}
	for i, sec := range f.SecretsManager.Secrets {
		if sec.Name == "" {
			return fmt.Errorf("secretsmanager.secrets[%d].name is required", i)
		}
		if sec.SecretString == "" {
			return fmt.Errorf("secretsmanager.secrets[%d].secretString is required", i)
		}
	}
	for i, rule := range f.EventBridge.Rules {
		if rule.Name == "" {
			return fmt.Errorf("eventbridge.rules[%d].name is required", i)
		}
		if rule.ScheduleExpression == "" {
			return fmt.Errorf("eventbridge.rules[%d].scheduleExpression is required", i)
		}
		lower := strings.ToLower(strings.TrimSpace(rule.ScheduleExpression))
		if !strings.HasPrefix(lower, "rate(") && !strings.HasPrefix(lower, "cron(") {
			return fmt.Errorf("eventbridge.rules[%d].scheduleExpression must be rate(...) or cron(...)", i)
		}
		for j, t := range rule.Targets {
			if t.ID == "" {
				return fmt.Errorf("eventbridge.rules[%d].targets[%d].id is required", i, j)
			}
			if t.ARN == "" && t.FunctionName == "" {
				return fmt.Errorf("eventbridge.rules[%d].targets[%d]: arn or functionName required", i, j)
			}
		}
	}
	for i, group := range f.CloudWatchLogs.LogGroups {
		if group.Name == "" {
			return fmt.Errorf("cloudwatchLogs.logGroups[%d].name is required", i)
		}
		for j, stream := range group.Streams {
			if stream.Name == "" {
				return fmt.Errorf("cloudwatchLogs.logGroups[%d].streams[%d].name is required", i, j)
			}
			for k, ev := range stream.Events {
				if ev.Message == "" {
					return fmt.Errorf("cloudwatchLogs.logGroups[%d].streams[%d].events[%d].message is required", i, j, k)
				}
			}
		}
	}
	for i, pool := range f.Cognito.UserPools {
		if pool.ID == "" {
			return fmt.Errorf("cognito.userPools[%d].id is required", i)
		}
		if pool.Name == "" {
			return fmt.Errorf("cognito.userPools[%d].name is required", i)
		}
		for j, c := range pool.Clients {
			if c.ClientID == "" {
				return fmt.Errorf("cognito.userPools[%d].clients[%d].clientId is required", i, j)
			}
			if c.ClientName == "" {
				return fmt.Errorf("cognito.userPools[%d].clients[%d].clientName is required", i, j)
			}
		}
		for j, g := range pool.Groups {
			if g.GroupName == "" {
				return fmt.Errorf("cognito.userPools[%d].groups[%d].groupName is required", i, j)
			}
		}
	}
	for i, id := range f.SES.Identities {
		if id.Email == "" {
			return fmt.Errorf("ses.identities[%d].email is required", i)
		}
	}
	for i, tmpl := range f.SES.Templates {
		if tmpl.Name == "" {
			return fmt.Errorf("ses.templates[%d].name is required", i)
		}
	}
	for i, msg := range f.SES.OutboxMessages {
		if msg.Source == "" {
			return fmt.Errorf("ses.outboxMessages[%d].source is required", i)
		}
		if len(msg.ToAddresses) == 0 {
			return fmt.Errorf("ses.outboxMessages[%d].toAddresses is required", i)
		}
	}
	for i, topic := range f.SNS.Topics {
		if topic.Name == "" {
			return fmt.Errorf("sns.topics[%d].name is required", i)
		}
	}
	for i, g := range f.RDS.SubnetGroups {
		if g.Name == "" {
			return fmt.Errorf("rds.subnetGroups[%d].name is required", i)
		}
		if len(g.SubnetIDs) == 0 {
			return fmt.Errorf("rds.subnetGroups[%d].subnetIds is required", i)
		}
	}
	for i, g := range f.RDS.ParameterGroups {
		if g.Name == "" {
			return fmt.Errorf("rds.parameterGroups[%d].name is required", i)
		}
		if g.Family == "" {
			return fmt.Errorf("rds.parameterGroups[%d].family is required", i)
		}
	}
	for i, inst := range f.RDS.Instances {
		if inst.Identifier == "" {
			return fmt.Errorf("rds.instances[%d].identifier is required", i)
		}
		if inst.MasterUserPassword == "" {
			return fmt.Errorf("rds.instances[%d].masterUserPassword is required", i)
		}
	}
	for i, v := range f.VPC.VPCs {
		if v.CIDRBlock == "" {
			return fmt.Errorf("vpc.vpcs[%d].cidrBlock is required", i)
		}
	}
	for i, sn := range f.VPC.Subnets {
		if sn.VPCID == "" {
			return fmt.Errorf("vpc.subnets[%d].vpcId is required", i)
		}
		if sn.CIDRBlock == "" {
			return fmt.Errorf("vpc.subnets[%d].cidrBlock is required", i)
		}
	}
	for i, g := range f.VPC.SecurityGroups {
		if g.GroupName == "" {
			return fmt.Errorf("vpc.securityGroups[%d].groupName is required", i)
		}
		if g.VPCID == "" {
			return fmt.Errorf("vpc.securityGroups[%d].vpcId is required", i)
		}
	}
	for i, role := range f.IAM.Roles {
		if role.Name == "" {
			return fmt.Errorf("iam.roles[%d].name is required", i)
		}
		if strings.TrimSpace(role.AssumeRolePolicyDocument) == "" {
			return fmt.Errorf("iam.roles[%d].assumeRolePolicyDocument is required", i)
		}
		for j, policy := range role.Policies {
			if policy.Name == "" {
				return fmt.Errorf("iam.roles[%d].policies[%d].name is required", i, j)
			}
			if strings.TrimSpace(policy.Document) == "" {
				return fmt.Errorf("iam.roles[%d].policies[%d].document is required", i, j)
			}
		}
	}
	for i, key := range f.KMS.Keys {
		if strings.TrimSpace(key.KeyID) == "" {
			return fmt.Errorf("kms.keys[%d].keyId is required", i)
		}
	}
	for i, zone := range f.Route53.HostedZones {
		if strings.TrimSpace(zone.ZoneID) == "" {
			return fmt.Errorf("route53.hostedZones[%d].zoneId is required", i)
		}
		if strings.TrimSpace(zone.Name) == "" {
			return fmt.Errorf("route53.hostedZones[%d].name is required", i)
		}
		if strings.TrimSpace(zone.CallerReference) == "" {
			return fmt.Errorf("route53.hostedZones[%d].callerReference is required", i)
		}
		for j, rs := range zone.RecordSets {
			recordType := strings.ToUpper(strings.TrimSpace(rs.Type))
			if recordType != "A" && recordType != "CNAME" {
				return fmt.Errorf("route53.hostedZones[%d].recordSets[%d].type must be A or CNAME", i, j)
			}
			if len(rs.Records) == 0 {
				return fmt.Errorf("route53.hostedZones[%d].recordSets[%d].records is required", i, j)
			}
			if rs.TTL <= 0 {
				return fmt.Errorf("route53.hostedZones[%d].recordSets[%d].ttl must be > 0", i, j)
			}
		}
	}
	for i, cert := range f.ACM.Certificates {
		if strings.TrimSpace(cert.CertificateID) == "" {
			return fmt.Errorf("acm.certificates[%d].certificateId is required", i)
		}
		if strings.TrimSpace(cert.DomainName) == "" {
			return fmt.Errorf("acm.certificates[%d].domainName is required", i)
		}
		if strings.TrimSpace(cert.ClientToken) == "" {
			return fmt.Errorf("acm.certificates[%d].clientToken is required", i)
		}
	}
	for i, oac := range f.CloudFront.OriginAccessControls {
		if strings.TrimSpace(oac.ID) == "" {
			return fmt.Errorf("cloudfront.originAccessControls[%d].id is required", i)
		}
		if strings.TrimSpace(oac.Name) == "" {
			return fmt.Errorf("cloudfront.originAccessControls[%d].name is required", i)
		}
	}
	for i, dist := range f.CloudFront.Distributions {
		if strings.TrimSpace(dist.ID) == "" {
			return fmt.Errorf("cloudfront.distributions[%d].id is required", i)
		}
		if strings.TrimSpace(dist.DomainName) == "" {
			return fmt.Errorf("cloudfront.distributions[%d].domainName is required", i)
		}
		if strings.TrimSpace(dist.CallerReference) == "" {
			return fmt.Errorf("cloudfront.distributions[%d].callerReference is required", i)
		}
		if strings.TrimSpace(dist.OriginID) == "" {
			return fmt.Errorf("cloudfront.distributions[%d].originId is required", i)
		}
		if strings.TrimSpace(dist.OriginDomainName) == "" {
			return fmt.Errorf("cloudfront.distributions[%d].originDomainName is required", i)
		}
		if strings.TrimSpace(dist.OriginAccessControlID) == "" {
			return fmt.Errorf("cloudfront.distributions[%d].originAccessControlId is required", i)
		}
	}
	return nil
}

// Load reads a fixture from path or the embedded default when path is empty.
func Load(path string) (*Fixture, error) {
	var raw []byte
	var err error
	if path == "" {
		raw = defaultFixtureJSON
	} else {
		raw, err = os.ReadFile(path)
		if err != nil {
			return nil, fmt.Errorf("read fixture: %w", err)
		}
	}

	var fixture Fixture
	if err := json.Unmarshal(raw, &fixture); err != nil {
		return nil, fmt.Errorf("parse fixture: %w", err)
	}
	if err := fixture.Validate(); err != nil {
		return nil, err
	}
	return &fixture, nil
}
