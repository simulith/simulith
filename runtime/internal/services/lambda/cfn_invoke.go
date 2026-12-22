package lambda

import "context"

// CFNInvoker implements cloudformation.LambdaInvoker for custom resources.
type CFNInvoker struct {
	Handler *Handler
}

// InvokeSync invokes the provider Lambda synchronously.
func (c CFNInvoker) InvokeSync(ctx context.Context, functionName string, event []byte) (payload []byte, functionError string, err error) {
	out, err := c.Handler.InvokeSync(ctx, functionName, event)
	if err != nil {
		return nil, "", err
	}
	return out.payload, out.functionErr, nil
}
