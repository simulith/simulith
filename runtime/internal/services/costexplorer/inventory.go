package costexplorer

import (
	"context"
	"time"

	"github.com/simulith/simulith/runtime/internal/state"
)

// InventoryStore is the subset of SQLite needed for inventory snapshots.
type InventoryStore interface {
	state.CostUsageStore
	CountCostInventory(ctx context.Context) (state.CostInventorySnapshot, error)
}

// SyncInventoryForDay writes Fixed:* usage rows for the given UTC day (idempotent per day).
func SyncInventoryForDay(ctx context.Context, store InventoryStore, day time.Time) error {
	if store == nil {
		return nil
	}
	day = day.UTC()
	dayStr := day.Format("2006-01-02")
	counts, err := store.CountCostInventory(ctx)
	if err != nil {
		return err
	}
	var rows []state.CostUsageRow

	if gb := dynamoStorageGB(counts); gb > 0 {
		rows = append(rows, state.CostUsageRow{
			AWSService: BillingServiceName("dynamodb"),
			UsageType:  state.FixedUsagePrefix + "StorageGB",
			Quantity:   gb,
			Unit:       "GB-Month",
		})
	}
	if counts.S3Bytes > 0 {
		rows = append(rows, state.CostUsageRow{
			AWSService: BillingServiceName("s3"),
			UsageType:  state.FixedUsagePrefix + "StorageGB",
			Quantity:   float64(counts.S3Bytes) / (1024 * 1024 * 1024),
			Unit:       "GB-Month",
		})
	} else if counts.S3Buckets > 0 {
		rows = append(rows, state.CostUsageRow{
			AWSService: BillingServiceName("s3"),
			UsageType:  state.FixedUsagePrefix + "StorageGB",
			Quantity:   float64(counts.S3Buckets) * 0.001,
			Unit:       "GB-Month",
		})
	}
	if counts.RDSInstances > 0 {
		rows = append(rows, state.CostUsageRow{
			AWSService: BillingServiceName("rds"),
			UsageType:  state.FixedUsagePrefix + "InstanceHrs",
			Quantity:   float64(counts.RDSInstances) * 24,
			Unit:       "Hrs",
		})
	}
	if counts.Secrets > 0 {
		rows = append(rows, state.CostUsageRow{
			AWSService: BillingServiceName("secretsmanager"),
			UsageType:  state.FixedUsagePrefix + "Secrets",
			Quantity:   float64(counts.Secrets),
			Unit:       "Secrets",
		})
	}
	if counts.LogGroups > 0 {
		rows = append(rows, state.CostUsageRow{
			AWSService: BillingServiceName("logs"),
			UsageType:  state.FixedUsagePrefix + "LogGroups",
			Quantity:   float64(counts.LogGroups),
			Unit:       "Count",
		})
	}
	if counts.NATGateways > 0 {
		rows = append(rows, state.CostUsageRow{
			AWSService: billingVPCServiceName(),
			UsageType:  state.FixedUsagePrefix + "NATGatewayHrs",
			Quantity:   float64(counts.NATGateways) * 24,
			Unit:       "Hrs",
		})
	}
	if counts.InternetGWsAttached > 0 {
		rows = append(rows, state.CostUsageRow{
			AWSService: billingEC2OtherServiceName(),
			UsageType:  state.FixedUsagePrefix + "InternetGateway",
			Quantity:   float64(counts.InternetGWsAttached),
			Unit:       "Count",
		})
	}
	if counts.Route53HostedZones > 0 {
		rows = append(rows, state.CostUsageRow{
			AWSService: BillingServiceName("route53"),
			UsageType:  state.FixedUsagePrefix + "HostedZone",
			Quantity:   float64(counts.Route53HostedZones),
			Unit:       "Zones",
		})
		// Education proxy: ~$33/mo domain registration amortized per public hosted zone.
		rows = append(rows, state.CostUsageRow{
			AWSService: billingRegistrarServiceName(),
			UsageType:  state.FixedUsagePrefix + "DomainMonthly",
			Quantity:   float64(counts.Route53HostedZones),
			Unit:       "Domains",
		})
	}
	if counts.EBSVolumeGiB > 0 {
		rows = append(rows, state.CostUsageRow{
			AWSService: billingEC2OtherServiceName(),
			UsageType:  state.FixedUsagePrefix + "EBSVolumeGiB",
			Quantity:   float64(counts.EBSVolumeGiB),
			Unit:       "GB-Month",
		})
	}
	return store.ReplaceFixedCostUsageForDay(ctx, dayStr, rows)
}

func billingVPCServiceName() string {
	return "Amazon VPC"
}

func billingEC2OtherServiceName() string {
	return "EC2 - Other"
}

func billingRegistrarServiceName() string {
	return "Amazon Registrar"
}

func dynamoStorageGB(c state.CostInventorySnapshot) float64 {
	if c.DynamoDBTables == 0 && c.DynamoDBItems == 0 {
		return 0
	}
	gb := float64(c.DynamoDBTables)*0.025 + float64(c.DynamoDBItems)*0.000001
	if gb < 0.001 && c.DynamoDBTables > 0 {
		gb = 0.001
	}
	return gb
}
