package cli

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	verifyacm "github.com/simulith/simulith/runtime/internal/verify/acm"
	verifyapigateway "github.com/simulith/simulith/runtime/internal/verify/apigateway"
	verifycloudformation "github.com/simulith/simulith/runtime/internal/verify/cloudformation"
	verifycloudfront "github.com/simulith/simulith/runtime/internal/verify/cloudfront"
	verifycloudwatch "github.com/simulith/simulith/runtime/internal/verify/cloudwatch"
	verifycloudwatchalarms "github.com/simulith/simulith/runtime/internal/verify/cloudwatchalarms"
	verifycloudwatchdashboards "github.com/simulith/simulith/runtime/internal/verify/cloudwatchdashboards"
	verifycloudwatchmetrics "github.com/simulith/simulith/runtime/internal/verify/cloudwatchmetrics"
	verifycognito "github.com/simulith/simulith/runtime/internal/verify/cognito"
	verifycost "github.com/simulith/simulith/runtime/internal/verify/cost"
	verifydynamodb "github.com/simulith/simulith/runtime/internal/verify/dynamodb"
	verifyec2 "github.com/simulith/simulith/runtime/internal/verify/ec2"
	verifyeventbridge "github.com/simulith/simulith/runtime/internal/verify/eventbridge"
	verifyiam "github.com/simulith/simulith/runtime/internal/verify/iam"
	verifykms "github.com/simulith/simulith/runtime/internal/verify/kms"
	verifylambda "github.com/simulith/simulith/runtime/internal/verify/lambda"
	verifyrds "github.com/simulith/simulith/runtime/internal/verify/rds"
	"github.com/simulith/simulith/runtime/internal/verify/report"
	verifyroute53 "github.com/simulith/simulith/runtime/internal/verify/route53"
	verifys3 "github.com/simulith/simulith/runtime/internal/verify/s3"
	verifysecretsmanager "github.com/simulith/simulith/runtime/internal/verify/secretsmanager"
	verifyses "github.com/simulith/simulith/runtime/internal/verify/ses"
	verifysns "github.com/simulith/simulith/runtime/internal/verify/sns"
	verifysqs "github.com/simulith/simulith/runtime/internal/verify/sqs"
	verifyssm "github.com/simulith/simulith/runtime/internal/verify/ssm"
	verifyvpc "github.com/simulith/simulith/runtime/internal/verify/vpc"
	"github.com/spf13/cobra"
)

const defaultVerifyTimeout = 20 * time.Minute

var verifyFlags struct {
	region         string
	endpoint       string
	skipAWS        bool
	filter         string
	timeout        time.Duration
	costTimeout    time.Duration
	output         string
	saveLast       bool
	recordFixtures string
	replayFixtures string
}

var verifyCmd = &cobra.Command{
	Use:   "verify",
	Short: "Run compatibility verification against AWS",
}

var verifyDynamoDBCmd = &cobra.Command{
	Use:   "dynamodb",
	Short: "Compare DynamoDB behavior between AWS and Simulith",
	Long:  "Runs curated DynamoDB scenarios against Simulith and, unless --skip-aws is set, against real AWS. Requires Simulith to be running for HTTP checks.",
	RunE:  runVerifyDynamoDB,
}

var verifySSMCmd = &cobra.Command{
	Use:   "ssm",
	Short: "Compare SSM behavior between AWS and Simulith",
	Long:  "Runs curated SSM scenarios against Simulith and, unless --skip-aws is set, against real AWS. Requires Simulith to be running for HTTP checks.",
	RunE:  runVerifySSM,
}

var verifySQSCmd = &cobra.Command{
	Use:   "sqs",
	Short: "Compare SQS behavior between AWS and Simulith",
	Long: `Runs curated SQS scenarios against Simulith and, unless --skip-aws is set, against real AWS. Requires Simulith to be running for HTTP checks.

--record-fixtures stores the normalized AWS side of each compared scenario (P-dev, with credentials).
--replay-fixtures compares Simulith to those files and does not call AWS. CI uses replay when runtime/testdata/parity-fixtures/sqs contains JSON files.`,
	RunE: runVerifySQS,
}

var verifyS3Cmd = &cobra.Command{
	Use:   "s3",
	Short: "Compare S3 behavior between AWS and Simulith",
	Long:  "Runs curated S3 scenarios against Simulith and, unless --skip-aws is set, against real AWS. Requires Simulith to be running for HTTP checks.",
	RunE:  runVerifyS3,
}

var verifyLambdaCmd = &cobra.Command{
	Use:   "lambda",
	Short: "Compare Lambda behavior between AWS and Simulith",
	Long:  "Runs curated Lambda scenarios against Simulith and, unless --skip-aws is set, against real AWS. Requires Simulith to be running. AWS parity requires SIMULITH_VERIFY_LAMBDA_ROLE_ARN.",
	RunE:  runVerifyLambda,
}

var verifyAPIGatewayCmd = &cobra.Command{
	Use:   "apigateway",
	Short: "Compare API Gateway behavior between AWS and Simulith",
	Long:  "Runs curated API Gateway scenarios against Simulith and, unless --skip-aws is set, against real AWS. Requires Simulith to be running. AWS parity requires SIMULITH_VERIFY_LAMBDA_ROLE_ARN for stage invoke.",
	RunE:  runVerifyAPIGateway,
}

var verifySecretsManagerCmd = &cobra.Command{
	Use:   "secretsmanager",
	Short: "Compare Secrets Manager behavior between AWS and Simulith",
	Long:  "Runs curated Secrets Manager scenarios against Simulith and, unless --skip-aws is set, against real AWS. Requires Simulith to be running for HTTP checks.",
	RunE:  runVerifySecretsManager,
}

var verifyCognitoCmd = &cobra.Command{
	Use:   "cognito",
	Short: "Compare Cognito User Pools behavior between AWS and Simulith",
	Long:  "Runs curated Cognito scenarios against Simulith and, unless --skip-aws is set, against real AWS. Requires Simulith to be running for HTTP checks (including JWKS).",
	RunE:  runVerifyCognito,
}

var verifySESCmd = &cobra.Command{
	Use:   "ses",
	Short: "Compare SES behavior between AWS and Simulith",
	Long:  "Runs curated SES scenarios against Simulith and, unless --skip-aws is set, against real AWS. Requires Simulith to be running for HTTP checks. AWS send path is limited (sandbox).",
	RunE:  runVerifySES,
}

var verifySNSCmd = &cobra.Command{
	Use:   "sns",
	Short: "Compare SNS behavior between AWS and Simulith",
	Long:  "Runs curated SNS scenarios against Simulith and, unless --skip-aws is set, against real AWS. Requires Simulith to be running. Includes Simulith-only SQS fan-out smoke.",
	RunE:  runVerifySNS,
}

var verifyEventBridgeCmd = &cobra.Command{
	Use:   "eventbridge",
	Short: "Compare EventBridge schedule behavior between AWS and Simulith",
	Long:  "Runs curated EventBridge scenarios against Simulith and, unless --skip-aws is set, against real AWS. Requires Simulith to be running (schedule poller + Lambda). AWS schedule fire is limited.",
	RunE:  runVerifyEventBridge,
}

var verifyCloudWatchCmd = &cobra.Command{
	Use:   "cloudwatch",
	Short: "Compare CloudWatch Logs behavior between AWS and Simulith",
	Long:  "Runs curated CloudWatch Logs scenarios against Simulith and, unless --skip-aws is set, against real AWS. Requires Simulith to be running for HTTP checks.",
	RunE:  runVerifyCloudWatch,
}

var verifyCloudWatchMetricsCmd = &cobra.Command{
	Use:   "cloudwatch-metrics",
	Short: "Compare CloudWatch Metrics behavior between AWS and Simulith",
	Long:  "Runs curated CloudWatch Metrics scenarios (PutMetricData, ListMetrics, GetMetricStatistics) against Simulith and, unless --skip-aws is set, against real AWS. AWS GetMetricStatistics may take up to ~30s after PutMetricData.",
	RunE:  runVerifyCloudWatchMetrics,
}

var verifyCloudWatchAlarmsCmd = &cobra.Command{
	Use:   "cloudwatch-alarms",
	Short: "Compare CloudWatch Alarms behavior between AWS and Simulith",
	Long:  "Runs curated CloudWatch Alarms scenarios (PutMetricAlarm, DescribeAlarms, DeleteAlarms) against Simulith and, unless --skip-aws is set, against real AWS. Requires Simulith to be running for HTTP checks.",
	RunE:  runVerifyCloudWatchAlarms,
}

var verifyCloudWatchDashboardsCmd = &cobra.Command{
	Use:   "cloudwatch-dashboards",
	Short: "Compare CloudWatch Dashboards behavior between AWS and Simulith",
	Long:  "Runs curated CloudWatch Dashboards scenarios (PutDashboard, GetDashboard, ListDashboards, DeleteDashboards) against Simulith and, unless --skip-aws is set, against real AWS. Requires Simulith to be running for HTTP checks.",
	RunE:  runVerifyCloudWatchDashboards,
}

var verifyRDSCmd = &cobra.Command{
	Use:   "rds",
	Short: "Compare RDS behavior between AWS and Simulith",
	Long:  "Runs curated RDS scenarios against Simulith and, unless --skip-aws is set, against real AWS. Requires Simulith to be running and Docker on PATH for Postgres sidecar scenarios.",
	RunE:  runVerifyRDS,
}

var verifyVPCCmd = &cobra.Command{
	Use:   "vpc",
	Short: "Compare VPC (EC2) behavior between AWS and Simulith",
	Long:  "Runs curated VPC scenarios against Simulith and, unless --skip-aws is set, against real AWS. Requires Simulith to be running; Lambda VPC invoke scenario needs node on PATH.",
	RunE:  runVerifyVPC,
}

var verifyEC2Cmd = &cobra.Command{
	Use:   "ec2",
	Short: "Compare EC2 compute metadata between AWS and Simulith",
	Long:  "Runs curated EC2 compute scenarios (DescribeAvailabilityZones, RunInstances metadata) against Simulith and, unless --skip-aws is set, against real AWS. Requires Simulith to be running.",
	RunE:  runVerifyEC2,
}

var verifyIAMCmd = &cobra.Command{
	Use:   "iam",
	Short: "Compare IAM behavior between AWS and Simulith",
	Long:  "Runs curated IAM scenarios against Simulith and, unless --skip-aws is set, against real AWS. Requires Simulith to be running for HTTP checks.",
	RunE:  runVerifyIAM,
}

var verifyKMSCmd = &cobra.Command{
	Use:   "kms",
	Short: "Compare KMS behavior between AWS and Simulith",
	Long:  "Runs curated KMS scenarios against Simulith and, unless --skip-aws is set, against real AWS. Requires Simulith to be running for HTTP checks.",
	RunE:  runVerifyKMS,
}

var verifyRoute53Cmd = &cobra.Command{
	Use:   "route53",
	Short: "Compare Route 53 behavior between AWS and Simulith",
	Long:  "Runs curated Route 53 scenarios against Simulith and, unless --skip-aws is set, against real AWS. Requires Simulith to be running for HTTP checks.",
	RunE:  runVerifyRoute53,
}

var verifyACMCmd = &cobra.Command{
	Use:   "acm",
	Short: "Compare ACM behavior between AWS and Simulith",
	Long:  "Runs curated ACM scenarios against Simulith and, unless --skip-aws is set, against real AWS. Requires Simulith to be running for HTTP checks.",
	RunE:  runVerifyACM,
}

var verifyCostCmd = &cobra.Command{
	Use:   "cost",
	Short: "Verify Cost Explorer estimate (Simulith-only)",
	Long:  "Runs Cost Explorer metering and inventory scenarios against a running Simulith runtime. No AWS comparison.",
	RunE:  runVerifyCost,
}

var verifyCloudFormationCmd = &cobra.Command{
	Use:   "cloudformation",
	Short: "Compare CloudFormation behavior between AWS and Simulith",
	Long:  "Runs curated CloudFormation scenarios (CreateStack, UpdateStack, DeleteStack, ValidateTemplate) against Simulith and, unless --skip-aws is set, against real AWS. Requires Simulith to be running for HTTP checks.",
	RunE:  runVerifyCloudFormation,
}

var verifyCloudFrontCmd = &cobra.Command{
	Use:   "cloudfront",
	Short: "Compare CloudFront behavior between AWS and Simulith",
	Long:  "Runs curated CloudFront scenarios against Simulith and, unless --skip-aws is set, against real AWS (OAC only; distribution scenarios are Simulith smoke). Requires Simulith to be running for HTTP checks.",
	RunE:  runVerifyCloudFront,
}

func initVerify() {
	verifyCmd.SilenceUsage = true
	verifyDynamoDBCmd.SilenceUsage = true

	verifyDynamoDBCmd.Flags().StringVar(&verifyFlags.region, "region", "", "AWS region (default us-east-1 or AWS_REGION)")
	verifyDynamoDBCmd.Flags().StringVar(&verifyFlags.endpoint, "endpoint", "", "Simulith base URL (default http://127.0.0.1:4566 or SIMULITH_ENDPOINT)")
	verifyDynamoDBCmd.Flags().BoolVar(&verifyFlags.skipAWS, "skip-aws", false, "Run Simulith-only smoke (no AWS parity comparison)")
	verifyDynamoDBCmd.Flags().StringVar(&verifyFlags.filter, "filter", "", "Run scenarios matching this name prefix")
	verifyDynamoDBCmd.Flags().DurationVar(&verifyFlags.timeout, "timeout", defaultVerifyTimeout, "Maximum time for the full verify run")
	verifyDynamoDBCmd.Flags().StringVar(&verifyFlags.output, "output", "", "Write JSON compatibility report to this path")
	verifyDynamoDBCmd.Flags().BoolVar(&verifyFlags.saveLast, "save-last", false, fmt.Sprintf("Also write JSON report to %s", report.DefaultLastReportPath))

	verifySSMCmd.Flags().StringVar(&verifyFlags.region, "region", "", "AWS region (default us-east-1 or AWS_REGION)")
	verifySSMCmd.Flags().StringVar(&verifyFlags.endpoint, "endpoint", "", "Simulith base URL (default http://127.0.0.1:4566 or SIMULITH_ENDPOINT)")
	verifySSMCmd.Flags().BoolVar(&verifyFlags.skipAWS, "skip-aws", false, "Run Simulith-only smoke (no AWS parity comparison)")
	verifySSMCmd.Flags().StringVar(&verifyFlags.filter, "filter", "", "Run scenarios matching this name prefix")
	verifySSMCmd.Flags().DurationVar(&verifyFlags.timeout, "timeout", defaultVerifyTimeout, "Maximum time for the full verify run")
	verifySSMCmd.Flags().StringVar(&verifyFlags.output, "output", "", "Write JSON compatibility report to this path")
	verifySSMCmd.Flags().BoolVar(&verifyFlags.saveLast, "save-last", false, fmt.Sprintf("Also write JSON report to %s", report.DefaultLastReportPath))
	verifySSMCmd.SilenceUsage = true

	verifySQSCmd.Flags().StringVar(&verifyFlags.region, "region", "", "AWS region (default us-east-1 or AWS_REGION)")
	verifySQSCmd.Flags().StringVar(&verifyFlags.endpoint, "endpoint", "", "Simulith base URL (default http://127.0.0.1:4566 or SIMULITH_ENDPOINT)")
	verifySQSCmd.Flags().BoolVar(&verifyFlags.skipAWS, "skip-aws", false, "Run Simulith-only smoke (no AWS parity comparison)")
	verifySQSCmd.Flags().StringVar(&verifyFlags.filter, "filter", "", "Run scenarios matching this name prefix")
	verifySQSCmd.Flags().DurationVar(&verifyFlags.timeout, "timeout", defaultVerifyTimeout, "Maximum time for the full verify run")
	verifySQSCmd.Flags().StringVar(&verifyFlags.output, "output", "", "Write JSON compatibility report to this path")
	verifySQSCmd.Flags().BoolVar(&verifyFlags.saveLast, "save-last", false, fmt.Sprintf("Also write JSON report to %s", report.DefaultLastReportPath))
	verifySQSCmd.Flags().StringVar(&verifyFlags.recordFixtures, "record-fixtures", "", "Write normalized AWS responses for SQS scenarios into this directory (live AWS run)")
	verifySQSCmd.Flags().StringVar(&verifyFlags.replayFixtures, "replay-fixtures", "", "Compare Simulith to recorded AWS fixtures in this directory (no AWS credentials)")
	verifySQSCmd.SilenceUsage = true

	verifyS3Cmd.Flags().StringVar(&verifyFlags.region, "region", "", "AWS region (default us-east-1 or AWS_REGION)")
	verifyS3Cmd.Flags().StringVar(&verifyFlags.endpoint, "endpoint", "", "Simulith base URL (default http://127.0.0.1:4566 or SIMULITH_ENDPOINT)")
	verifyS3Cmd.Flags().BoolVar(&verifyFlags.skipAWS, "skip-aws", false, "Run Simulith-only smoke (no AWS parity comparison)")
	verifyS3Cmd.Flags().StringVar(&verifyFlags.filter, "filter", "", "Run scenarios matching this name prefix")
	verifyS3Cmd.Flags().DurationVar(&verifyFlags.timeout, "timeout", defaultVerifyTimeout, "Maximum time for the full verify run")
	verifyS3Cmd.Flags().StringVar(&verifyFlags.output, "output", "", "Write JSON compatibility report to this path")
	verifyS3Cmd.Flags().BoolVar(&verifyFlags.saveLast, "save-last", false, fmt.Sprintf("Also write JSON report to %s", report.DefaultLastReportPath))
	verifyS3Cmd.SilenceUsage = true

	verifyLambdaCmd.Flags().StringVar(&verifyFlags.region, "region", "", "AWS region (default us-east-1 or AWS_REGION)")
	verifyLambdaCmd.Flags().StringVar(&verifyFlags.endpoint, "endpoint", "", "Simulith base URL (default http://127.0.0.1:4566 or SIMULITH_ENDPOINT)")
	verifyLambdaCmd.Flags().BoolVar(&verifyFlags.skipAWS, "skip-aws", false, "Run Simulith-only smoke (no AWS parity comparison)")
	verifyLambdaCmd.Flags().StringVar(&verifyFlags.filter, "filter", "", "Run scenarios matching this name prefix")
	verifyLambdaCmd.Flags().DurationVar(&verifyFlags.timeout, "timeout", defaultVerifyTimeout, "Maximum time for the full verify run")
	verifyLambdaCmd.Flags().StringVar(&verifyFlags.output, "output", "", "Write JSON compatibility report to this path")
	verifyLambdaCmd.Flags().BoolVar(&verifyFlags.saveLast, "save-last", false, fmt.Sprintf("Also write JSON report to %s", report.DefaultLastReportPath))
	verifyLambdaCmd.SilenceUsage = true

	verifyAPIGatewayCmd.Flags().StringVar(&verifyFlags.region, "region", "", "AWS region (default us-east-1 or AWS_REGION)")
	verifyAPIGatewayCmd.Flags().StringVar(&verifyFlags.endpoint, "endpoint", "", "Simulith base URL (default http://127.0.0.1:4566 or SIMULITH_ENDPOINT)")
	verifyAPIGatewayCmd.Flags().BoolVar(&verifyFlags.skipAWS, "skip-aws", false, "Run Simulith-only smoke (no AWS parity comparison)")
	verifyAPIGatewayCmd.Flags().StringVar(&verifyFlags.filter, "filter", "", "Run scenarios matching this name prefix")
	verifyAPIGatewayCmd.Flags().DurationVar(&verifyFlags.timeout, "timeout", defaultVerifyTimeout, "Maximum time for the full verify run")
	verifyAPIGatewayCmd.Flags().StringVar(&verifyFlags.output, "output", "", "Write JSON compatibility report to this path")
	verifyAPIGatewayCmd.Flags().BoolVar(&verifyFlags.saveLast, "save-last", false, fmt.Sprintf("Also write JSON report to %s", report.DefaultLastReportPath))
	verifyAPIGatewayCmd.SilenceUsage = true

	verifySecretsManagerCmd.Flags().StringVar(&verifyFlags.region, "region", "", "AWS region (default us-east-1 or AWS_REGION)")
	verifySecretsManagerCmd.Flags().StringVar(&verifyFlags.endpoint, "endpoint", "", "Simulith base URL (default http://127.0.0.1:4566 or SIMULITH_ENDPOINT)")
	verifySecretsManagerCmd.Flags().BoolVar(&verifyFlags.skipAWS, "skip-aws", false, "Run Simulith-only smoke (no AWS parity comparison)")
	verifySecretsManagerCmd.Flags().StringVar(&verifyFlags.filter, "filter", "", "Run scenarios matching this name prefix")
	verifySecretsManagerCmd.Flags().DurationVar(&verifyFlags.timeout, "timeout", defaultVerifyTimeout, "Maximum time for the full verify run")
	verifySecretsManagerCmd.Flags().StringVar(&verifyFlags.output, "output", "", "Write JSON compatibility report to this path")
	verifySecretsManagerCmd.Flags().BoolVar(&verifyFlags.saveLast, "save-last", false, fmt.Sprintf("Also write JSON report to %s", report.DefaultLastReportPath))
	verifySecretsManagerCmd.SilenceUsage = true

	verifyCognitoCmd.Flags().StringVar(&verifyFlags.region, "region", "", "AWS region (default us-east-1 or AWS_REGION)")
	verifyCognitoCmd.Flags().StringVar(&verifyFlags.endpoint, "endpoint", "", "Simulith base URL (default http://127.0.0.1:4566 or SIMULITH_ENDPOINT)")
	verifyCognitoCmd.Flags().BoolVar(&verifyFlags.skipAWS, "skip-aws", false, "Run Simulith-only smoke (no AWS parity comparison)")
	verifyCognitoCmd.Flags().StringVar(&verifyFlags.filter, "filter", "", "Run scenarios matching this name prefix")
	verifyCognitoCmd.Flags().DurationVar(&verifyFlags.timeout, "timeout", defaultVerifyTimeout, "Maximum time for the full verify run")
	verifyCognitoCmd.Flags().StringVar(&verifyFlags.output, "output", "", "Write JSON compatibility report to this path")
	verifyCognitoCmd.Flags().BoolVar(&verifyFlags.saveLast, "save-last", false, fmt.Sprintf("Also write JSON report to %s", report.DefaultLastReportPath))
	verifyCognitoCmd.SilenceUsage = true

	verifySESCmd.Flags().StringVar(&verifyFlags.region, "region", "", "AWS region (default us-east-1 or AWS_REGION)")
	verifySESCmd.Flags().StringVar(&verifyFlags.endpoint, "endpoint", "", "Simulith base URL (default http://127.0.0.1:4566 or SIMULITH_ENDPOINT)")
	verifySESCmd.Flags().BoolVar(&verifyFlags.skipAWS, "skip-aws", false, "Run Simulith-only smoke (no AWS parity comparison)")
	verifySESCmd.Flags().StringVar(&verifyFlags.filter, "filter", "", "Run scenarios matching this name prefix")
	verifySESCmd.Flags().DurationVar(&verifyFlags.timeout, "timeout", defaultVerifyTimeout, "Maximum time for the full verify run")
	verifySESCmd.Flags().StringVar(&verifyFlags.output, "output", "", "Write JSON compatibility report to this path")
	verifySESCmd.Flags().BoolVar(&verifyFlags.saveLast, "save-last", false, fmt.Sprintf("Also write JSON report to %s", report.DefaultLastReportPath))
	verifySESCmd.SilenceUsage = true

	verifySNSCmd.Flags().StringVar(&verifyFlags.region, "region", "", "AWS region (default us-east-1 or AWS_REGION)")
	verifySNSCmd.Flags().StringVar(&verifyFlags.endpoint, "endpoint", "", "Simulith base URL (default http://127.0.0.1:4566 or SIMULITH_ENDPOINT)")
	verifySNSCmd.Flags().BoolVar(&verifyFlags.skipAWS, "skip-aws", false, "Run Simulith-only smoke (no AWS parity comparison)")
	verifySNSCmd.Flags().StringVar(&verifyFlags.filter, "filter", "", "Run scenarios matching this name prefix")
	verifySNSCmd.Flags().DurationVar(&verifyFlags.timeout, "timeout", defaultVerifyTimeout, "Maximum time for the full verify run")
	verifySNSCmd.Flags().StringVar(&verifyFlags.output, "output", "", "Write JSON compatibility report to this path")
	verifySNSCmd.Flags().BoolVar(&verifyFlags.saveLast, "save-last", false, fmt.Sprintf("Also write JSON report to %s", report.DefaultLastReportPath))
	verifySNSCmd.SilenceUsage = true

	verifyEventBridgeCmd.Flags().StringVar(&verifyFlags.region, "region", "", "AWS region (default us-east-1 or AWS_REGION)")
	verifyEventBridgeCmd.Flags().StringVar(&verifyFlags.endpoint, "endpoint", "", "Simulith base URL (default http://127.0.0.1:4566 or SIMULITH_ENDPOINT)")
	verifyEventBridgeCmd.Flags().BoolVar(&verifyFlags.skipAWS, "skip-aws", false, "Run Simulith-only smoke (no AWS parity comparison)")
	verifyEventBridgeCmd.Flags().StringVar(&verifyFlags.filter, "filter", "", "Run scenarios matching this name prefix")
	verifyEventBridgeCmd.Flags().DurationVar(&verifyFlags.timeout, "timeout", defaultVerifyTimeout, "Maximum time for the full verify run")
	verifyEventBridgeCmd.Flags().StringVar(&verifyFlags.output, "output", "", "Write JSON compatibility report to this path")
	verifyEventBridgeCmd.Flags().BoolVar(&verifyFlags.saveLast, "save-last", false, fmt.Sprintf("Also write JSON report to %s", report.DefaultLastReportPath))
	verifyEventBridgeCmd.SilenceUsage = true

	verifyCloudWatchCmd.Flags().StringVar(&verifyFlags.region, "region", "", "AWS region (default us-east-1 or AWS_REGION)")
	verifyCloudWatchCmd.Flags().StringVar(&verifyFlags.endpoint, "endpoint", "", "Simulith base URL (default http://127.0.0.1:4566 or SIMULITH_ENDPOINT)")
	verifyCloudWatchCmd.Flags().BoolVar(&verifyFlags.skipAWS, "skip-aws", false, "Run Simulith-only smoke (no AWS parity comparison)")
	verifyCloudWatchCmd.Flags().StringVar(&verifyFlags.filter, "filter", "", "Run scenarios matching this name prefix")
	verifyCloudWatchCmd.Flags().DurationVar(&verifyFlags.timeout, "timeout", defaultVerifyTimeout, "Maximum time for the full verify run")
	verifyCloudWatchCmd.Flags().StringVar(&verifyFlags.output, "output", "", "Write JSON compatibility report to this path")
	verifyCloudWatchCmd.Flags().BoolVar(&verifyFlags.saveLast, "save-last", false, fmt.Sprintf("Also write JSON report to %s", report.DefaultLastReportPath))
	verifyCloudWatchCmd.SilenceUsage = true

	verifyCloudWatchMetricsCmd.Flags().StringVar(&verifyFlags.region, "region", "", "AWS region (default us-east-1 or AWS_REGION)")
	verifyCloudWatchMetricsCmd.Flags().StringVar(&verifyFlags.endpoint, "endpoint", "", "Simulith base URL (default http://127.0.0.1:4566 or SIMULITH_ENDPOINT)")
	verifyCloudWatchMetricsCmd.Flags().BoolVar(&verifyFlags.skipAWS, "skip-aws", false, "Run Simulith-only smoke (no AWS parity comparison)")
	verifyCloudWatchMetricsCmd.Flags().StringVar(&verifyFlags.filter, "filter", "", "Run scenarios matching this name prefix")
	verifyCloudWatchMetricsCmd.Flags().DurationVar(&verifyFlags.timeout, "timeout", defaultVerifyTimeout, "Maximum time for the full verify run")
	verifyCloudWatchMetricsCmd.Flags().StringVar(&verifyFlags.output, "output", "", "Write JSON compatibility report to this path")
	verifyCloudWatchMetricsCmd.Flags().BoolVar(&verifyFlags.saveLast, "save-last", false, fmt.Sprintf("Also write JSON report to %s", report.DefaultLastReportPath))
	verifyCloudWatchMetricsCmd.SilenceUsage = true

	verifyCloudWatchAlarmsCmd.Flags().StringVar(&verifyFlags.region, "region", "", "AWS region (default us-east-1 or AWS_REGION)")
	verifyCloudWatchAlarmsCmd.Flags().StringVar(&verifyFlags.endpoint, "endpoint", "", "Simulith base URL (default http://127.0.0.1:4566 or SIMULITH_ENDPOINT)")
	verifyCloudWatchAlarmsCmd.Flags().BoolVar(&verifyFlags.skipAWS, "skip-aws", false, "Run Simulith-only smoke (no AWS parity comparison)")
	verifyCloudWatchAlarmsCmd.Flags().StringVar(&verifyFlags.filter, "filter", "", "Run scenarios matching this name prefix")
	verifyCloudWatchAlarmsCmd.Flags().DurationVar(&verifyFlags.timeout, "timeout", defaultVerifyTimeout, "Maximum time for the full verify run")
	verifyCloudWatchAlarmsCmd.Flags().StringVar(&verifyFlags.output, "output", "", "Write JSON compatibility report to this path")
	verifyCloudWatchAlarmsCmd.Flags().BoolVar(&verifyFlags.saveLast, "save-last", false, fmt.Sprintf("Also write JSON report to %s", report.DefaultLastReportPath))
	verifyCloudWatchAlarmsCmd.SilenceUsage = true

	verifyCloudWatchDashboardsCmd.Flags().StringVar(&verifyFlags.region, "region", "", "AWS region (default us-east-1 or AWS_REGION)")
	verifyCloudWatchDashboardsCmd.Flags().StringVar(&verifyFlags.endpoint, "endpoint", "", "Simulith base URL (default http://127.0.0.1:4566 or SIMULITH_ENDPOINT)")
	verifyCloudWatchDashboardsCmd.Flags().BoolVar(&verifyFlags.skipAWS, "skip-aws", false, "Run Simulith-only smoke (no AWS parity comparison)")
	verifyCloudWatchDashboardsCmd.Flags().StringVar(&verifyFlags.filter, "filter", "", "Run scenarios matching this name prefix")
	verifyCloudWatchDashboardsCmd.Flags().DurationVar(&verifyFlags.timeout, "timeout", defaultVerifyTimeout, "Maximum time for the full verify run")
	verifyCloudWatchDashboardsCmd.Flags().StringVar(&verifyFlags.output, "output", "", "Write JSON compatibility report to this path")
	verifyCloudWatchDashboardsCmd.Flags().BoolVar(&verifyFlags.saveLast, "save-last", false, fmt.Sprintf("Also write JSON report to %s", report.DefaultLastReportPath))
	verifyCloudWatchDashboardsCmd.SilenceUsage = true

	verifyRDSCmd.Flags().StringVar(&verifyFlags.region, "region", "", "AWS region (default us-east-1 or AWS_REGION)")
	verifyRDSCmd.Flags().StringVar(&verifyFlags.endpoint, "endpoint", "", "Simulith base URL (default http://127.0.0.1:4566 or SIMULITH_ENDPOINT)")
	verifyRDSCmd.Flags().BoolVar(&verifyFlags.skipAWS, "skip-aws", false, "Run Simulith-only smoke (no AWS parity comparison)")
	verifyRDSCmd.Flags().StringVar(&verifyFlags.filter, "filter", "", "Run scenarios matching this name prefix")
	verifyRDSCmd.Flags().DurationVar(&verifyFlags.timeout, "timeout", defaultVerifyTimeout, "Maximum time for the full verify run")
	verifyRDSCmd.Flags().StringVar(&verifyFlags.output, "output", "", "Write JSON compatibility report to this path")
	verifyRDSCmd.Flags().BoolVar(&verifyFlags.saveLast, "save-last", false, fmt.Sprintf("Also write JSON report to %s", report.DefaultLastReportPath))
	verifyRDSCmd.SilenceUsage = true

	verifyVPCCmd.Flags().StringVar(&verifyFlags.region, "region", "", "AWS region (default us-east-1 or AWS_REGION)")
	verifyVPCCmd.Flags().StringVar(&verifyFlags.endpoint, "endpoint", "", "Simulith base URL (default http://127.0.0.1:4566 or SIMULITH_ENDPOINT)")
	verifyVPCCmd.Flags().BoolVar(&verifyFlags.skipAWS, "skip-aws", false, "Run Simulith-only smoke (no AWS parity comparison)")
	verifyVPCCmd.Flags().StringVar(&verifyFlags.filter, "filter", "", "Run scenarios matching this name prefix")
	verifyVPCCmd.Flags().DurationVar(&verifyFlags.timeout, "timeout", defaultVerifyTimeout, "Maximum time for the full verify run")
	verifyVPCCmd.Flags().StringVar(&verifyFlags.output, "output", "", "Write JSON compatibility report to this path")
	verifyVPCCmd.Flags().BoolVar(&verifyFlags.saveLast, "save-last", false, fmt.Sprintf("Also write JSON report to %s", report.DefaultLastReportPath))
	verifyVPCCmd.SilenceUsage = true

	verifyEC2Cmd.Flags().StringVar(&verifyFlags.region, "region", "", "AWS region (default us-east-1 or AWS_REGION)")
	verifyEC2Cmd.Flags().StringVar(&verifyFlags.endpoint, "endpoint", "", "Simulith base URL (default http://127.0.0.1:4566 or SIMULITH_ENDPOINT)")
	verifyEC2Cmd.Flags().BoolVar(&verifyFlags.skipAWS, "skip-aws", false, "Run Simulith-only smoke (no AWS parity comparison)")
	verifyEC2Cmd.Flags().StringVar(&verifyFlags.filter, "filter", "", "Run scenarios matching this name prefix")
	verifyEC2Cmd.Flags().DurationVar(&verifyFlags.timeout, "timeout", defaultVerifyTimeout, "Maximum time for the full verify run")
	verifyEC2Cmd.Flags().StringVar(&verifyFlags.output, "output", "", "Write JSON compatibility report to this path")
	verifyEC2Cmd.Flags().BoolVar(&verifyFlags.saveLast, "save-last", false, fmt.Sprintf("Also write JSON report to %s", report.DefaultLastReportPath))
	verifyEC2Cmd.SilenceUsage = true

	verifyIAMCmd.Flags().StringVar(&verifyFlags.region, "region", "", "AWS region (default us-east-1 or AWS_REGION)")
	verifyIAMCmd.Flags().StringVar(&verifyFlags.endpoint, "endpoint", "", "Simulith base URL (default http://127.0.0.1:4566 or SIMULITH_ENDPOINT)")
	verifyIAMCmd.Flags().BoolVar(&verifyFlags.skipAWS, "skip-aws", false, "Run Simulith-only smoke (no AWS parity comparison)")
	verifyIAMCmd.Flags().StringVar(&verifyFlags.filter, "filter", "", "Run scenarios matching this name prefix")
	verifyIAMCmd.Flags().DurationVar(&verifyFlags.timeout, "timeout", defaultVerifyTimeout, "Maximum time for the full verify run")
	verifyIAMCmd.Flags().StringVar(&verifyFlags.output, "output", "", "Write JSON compatibility report to this path")
	verifyIAMCmd.Flags().BoolVar(&verifyFlags.saveLast, "save-last", false, fmt.Sprintf("Also write JSON report to %s", report.DefaultLastReportPath))
	verifyIAMCmd.SilenceUsage = true

	verifyKMSCmd.Flags().StringVar(&verifyFlags.region, "region", "", "AWS region (default us-east-1 or AWS_REGION)")
	verifyKMSCmd.Flags().StringVar(&verifyFlags.endpoint, "endpoint", "", "Simulith base URL (default http://127.0.0.1:4566 or SIMULITH_ENDPOINT)")
	verifyKMSCmd.Flags().BoolVar(&verifyFlags.skipAWS, "skip-aws", false, "Run Simulith-only smoke (no AWS parity comparison)")
	verifyKMSCmd.Flags().StringVar(&verifyFlags.filter, "filter", "", "Run scenarios matching this name prefix")
	verifyKMSCmd.Flags().DurationVar(&verifyFlags.timeout, "timeout", defaultVerifyTimeout, "Maximum time for the full verify run")
	verifyKMSCmd.Flags().StringVar(&verifyFlags.output, "output", "", "Write JSON compatibility report to this path")
	verifyKMSCmd.Flags().BoolVar(&verifyFlags.saveLast, "save-last", false, fmt.Sprintf("Also write JSON report to %s", report.DefaultLastReportPath))
	verifyKMSCmd.SilenceUsage = true

	verifyRoute53Cmd.Flags().StringVar(&verifyFlags.region, "region", "", "AWS region (default us-east-1 or AWS_REGION)")
	verifyRoute53Cmd.Flags().StringVar(&verifyFlags.endpoint, "endpoint", "", "Simulith base URL (default http://127.0.0.1:4566 or SIMULITH_ENDPOINT)")
	verifyRoute53Cmd.Flags().BoolVar(&verifyFlags.skipAWS, "skip-aws", false, "Run Simulith-only smoke (no AWS parity comparison)")
	verifyRoute53Cmd.Flags().StringVar(&verifyFlags.filter, "filter", "", "Run scenarios matching this name prefix")
	verifyRoute53Cmd.Flags().DurationVar(&verifyFlags.timeout, "timeout", defaultVerifyTimeout, "Maximum time for the full verify run")
	verifyRoute53Cmd.Flags().StringVar(&verifyFlags.output, "output", "", "Write JSON compatibility report to this path")
	verifyRoute53Cmd.Flags().BoolVar(&verifyFlags.saveLast, "save-last", false, fmt.Sprintf("Also write JSON report to %s", report.DefaultLastReportPath))
	verifyRoute53Cmd.SilenceUsage = true

	verifyACMCmd.Flags().StringVar(&verifyFlags.region, "region", "", "AWS region (default us-east-1 or AWS_REGION)")
	verifyACMCmd.Flags().StringVar(&verifyFlags.endpoint, "endpoint", "", "Simulith base URL (default http://127.0.0.1:4566 or SIMULITH_ENDPOINT)")
	verifyACMCmd.Flags().BoolVar(&verifyFlags.skipAWS, "skip-aws", false, "Run Simulith-only smoke (no AWS parity comparison)")
	verifyACMCmd.Flags().StringVar(&verifyFlags.filter, "filter", "", "Run scenarios matching this name prefix")
	verifyACMCmd.Flags().DurationVar(&verifyFlags.timeout, "timeout", defaultVerifyTimeout, "Maximum time for the full verify run")
	verifyACMCmd.Flags().StringVar(&verifyFlags.output, "output", "", "Write JSON compatibility report to this path")
	verifyACMCmd.Flags().BoolVar(&verifyFlags.saveLast, "save-last", false, fmt.Sprintf("Also write JSON report to %s", report.DefaultLastReportPath))
	verifyACMCmd.SilenceUsage = true

	verifyCloudFrontCmd.Flags().StringVar(&verifyFlags.region, "region", "", "AWS region (default us-east-1 or AWS_REGION)")
	verifyCloudFrontCmd.Flags().StringVar(&verifyFlags.endpoint, "endpoint", "", "Simulith base URL (default http://127.0.0.1:4566 or SIMULITH_ENDPOINT)")
	verifyCloudFrontCmd.Flags().BoolVar(&verifyFlags.skipAWS, "skip-aws", false, "Run Simulith-only smoke (no AWS parity comparison)")
	verifyCloudFrontCmd.Flags().StringVar(&verifyFlags.filter, "filter", "", "Run scenarios matching this name prefix")
	verifyCloudFrontCmd.Flags().DurationVar(&verifyFlags.timeout, "timeout", defaultVerifyTimeout, "Maximum time for the full verify run")
	verifyCloudFrontCmd.Flags().StringVar(&verifyFlags.output, "output", "", "Write JSON compatibility report to this path")
	verifyCloudFrontCmd.Flags().BoolVar(&verifyFlags.saveLast, "save-last", false, fmt.Sprintf("Also write JSON report to %s", report.DefaultLastReportPath))
	verifyCloudFrontCmd.SilenceUsage = true

	verifyCmd.AddCommand(verifyDynamoDBCmd)
	verifyCmd.AddCommand(verifySSMCmd)
	verifyCmd.AddCommand(verifySQSCmd)
	verifyCmd.AddCommand(verifyS3Cmd)
	verifyCmd.AddCommand(verifyLambdaCmd)
	verifyCmd.AddCommand(verifyAPIGatewayCmd)
	verifyCmd.AddCommand(verifySecretsManagerCmd)
	verifyCmd.AddCommand(verifyCognitoCmd)
	verifyCmd.AddCommand(verifySESCmd)
	verifyCmd.AddCommand(verifySNSCmd)
	verifyCmd.AddCommand(verifyEventBridgeCmd)
	verifyCmd.AddCommand(verifyCloudWatchCmd)
	verifyCmd.AddCommand(verifyCloudWatchMetricsCmd)
	verifyCmd.AddCommand(verifyCloudWatchAlarmsCmd)
	verifyCmd.AddCommand(verifyCloudWatchDashboardsCmd)
	verifyCmd.AddCommand(verifyRDSCmd)
	verifyCmd.AddCommand(verifyVPCCmd)
	verifyCmd.AddCommand(verifyEC2Cmd)
	verifyCmd.AddCommand(verifyIAMCmd)
	verifyCmd.AddCommand(verifyKMSCmd)
	verifyCmd.AddCommand(verifyRoute53Cmd)
	verifyCmd.AddCommand(verifyACMCmd)
	verifyCloudFormationCmd.Flags().StringVar(&verifyFlags.region, "region", "", "AWS region (default us-east-1 or AWS_REGION)")
	verifyCloudFormationCmd.Flags().StringVar(&verifyFlags.endpoint, "endpoint", "", "Simulith base URL (default http://127.0.0.1:4566 or SIMULITH_ENDPOINT)")
	verifyCloudFormationCmd.Flags().BoolVar(&verifyFlags.skipAWS, "skip-aws", false, "Run Simulith-only smoke (no AWS parity comparison)")
	verifyCloudFormationCmd.Flags().StringVar(&verifyFlags.filter, "filter", "", "Run scenarios matching this name prefix")
	verifyCloudFormationCmd.Flags().DurationVar(&verifyFlags.timeout, "timeout", defaultVerifyTimeout, "Maximum time for the full verify run")
	verifyCloudFormationCmd.Flags().StringVar(&verifyFlags.output, "output", "", "Write JSON compatibility report to this path")
	verifyCloudFormationCmd.Flags().BoolVar(&verifyFlags.saveLast, "save-last", false, fmt.Sprintf("Also write JSON report to %s", report.DefaultLastReportPath))
	verifyCloudFormationCmd.SilenceUsage = true

	verifyCostCmd.Flags().StringVar(&verifyFlags.region, "region", "", "AWS region (default us-east-1 or AWS_REGION)")
	verifyCostCmd.Flags().StringVar(&verifyFlags.endpoint, "endpoint", "", "Simulith base URL (default http://127.0.0.1:4566 or SIMULITH_ENDPOINT)")
	// Cost verify is always Simulith-only (see runVerifyCost). Do not register --skip-aws here:
	// it shares verifyFlags.skipAWS with other subcommands and a default of true broke real-AWS parity.
	verifyCostCmd.Flags().StringVar(&verifyFlags.filter, "filter", "", "Run scenarios matching this name prefix")
	verifyCostCmd.Flags().DurationVar(&verifyFlags.costTimeout, "timeout", verifycost.DefaultTimeout, "Maximum time for the full verify run")
	verifyCostCmd.Flags().StringVar(&verifyFlags.output, "output", "", "Write JSON compatibility report to this path")
	verifyCostCmd.Flags().BoolVar(&verifyFlags.saveLast, "save-last", false, fmt.Sprintf("Also write JSON report to %s", report.DefaultLastReportPath))
	verifyCostCmd.SilenceUsage = true

	verifyCmd.AddCommand(verifyCostCmd)
	verifyCmd.AddCommand(verifyCloudFormationCmd)
	verifyCmd.AddCommand(verifyCloudFrontCmd)
}

func runVerifyCost(_ *cobra.Command, _ []string) error {
	region := verifyFlags.region
	if region == "" {
		region = os.Getenv("AWS_REGION")
	}
	endpoint := verifyFlags.endpoint
	if endpoint == "" {
		endpoint = os.Getenv("SIMULITH_ENDPOINT")
	}
	timeout := verifyFlags.costTimeout
	if timeout <= 0 {
		timeout = verifycost.DefaultTimeout
	}
	ctx, cancel := verifyRunContext(timeout)
	defer cancel()

	runReport, err := verifycost.Run(ctx, verifycost.Options{
		Region:           region,
		SimulithEndpoint: endpoint,
		Filter:           verifyFlags.filter,
	})
	if err != nil {
		return err
	}
	for _, r := range runReport.Results {
		status := "PASS"
		if !r.Passed {
			status = "FAIL"
		}
		fmt.Printf("%s  %s (simulith-only)\n", status, r.Name)
		if r.Error != "" {
			fmt.Printf("       %s\n", r.Error)
		}
	}
	fmt.Printf("\n%d passed, %d failed\n", runReport.Passed, runReport.Failed)

	if err := writeVerifyCostReports(runReport, region, endpoint); err != nil {
		return err
	}
	if runReport.FailedAny() {
		return fmt.Errorf("%d scenario(s) failed", runReport.Failed)
	}
	return nil
}

func runVerifyDynamoDB(_ *cobra.Command, _ []string) error {
	region := verifyFlags.region
	if region == "" {
		region = os.Getenv("AWS_REGION")
	}
	endpoint := verifyFlags.endpoint
	if endpoint == "" {
		endpoint = os.Getenv("SIMULITH_ENDPOINT")
	}

	timeout := verifyFlags.timeout
	if timeout <= 0 {
		timeout = defaultVerifyTimeout
	}
	ctx, cancel := verifyRunContext(timeout)
	defer cancel()

	runReport, err := verifydynamodb.Run(ctx, verifydynamodb.Options{
		Region:           region,
		SimulithEndpoint: endpoint,
		SkipAWS:          verifyFlags.skipAWS,
		Filter:           verifyFlags.filter,
	})
	if err != nil {
		return err
	}

	if err := writeVerifyReports(runReport, region, endpoint, verifyFlags.skipAWS); err != nil {
		return err
	}

	if runReport.HasFailures() {
		if runReport.FailedAny() && len(runReport.CleanupFailed) > 0 {
			return fmt.Errorf("%d scenario(s) failed; %d table(s) not deleted",
				runReport.Failed, len(runReport.CleanupFailed))
		}
		if runReport.FailedAny() {
			return fmt.Errorf("%d scenario(s) failed", runReport.Failed)
		}
		return fmt.Errorf("%d table(s) could not be deleted", len(runReport.CleanupFailed))
	}
	return nil
}

// VerifyBoundTimeout returns the timeout bound to a verify subcommand after flag parse (tests).
func VerifyBoundTimeout(subcommand string) time.Duration {
	if subcommand == "cost" {
		return verifyFlags.costTimeout
	}
	return verifyFlags.timeout
}

// ParseVerifySubcommandFlags parses flags for verify <subcommand> (tests).
func ParseVerifySubcommandFlags(subcommand string, args []string) error {
	cmd, _, err := RootCommand().Find([]string{"verify", subcommand})
	if err != nil {
		return err
	}
	return cmd.ParseFlags(args)
}

func runVerifySSM(_ *cobra.Command, _ []string) error {
	region := verifyFlags.region
	if region == "" {
		region = os.Getenv("AWS_REGION")
	}
	endpoint := verifyFlags.endpoint
	if endpoint == "" {
		endpoint = os.Getenv("SIMULITH_ENDPOINT")
	}

	timeout := verifyFlags.timeout
	if timeout <= 0 {
		timeout = defaultVerifyTimeout
	}
	ctx, cancel := verifyRunContext(timeout)
	defer cancel()

	runReport, err := verifyssm.Run(ctx, verifyssm.Options{
		Region:           region,
		SimulithEndpoint: endpoint,
		SkipAWS:          verifyFlags.skipAWS,
		Filter:           verifyFlags.filter,
	})
	if err != nil {
		return err
	}

	if err := writeVerifySSMReports(runReport, region, endpoint, verifyFlags.skipAWS); err != nil {
		return err
	}

	if runReport.HasFailures() {
		if runReport.FailedAny() && len(runReport.CleanupFailed) > 0 {
			return fmt.Errorf("%d scenario(s) failed; %d AWS parameter(s) not deleted",
				runReport.Failed, len(runReport.CleanupFailed))
		}
		if runReport.FailedAny() {
			return fmt.Errorf("%d scenario(s) failed", runReport.Failed)
		}
		return fmt.Errorf("%d AWS parameter(s) could not be deleted", len(runReport.CleanupFailed))
	}
	return nil
}

func runVerifySQS(_ *cobra.Command, _ []string) error {
	region := verifyFlags.region
	if region == "" {
		region = os.Getenv("AWS_REGION")
	}
	endpoint := verifyFlags.endpoint
	if endpoint == "" {
		endpoint = os.Getenv("SIMULITH_ENDPOINT")
	}

	timeout := verifyFlags.timeout
	if timeout <= 0 {
		timeout = defaultVerifyTimeout
	}
	ctx, cancel := verifyRunContext(timeout)
	defer cancel()

	runReport, err := verifysqs.Run(ctx, verifysqs.Options{
		Region:           region,
		SimulithEndpoint: endpoint,
		SkipAWS:          verifyFlags.skipAWS,
		Filter:           verifyFlags.filter,
		RecordFixtures:   verifyFlags.recordFixtures,
		ReplayFixtures:   verifyFlags.replayFixtures,
	})
	if err != nil {
		return err
	}

	if err := writeVerifySQSReports(runReport, region, endpoint, verifyFlags.skipAWS || verifyFlags.replayFixtures != ""); err != nil {
		return err
	}

	if runReport.HasFailures() {
		if runReport.FailedAny() && len(runReport.CleanupFailed) > 0 {
			return fmt.Errorf("%d scenario(s) failed; %d queue(s) not deleted",
				runReport.Failed, len(runReport.CleanupFailed))
		}
		if runReport.FailedAny() {
			return fmt.Errorf("%d scenario(s) failed", runReport.Failed)
		}
		return fmt.Errorf("%d queue(s) could not be deleted", len(runReport.CleanupFailed))
	}
	return nil
}

func runVerifyS3(_ *cobra.Command, _ []string) error {
	region := verifyFlags.region
	if region == "" {
		region = os.Getenv("AWS_REGION")
	}
	endpoint := verifyFlags.endpoint
	if endpoint == "" {
		endpoint = os.Getenv("SIMULITH_ENDPOINT")
	}

	timeout := verifyFlags.timeout
	if timeout <= 0 {
		timeout = defaultVerifyTimeout
	}
	ctx, cancel := verifyRunContext(timeout)
	defer cancel()

	runReport, err := verifys3.Run(ctx, verifys3.Options{
		Region:           region,
		SimulithEndpoint: endpoint,
		SkipAWS:          verifyFlags.skipAWS,
		Filter:           verifyFlags.filter,
	})
	if err != nil {
		return err
	}

	if err := writeVerifyS3Reports(runReport, region, endpoint, verifyFlags.skipAWS); err != nil {
		return err
	}

	if runReport.HasFailures() {
		if runReport.FailedAny() && len(runReport.CleanupFailed) > 0 {
			return fmt.Errorf("%d scenario(s) failed; %d AWS bucket(s) not deleted",
				runReport.Failed, len(runReport.CleanupFailed))
		}
		if runReport.FailedAny() {
			return fmt.Errorf("%d scenario(s) failed", runReport.Failed)
		}
		return fmt.Errorf("%d AWS bucket(s) could not be deleted", len(runReport.CleanupFailed))
	}
	return nil
}

func runVerifyLambda(_ *cobra.Command, _ []string) error {
	region := verifyFlags.region
	if region == "" {
		region = os.Getenv("AWS_REGION")
	}
	endpoint := verifyFlags.endpoint
	if endpoint == "" {
		endpoint = os.Getenv("SIMULITH_ENDPOINT")
	}

	timeout := verifyFlags.timeout
	if timeout <= 0 {
		timeout = defaultVerifyTimeout
	}
	ctx, cancel := verifyRunContext(timeout)
	defer cancel()

	runReport, err := verifylambda.Run(ctx, verifylambda.Options{
		Region:           region,
		SimulithEndpoint: endpoint,
		SkipAWS:          verifyFlags.skipAWS,
		Filter:           verifyFlags.filter,
	})
	if err != nil {
		return err
	}

	if err := writeVerifyLambdaReports(runReport, region, endpoint, verifyFlags.skipAWS); err != nil {
		return err
	}

	if runReport.HasFailures() {
		if runReport.FailedAny() && len(runReport.CleanupFailed) > 0 {
			return fmt.Errorf("%d scenario(s) failed; %d AWS resource(s) not deleted",
				runReport.Failed, len(runReport.CleanupFailed))
		}
		if runReport.FailedAny() {
			return fmt.Errorf("%d scenario(s) failed", runReport.Failed)
		}
		return fmt.Errorf("%d AWS resource(s) could not be deleted", len(runReport.CleanupFailed))
	}
	return nil
}

func runVerifyAPIGateway(_ *cobra.Command, _ []string) error {
	region := verifyFlags.region
	if region == "" {
		region = os.Getenv("AWS_REGION")
	}
	endpoint := verifyFlags.endpoint
	if endpoint == "" {
		endpoint = os.Getenv("SIMULITH_ENDPOINT")
	}

	timeout := verifyFlags.timeout
	if timeout <= 0 {
		timeout = defaultVerifyTimeout
	}
	ctx, cancel := verifyRunContext(timeout)
	defer cancel()

	runReport, err := verifyapigateway.Run(ctx, verifyapigateway.Options{
		Region:           region,
		SimulithEndpoint: endpoint,
		SkipAWS:          verifyFlags.skipAWS,
		Filter:           verifyFlags.filter,
	})
	if err != nil {
		return err
	}

	if err := writeVerifyAPIGatewayReports(runReport, region, endpoint, verifyFlags.skipAWS); err != nil {
		return err
	}

	if runReport.HasFailures() {
		if runReport.FailedAny() && len(runReport.CleanupFailed) > 0 {
			return fmt.Errorf("%d scenario(s) failed; %d AWS resource(s) not deleted",
				runReport.Failed, len(runReport.CleanupFailed))
		}
		if runReport.FailedAny() {
			return fmt.Errorf("%d scenario(s) failed", runReport.Failed)
		}
		return fmt.Errorf("%d AWS resource(s) could not be deleted", len(runReport.CleanupFailed))
	}
	return nil
}

func runVerifySecretsManager(_ *cobra.Command, _ []string) error {
	region := verifyFlags.region
	if region == "" {
		region = os.Getenv("AWS_REGION")
	}
	endpoint := verifyFlags.endpoint
	if endpoint == "" {
		endpoint = os.Getenv("SIMULITH_ENDPOINT")
	}

	timeout := verifyFlags.timeout
	if timeout <= 0 {
		timeout = defaultVerifyTimeout
	}
	ctx, cancel := verifyRunContext(timeout)
	defer cancel()

	runReport, err := verifysecretsmanager.Run(ctx, verifysecretsmanager.Options{
		Region:           region,
		SimulithEndpoint: endpoint,
		SkipAWS:          verifyFlags.skipAWS,
		Filter:           verifyFlags.filter,
	})
	if err != nil {
		return err
	}

	if err := writeVerifySecretsManagerReports(runReport, region, endpoint, verifyFlags.skipAWS); err != nil {
		return err
	}

	if runReport.HasFailures() {
		if runReport.FailedAny() && len(runReport.CleanupFailed) > 0 {
			return fmt.Errorf("%d scenario(s) failed; %d AWS resource(s) not deleted",
				runReport.Failed, len(runReport.CleanupFailed))
		}
		if runReport.FailedAny() {
			return fmt.Errorf("%d scenario(s) failed", runReport.Failed)
		}
		return fmt.Errorf("%d AWS resource(s) could not be deleted", len(runReport.CleanupFailed))
	}
	return nil
}

func runVerifyCognito(_ *cobra.Command, _ []string) error {
	region := verifyFlags.region
	if region == "" {
		region = os.Getenv("AWS_REGION")
	}
	endpoint := verifyFlags.endpoint
	if endpoint == "" {
		endpoint = os.Getenv("SIMULITH_ENDPOINT")
	}

	timeout := verifyFlags.timeout
	if timeout <= 0 {
		timeout = defaultVerifyTimeout
	}
	ctx, cancel := verifyRunContext(timeout)
	defer cancel()

	runReport, err := verifycognito.Run(ctx, verifycognito.Options{
		Region:           region,
		SimulithEndpoint: endpoint,
		SkipAWS:          verifyFlags.skipAWS,
		Filter:           verifyFlags.filter,
	})
	if err != nil {
		return err
	}

	if err := writeVerifyCognitoReports(runReport, region, endpoint, verifyFlags.skipAWS); err != nil {
		return err
	}

	if runReport.HasFailures() {
		if runReport.FailedAny() && len(runReport.CleanupFailed) > 0 {
			return fmt.Errorf("%d scenario(s) failed; %d AWS resource(s) not deleted",
				runReport.Failed, len(runReport.CleanupFailed))
		}
		if runReport.FailedAny() {
			return fmt.Errorf("%d scenario(s) failed", runReport.Failed)
		}
		return fmt.Errorf("%d AWS resource(s) could not be deleted", len(runReport.CleanupFailed))
	}
	return nil
}

func runVerifySES(_ *cobra.Command, _ []string) error {
	region := verifyFlags.region
	if region == "" {
		region = os.Getenv("AWS_REGION")
	}
	endpoint := verifyFlags.endpoint
	if endpoint == "" {
		endpoint = os.Getenv("SIMULITH_ENDPOINT")
	}

	timeout := verifyFlags.timeout
	if timeout <= 0 {
		timeout = defaultVerifyTimeout
	}
	ctx, cancel := verifyRunContext(timeout)
	defer cancel()

	runReport, err := verifyses.Run(ctx, verifyses.Options{
		Region:           region,
		SimulithEndpoint: endpoint,
		SkipAWS:          verifyFlags.skipAWS,
		Filter:           verifyFlags.filter,
	})
	if err != nil {
		return err
	}

	if err := writeVerifySESReports(runReport, region, endpoint, verifyFlags.skipAWS); err != nil {
		return err
	}

	if runReport.HasFailures() {
		if runReport.FailedAny() && len(runReport.CleanupFailed) > 0 {
			return fmt.Errorf("%d scenario(s) failed; %d AWS resource(s) not deleted",
				runReport.Failed, len(runReport.CleanupFailed))
		}
		if runReport.FailedAny() {
			return fmt.Errorf("%d scenario(s) failed", runReport.Failed)
		}
		return fmt.Errorf("%d AWS resource(s) could not be deleted", len(runReport.CleanupFailed))
	}
	return nil
}

func runVerifySNS(_ *cobra.Command, _ []string) error {
	region := verifyFlags.region
	if region == "" {
		region = os.Getenv("AWS_REGION")
	}
	endpoint := verifyFlags.endpoint
	if endpoint == "" {
		endpoint = os.Getenv("SIMULITH_ENDPOINT")
	}

	timeout := verifyFlags.timeout
	if timeout <= 0 {
		timeout = defaultVerifyTimeout
	}
	ctx, cancel := verifyRunContext(timeout)
	defer cancel()

	runReport, err := verifysns.Run(ctx, verifysns.Options{
		Region:           region,
		SimulithEndpoint: endpoint,
		SkipAWS:          verifyFlags.skipAWS,
		Filter:           verifyFlags.filter,
	})
	if err != nil {
		return err
	}

	if err := writeVerifySNSReports(runReport, region, endpoint, verifyFlags.skipAWS); err != nil {
		return err
	}

	if runReport.HasFailures() {
		if runReport.FailedAny() && len(runReport.CleanupFailed) > 0 {
			return fmt.Errorf("%d scenario(s) failed; %d AWS resource(s) not deleted",
				runReport.Failed, len(runReport.CleanupFailed))
		}
		if runReport.FailedAny() {
			return fmt.Errorf("%d scenario(s) failed", runReport.Failed)
		}
		return fmt.Errorf("%d AWS resource(s) could not be deleted", len(runReport.CleanupFailed))
	}
	return nil
}

func runVerifyEventBridge(_ *cobra.Command, _ []string) error {
	region := verifyFlags.region
	if region == "" {
		region = os.Getenv("AWS_REGION")
	}
	endpoint := verifyFlags.endpoint
	if endpoint == "" {
		endpoint = os.Getenv("SIMULITH_ENDPOINT")
	}

	timeout := verifyFlags.timeout
	if timeout <= 0 {
		timeout = defaultVerifyTimeout
	}
	ctx, cancel := verifyRunContext(timeout)
	defer cancel()

	runReport, err := verifyeventbridge.Run(ctx, verifyeventbridge.Options{
		Region:           region,
		SimulithEndpoint: endpoint,
		SkipAWS:          verifyFlags.skipAWS,
		Filter:           verifyFlags.filter,
	})
	if err != nil {
		return err
	}

	if err := writeVerifyEventBridgeReports(runReport, region, endpoint, verifyFlags.skipAWS); err != nil {
		return err
	}

	if runReport.HasFailures() {
		if runReport.FailedAny() && len(runReport.CleanupFailed) > 0 {
			return fmt.Errorf("%d scenario(s) failed; %d AWS resource(s) not deleted",
				runReport.Failed, len(runReport.CleanupFailed))
		}
		if runReport.FailedAny() {
			return fmt.Errorf("%d scenario(s) failed", runReport.Failed)
		}
		return fmt.Errorf("%d AWS resource(s) could not be deleted", len(runReport.CleanupFailed))
	}
	return nil
}

func runVerifyRDS(_ *cobra.Command, _ []string) error {
	region := verifyFlags.region
	if region == "" {
		region = os.Getenv("AWS_REGION")
	}
	endpoint := verifyFlags.endpoint
	if endpoint == "" {
		endpoint = os.Getenv("SIMULITH_ENDPOINT")
	}

	timeout := verifyFlags.timeout
	if timeout <= 0 {
		timeout = defaultVerifyTimeout
	}
	ctx, cancel := verifyRunContext(timeout)
	defer cancel()

	runReport, err := verifyrds.Run(ctx, verifyrds.Options{
		Region:           region,
		SimulithEndpoint: endpoint,
		SkipAWS:          verifyFlags.skipAWS,
		Filter:           verifyFlags.filter,
	})
	if err != nil {
		return err
	}

	if err := writeVerifyRDSReports(runReport, region, endpoint, verifyFlags.skipAWS); err != nil {
		return err
	}

	if runReport.HasFailures() {
		if runReport.FailedAny() && len(runReport.CleanupFailed) > 0 {
			return fmt.Errorf("%d scenario(s) failed; %d AWS resource(s) not deleted",
				runReport.Failed, len(runReport.CleanupFailed))
		}
		if runReport.FailedAny() {
			return fmt.Errorf("%d scenario(s) failed", runReport.Failed)
		}
		return fmt.Errorf("%d AWS resource(s) could not be deleted", len(runReport.CleanupFailed))
	}
	return nil
}

func runVerifyVPC(_ *cobra.Command, _ []string) error {
	region := verifyFlags.region
	if region == "" {
		region = os.Getenv("AWS_REGION")
	}
	endpoint := verifyFlags.endpoint
	if endpoint == "" {
		endpoint = os.Getenv("SIMULITH_ENDPOINT")
	}

	timeout := verifyFlags.timeout
	if timeout <= 0 {
		timeout = defaultVerifyTimeout
	}
	ctx, cancel := verifyRunContext(timeout)
	defer cancel()

	runReport, err := verifyvpc.Run(ctx, verifyvpc.Options{
		Region:           region,
		SimulithEndpoint: endpoint,
		SkipAWS:          verifyFlags.skipAWS,
		Filter:           verifyFlags.filter,
	})
	if err != nil {
		return err
	}

	if err := writeVerifyVPCReports(runReport, region, endpoint, verifyFlags.skipAWS); err != nil {
		return err
	}

	if runReport.HasFailures() {
		if runReport.FailedAny() && len(runReport.CleanupFailed) > 0 {
			return fmt.Errorf("%d scenario(s) failed; %d AWS resource(s) not deleted",
				runReport.Failed, len(runReport.CleanupFailed))
		}
		if runReport.FailedAny() {
			return fmt.Errorf("%d scenario(s) failed", runReport.Failed)
		}
		return fmt.Errorf("%d AWS resource(s) could not be deleted", len(runReport.CleanupFailed))
	}
	return nil
}

func runVerifyEC2(_ *cobra.Command, _ []string) error {
	region := verifyFlags.region
	if region == "" {
		region = os.Getenv("AWS_REGION")
	}
	endpoint := verifyFlags.endpoint
	if endpoint == "" {
		endpoint = os.Getenv("SIMULITH_ENDPOINT")
	}

	timeout := verifyFlags.timeout
	if timeout <= 0 {
		timeout = defaultVerifyTimeout
	}
	ctx, cancel := verifyRunContext(timeout)
	defer cancel()

	runReport, err := verifyec2.Run(ctx, verifyec2.Options{
		Region:           region,
		SimulithEndpoint: endpoint,
		SkipAWS:          verifyFlags.skipAWS,
		Filter:           verifyFlags.filter,
	})
	if err != nil {
		return err
	}

	if err := writeVerifyEC2Reports(runReport, region, endpoint, verifyFlags.skipAWS); err != nil {
		return err
	}

	if runReport.HasFailures() {
		if runReport.FailedAny() && len(runReport.CleanupFailed) > 0 {
			return fmt.Errorf("%d scenario(s) failed; %d AWS resource(s) not deleted",
				runReport.Failed, len(runReport.CleanupFailed))
		}
		if runReport.FailedAny() {
			return fmt.Errorf("%d scenario(s) failed", runReport.Failed)
		}
		return fmt.Errorf("%d AWS resource(s) could not be deleted", len(runReport.CleanupFailed))
	}
	return nil
}

func runVerifyIAM(_ *cobra.Command, _ []string) error {
	region := verifyFlags.region
	if region == "" {
		region = os.Getenv("AWS_REGION")
	}
	endpoint := verifyFlags.endpoint
	if endpoint == "" {
		endpoint = os.Getenv("SIMULITH_ENDPOINT")
	}

	timeout := verifyFlags.timeout
	if timeout <= 0 {
		timeout = defaultVerifyTimeout
	}
	ctx, cancel := verifyRunContext(timeout)
	defer cancel()

	runReport, err := verifyiam.Run(ctx, verifyiam.Options{
		Region:           region,
		SimulithEndpoint: endpoint,
		SkipAWS:          verifyFlags.skipAWS,
		Filter:           verifyFlags.filter,
	})
	if err != nil {
		return err
	}

	if err := writeVerifyIAMReports(runReport, region, endpoint, verifyFlags.skipAWS); err != nil {
		return err
	}

	if runReport.HasFailures() {
		if runReport.FailedAny() && len(runReport.CleanupFailed) > 0 {
			return fmt.Errorf("%d scenario(s) failed; %d AWS resource(s) not deleted",
				runReport.Failed, len(runReport.CleanupFailed))
		}
		if runReport.FailedAny() {
			return fmt.Errorf("%d scenario(s) failed", runReport.Failed)
		}
		return fmt.Errorf("%d AWS resource(s) could not be deleted", len(runReport.CleanupFailed))
	}
	return nil
}

func runVerifyKMS(_ *cobra.Command, _ []string) error {
	region := verifyFlags.region
	if region == "" {
		region = os.Getenv("AWS_REGION")
	}
	endpoint := verifyFlags.endpoint
	if endpoint == "" {
		endpoint = os.Getenv("SIMULITH_ENDPOINT")
	}

	timeout := verifyFlags.timeout
	if timeout <= 0 {
		timeout = defaultVerifyTimeout
	}
	ctx, cancel := verifyRunContext(timeout)
	defer cancel()

	runReport, err := verifykms.Run(ctx, verifykms.Options{
		Region:           region,
		SimulithEndpoint: endpoint,
		SkipAWS:          verifyFlags.skipAWS,
		Filter:           verifyFlags.filter,
	})
	if err != nil {
		return err
	}

	if err := writeVerifyKMSReports(runReport, region, endpoint, verifyFlags.skipAWS); err != nil {
		return err
	}

	if runReport.HasFailures() {
		if runReport.FailedAny() && len(runReport.CleanupFailed) > 0 {
			return fmt.Errorf("%d scenario(s) failed; %d AWS resource(s) not deleted",
				runReport.Failed, len(runReport.CleanupFailed))
		}
		if runReport.FailedAny() {
			return fmt.Errorf("%d scenario(s) failed", runReport.Failed)
		}
		return fmt.Errorf("%d AWS resource(s) could not be deleted", len(runReport.CleanupFailed))
	}
	return nil
}

func runVerifyCloudWatch(_ *cobra.Command, _ []string) error {
	region := verifyFlags.region
	if region == "" {
		region = os.Getenv("AWS_REGION")
	}
	endpoint := verifyFlags.endpoint
	if endpoint == "" {
		endpoint = os.Getenv("SIMULITH_ENDPOINT")
	}

	timeout := verifyFlags.timeout
	if timeout <= 0 {
		timeout = defaultVerifyTimeout
	}
	ctx, cancel := verifyRunContext(timeout)
	defer cancel()

	runReport, err := verifycloudwatch.Run(ctx, verifycloudwatch.Options{
		Region:           region,
		SimulithEndpoint: endpoint,
		SkipAWS:          verifyFlags.skipAWS,
		Filter:           verifyFlags.filter,
	})
	if err != nil {
		return err
	}

	if err := writeVerifyCloudWatchReports(runReport, region, endpoint, verifyFlags.skipAWS); err != nil {
		return err
	}

	if runReport.HasFailures() {
		if runReport.FailedAny() && len(runReport.CleanupFailed) > 0 {
			return fmt.Errorf("%d scenario(s) failed; %d AWS resource(s) not deleted",
				runReport.Failed, len(runReport.CleanupFailed))
		}
		if runReport.FailedAny() {
			return fmt.Errorf("%d scenario(s) failed", runReport.Failed)
		}
		return fmt.Errorf("%d AWS resource(s) could not be deleted", len(runReport.CleanupFailed))
	}
	return nil
}

func runVerifyCloudWatchMetrics(_ *cobra.Command, _ []string) error {
	region := verifyFlags.region
	if region == "" {
		region = os.Getenv("AWS_REGION")
	}
	endpoint := verifyFlags.endpoint
	if endpoint == "" {
		endpoint = os.Getenv("SIMULITH_ENDPOINT")
	}

	timeout := verifyFlags.timeout
	if timeout <= 0 {
		timeout = defaultVerifyTimeout
	}
	ctx, cancel := verifyRunContext(timeout)
	defer cancel()

	runReport, err := verifycloudwatchmetrics.Run(ctx, verifycloudwatchmetrics.Options{
		Region:           region,
		SimulithEndpoint: endpoint,
		SkipAWS:          verifyFlags.skipAWS,
		Filter:           verifyFlags.filter,
	})
	if err != nil {
		return err
	}

	if err := writeVerifyCloudWatchMetricsReports(runReport, region, endpoint, verifyFlags.skipAWS); err != nil {
		return err
	}

	if runReport.HasFailures() {
		return fmt.Errorf("%d scenario(s) failed", runReport.Failed)
	}
	return nil
}

func runVerifyCloudWatchAlarms(_ *cobra.Command, _ []string) error {
	region := verifyFlags.region
	if region == "" {
		region = os.Getenv("AWS_REGION")
	}
	endpoint := verifyFlags.endpoint
	if endpoint == "" {
		endpoint = os.Getenv("SIMULITH_ENDPOINT")
	}

	timeout := verifyFlags.timeout
	if timeout <= 0 {
		timeout = defaultVerifyTimeout
	}
	ctx, cancel := verifyRunContext(timeout)
	defer cancel()

	runReport, err := verifycloudwatchalarms.Run(ctx, verifycloudwatchalarms.Options{
		Region:           region,
		SimulithEndpoint: endpoint,
		SkipAWS:          verifyFlags.skipAWS,
		Filter:           verifyFlags.filter,
	})
	if err != nil {
		return err
	}

	if err := writeVerifyCloudWatchAlarmsReports(runReport, region, endpoint, verifyFlags.skipAWS); err != nil {
		return err
	}

	if runReport.HasFailures() {
		if runReport.FailedAny() && len(runReport.CleanupFailed) > 0 {
			return fmt.Errorf("%d scenario(s) failed; %d AWS resource(s) not deleted",
				runReport.Failed, len(runReport.CleanupFailed))
		}
		if len(runReport.CleanupFailed) > 0 {
			return fmt.Errorf("%d AWS resource(s) could not be deleted", len(runReport.CleanupFailed))
		}
		return fmt.Errorf("%d scenario(s) failed", runReport.Failed)
	}
	return nil
}

func runVerifyCloudWatchDashboards(_ *cobra.Command, _ []string) error {
	region := verifyFlags.region
	if region == "" {
		region = os.Getenv("AWS_REGION")
	}
	endpoint := verifyFlags.endpoint
	if endpoint == "" {
		endpoint = os.Getenv("SIMULITH_ENDPOINT")
	}

	timeout := verifyFlags.timeout
	if timeout <= 0 {
		timeout = defaultVerifyTimeout
	}
	ctx, cancel := verifyRunContext(timeout)
	defer cancel()

	runReport, err := verifycloudwatchdashboards.Run(ctx, verifycloudwatchdashboards.Options{
		Region:           region,
		SimulithEndpoint: endpoint,
		SkipAWS:          verifyFlags.skipAWS,
		Filter:           verifyFlags.filter,
	})
	if err != nil {
		return err
	}

	if err := writeVerifyCloudWatchDashboardsReports(runReport, region, endpoint, verifyFlags.skipAWS); err != nil {
		return err
	}

	if runReport.HasFailures() {
		if runReport.FailedAny() && len(runReport.CleanupFailed) > 0 {
			return fmt.Errorf("%d scenario(s) failed; %d AWS resource(s) not deleted",
				runReport.Failed, len(runReport.CleanupFailed))
		}
		if len(runReport.CleanupFailed) > 0 {
			return fmt.Errorf("%d AWS resource(s) could not be deleted", len(runReport.CleanupFailed))
		}
		return fmt.Errorf("%d scenario(s) failed", runReport.Failed)
	}
	return nil
}

func runVerifyCloudFormation(_ *cobra.Command, _ []string) error {
	region := verifyFlags.region
	if region == "" {
		region = os.Getenv("AWS_REGION")
	}
	endpoint := verifyFlags.endpoint
	if endpoint == "" {
		endpoint = os.Getenv("SIMULITH_ENDPOINT")
	}

	timeout := verifyFlags.timeout
	if timeout <= 0 {
		timeout = defaultVerifyTimeout
	}
	ctx, cancel := verifyRunContext(timeout)
	defer cancel()

	runReport, err := verifycloudformation.Run(ctx, verifycloudformation.Options{
		Region:           region,
		SimulithEndpoint: endpoint,
		SkipAWS:          verifyFlags.skipAWS,
		Filter:           verifyFlags.filter,
	})
	if err != nil {
		return err
	}

	if err := writeVerifyCloudFormationReports(runReport, region, endpoint, verifyFlags.skipAWS); err != nil {
		return err
	}

	if runReport.HasFailures() {
		if runReport.FailedAny() && len(runReport.CleanupFailed) > 0 {
			return fmt.Errorf("%d scenario(s) failed; %d AWS resource(s) not deleted",
				runReport.Failed, len(runReport.CleanupFailed))
		}
		if len(runReport.CleanupFailed) > 0 {
			return fmt.Errorf("%d AWS resource(s) could not be deleted", len(runReport.CleanupFailed))
		}
		return fmt.Errorf("%d scenario(s) failed", runReport.Failed)
	}
	return nil
}

func runVerifyRoute53(_ *cobra.Command, _ []string) error {
	region := verifyFlags.region
	if region == "" {
		region = os.Getenv("AWS_REGION")
	}
	endpoint := verifyFlags.endpoint
	if endpoint == "" {
		endpoint = os.Getenv("SIMULITH_ENDPOINT")
	}

	timeout := verifyFlags.timeout
	if timeout <= 0 {
		timeout = defaultVerifyTimeout
	}
	ctx, cancel := verifyRunContext(timeout)
	defer cancel()

	runReport, err := verifyroute53.Run(ctx, verifyroute53.Options{
		Region:           region,
		SimulithEndpoint: endpoint,
		SkipAWS:          verifyFlags.skipAWS,
		Filter:           verifyFlags.filter,
	})
	if err != nil {
		return err
	}

	if err := writeVerifyRoute53Reports(runReport, region, endpoint, verifyFlags.skipAWS); err != nil {
		return err
	}

	if runReport.HasFailures() {
		if runReport.FailedAny() && len(runReport.CleanupFailed) > 0 {
			return fmt.Errorf("%d scenario(s) failed; %d AWS resource(s) not deleted",
				runReport.Failed, len(runReport.CleanupFailed))
		}
		if runReport.FailedAny() {
			return fmt.Errorf("%d scenario(s) failed", runReport.Failed)
		}
		return fmt.Errorf("%d AWS resource(s) could not be deleted", len(runReport.CleanupFailed))
	}
	return nil
}

func runVerifyACM(_ *cobra.Command, _ []string) error {
	region := verifyFlags.region
	if region == "" {
		region = os.Getenv("AWS_REGION")
	}
	endpoint := verifyFlags.endpoint
	if endpoint == "" {
		endpoint = os.Getenv("SIMULITH_ENDPOINT")
	}

	timeout := verifyFlags.timeout
	if timeout <= 0 {
		timeout = defaultVerifyTimeout
	}
	ctx, cancel := verifyRunContext(timeout)
	defer cancel()

	runReport, err := verifyacm.Run(ctx, verifyacm.Options{
		Region:           region,
		SimulithEndpoint: endpoint,
		SkipAWS:          verifyFlags.skipAWS,
		Filter:           verifyFlags.filter,
	})
	if err != nil {
		return err
	}

	if err := writeVerifyACMReports(runReport, region, endpoint, verifyFlags.skipAWS); err != nil {
		return err
	}

	if runReport.HasFailures() {
		if runReport.FailedAny() && len(runReport.CleanupFailed) > 0 {
			return fmt.Errorf("%d scenario(s) failed; %d AWS resource(s) not deleted",
				runReport.Failed, len(runReport.CleanupFailed))
		}
		if runReport.FailedAny() {
			return fmt.Errorf("%d scenario(s) failed", runReport.Failed)
		}
		return fmt.Errorf("%d AWS resource(s) could not be deleted", len(runReport.CleanupFailed))
	}
	return nil
}

func runVerifyCloudFront(_ *cobra.Command, _ []string) error {
	region := verifyFlags.region
	if region == "" {
		region = os.Getenv("AWS_REGION")
	}
	endpoint := verifyFlags.endpoint
	if endpoint == "" {
		endpoint = os.Getenv("SIMULITH_ENDPOINT")
	}

	timeout := verifyFlags.timeout
	if timeout <= 0 {
		timeout = defaultVerifyTimeout
	}
	ctx, cancel := verifyRunContext(timeout)
	defer cancel()

	runReport, err := verifycloudfront.Run(ctx, verifycloudfront.Options{
		Region:           region,
		SimulithEndpoint: endpoint,
		SkipAWS:          verifyFlags.skipAWS,
		Filter:           verifyFlags.filter,
	})
	if err != nil {
		return err
	}

	if err := writeVerifyCloudFrontReports(runReport, region, endpoint, verifyFlags.skipAWS); err != nil {
		return err
	}

	if runReport.HasFailures() {
		if runReport.FailedAny() && len(runReport.CleanupFailed) > 0 {
			return fmt.Errorf("%d scenario(s) failed; %d AWS resource(s) not deleted",
				runReport.Failed, len(runReport.CleanupFailed))
		}
		if runReport.FailedAny() {
			return fmt.Errorf("%d scenario(s) failed", runReport.Failed)
		}
		return fmt.Errorf("%d AWS resource(s) could not be deleted", len(runReport.CleanupFailed))
	}
	return nil
}

func writeVerifyReports(runReport *verifydynamodb.Report, region, endpoint string, skipAWS bool) error {
	if verifyFlags.output == "" && !verifyFlags.saveLast {
		return nil
	}

	if region == "" {
		region = "us-east-1"
	}
	if endpoint == "" {
		endpoint = "http://127.0.0.1:4566"
	}

	compat := report.FromDynamoDB(runReport, report.DynamoDBMeta{
		Region:           region,
		SimulithEndpoint: endpoint,
		SkipAWS:          skipAWS,
	})

	if verifyFlags.output != "" {
		if err := report.WriteJSON(verifyFlags.output, compat); err != nil {
			return fmt.Errorf("write report: %w", err)
		}
	}
	if verifyFlags.saveLast {
		if err := report.WriteJSON(report.DefaultLastReportPath, compat); err != nil {
			return fmt.Errorf("write last report: %w", err)
		}
	}
	return nil
}

func writeVerifySSMReports(runReport *verifyssm.Report, region, endpoint string, skipAWS bool) error {
	if verifyFlags.output == "" && !verifyFlags.saveLast {
		return nil
	}

	if region == "" {
		region = "us-east-1"
	}
	if endpoint == "" {
		endpoint = "http://127.0.0.1:4566"
	}

	compat := report.FromSSM(runReport, report.SSMMeta{
		Region:           region,
		SimulithEndpoint: endpoint,
		SkipAWS:          skipAWS,
	})

	if verifyFlags.output != "" {
		if err := report.WriteJSON(verifyFlags.output, compat); err != nil {
			return fmt.Errorf("write report: %w", err)
		}
	}
	if verifyFlags.saveLast {
		if err := report.WriteJSON(report.DefaultLastReportPath, compat); err != nil {
			return fmt.Errorf("write last report: %w", err)
		}
	}
	return nil
}

func writeVerifySQSReports(runReport *verifysqs.Report, region, endpoint string, skipAWS bool) error {
	if verifyFlags.output == "" && !verifyFlags.saveLast {
		return nil
	}

	if region == "" {
		region = "us-east-1"
	}
	if endpoint == "" {
		endpoint = "http://127.0.0.1:4566"
	}

	compat := report.FromSQS(runReport, report.SQSMeta{
		Region:           region,
		SimulithEndpoint: endpoint,
		SkipAWS:          skipAWS,
		Replay:           verifyFlags.replayFixtures != "",
	})

	if verifyFlags.output != "" {
		if err := report.WriteJSON(verifyFlags.output, compat); err != nil {
			return fmt.Errorf("write report: %w", err)
		}
	}
	if verifyFlags.saveLast {
		if err := report.WriteJSON(report.DefaultLastReportPath, compat); err != nil {
			return fmt.Errorf("write last report: %w", err)
		}
	}
	return nil
}

func writeVerifyS3Reports(runReport *verifys3.Report, region, endpoint string, skipAWS bool) error {
	if verifyFlags.output == "" && !verifyFlags.saveLast {
		return nil
	}

	if region == "" {
		region = "us-east-1"
	}
	if endpoint == "" {
		endpoint = "http://127.0.0.1:4566"
	}

	compat := report.FromS3(runReport, report.S3Meta{
		Region:           region,
		SimulithEndpoint: endpoint,
		SkipAWS:          skipAWS,
	})

	if verifyFlags.output != "" {
		if err := report.WriteJSON(verifyFlags.output, compat); err != nil {
			return fmt.Errorf("write report: %w", err)
		}
	}
	if verifyFlags.saveLast {
		if err := report.WriteJSON(report.DefaultLastReportPath, compat); err != nil {
			return fmt.Errorf("write last report: %w", err)
		}
	}
	return nil
}

func writeVerifyLambdaReports(runReport *verifylambda.Report, region, endpoint string, skipAWS bool) error {
	if verifyFlags.output == "" && !verifyFlags.saveLast {
		return nil
	}

	if region == "" {
		region = "us-east-1"
	}
	if endpoint == "" {
		endpoint = "http://127.0.0.1:4566"
	}

	compat := report.FromLambda(runReport, report.LambdaMeta{
		Region:           region,
		SimulithEndpoint: endpoint,
		SkipAWS:          skipAWS,
	})

	if verifyFlags.output != "" {
		if err := report.WriteJSON(verifyFlags.output, compat); err != nil {
			return fmt.Errorf("write report: %w", err)
		}
	}
	if verifyFlags.saveLast {
		if err := report.WriteJSON(report.DefaultLastReportPath, compat); err != nil {
			return fmt.Errorf("write last report: %w", err)
		}
	}
	return nil
}

func writeVerifyAPIGatewayReports(runReport *verifyapigateway.Report, region, endpoint string, skipAWS bool) error {
	if verifyFlags.output == "" && !verifyFlags.saveLast {
		return nil
	}

	if region == "" {
		region = "us-east-1"
	}
	if endpoint == "" {
		endpoint = "http://127.0.0.1:4566"
	}

	compat := report.FromAPIGateway(runReport, report.APIGatewayMeta{
		Region:           region,
		SimulithEndpoint: endpoint,
		SkipAWS:          skipAWS,
	})

	if verifyFlags.output != "" {
		if err := report.WriteJSON(verifyFlags.output, compat); err != nil {
			return fmt.Errorf("write report: %w", err)
		}
	}
	if verifyFlags.saveLast {
		if err := report.WriteJSON(report.DefaultLastReportPath, compat); err != nil {
			return fmt.Errorf("write last report: %w", err)
		}
	}
	return nil
}

func writeVerifySecretsManagerReports(runReport *verifysecretsmanager.Report, region, endpoint string, skipAWS bool) error {
	if verifyFlags.output == "" && !verifyFlags.saveLast {
		return nil
	}

	if region == "" {
		region = "us-east-1"
	}
	if endpoint == "" {
		endpoint = "http://127.0.0.1:4566"
	}

	compat := report.FromSecretsManager(runReport, report.SecretsManagerMeta{
		Region:           region,
		SimulithEndpoint: endpoint,
		SkipAWS:          skipAWS,
	})

	if verifyFlags.output != "" {
		if err := report.WriteJSON(verifyFlags.output, compat); err != nil {
			return fmt.Errorf("write report: %w", err)
		}
	}
	if verifyFlags.saveLast {
		if err := report.WriteJSON(report.DefaultLastReportPath, compat); err != nil {
			return fmt.Errorf("write last report: %w", err)
		}
	}
	return nil
}

func writeVerifySNSReports(runReport *verifysns.Report, region, endpoint string, skipAWS bool) error {
	if verifyFlags.output == "" && !verifyFlags.saveLast {
		return nil
	}

	if region == "" {
		region = "us-east-1"
	}
	if endpoint == "" {
		endpoint = "http://127.0.0.1:4566"
	}

	compat := report.FromSNS(runReport, report.SNSMeta{
		Region:           region,
		SimulithEndpoint: endpoint,
		SkipAWS:          skipAWS,
	})

	if verifyFlags.output != "" {
		if err := report.WriteJSON(verifyFlags.output, compat); err != nil {
			return fmt.Errorf("write report: %w", err)
		}
	}
	if verifyFlags.saveLast {
		if err := report.WriteJSON(report.DefaultLastReportPath, compat); err != nil {
			return fmt.Errorf("write last report: %w", err)
		}
	}
	return nil
}

func writeVerifyCognitoReports(runReport *verifycognito.Report, region, endpoint string, skipAWS bool) error {
	if verifyFlags.output == "" && !verifyFlags.saveLast {
		return nil
	}

	if region == "" {
		region = "us-east-1"
	}
	if endpoint == "" {
		endpoint = "http://127.0.0.1:4566"
	}

	compat := report.FromCognito(runReport, report.CognitoMeta{
		Region:           region,
		SimulithEndpoint: endpoint,
		SkipAWS:          skipAWS,
	})

	if verifyFlags.output != "" {
		if err := report.WriteJSON(verifyFlags.output, compat); err != nil {
			return fmt.Errorf("write report: %w", err)
		}
	}
	if verifyFlags.saveLast {
		if err := report.WriteJSON(report.DefaultLastReportPath, compat); err != nil {
			return fmt.Errorf("write last report: %w", err)
		}
	}
	return nil
}

func writeVerifySESReports(runReport *verifyses.Report, region, endpoint string, skipAWS bool) error {
	if verifyFlags.output == "" && !verifyFlags.saveLast {
		return nil
	}

	if region == "" {
		region = "us-east-1"
	}
	if endpoint == "" {
		endpoint = "http://127.0.0.1:4566"
	}

	compat := report.FromSES(runReport, report.SESMeta{
		Region:           region,
		SimulithEndpoint: endpoint,
		SkipAWS:          skipAWS,
	})

	if verifyFlags.output != "" {
		if err := report.WriteJSON(verifyFlags.output, compat); err != nil {
			return fmt.Errorf("write report: %w", err)
		}
	}
	if verifyFlags.saveLast {
		if err := report.WriteJSON(report.DefaultLastReportPath, compat); err != nil {
			return fmt.Errorf("write last report: %w", err)
		}
	}
	return nil
}

func writeVerifyEventBridgeReports(runReport *verifyeventbridge.Report, region, endpoint string, skipAWS bool) error {
	if verifyFlags.output == "" && !verifyFlags.saveLast {
		return nil
	}

	if region == "" {
		region = "us-east-1"
	}
	if endpoint == "" {
		endpoint = "http://127.0.0.1:4566"
	}

	compat := report.FromEventBridge(runReport, report.EventBridgeMeta{
		Region:           region,
		SimulithEndpoint: endpoint,
		SkipAWS:          skipAWS,
	})

	if verifyFlags.output != "" {
		if err := report.WriteJSON(verifyFlags.output, compat); err != nil {
			return fmt.Errorf("write report: %w", err)
		}
	}
	if verifyFlags.saveLast {
		if err := report.WriteJSON(report.DefaultLastReportPath, compat); err != nil {
			return fmt.Errorf("write last report: %w", err)
		}
	}
	return nil
}

func writeVerifyRDSReports(runReport *verifyrds.Report, region, endpoint string, skipAWS bool) error {
	if verifyFlags.output == "" && !verifyFlags.saveLast {
		return nil
	}

	if region == "" {
		region = "us-east-1"
	}
	if endpoint == "" {
		endpoint = "http://127.0.0.1:4566"
	}

	compat := report.FromRDS(runReport, report.RDSMeta{
		Region:           region,
		SimulithEndpoint: endpoint,
		SkipAWS:          skipAWS,
	})

	if verifyFlags.output != "" {
		if err := report.WriteJSON(verifyFlags.output, compat); err != nil {
			return fmt.Errorf("write report: %w", err)
		}
	}
	if verifyFlags.saveLast {
		if err := report.WriteJSON(report.DefaultLastReportPath, compat); err != nil {
			return fmt.Errorf("write last report: %w", err)
		}
	}
	return nil
}

func writeVerifyVPCReports(runReport *verifyvpc.Report, region, endpoint string, skipAWS bool) error {
	if verifyFlags.output == "" && !verifyFlags.saveLast {
		return nil
	}

	if region == "" {
		region = "us-east-1"
	}
	if endpoint == "" {
		endpoint = "http://127.0.0.1:4566"
	}

	compat := report.FromVPC(runReport, report.VPCMeta{
		Region:           region,
		SimulithEndpoint: endpoint,
		SkipAWS:          skipAWS,
	})

	if verifyFlags.output != "" {
		if err := report.WriteJSON(verifyFlags.output, compat); err != nil {
			return fmt.Errorf("write report: %w", err)
		}
	}
	if verifyFlags.saveLast {
		if err := report.WriteJSON(report.DefaultLastReportPath, compat); err != nil {
			return fmt.Errorf("write last report: %w", err)
		}
	}
	return nil
}

func writeVerifyEC2Reports(runReport *verifyec2.Report, region, endpoint string, skipAWS bool) error {
	if verifyFlags.output == "" && !verifyFlags.saveLast {
		return nil
	}

	if region == "" {
		region = "us-east-1"
	}
	if endpoint == "" {
		endpoint = "http://127.0.0.1:4566"
	}

	compat := report.FromEC2(runReport, report.EC2Meta{
		Region:           region,
		SimulithEndpoint: endpoint,
		SkipAWS:          skipAWS,
	})

	if verifyFlags.output != "" {
		if err := report.WriteJSON(verifyFlags.output, compat); err != nil {
			return fmt.Errorf("write report: %w", err)
		}
	}
	if verifyFlags.saveLast {
		if err := report.WriteJSON(report.DefaultLastReportPath, compat); err != nil {
			return fmt.Errorf("write last report: %w", err)
		}
	}
	return nil
}

func writeVerifyIAMReports(runReport *verifyiam.Report, region, endpoint string, skipAWS bool) error {
	if verifyFlags.output == "" && !verifyFlags.saveLast {
		return nil
	}

	if region == "" {
		region = "us-east-1"
	}
	if endpoint == "" {
		endpoint = "http://127.0.0.1:4566"
	}

	compat := report.FromIAM(runReport, report.IAMMeta{
		Region:           region,
		SimulithEndpoint: endpoint,
		SkipAWS:          skipAWS,
	})

	if verifyFlags.output != "" {
		if err := report.WriteJSON(verifyFlags.output, compat); err != nil {
			return fmt.Errorf("write report: %w", err)
		}
	}
	if verifyFlags.saveLast {
		if err := report.WriteJSON(report.DefaultLastReportPath, compat); err != nil {
			return fmt.Errorf("write last report: %w", err)
		}
	}
	return nil
}

func writeVerifyKMSReports(runReport *verifykms.Report, region, endpoint string, skipAWS bool) error {
	if verifyFlags.output == "" && !verifyFlags.saveLast {
		return nil
	}

	if region == "" {
		region = "us-east-1"
	}
	if endpoint == "" {
		endpoint = "http://127.0.0.1:4566"
	}

	compat := report.FromKMS(runReport, report.KMSMeta{
		Region:           region,
		SimulithEndpoint: endpoint,
		SkipAWS:          skipAWS,
	})

	if verifyFlags.output != "" {
		if err := report.WriteJSON(verifyFlags.output, compat); err != nil {
			return fmt.Errorf("write report: %w", err)
		}
	}
	if verifyFlags.saveLast {
		if err := report.WriteJSON(report.DefaultLastReportPath, compat); err != nil {
			return fmt.Errorf("write last report: %w", err)
		}
	}
	return nil
}

func writeVerifyCloudWatchReports(runReport *verifycloudwatch.Report, region, endpoint string, skipAWS bool) error {
	if verifyFlags.output == "" && !verifyFlags.saveLast {
		return nil
	}

	if region == "" {
		region = "us-east-1"
	}
	if endpoint == "" {
		endpoint = "http://127.0.0.1:4566"
	}

	compat := report.FromCloudWatch(runReport, report.CloudWatchMeta{
		Region:           region,
		SimulithEndpoint: endpoint,
		SkipAWS:          skipAWS,
	})

	if verifyFlags.output != "" {
		if err := report.WriteJSON(verifyFlags.output, compat); err != nil {
			return fmt.Errorf("write report: %w", err)
		}
	}
	if verifyFlags.saveLast {
		if err := report.WriteJSON(report.DefaultLastReportPath, compat); err != nil {
			return fmt.Errorf("write last report: %w", err)
		}
	}
	return nil
}

func writeVerifyCloudWatchMetricsReports(runReport *verifycloudwatchmetrics.Report, region, endpoint string, skipAWS bool) error {
	if verifyFlags.output == "" && !verifyFlags.saveLast {
		return nil
	}

	if region == "" {
		region = "us-east-1"
	}
	if endpoint == "" {
		endpoint = "http://127.0.0.1:4566"
	}

	compat := report.FromCloudWatchMetrics(runReport, report.CloudWatchMetricsMeta{
		Region:           region,
		SimulithEndpoint: endpoint,
		SkipAWS:          skipAWS,
	})

	if verifyFlags.output != "" {
		if err := report.WriteJSON(verifyFlags.output, compat); err != nil {
			return fmt.Errorf("write report: %w", err)
		}
	}
	if verifyFlags.saveLast {
		if err := report.WriteJSON(report.DefaultLastReportPath, compat); err != nil {
			return fmt.Errorf("write last report: %w", err)
		}
	}
	return nil
}

func writeVerifyCloudWatchAlarmsReports(runReport *verifycloudwatchalarms.Report, region, endpoint string, skipAWS bool) error {
	if verifyFlags.output == "" && !verifyFlags.saveLast {
		return nil
	}

	if region == "" {
		region = "us-east-1"
	}
	if endpoint == "" {
		endpoint = "http://127.0.0.1:4566"
	}

	compat := report.FromCloudWatchAlarms(runReport, report.CloudWatchAlarmsMeta{
		Region:           region,
		SimulithEndpoint: endpoint,
		SkipAWS:          skipAWS,
	})

	if verifyFlags.output != "" {
		if err := report.WriteJSON(verifyFlags.output, compat); err != nil {
			return fmt.Errorf("write report: %w", err)
		}
	}
	if verifyFlags.saveLast {
		if err := report.WriteJSON(report.DefaultLastReportPath, compat); err != nil {
			return fmt.Errorf("write last report: %w", err)
		}
	}
	return nil
}

func writeVerifyCloudWatchDashboardsReports(runReport *verifycloudwatchdashboards.Report, region, endpoint string, skipAWS bool) error {
	if verifyFlags.output == "" && !verifyFlags.saveLast {
		return nil
	}

	if region == "" {
		region = "us-east-1"
	}
	if endpoint == "" {
		endpoint = "http://127.0.0.1:4566"
	}

	compat := report.FromCloudWatchDashboards(runReport, report.CloudWatchDashboardsMeta{
		Region:           region,
		SimulithEndpoint: endpoint,
		SkipAWS:          skipAWS,
	})

	if verifyFlags.output != "" {
		if err := report.WriteJSON(verifyFlags.output, compat); err != nil {
			return fmt.Errorf("write report: %w", err)
		}
	}
	if verifyFlags.saveLast {
		if err := report.WriteJSON(report.DefaultLastReportPath, compat); err != nil {
			return fmt.Errorf("write last report: %w", err)
		}
	}
	return nil
}

func writeVerifyCloudFormationReports(runReport *verifycloudformation.Report, region, endpoint string, skipAWS bool) error {
	if verifyFlags.output == "" && !verifyFlags.saveLast {
		return nil
	}

	if region == "" {
		region = "us-east-1"
	}
	if endpoint == "" {
		endpoint = "http://127.0.0.1:4566"
	}

	compat := report.FromCloudFormation(runReport, report.CloudFormationMeta{
		Region:           region,
		SimulithEndpoint: endpoint,
		SkipAWS:          skipAWS,
	})

	if verifyFlags.output != "" {
		if err := report.WriteJSON(verifyFlags.output, compat); err != nil {
			return fmt.Errorf("write report: %w", err)
		}
	}
	if verifyFlags.saveLast {
		if err := report.WriteJSON(report.DefaultLastReportPath, compat); err != nil {
			return fmt.Errorf("write last report: %w", err)
		}
	}
	return nil
}

func writeVerifyRoute53Reports(runReport *verifyroute53.Report, region, endpoint string, skipAWS bool) error {
	if verifyFlags.output == "" && !verifyFlags.saveLast {
		return nil
	}

	if region == "" {
		region = "us-east-1"
	}
	if endpoint == "" {
		endpoint = "http://127.0.0.1:4566"
	}

	compat := report.FromRoute53(runReport, report.Route53Meta{
		Region:           region,
		SimulithEndpoint: endpoint,
		SkipAWS:          skipAWS,
	})

	if verifyFlags.output != "" {
		if err := report.WriteJSON(verifyFlags.output, compat); err != nil {
			return fmt.Errorf("write report: %w", err)
		}
	}
	if verifyFlags.saveLast {
		if err := report.WriteJSON(report.DefaultLastReportPath, compat); err != nil {
			return fmt.Errorf("write last report: %w", err)
		}
	}
	return nil
}

func writeVerifyACMReports(runReport *verifyacm.Report, region, endpoint string, skipAWS bool) error {
	if verifyFlags.output == "" && !verifyFlags.saveLast {
		return nil
	}

	if region == "" {
		region = "us-east-1"
	}
	if endpoint == "" {
		endpoint = "http://127.0.0.1:4566"
	}

	compat := report.FromACM(runReport, report.ACMMeta{
		Region:           region,
		SimulithEndpoint: endpoint,
		SkipAWS:          skipAWS,
	})

	if verifyFlags.output != "" {
		if err := report.WriteJSON(verifyFlags.output, compat); err != nil {
			return fmt.Errorf("write report: %w", err)
		}
	}
	if verifyFlags.saveLast {
		if err := report.WriteJSON(report.DefaultLastReportPath, compat); err != nil {
			return fmt.Errorf("write last report: %w", err)
		}
	}
	return nil
}

func writeVerifyCloudFrontReports(runReport *verifycloudfront.Report, region, endpoint string, skipAWS bool) error {
	if verifyFlags.output == "" && !verifyFlags.saveLast {
		return nil
	}

	if region == "" {
		region = "us-east-1"
	}
	if endpoint == "" {
		endpoint = "http://127.0.0.1:4566"
	}

	compat := report.FromCloudFront(runReport, report.CloudFrontMeta{
		Region:           region,
		SimulithEndpoint: endpoint,
		SkipAWS:          skipAWS,
	})

	if verifyFlags.output != "" {
		if err := report.WriteJSON(verifyFlags.output, compat); err != nil {
			return fmt.Errorf("write report: %w", err)
		}
	}
	if verifyFlags.saveLast {
		if err := report.WriteJSON(report.DefaultLastReportPath, compat); err != nil {
			return fmt.Errorf("write last report: %w", err)
		}
	}
	return nil
}

func writeVerifyCostReports(runReport *verifycost.Report, region, endpoint string) error {
	if verifyFlags.output == "" && !verifyFlags.saveLast {
		return nil
	}

	if region == "" {
		region = "us-east-1"
	}
	if endpoint == "" {
		endpoint = "http://127.0.0.1:4566"
	}

	compat := report.FromCost(runReport, report.CostMeta{
		Region:           region,
		SimulithEndpoint: endpoint,
	})

	if verifyFlags.output != "" {
		if err := report.WriteJSON(verifyFlags.output, compat); err != nil {
			return fmt.Errorf("write report: %w", err)
		}
	}
	if verifyFlags.saveLast {
		if err := report.WriteJSON(report.DefaultLastReportPath, compat); err != nil {
			return fmt.Errorf("write last report: %w", err)
		}
	}
	return nil
}

// ResetVerifyFlags clears package-level verify flag storage between tests.
func ResetVerifyFlags() {
	verifyFlags = struct {
		region         string
		endpoint       string
		skipAWS        bool
		filter         string
		timeout        time.Duration
		costTimeout    time.Duration
		output         string
		saveLast       bool
		recordFixtures string
		replayFixtures string
	}{}
	resetVerifyCmdFlags(verifyDynamoDBCmd)
	resetVerifyCmdFlags(verifySSMCmd)
	resetVerifyCmdFlags(verifySQSCmd)
	resetVerifyCmdFlags(verifyS3Cmd)
	resetVerifyCmdFlags(verifyLambdaCmd)
	resetVerifyCmdFlags(verifyAPIGatewayCmd)
	resetVerifyCmdFlags(verifySecretsManagerCmd)
	resetVerifyCmdFlags(verifyCognitoCmd)
	resetVerifyCmdFlags(verifySESCmd)
	resetVerifyCmdFlags(verifySNSCmd)
	resetVerifyCmdFlags(verifyEventBridgeCmd)
	resetVerifyCmdFlags(verifyRDSCmd)
	resetVerifyCmdFlags(verifyVPCCmd)
	resetVerifyCmdFlags(verifyEC2Cmd)
	resetVerifyCmdFlags(verifyIAMCmd)
	resetVerifyCmdFlags(verifyKMSCmd)
	resetVerifyCmdFlags(verifyRoute53Cmd)
	resetVerifyCmdFlags(verifyACMCmd)
	resetVerifyCmdFlags(verifyCloudFrontCmd)
	resetVerifyCmdFlags(verifyCostCmd)
}

func verifyRunContext(timeout time.Duration) (context.Context, context.CancelFunc) {
	notifyCtx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	ctx, cancel := context.WithTimeout(notifyCtx, timeout)
	go func() {
		<-notifyCtx.Done()
		stop()
	}()
	return ctx, cancel
}

func resetVerifyCmdFlags(cmd *cobra.Command) {
	for _, flagName := range []string{"region", "endpoint", "filter", "output"} {
		if f := cmd.Flags().Lookup(flagName); f != nil {
			_ = f.Value.Set("")
			f.Changed = false
		}
	}
	if f := cmd.Flags().Lookup("skip-aws"); f != nil {
		_ = f.Value.Set("false")
		f.Changed = false
	}
	if f := cmd.Flags().Lookup("save-last"); f != nil {
		_ = f.Value.Set("false")
		f.Changed = false
	}
	if f := cmd.Flags().Lookup("timeout"); f != nil {
		def := defaultVerifyTimeout.String()
		if cmd.Name() == "cost" {
			def = verifycost.DefaultTimeout.String()
		}
		_ = f.Value.Set(def)
		f.Changed = false
	}
}
