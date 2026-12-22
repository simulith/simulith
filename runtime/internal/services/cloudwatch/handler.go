package cloudwatch

import (
	"github.com/simulith/simulith/runtime/internal/state"
)

const (
	defaultAccountID = "000000000000"
	serviceNS        = "com.amazonaws.logs"
)

// Handler serves CloudWatch Logs operations over AWS JSON 1.1.
type Handler struct {
	Store     state.CloudWatchLogsStore
	Region    string
	AccountID string
	insights  *insightsQueryStore
}

// NewHandler builds a CloudWatch Logs handler.
func NewHandler(store state.CloudWatchLogsStore, region, accountID string) *Handler {
	if accountID == "" {
		accountID = defaultAccountID
	}
	return &Handler{Store: store, Region: region, AccountID: accountID}
}

func (h *Handler) logGroupARN(name string) string {
	return "arn:aws:logs:" + h.Region + ":" + h.AccountID + ":log-group:" + name
}

func (h *Handler) logStreamARN(groupName, streamName string) string {
	return h.logGroupARN(groupName) + ":log-stream:" + streamName
}
