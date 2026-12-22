package acm

import (
	"github.com/simulith/simulith/runtime/internal/state"
)

const (
	defaultAccountID = "000000000000"
	serviceNS        = "com.amazonaws.acm"
)

// Handler serves ACM operations over AWS JSON 1.1 (X-Amz-Target CertificateManager.*).
type Handler struct {
	Store     state.ACMStore
	Region    string
	AccountID string
}

// NewHandler builds an ACM handler.
func NewHandler(store state.ACMStore, region, accountID string) *Handler {
	if accountID == "" {
		accountID = defaultAccountID
	}
	return &Handler{Store: store, Region: region, AccountID: accountID}
}
