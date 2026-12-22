package schemas

import (
	"context"
	"log/slog"

	"github.com/simulith/simulith/runtime/internal/config"
	"github.com/simulith/simulith/runtime/internal/protocol/sigv4"
	"github.com/simulith/simulith/runtime/internal/state"
)

const (
	defaultAccountID = "000000000000"
	serviceName      = "schemas"
)

// EventBusLookup validates event bus ARNs for discoverers.
type EventBusLookup interface {
	GetEventBus(ctx context.Context, name string) (*state.StoredEventBridgeBus, error)
}

// Handler serves EventBridge Schemas REST API (restjson1).
type Handler struct {
	Schemas      state.SchemasStore
	EventBuses   EventBusLookup
	Region       string
	AccountID    string
	SigV4        *sigv4.Verifier
	Logger       *slog.Logger
}

// NewHandler builds a Schemas handler.
func NewHandler(logger *slog.Logger, auth config.Auth, schemas state.SchemasStore, buses EventBusLookup) *Handler {
	if logger == nil {
		logger = slog.Default()
	}
	region := auth.Region
	if region == "" {
		region = "us-east-1"
	}
	sigv4Cfg := sigv4.Config{
		ValidateSignatures: auth.ValidateSignatures,
		AccessKeyID:        auth.AccessKeyID,
		SecretAccessKey:    auth.SecretAccessKey,
		Region:             region,
	}
	return &Handler{
		Schemas:    schemas,
		EventBuses: buses,
		Region:     region,
		AccountID:  defaultAccountID,
		SigV4:      sigv4.NewVerifier(sigv4Cfg),
		Logger:     logger,
	}
}

func (h *Handler) registryARN(name string) string {
	return "arn:aws:schemas:" + h.Region + ":" + h.AccountID + ":registry/" + name
}

func (h *Handler) schemaARN(registryName, schemaName string) string {
	return "arn:aws:schemas:" + h.Region + ":" + h.AccountID + ":schema/" + registryName + "/" + schemaName
}

func (h *Handler) discovererARN(id string) string {
	return "arn:aws:schemas:" + h.Region + ":" + h.AccountID + ":discoverer/" + id
}
