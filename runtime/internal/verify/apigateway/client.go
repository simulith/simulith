package apigateway

import (
	"context"
	"fmt"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	awsapigateway "github.com/aws/aws-sdk-go-v2/service/apigateway"
)

// NewAWSClient builds an API Gateway client for real AWS using the default credential chain.
func NewAWSClient(ctx context.Context, region string) (*awsapigateway.Client, error) {
	cfg, err := config.LoadDefaultConfig(ctx, config.WithRegion(region))
	if err != nil {
		return nil, fmt.Errorf("load aws config: %w", err)
	}
	return awsapigateway.NewFromConfig(cfg), nil
}

// NewSimulithClient builds an API Gateway client pointed at a Simulith HTTP endpoint.
func NewSimulithClient(ctx context.Context, region, endpoint string) (*awsapigateway.Client, error) {
	cfg, err := config.LoadDefaultConfig(ctx,
		config.WithRegion(region),
		config.WithCredentialsProvider(credentials.NewStaticCredentialsProvider("test", "secret", "")),
	)
	if err != nil {
		return nil, fmt.Errorf("load simulith config: %w", err)
	}
	return awsapigateway.NewFromConfig(cfg, func(o *awsapigateway.Options) {
		o.BaseEndpoint = aws.String(endpoint)
	}), nil
}
