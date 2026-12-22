package lambda

import (
	"context"
	"errors"

	"github.com/simulith/simulith/runtime/internal/state"
)

// SNSInvoker adapts Handler for SNS subscription dispatch.
type SNSInvoker struct {
	Handler *Handler
}

// InvokeAsync implements sns.AsyncLambdaInvoker.
func (s SNSInvoker) InvokeAsync(ctx context.Context, functionName string, event []byte) {
	if s.Handler == nil || s.Handler.Store == nil {
		return
	}
	fn, err := s.Handler.Store.GetFunction(ctx, parseFunctionName(functionName))
	if err != nil {
		if s.Handler.Logger != nil {
			if errors.Is(err, state.ErrFunctionNotFound) {
				s.Handler.Logger.Warn("sns subscription: lambda function not found", "function", functionName)
			} else {
				s.Handler.Logger.Error("sns subscription: get function failed", "function", functionName, "error", err)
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
