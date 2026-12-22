package lambda

import "context"

// GatewayInvoker adapts Handler for API Gateway AWS_PROXY integrations.
type GatewayInvoker struct {
	Handler *Handler
}

// InvokeSync implements apigateway.LambdaInvoker.
func (g GatewayInvoker) InvokeSync(ctx context.Context, functionName string, event []byte) (payload []byte, functionError string, err error) {
	out, err := g.Handler.InvokeSync(ctx, functionName, event)
	if err != nil {
		return nil, "", err
	}
	return out.payload, out.functionErr, nil
}
