package report

import (
	"runtime/debug"
	"sync"
)

// smithyModelsCommit is the pinned api-models-aws SHA in internal/contracts/MODELS.md.
const smithyModelsCommit = "977ea99a29505cfa59136932af1342d4ce25efca"

const awsCoreModule = "github.com/aws/aws-sdk-go-v2"

// fallbackModuleVersions is used when the binary has no module list (go test).
// TestProvenanceSDKMatchesGoMod fails if these drift from runtime/go.mod.
var fallbackModuleVersions = map[string]string{
	awsCoreModule: "v1.48.0",
	"github.com/aws/aws-sdk-go-v2/service/dynamodb":                "v1.57.5",
	"github.com/aws/aws-sdk-go-v2/service/ssm":                     "v1.69.0",
	"github.com/aws/aws-sdk-go-v2/service/sqs":                     "v1.44.0",
	"github.com/aws/aws-sdk-go-v2/service/s3":                      "v1.105.0",
	"github.com/aws/aws-sdk-go-v2/service/lambda":                  "v1.97.0",
	"github.com/aws/aws-sdk-go-v2/service/apigateway":              "v1.38.0",
	"github.com/aws/aws-sdk-go-v2/service/secretsmanager":          "v1.44.0",
	"github.com/aws/aws-sdk-go-v2/service/cognitoidentityprovider": "v1.67.1",
	"github.com/aws/aws-sdk-go-v2/service/ses":                     "v1.37.2",
	"github.com/aws/aws-sdk-go-v2/service/sns":                     "v1.47.2",
	"github.com/aws/aws-sdk-go-v2/service/eventbridge":             "v1.48.2",
	"github.com/aws/aws-sdk-go-v2/service/cloudwatchlogs":          "v1.87.0",
	"github.com/aws/aws-sdk-go-v2/service/cloudwatch":              "v1.51.0",
	"github.com/aws/aws-sdk-go-v2/service/rds":                     "v1.104.0",
	"github.com/aws/aws-sdk-go-v2/service/ec2":                     "v1.261.0",
	"github.com/aws/aws-sdk-go-v2/service/iam":                     "v1.58.1",
	"github.com/aws/aws-sdk-go-v2/service/kms":                     "v1.45.0",
	"github.com/aws/aws-sdk-go-v2/service/route53":                 "v1.65.7",
	"github.com/aws/aws-sdk-go-v2/service/acm":                     "v1.43.5",
	"github.com/aws/aws-sdk-go-v2/service/cloudfront":              "v1.67.5",
	"github.com/aws/aws-sdk-go-v2/service/cloudformation":          "v1.81.0",
}

type apiSurface struct {
	module       string
	api          string
	models       string
	modelsCommit string
}

// apiSurfaces names the SDK module and API generation under test.
// Smithy-vendored services also record the pinned models commit.
var apiSurfaces = map[string]apiSurface{
	"dynamodb": {
		module:       "github.com/aws/aws-sdk-go-v2/service/dynamodb",
		api:          "DynamoDB 2012-08-10",
		models:       "runtime/internal/contracts/models/dynamodb-2012-08-10.json",
		modelsCommit: smithyModelsCommit,
	},
	"ssm": {
		module:       "github.com/aws/aws-sdk-go-v2/service/ssm",
		api:          "SSM 2014-11-06",
		models:       "runtime/internal/contracts/models/ssm-2014-11-06.json",
		modelsCommit: smithyModelsCommit,
	},
	"sqs": {
		module:       "github.com/aws/aws-sdk-go-v2/service/sqs",
		api:          "SQS 2012-11-05",
		models:       "runtime/internal/contracts/models/sqs-2012-11-05.json",
		modelsCommit: smithyModelsCommit,
	},
	"s3":                    {module: "github.com/aws/aws-sdk-go-v2/service/s3", api: "S3 2006-03-01"},
	"lambda":                {module: "github.com/aws/aws-sdk-go-v2/service/lambda", api: "Lambda 2015-03-31"},
	"apigateway":            {module: "github.com/aws/aws-sdk-go-v2/service/apigateway", api: "API Gateway"},
	"secretsmanager":        {module: "github.com/aws/aws-sdk-go-v2/service/secretsmanager", api: "Secrets Manager"},
	"cognito":               {module: "github.com/aws/aws-sdk-go-v2/service/cognitoidentityprovider", api: "Cognito Identity Provider"},
	"ses":                   {module: "github.com/aws/aws-sdk-go-v2/service/ses", api: "SES"},
	"sns":                   {module: "github.com/aws/aws-sdk-go-v2/service/sns", api: "SNS"},
	"eventbridge":           {module: "github.com/aws/aws-sdk-go-v2/service/eventbridge", api: "EventBridge"},
	"cloudwatch":            {module: "github.com/aws/aws-sdk-go-v2/service/cloudwatchlogs", api: "CloudWatch Logs"},
	"cloudwatch-metrics":    {module: "github.com/aws/aws-sdk-go-v2/service/cloudwatch", api: "CloudWatch Metrics"},
	"cloudwatch-alarms":     {module: "github.com/aws/aws-sdk-go-v2/service/cloudwatch", api: "CloudWatch Alarms"},
	"cloudwatch-dashboards": {module: "github.com/aws/aws-sdk-go-v2/service/cloudwatch", api: "CloudWatch Dashboards"},
	"rds":                   {module: "github.com/aws/aws-sdk-go-v2/service/rds", api: "RDS"},
	"vpc":                   {module: "github.com/aws/aws-sdk-go-v2/service/ec2", api: "EC2 VPC"},
	"ec2":                   {module: "github.com/aws/aws-sdk-go-v2/service/ec2", api: "EC2"},
	"iam":                   {module: "github.com/aws/aws-sdk-go-v2/service/iam", api: "IAM"},
	"kms":                   {module: "github.com/aws/aws-sdk-go-v2/service/kms", api: "KMS"},
	"route53":               {module: "github.com/aws/aws-sdk-go-v2/service/route53", api: "Route 53"},
	"acm":                   {module: "github.com/aws/aws-sdk-go-v2/service/acm", api: "ACM"},
	"cloudfront":            {module: "github.com/aws/aws-sdk-go-v2/service/cloudfront", api: "CloudFront"},
	"cloudformation":        {module: "github.com/aws/aws-sdk-go-v2/service/cloudformation", api: "CloudFormation"},
	"cost":                  {api: "local cost estimate", models: "simulith-only"},
}

var (
	buildMu      sync.RWMutex
	buildVersion = "dev"
	buildCommit  = ""
)

// SetBuildMeta records release ldflags (version, commit). Empty commit keeps the
// VCS revision from the build. "none" is treated as unavailable.
func SetBuildMeta(version, commit string) {
	buildMu.Lock()
	defer buildMu.Unlock()
	if version != "" {
		buildVersion = version
	}
	if commit != "" && commit != "none" {
		buildCommit = commit
	}
}

// ResolveProvenance fills provenance for a verify service. Safe for smoke and parity.
func ResolveProvenance(service string) Provenance {
	surface, ok := apiSurfaces[service]
	if !ok {
		surface = apiSurface{api: service}
	}

	p := Provenance{
		SimulithVersion: "dev",
		SimulithCommit:  "unknown",
		AWSSDK:          "unknown",
		API:             surface.api,
		Models:          surface.models,
		ModelsCommit:    surface.modelsCommit,
	}
	if surface.module != "" && p.Models == "" {
		p.Models = surface.module
	}

	buildMu.RLock()
	version, commit := buildVersion, buildCommit
	buildMu.RUnlock()
	if version != "" {
		p.SimulithVersion = version
	}
	if commit != "" {
		p.SimulithCommit = commit
	}

	info, ok := debug.ReadBuildInfo()
	if !ok {
		return p
	}
	if p.SimulithCommit == "unknown" {
		if rev := setting(info, "vcs.revision"); rev != "" {
			p.SimulithCommit = rev
		}
	}
	if core := moduleVersion(info, awsCoreModule); core != "" {
		p.AWSSDK = awsCoreModule + "@" + core
	}
	if surface.module != "" {
		if ver := moduleVersion(info, surface.module); ver != "" {
			p.AWSServiceSDK = surface.module + "@" + ver
		}
	}
	return p
}

func setting(info *debug.BuildInfo, key string) string {
	for _, s := range info.Settings {
		if s.Key == key {
			return s.Value
		}
	}
	return ""
}

func moduleVersion(info *debug.BuildInfo, path string) string {
	if info != nil {
		for _, m := range info.Deps {
			if m.Path == path && m.Version != "" {
				return m.Version
			}
		}
	}
	return fallbackModuleVersions[path]
}
