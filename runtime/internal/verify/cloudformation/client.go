package cloudformation

import (
	"context"
	"fmt"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	awscfn "github.com/aws/aws-sdk-go-v2/service/cloudformation"
)

// NewAWSClient builds a CloudFormation client for real AWS.
func NewAWSClient(ctx context.Context, region string) (*awscfn.Client, error) {
	cfg, err := config.LoadDefaultConfig(ctx, config.WithRegion(region))
	if err != nil {
		return nil, fmt.Errorf("load aws config: %w", err)
	}
	return awscfn.NewFromConfig(cfg), nil
}

// NewSimulithClient builds a CloudFormation client pointed at Simulith.
func NewSimulithClient(ctx context.Context, region, endpoint string) (*awscfn.Client, error) {
	cfg, err := config.LoadDefaultConfig(ctx,
		config.WithRegion(region),
		config.WithCredentialsProvider(credentials.NewStaticCredentialsProvider("test", "secret", "")),
	)
	if err != nil {
		return nil, fmt.Errorf("load simulith config: %w", err)
	}
	return awscfn.NewFromConfig(cfg, func(o *awscfn.Options) {
		o.BaseEndpoint = aws.String(endpoint)
	}), nil
}
