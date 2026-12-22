package ec2

import (
	"context"
	"fmt"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	awsec2 "github.com/aws/aws-sdk-go-v2/service/ec2"
	awsssm "github.com/aws/aws-sdk-go-v2/service/ssm"
)

// NewAWSClient builds an EC2 client for real AWS.
func NewAWSClient(ctx context.Context, region string) (*awsec2.Client, error) {
	cfg, err := config.LoadDefaultConfig(ctx, config.WithRegion(region))
	if err != nil {
		return nil, fmt.Errorf("load aws config: %w", err)
	}
	return awsec2.NewFromConfig(cfg), nil
}

// NewSimulithClient builds an EC2 client pointed at Simulith.
func NewSimulithClient(ctx context.Context, region, endpoint string) (*awsec2.Client, error) {
	cfg, err := config.LoadDefaultConfig(ctx,
		config.WithRegion(region),
		config.WithCredentialsProvider(credentials.NewStaticCredentialsProvider("test", "secret", "")),
	)
	if err != nil {
		return nil, fmt.Errorf("load simulith config: %w", err)
	}
	return awsec2.NewFromConfig(cfg, func(o *awsec2.Options) {
		o.BaseEndpoint = aws.String(endpoint)
	}), nil
}

// NewSimulithSSMClient builds an SSM client pointed at Simulith.
func NewSimulithSSMClient(ctx context.Context, region, endpoint string) (*awsssm.Client, error) {
	cfg, err := config.LoadDefaultConfig(ctx,
		config.WithRegion(region),
		config.WithCredentialsProvider(credentials.NewStaticCredentialsProvider("test", "secret", "")),
	)
	if err != nil {
		return nil, fmt.Errorf("load simulith ssm config: %w", err)
	}
	return awsssm.NewFromConfig(cfg, func(o *awsssm.Options) {
		o.BaseEndpoint = aws.String(endpoint)
	}), nil
}

// NewAWSSSMClient builds an SSM client for real AWS (AMI resolution).
func NewAWSSSMClient(ctx context.Context, region string) (*awsssm.Client, error) {
	cfg, err := config.LoadDefaultConfig(ctx, config.WithRegion(region))
	if err != nil {
		return nil, fmt.Errorf("load aws ssm config: %w", err)
	}
	return awsssm.NewFromConfig(cfg), nil
}
