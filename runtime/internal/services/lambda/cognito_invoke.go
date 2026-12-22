package lambda

import "context"

// CognitoInvoker adapts Handler for Cognito Lambda triggers.
type CognitoInvoker struct {
	Handler *Handler
}

// InvokeSync implements cognito.LambdaInvoker.
func (c CognitoInvoker) InvokeSync(ctx context.Context, functionName string, event []byte) (payload []byte, functionError string, err error) {
	out, err := c.Handler.InvokeSync(ctx, functionName, event)
	if err != nil {
		return nil, "", err
	}
	return out.payload, out.functionErr, nil
}
