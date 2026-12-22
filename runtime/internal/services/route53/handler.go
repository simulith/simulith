package route53

import (
	"github.com/simulith/simulith/runtime/internal/state"
)

const (
	defaultAccountID = "000000000000"
	serviceNS        = "com.amazonaws.route53"
)

// Handler serves Route 53 operations over AWS JSON 1.1 (X-Amz-Target Route53_2013-04-01.*).
type Handler struct {
	Store     state.Route53Store
	Region    string
	AccountID string
}

// NewHandler builds a Route 53 handler.
func NewHandler(store state.Route53Store, region, accountID string) *Handler {
	if accountID == "" {
		accountID = defaultAccountID
	}
	return &Handler{Store: store, Region: region, AccountID: accountID}
}
