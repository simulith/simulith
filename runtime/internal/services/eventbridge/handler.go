package eventbridge

import (
	"context"
	"log/slog"
	"strings"

	"github.com/simulith/simulith/runtime/internal/state"
)

const (
	defaultAccountID = "000000000000"
	serviceNS        = "com.amazonaws.events"
	defaultBusName   = "default"
)

// SyncInvoker invokes a Lambda function synchronously (schedule target).
type SyncInvoker interface {
	InvokeSync(ctx context.Context, functionName string, event []byte) error
}

// SchemaDiscoverer records schemas from PutEvents when discoverers are active.
type SchemaDiscoverer interface {
	DiscoverFromEvent(ctx context.Context, busName, source, detailType, detailJSON string) error
}

// Handler serves EventBridge (CloudWatch Events) operations over AWS JSON 1.1.
type Handler struct {
	Store            state.EventBridgeStore
	Region           string
	AccountID        string
	Lambda           SyncInvoker
	SchemaDiscovery  SchemaDiscoverer
	Logger           *slog.Logger
}

// NewHandler builds an EventBridge handler.
func NewHandler(store state.EventBridgeStore, region, accountID string) *Handler {
	if accountID == "" {
		accountID = defaultAccountID
	}
	return &Handler{Store: store, Region: region, AccountID: accountID}
}

func (h *Handler) ruleARN(bus, name string) string {
	bus = strings.TrimSpace(bus)
	if bus == "" || strings.EqualFold(bus, defaultBusName) {
		return "arn:aws:events:" + h.Region + ":" + h.AccountID + ":rule/" + name
	}
	return "arn:aws:events:" + h.Region + ":" + h.AccountID + ":rule/" + bus + "/" + name
}
