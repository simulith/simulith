package eventbridge

import (
	"context"
	"fmt"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	awsevents "github.com/aws/aws-sdk-go-v2/service/eventbridge"
	awslambda "github.com/aws/aws-sdk-go-v2/service/lambda"
	"github.com/aws/aws-sdk-go-v2/service/schemas"
)

// NewAWSClient builds an EventBridge client for real AWS.
func NewAWSClient(ctx context.Context, region string) (*awsevents.Client, error) {
	cfg, err := config.LoadDefaultConfig(ctx, config.WithRegion(region))
	if err != nil {
		return nil, fmt.Errorf("load aws config: %w", err)
	}
	return awsevents.NewFromConfig(cfg), nil
}

// NewSimulithClient builds an EventBridge client pointed at Simulith.
func NewSimulithClient(ctx context.Context, region, endpoint string) (*awsevents.Client, error) {
	cfg, err := config.LoadDefaultConfig(ctx,
		config.WithRegion(region),
		config.WithCredentialsProvider(credentials.NewStaticCredentialsProvider("test", "secret", "")),
	)
	if err != nil {
		return nil, fmt.Errorf("load simulith config: %w", err)
	}
	return awsevents.NewFromConfig(cfg, func(o *awsevents.Options) {
		o.BaseEndpoint = aws.String(endpoint)
	}), nil
}

// NewSimulithLambdaClient builds a Lambda client pointed at Simulith (for schedule→invoke smoke).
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

// NewSimulithSchemasClient builds a Schemas client pointed at Simulith.
func NewSimulithSchemasClient(ctx context.Context, region, endpoint string) (*schemas.Client, error) {
	cfg, err := config.LoadDefaultConfig(ctx,
		config.WithRegion(region),
		config.WithCredentialsProvider(credentials.NewStaticCredentialsProvider("test", "secret", "")),
	)
	if err != nil {
		return nil, fmt.Errorf("load simulith schemas config: %w", err)
	}
	return schemas.NewFromConfig(cfg, func(o *schemas.Options) {
		o.BaseEndpoint = aws.String(endpoint)
	}), nil
}
