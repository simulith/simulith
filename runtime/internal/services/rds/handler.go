package rds

import (
	"github.com/simulith/simulith/runtime/internal/state"
)

const (
	defaultAccountID = "000000000000"
	serviceNS        = "com.amazonaws.rds"
)

// Handler serves RDS operations over AWS JSON 1.1.
type Handler struct {
	Store     state.RDSStore
	Sidecar   Sidecar
	Proxy     ProxyForwarder
	Region    string
	AccountID string
}

// NewHandler builds an RDS handler. Sidecar defaults to DockerSidecar when nil.
func NewHandler(store state.RDSStore, region, accountID string, sidecar Sidecar) *Handler {
	if accountID == "" {
		accountID = defaultAccountID
	}
	if sidecar == nil {
		sidecar = DockerSidecar{}
	}
	return &Handler{
		Store:     store,
		Sidecar:   sidecar,
		Proxy:     NewTCPProxyForwarder(),
		Region:    region,
		AccountID: accountID,
	}
}
