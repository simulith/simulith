package costexplorer

import (
	"strings"

	"github.com/simulith/simulith/runtime/internal/state"
)

// Reference on-demand list prices (USD) for local estimates — us-east-1, rounded for education.

const defaultUsageType = "Requests-Tier1"

// UnitPriceUSD returns estimated USD per unit for usageType (per service when needed).
func UnitPriceUSD(awsService, usageType string) float64 {
	if strings.HasPrefix(usageType, state.FixedUsagePrefix) {
		return fixedUnitPriceUSD(awsService, usageType)
	}
	switch awsService {
	case "Amazon DynamoDB":
		switch usageType {
		case "WriteRequestUnits":
			return 0.00000125
		case "ReadRequestUnits":
			return 0.00000025
		default:
			return 0.00000025
		}
	case "Amazon Simple Storage Service":
		switch usageType {
		case "Requests-Tier1":
			return 0.000005 // PUT/LIST
		case "Requests-Tier2":
			return 0.0000004 // GET
		default:
			return 0.0000004
		}
	case "Amazon Simple Queue Service":
		return 0.0000004
	case "AWS Lambda":
		switch usageType {
		case "Lambda-GB-Second":
			return 0.0000166667 // ~$0.0000166667 per GB-s (us-east-1 proxy)
		case "Request":
			return 0.0000002
		default:
			return 0.0000002
		}
	case "Amazon API Gateway":
		return 0.0000035
	case "Amazon EventBridge":
		return 0.000001
	case "Amazon Simple Notification Service":
		return 0.0000005
	case "Amazon Simple Email Service":
		return 0.0001
	case "AWS Key Management Service":
		return 0.000003
	case "Amazon Relational Database Service":
		return 0.01
	case "Amazon CloudWatch":
		return 0.000001
	default:
		return 0.0000001
	}
}

func fixedUnitPriceUSD(awsService, usageType string) float64 {
	switch {
	case strings.Contains(usageType, "StorageGB"):
		if awsService == "Amazon Simple Storage Service" {
			return 0.023 / 30 // GB-day slice of GB-month
		}
		return 0.25 / 30 // DynamoDB GB-day
	case strings.Contains(usageType, "InstanceHrs"):
		return 0.017 // db.t3.micro class proxy per hour
	case strings.Contains(usageType, "Secrets"):
		return 0.40 / 30 // secret-day (prorated month)
	case strings.Contains(usageType, "LogGroups"):
		return 0.50 / 30
	case strings.Contains(usageType, "NATGatewayHrs"):
		return 0.045 // NAT gateway hourly (us-east-1 proxy)
	case strings.Contains(usageType, "HostedZone"):
		return 0.50 / 30
	case strings.Contains(usageType, "DomainMonthly"):
		return 33.0 / 30 // calibrated domain registration proxy per zone
	case strings.Contains(usageType, "EBSVolumeGiB"):
		return 0.08 / 30 // gp3 GB-month prorated daily
	case strings.Contains(usageType, "InternetGateway"):
		return 0 // attached IGW has no hourly in this estimate
	default:
		return 0
	}
}

// EstimateUSD computes unblended cost for a quantity at reference price.
func EstimateUSD(awsService, usageType string, quantity float64) float64 {
	return quantity * UnitPriceUSD(awsService, usageType)
}
