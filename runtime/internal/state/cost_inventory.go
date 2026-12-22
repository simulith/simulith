package state

import (
	"context"
)

// CostInventorySnapshot holds resource totals for always-on cost estimates.
type CostInventorySnapshot struct {
	DynamoDBTables int64
	DynamoDBItems  int64
	S3Buckets      int64
	S3Bytes        int64
	SQSQueues      int64
	LambdaFns      int64
	RestAPIs       int64
	RDSInstances   int64
	Secrets        int64
	LogGroups      int64
	SNSTopics      int64
	CFNStacks      int64
	VPCs                 int64
	NATGateways          int64
	InternetGWsAttached  int64
	Route53HostedZones   int64
	EBSVolumeCount       int64
	EBSVolumeGiB         int64
}

// CountCostInventory returns resource totals for always-on cost estimates.
func (s *SQLiteStore) CountCostInventory(ctx context.Context) (CostInventorySnapshot, error) {
	var out CostInventorySnapshot
	if s == nil || s.db == nil {
		return out, nil
	}
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM dynamodb_tables`).Scan(&out.DynamoDBTables); err != nil {
		return out, err
	}
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM dynamodb_items`).Scan(&out.DynamoDBItems); err != nil {
		return out, err
	}
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM s3_buckets`).Scan(&out.S3Buckets); err != nil {
		return out, err
	}
	if err := s.db.QueryRowContext(ctx, `SELECT COALESCE(SUM(size), 0) FROM s3_objects`).Scan(&out.S3Bytes); err != nil {
		return out, err
	}
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM sqs_queues`).Scan(&out.SQSQueues); err != nil {
		return out, err
	}
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM lambda_functions`).Scan(&out.LambdaFns); err != nil {
		return out, err
	}
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM apigateway_rest_apis`).Scan(&out.RestAPIs); err != nil {
		return out, err
	}
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM rds_db_instances`).Scan(&out.RDSInstances); err != nil {
		return out, err
	}
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM secretsmanager_secrets`).Scan(&out.Secrets); err != nil {
		return out, err
	}
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM cloudwatch_log_groups`).Scan(&out.LogGroups); err != nil {
		return out, err
	}
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM sns_topics`).Scan(&out.SNSTopics); err != nil {
		return out, err
	}
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM cfn_stacks`).Scan(&out.CFNStacks); err != nil {
		return out, err
	}
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM ec2_vpcs`).Scan(&out.VPCs); err != nil {
		return out, err
	}
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM ec2_nat_gateways`).Scan(&out.NATGateways); err != nil {
		return out, err
	}
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM ec2_internet_gateways WHERE vpc_id != ''`).Scan(&out.InternetGWsAttached); err != nil {
		return out, err
	}
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM route53_hosted_zones`).Scan(&out.Route53HostedZones); err != nil {
		return out, err
	}
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*), COALESCE(SUM(size_gib), 0) FROM ec2_volumes`).Scan(&out.EBSVolumeCount, &out.EBSVolumeGiB); err != nil {
		return out, err
	}
	return out, nil
}
