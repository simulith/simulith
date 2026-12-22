package rds

import (
	"context"
	"fmt"

	"github.com/aws/aws-sdk-go-v2/config"
	awsrds "github.com/aws/aws-sdk-go-v2/service/rds"
)

// NewAWSClient builds an RDS client for real AWS using the default credential chain.
func NewAWSClient(ctx context.Context, region string) (*awsrds.Client, error) {
	cfg, err := config.LoadDefaultConfig(ctx, config.WithRegion(region))
	if err != nil {
		return nil, fmt.Errorf("load aws config: %w", err)
	}
	return awsrds.NewFromConfig(cfg), nil
}

// NewSimulithClient builds a JSON 1.1 client for Simulith (not the AWS SDK — RDS SDK uses awsQuery).
func NewSimulithClient(_ context.Context, region, endpoint string) (*simulithClient, error) {
	return newSimulithClient(region, endpoint), nil
}
