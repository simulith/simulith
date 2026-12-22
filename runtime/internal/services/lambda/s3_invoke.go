package lambda

import (
	"context"
	"errors"

	"github.com/simulith/simulith/runtime/internal/state"
)

// S3Invoker adapts Handler for S3 bucket notification dispatch.
type S3Invoker struct {
	Handler *Handler
}

// InvokeAsync implements s3.LambdaInvoker.
func (s S3Invoker) InvokeAsync(ctx context.Context, functionName string, event []byte) {
	if s.Handler == nil || s.Handler.Store == nil {
		return
	}
	fn, err := s.Handler.Store.GetFunction(ctx, parseFunctionName(functionName))
	if err != nil {
		if s.Handler.Logger != nil {
			if errors.Is(err, state.ErrFunctionNotFound) {
				s.Handler.Logger.Warn("s3 notification: lambda function not found", "function", functionName)
			} else {
				s.Handler.Logger.Error("s3 notification: get function failed", "function", functionName, "error", err)
			}
		}
		return
	}
	exec := s.Handler.Executor
	if exec == nil {
		exec = OSExecutor{}
	}
	s.Handler.invokeAsyncBackground(fn, event, exec)
}
