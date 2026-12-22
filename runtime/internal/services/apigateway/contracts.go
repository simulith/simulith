package apigateway

import "context"

const (
	serviceName   = "apigateway"
	defaultRegion = "us-east-1"
	apiPrefix     = "/restapis"
)

// LambdaInvoker runs synchronous Lambda invokes for AWS_PROXY integrations.
type LambdaInvoker interface {
	InvokeSync(ctx context.Context, functionName string, event []byte) (payload []byte, functionError string, err error)
}
