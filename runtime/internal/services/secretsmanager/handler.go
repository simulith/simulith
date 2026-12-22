package secretsmanager

import (
	"github.com/simulith/simulith/runtime/internal/state"
)

const (
	defaultAccountID = "000000000000"
	serviceNS        = "com.amazonaws.secretsmanager"
)

// Handler serves Secrets Manager operations over AWS JSON 1.1.
type Handler struct {
	Store     state.SecretsManagerStore
	KMS       state.KMSStore
	Region    string
	AccountID string
}

// NewHandler builds a Secrets Manager handler.
func NewHandler(store state.SecretsManagerStore, region, accountID string) *Handler {
	if accountID == "" {
		accountID = defaultAccountID
	}
	return &Handler{Store: store, Region: region, AccountID: accountID}
}
