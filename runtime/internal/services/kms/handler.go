package kms

import (
	"github.com/simulith/simulith/runtime/internal/state"
)

const (
	defaultAccountID = "000000000000"
	serviceNS        = "com.amazonaws.kms"
)

// Handler serves KMS operations over AWS JSON 1.1 (X-Amz-Target TrentService.*).
type Handler struct {
	Store     state.KMSStore
	Region    string
	AccountID string
}

// NewHandler builds a KMS handler.
func NewHandler(store state.KMSStore, region, accountID string) *Handler {
	if accountID == "" {
		accountID = defaultAccountID
	}
	return &Handler{Store: store, Region: region, AccountID: accountID}
}
