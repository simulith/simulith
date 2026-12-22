package lambda

import "context"

// EventsInvoker adapts Handler for EventBridge schedule targets.
type EventsInvoker struct {
	Handler *Handler
}

// InvokeSync implements eventbridge.SyncInvoker.
func (e EventsInvoker) InvokeSync(ctx context.Context, functionName string, event []byte) error {
	_, err := e.Handler.InvokeSync(ctx, functionName, event)
	return err
}
