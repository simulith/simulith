package costexplorer

import (
	"context"
	"strings"
	"time"

	"github.com/simulith/simulith/runtime/internal/state"
)

// Meter records billable-style usage from HTTP traffic.
type Meter struct {
	Store state.CostUsageStore
}

// NewMeter wires cost usage recording to the SQLite store.
func NewMeter(store state.CostUsageStore) *Meter {
	return &Meter{Store: store}
}

// RecordHTTP increments usage for a successful AWS API call.
func (m *Meter) RecordHTTP(service, action string, statusCode int, at time.Time) {
	if m == nil || m.Store == nil || statusCode < 200 || statusCode >= 400 {
		return
	}
	svc := strings.TrimSpace(strings.ToLower(service))
	if svc == "" || svc == "admin" || svc == "unknown" || svc == "ce" || strings.Contains(svc, "cost") {
		return
	}
	awsName := BillingServiceName(svc)
	usageType := UsageTypeFor(svc, action)
	day := at.UTC().Format("2006-01-02")
	_ = m.Store.AddCostUsage(context.Background(), day, awsName, usageType, "Requests", 1)
}

// RecordLambdaGBSecond records compute duration for a successful invoke.
func (m *Meter) RecordLambdaGBSecond(memoryMB int, durationMs int64, at time.Time) {
	if m == nil || m.Store == nil || durationMs <= 0 {
		return
	}
	gb := BillableGBSeconds(memoryMB, durationMs)
	if gb <= 0 {
		return
	}
	day := at.UTC().Format("2006-01-02")
	_ = m.Store.AddCostUsage(context.Background(), day, "AWS Lambda", lambdaUsageGBSecond, "GB-Second", gb)
}

// BillingServiceName maps runtime inspector service keys to AWS Billing console names.
func BillingServiceName(runtimeService string) string {
	switch runtimeService {
	case "dynamodb", "dynamodbstreams":
		return "Amazon DynamoDB"
	case "s3":
		return "Amazon Simple Storage Service"
	case "sqs":
		return "Amazon Simple Queue Service"
	case "lambda":
		return "AWS Lambda"
	case "apigateway":
		return "Amazon API Gateway"
	case "ssm":
		return "AWS Systems Manager"
	case "secretsmanager":
		return "AWS Secrets Manager"
	case "kms":
		return "AWS Key Management Service"
	case "cognito-idp":
		return "Amazon Cognito"
	case "ses":
		return "Amazon Simple Email Service"
	case "sns":
		return "Amazon Simple Notification Service"
	case "eventbridge", "events":
		return "Amazon EventBridge"
	case "logs", "cloudwatch-logs":
		return "Amazon CloudWatch"
	case "monitoring", "cloudwatch":
		return "Amazon CloudWatch"
	case "rds":
		return "Amazon Relational Database Service"
	case "ec2":
		return "Amazon Elastic Compute Cloud - Compute"
	case "iam":
		return "AWS Identity and Access Management"
	case "route53":
		return "Amazon Route 53"
	case "acm":
		return "AWS Certificate Manager"
	case "cloudfront":
		return "Amazon CloudFront"
	case "cloudformation":
		return "AWS CloudFormation"
	case "schemas":
		return "Amazon EventBridge Schemas"
	default:
		return "AWS Simulith Usage"
	}
}

// UsageTypeFor returns a simplified usage type label for cost grouping.
func UsageTypeFor(runtimeService, action string) string {
	a := strings.ToLower(strings.TrimSpace(action))
	switch runtimeService {
	case "dynamodb", "dynamodbstreams":
		if strings.Contains(a, "put") || strings.Contains(a, "update") || strings.Contains(a, "delete") || strings.Contains(a, "batchwrite") {
			return "WriteRequestUnits"
		}
		return "ReadRequestUnits"
	case "s3":
		if strings.Contains(a, "put") || strings.Contains(a, "post") || strings.Contains(a, "delete") || strings.Contains(a, "upload") {
			return "Requests-Tier1"
		}
		return "Requests-Tier2"
	case "lambda":
		return "Request"
	case "sqs":
		if strings.Contains(a, "send") {
			return "Requests-Tier1"
		}
		return "Requests-Tier2"
	case "apigateway":
		return "Requests"
	default:
		return defaultUsageType
	}
}
