package vpc

import (
	"context"
	"fmt"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	awsec2 "github.com/aws/aws-sdk-go-v2/service/ec2"
	awslambda "github.com/aws/aws-sdk-go-v2/service/lambda"
)

// NewAWSClient builds an EC2 client for real AWS using the default credential chain.
func NewAWSClient(ctx context.Context, region string) (*awsec2.Client, error) {
	cfg, err := config.LoadDefaultConfig(ctx, config.WithRegion(region))
	if err != nil {
		return nil, fmt.Errorf("load aws config: %w", err)
	}
	return awsec2.NewFromConfig(cfg), nil
}

// NewSimulithClient builds an EC2 client pointed at a Simulith HTTP endpoint.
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

// NewSimulithLambdaClient builds a Lambda client pointed at Simulith.
func NewSimulithLambdaClient(ctx context.Context, region, endpoint string) (*awslambda.Client, error) {
	cfg, err := config.LoadDefaultConfig(ctx,
		config.WithRegion(region),
		config.WithCredentialsProvider(credentials.NewStaticCredentialsProvider("test", "secret", "")),
	)
	if err != nil {
		return nil, fmt.Errorf("load simulith lambda config: %w", err)
	}
	return awslambda.NewFromConfig(cfg, func(o *awslambda.Options) {
		o.BaseEndpoint = aws.String(endpoint)
	}), nil
}
