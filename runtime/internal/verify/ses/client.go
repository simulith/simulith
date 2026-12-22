package ses

import (
	"context"
	"fmt"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	awsses "github.com/aws/aws-sdk-go-v2/service/ses"
)

// NewAWSClient builds an SES client for real AWS.
func NewAWSClient(ctx context.Context, region string) (*awsses.Client, error) {
	cfg, err := config.LoadDefaultConfig(ctx, config.WithRegion(region))
	if err != nil {
		return nil, fmt.Errorf("load aws config: %w", err)
	}
	return awsses.NewFromConfig(cfg), nil
}

// NewSimulithClient builds an SES client pointed at Simulith.
func NewSimulithClient(ctx context.Context, region, endpoint string) (*awsses.Client, error) {
	cfg, err := config.LoadDefaultConfig(ctx,
		config.WithRegion(region),
		config.WithCredentialsProvider(credentials.NewStaticCredentialsProvider("test", "secret", "")),
	)
	if err != nil {
		return nil, fmt.Errorf("load simulith config: %w", err)
	}
	return awsses.NewFromConfig(cfg, func(o *awsses.Options) {
		o.BaseEndpoint = aws.String(endpoint)
	}), nil
}
