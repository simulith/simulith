package s3

import "context"

// LambdaInvoker runs asynchronous Lambda invokes for S3 notification targets.
type LambdaInvoker interface {
	InvokeAsync(ctx context.Context, functionName string, event []byte)
}
