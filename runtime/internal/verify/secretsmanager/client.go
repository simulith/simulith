package secretsmanager

import (
	"context"
	"fmt"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	awssecretsmanager "github.com/aws/aws-sdk-go-v2/service/secretsmanager"
)

// NewAWSClient builds a Secrets Manager client for real AWS using the default credential chain.
func NewAWSClient(ctx context.Context, region string) (*awssecretsmanager.Client, error) {
	cfg, err := config.LoadDefaultConfig(ctx, config.WithRegion(region))
	if err != nil {
		return nil, fmt.Errorf("load aws config: %w", err)
	}
	return awssecretsmanager.NewFromConfig(cfg), nil
}

// NewSimulithClient builds a Secrets Manager client pointed at a Simulith HTTP endpoint.
func NewSimulithClient(ctx context.Context, region, endpoint string) (*awssecretsmanager.Client, error) {
	cfg, err := config.LoadDefaultConfig(ctx,
		config.WithRegion(region),
		config.WithCredentialsProvider(credentials.NewStaticCredentialsProvider("test", "secret", "")),
	)
	if err != nil {
		return nil, fmt.Errorf("load simulith config: %w", err)
	}
	return awssecretsmanager.NewFromConfig(cfg, func(o *awssecretsmanager.Options) {
		o.BaseEndpoint = aws.String(endpoint)
	}), nil
}
