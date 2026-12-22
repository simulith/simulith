package schemas

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/simulith/simulith/runtime/internal/state"
)

// DiscoverFromEvent records or updates a schema when discoverers are active on the bus.
func (h *Handler) DiscoverFromEvent(ctx context.Context, busName, source, detailType, detailJSON string) error {
	if h == nil || h.Schemas == nil {
		return nil
	}
	busName = strings.TrimSpace(busName)
	if busName == "" {
		busName = "default"
	}
	discoverers, err := h.Schemas.ListStartedDiscoverersForBus(ctx, busName)
	if err != nil || len(discoverers) == 0 {
		return err
	}
	_ = discoverers

	source = strings.TrimSpace(source)
	detailType = strings.TrimSpace(detailType)
	if source == "" || detailType == "" {
		return nil
	}
	var detail map[string]any
	if err := json.Unmarshal([]byte(detailJSON), &detail); err != nil {
		return nil
	}

	if err := h.ensureManagedRegistry(ctx); err != nil {
		return err
	}

	schemaName := discoveredSchemaName(source, detailType)
	now := time.Now().UTC().Format(time.RFC3339)
	content, err := inferJSONSchemaDraft4(detail)
	if err != nil {
		return err
	}

	existing, err := h.Schemas.GetSchema(ctx, state.ManagedSchemasRegistryName, schemaName)
	if err != nil && err != state.ErrSchemaNotFound {
		return err
	}
	if existing != nil {
		content, err = mergeJSONSchemaDraft4(existing.Content, detail)
		if err != nil {
			return err
		}
		versionCount := existing.VersionCount + 1
		existing.Content = content
		existing.SchemaVersion = strconv.FormatInt(versionCount, 10)
		existing.VersionCount = versionCount
		existing.LastModified = now
		return h.Schemas.UpdateSchema(ctx, *existing)
	}

	schema := state.StoredSchema{
		RegistryName:  state.ManagedSchemasRegistryName,
		SchemaName:    schemaName,
		ARN:           h.schemaARN(state.ManagedSchemasRegistryName, schemaName),
		Type:          "JSONSchemaDraft4",
		Content:       content,
		SchemaVersion: "1",
		VersionCount:  1,
		LastModified:  now,
	}
	return h.Schemas.PutSchema(ctx, schema)
}

func discoveredSchemaName(source, detailType string) string {
	return fmt.Sprintf("%s@%s", source, detailType)
}

func (h *Handler) ensureManagedRegistry(ctx context.Context) error {
	now := time.Now().UTC().Format(time.RFC3339)
	return h.Schemas.EnsureManagedRegistry(ctx, h.registryARN(state.ManagedSchemasRegistryName), now)
}
