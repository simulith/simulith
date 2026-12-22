package schemas

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/simulith/simulith/runtime/internal/protocol/sigv4"
	"github.com/simulith/simulith/runtime/internal/state"
)

const apiPrefix = "/v1"

// IsSchemasRequest reports whether r targets the Schemas REST API.
func IsSchemasRequest(r *http.Request) bool {
	if r == nil {
		return false
	}
	if svc, ok := sigv4.ServiceFromAuthorization(r); ok && svc == serviceName {
		return true
	}
	return strings.HasPrefix(r.URL.Path, apiPrefix+"/")
}

// Handles implements protocol restHandler.
func (h *Handler) Handles(r *http.Request) bool {
	return IsSchemasRequest(r)
}

// ServeHTTP implements http.Handler.
func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, err := readBody(r)
	if err != nil {
		writeRESTError(w, http.StatusBadRequest, "BadRequestException", err.Error())
		return
	}
	if err := h.SigV4.Verify(r, body, serviceName); err != nil {
		writeRESTError(w, http.StatusForbidden, "UnauthorizedException", err.Error())
		return
	}

	path := strings.TrimSuffix(r.URL.Path, "/")
	switch {
	case path == apiPrefix+"/registries" && r.Method == http.MethodGet:
		h.listRegistries(w, r)
	case path == apiPrefix+"/discoverers" && r.Method == http.MethodGet:
		h.listDiscoverers(w, r)
	case path == apiPrefix+"/discoverers" && r.Method == http.MethodPost:
		h.createDiscoverer(w, r, body)
	case strings.HasPrefix(path, apiPrefix+"/discoverers/id/") && strings.HasSuffix(path, "/start") && r.Method == http.MethodPost:
		id := strings.TrimSuffix(strings.TrimPrefix(path, apiPrefix+"/discoverers/id/"), "/start")
		id, _ = url.PathUnescape(id)
		h.startDiscoverer(w, r, id)
	case strings.HasPrefix(path, apiPrefix+"/discoverers/id/") && strings.HasSuffix(path, "/stop") && r.Method == http.MethodPost:
		id := strings.TrimSuffix(strings.TrimPrefix(path, apiPrefix+"/discoverers/id/"), "/stop")
		id, _ = url.PathUnescape(id)
		h.stopDiscoverer(w, r, id)
	case strings.HasPrefix(path, apiPrefix+"/discoverers/id/") && r.Method == http.MethodGet:
		id := strings.TrimPrefix(path, apiPrefix+"/discoverers/id/")
		id, _ = url.PathUnescape(id)
		h.describeDiscoverer(w, r, id)
	case strings.HasPrefix(path, apiPrefix+"/discoverers/id/") && r.Method == http.MethodDelete:
		id := strings.TrimPrefix(path, apiPrefix+"/discoverers/id/")
		id, _ = url.PathUnescape(id)
		h.deleteDiscoverer(w, r, id)
	default:
		if reg, schema, ok := parseSchemaItemPath(path); ok {
			switch r.Method {
			case http.MethodPost:
				h.createSchema(w, r, reg, schema, body)
			case http.MethodGet:
				h.describeSchema(w, r, reg, schema)
			case http.MethodDelete:
				h.deleteSchema(w, r, reg, schema)
			default:
				http.NotFound(w, r)
			}
			return
		}
		if reg, ok := parseRegistrySchemasListPath(path); ok && r.Method == http.MethodGet {
			h.listSchemas(w, r, reg)
			return
		}
		if reg, ok := parseRegistryItemPath(path); ok {
			switch r.Method {
			case http.MethodPost:
				h.createRegistry(w, r, reg, body)
			case http.MethodGet:
				h.describeRegistry(w, r, reg)
			case http.MethodDelete:
				h.deleteRegistry(w, r, reg)
			default:
				http.NotFound(w, r)
			}
			return
		}
		http.NotFound(w, r)
	}
}

func readBody(r *http.Request) ([]byte, error) {
	if r.Body == nil {
		return nil, nil
	}
	defer r.Body.Close()
	b, err := io.ReadAll(r.Body)
	if err != nil {
		return nil, err
	}
	return b, nil
}

func parseRegistryItemPath(path string) (string, bool) {
	const prefix = apiPrefix + "/registries/name/"
	if !strings.HasPrefix(path, prefix) {
		return "", false
	}
	rest := strings.TrimPrefix(path, prefix)
	if rest == "" || strings.Contains(rest, "/") {
		return "", false
	}
	name, err := url.PathUnescape(rest)
	if err != nil {
		return rest, true
	}
	return name, true
}

func parseRegistrySchemasListPath(path string) (string, bool) {
	const suffix = "/schemas"
	const prefix = apiPrefix + "/registries/name/"
	if !strings.HasPrefix(path, prefix) || !strings.HasSuffix(path, suffix) {
		return "", false
	}
	mid := strings.TrimPrefix(path, prefix)
	mid = strings.TrimSuffix(mid, suffix)
	if mid == "" || strings.Contains(mid, "/") {
		return "", false
	}
	name, err := url.PathUnescape(mid)
	if err != nil {
		return mid, true
	}
	return name, true
}

func parseSchemaItemPath(path string) (registry, schema string, ok bool) {
	const prefix = apiPrefix + "/registries/name/"
	const mid = "/schemas/name/"
	if !strings.HasPrefix(path, prefix) || !strings.Contains(path, mid) {
		return "", "", false
	}
	rest := strings.TrimPrefix(path, prefix)
	parts := strings.SplitN(rest, mid, 2)
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" || strings.Contains(parts[1], "/") {
		return "", "", false
	}
	reg, err := url.PathUnescape(parts[0])
	if err != nil {
		reg = parts[0]
	}
	sch, err := url.PathUnescape(parts[1])
	if err != nil {
		sch = parts[1]
	}
	return reg, sch, true
}

func (h *Handler) createRegistry(w http.ResponseWriter, _ *http.Request, name string, body []byte) {
	name = strings.TrimSpace(name)
	if name == "" {
		writeRESTError(w, http.StatusBadRequest, "BadRequestException", "RegistryName is required")
		return
	}
	var req struct {
		Description string            `json:"Description"`
		Tags        map[string]string `json:"tags"`
	}
	_ = json.Unmarshal(body, &req)
	ctx := context.Background()
	now := time.Now().UTC().Format(time.RFC3339)
	reg := state.StoredSchemasRegistry{
		Name:        name,
		ARN:         h.registryARN(name),
		Description: strings.TrimSpace(req.Description),
		CreatedAt:   now,
	}
	if err := h.Schemas.PutRegistry(ctx, reg); err != nil {
		if errors.Is(err, state.ErrSchemasRegistryExists) {
			writeRESTError(w, http.StatusConflict, "ConflictException", "Registry "+name+" already exists")
			return
		}
		writeRESTError(w, http.StatusBadRequest, "BadRequestException", "failed to create registry")
		return
	}
	writeRESTJSON(w, map[string]any{
		"RegistryArn":  reg.ARN,
		"RegistryName": reg.Name,
		"Description":  reg.Description,
		"tags":         req.Tags,
	})
}

func (h *Handler) describeRegistry(w http.ResponseWriter, _ *http.Request, name string) {
	ctx := context.Background()
	reg, err := h.Schemas.GetRegistry(ctx, name)
	if err != nil {
		if errors.Is(err, state.ErrSchemasRegistryNotFound) {
			writeRESTError(w, http.StatusNotFound, "NotFoundException", "Registry "+name+" not found")
			return
		}
		writeRESTError(w, http.StatusBadRequest, "BadRequestException", "failed to load registry")
		return
	}
	writeRESTJSON(w, map[string]any{
		"RegistryArn":  reg.ARN,
		"RegistryName": reg.Name,
		"Description":  reg.Description,
	})
}

func (h *Handler) listRegistries(w http.ResponseWriter, _ *http.Request) {
	ctx := context.Background()
	regs, err := h.Schemas.ListRegistries(ctx)
	if err != nil {
		writeRESTError(w, http.StatusBadRequest, "BadRequestException", "failed to list registries")
		return
	}
	items := make([]map[string]any, 0, len(regs))
	for _, reg := range regs {
		items = append(items, map[string]any{
			"RegistryArn":  reg.ARN,
			"RegistryName": reg.Name,
		})
	}
	writeRESTJSON(w, map[string]any{"Registries": items})
}

func (h *Handler) deleteRegistry(w http.ResponseWriter, _ *http.Request, name string) {
	ctx := context.Background()
	ok, err := h.Schemas.DeleteRegistry(ctx, name)
	if err != nil {
		if errors.Is(err, state.ErrSchemasRegistryProtected) {
			writeRESTError(w, http.StatusBadRequest, "BadRequestException", "Registry "+name+" cannot be deleted")
			return
		}
		writeRESTError(w, http.StatusBadRequest, "BadRequestException", "failed to delete registry")
		return
	}
	if !ok {
		writeRESTError(w, http.StatusNotFound, "NotFoundException", "Registry "+name+" not found")
		return
	}
	writeRESTJSON(w, map[string]any{})
}

func (h *Handler) createSchema(w http.ResponseWriter, _ *http.Request, registryName, schemaName string, body []byte) {
	var req struct {
		Content     string            `json:"Content"`
		Description string            `json:"Description"`
		Type        string            `json:"Type"`
		Tags        map[string]string `json:"tags"`
	}
	if err := json.Unmarshal(body, &req); err != nil {
		writeRESTError(w, http.StatusBadRequest, "BadRequestException", "invalid request body")
		return
	}
	if strings.TrimSpace(req.Content) == "" {
		writeRESTError(w, http.StatusBadRequest, "BadRequestException", "Content is required")
		return
	}
	schemaType := strings.TrimSpace(req.Type)
	if schemaType == "" {
		schemaType = "JSONSchemaDraft4"
	}
	ctx := context.Background()
	if _, err := h.Schemas.GetRegistry(ctx, registryName); err != nil {
		if errors.Is(err, state.ErrSchemasRegistryNotFound) {
			writeRESTError(w, http.StatusNotFound, "NotFoundException", "Registry "+registryName+" not found")
			return
		}
		writeRESTError(w, http.StatusBadRequest, "BadRequestException", "failed to load registry")
		return
	}
	now := time.Now().UTC()
	schema := state.StoredSchema{
		RegistryName:  registryName,
		SchemaName:    schemaName,
		ARN:           h.schemaARN(registryName, schemaName),
		Type:          schemaType,
		Description:   strings.TrimSpace(req.Description),
		Content:       req.Content,
		SchemaVersion: "1",
		VersionCount:  1,
		LastModified:  now.Format(time.RFC3339),
	}
	if err := h.Schemas.PutSchema(ctx, schema); err != nil {
		if errors.Is(err, state.ErrSchemaExists) {
			writeRESTError(w, http.StatusConflict, "ConflictException", "Schema "+schemaName+" already exists")
			return
		}
		writeRESTError(w, http.StatusBadRequest, "BadRequestException", "failed to create schema")
		return
	}
	writeRESTJSON(w, map[string]any{
		"SchemaArn":          schema.ARN,
		"SchemaName":         schema.SchemaName,
		"SchemaVersion":      schema.SchemaVersion,
		"Type":               schema.Type,
		"Description":        schema.Description,
		"LastModified":       now.UTC().Format(time.RFC3339),
		"VersionCreatedDate": now.UTC().Format(time.RFC3339),
		"tags":               req.Tags,
	})
}

func (h *Handler) describeSchema(w http.ResponseWriter, r *http.Request, registryName, schemaName string) {
	ctx := context.Background()
	schema, err := h.Schemas.GetSchema(ctx, registryName, schemaName)
	if err != nil {
		if errors.Is(err, state.ErrSchemaNotFound) {
			writeRESTError(w, http.StatusNotFound, "NotFoundException", "Schema "+schemaName+" not found")
			return
		}
		writeRESTError(w, http.StatusBadRequest, "BadRequestException", "failed to load schema")
		return
	}
	version := schema.SchemaVersion
	if v := r.URL.Query().Get("schemaVersion"); v != "" && v != version {
		writeRESTError(w, http.StatusNotFound, "NotFoundException", "Schema version not found")
		return
	}
	lastMod, _ := time.Parse(time.RFC3339, schema.LastModified)
	writeRESTJSON(w, map[string]any{
		"Content":            schema.Content,
		"SchemaArn":          schema.ARN,
		"SchemaName":         schema.SchemaName,
		"SchemaVersion":      schema.SchemaVersion,
		"Type":               schema.Type,
		"Description":        schema.Description,
		"LastModified":       lastMod.UTC().Format(time.RFC3339),
		"VersionCreatedDate": lastMod.UTC().Format(time.RFC3339),
	})
}

func (h *Handler) listSchemas(w http.ResponseWriter, r *http.Request, registryName string) {
	ctx := context.Background()
	if _, err := h.Schemas.GetRegistry(ctx, registryName); err != nil {
		if errors.Is(err, state.ErrSchemasRegistryNotFound) {
			writeRESTError(w, http.StatusNotFound, "NotFoundException", "Registry "+registryName+" not found")
			return
		}
		writeRESTError(w, http.StatusBadRequest, "BadRequestException", "failed to load registry")
		return
	}
	prefix := r.URL.Query().Get("schemaNamePrefix")
	schemas, err := h.Schemas.ListSchemas(ctx, registryName, prefix)
	if err != nil {
		writeRESTError(w, http.StatusBadRequest, "BadRequestException", "failed to list schemas")
		return
	}
	items := make([]map[string]any, 0, len(schemas))
	for _, s := range schemas {
		lastMod, _ := time.Parse(time.RFC3339, s.LastModified)
		items = append(items, map[string]any{
			"SchemaArn":    s.ARN,
			"SchemaName":   s.SchemaName,
			"VersionCount": s.VersionCount,
			"LastModified": lastMod.UTC().Format(time.RFC3339),
		})
	}
	writeRESTJSON(w, map[string]any{"Schemas": items})
}

func (h *Handler) deleteSchema(w http.ResponseWriter, _ *http.Request, registryName, schemaName string) {
	ctx := context.Background()
	ok, err := h.Schemas.DeleteSchema(ctx, registryName, schemaName)
	if err != nil {
		writeRESTError(w, http.StatusBadRequest, "BadRequestException", "failed to delete schema")
		return
	}
	if !ok {
		writeRESTError(w, http.StatusNotFound, "NotFoundException", "Schema "+schemaName+" not found")
		return
	}
	writeRESTJSON(w, map[string]any{})
}

func (h *Handler) createDiscoverer(w http.ResponseWriter, _ *http.Request, body []byte) {
	var req struct {
		SourceArn    string            `json:"SourceArn"`
		Description  string            `json:"Description"`
		CrossAccount *bool             `json:"CrossAccount"`
		Tags         map[string]string `json:"tags"`
	}
	if err := json.Unmarshal(body, &req); err != nil {
		writeRESTError(w, http.StatusBadRequest, "BadRequestException", "invalid request body")
		return
	}
	bus, err := parseEventBusARN(req.SourceArn)
	if err != nil {
		writeRESTError(w, http.StatusBadRequest, "BadRequestException", err.Error())
		return
	}
	ctx := context.Background()
	if h.EventBuses != nil {
		if _, err := h.EventBuses.GetEventBus(ctx, bus); err != nil {
			if errors.Is(err, state.ErrEventBridgeBusNotFound) {
				writeRESTError(w, http.StatusNotFound, "NotFoundException", "Event bus not found")
				return
			}
			writeRESTError(w, http.StatusBadRequest, "BadRequestException", "failed to load event bus")
			return
		}
	}
	cross := true
	if req.CrossAccount != nil {
		cross = *req.CrossAccount
	}
	existing, err := h.Schemas.ListDiscoverers(ctx)
	if err != nil {
		writeRESTError(w, http.StatusBadRequest, "BadRequestException", "failed to list discoverers")
		return
	}
	src := strings.TrimSpace(req.SourceArn)
	for _, d := range existing {
		if d.SourceARN == src {
			writeRESTError(w, http.StatusConflict, "ConflictException", "Discoverer already exists for event bus")
			return
		}
	}

	id := uuid.NewString()
	now := time.Now().UTC().Format(time.RFC3339)
	d := state.StoredSchemaDiscoverer{
		DiscovererID:  id,
		DiscovererARN: h.discovererARN(id),
		SourceARN:     strings.TrimSpace(req.SourceArn),
		EventBusName:  bus,
		Description:   strings.TrimSpace(req.Description),
		State:         "STARTED",
		CrossAccount:  cross,
		CreatedAt:     now,
	}
	if err := h.Schemas.PutDiscoverer(ctx, d); err != nil {
		if errors.Is(err, state.ErrSchemaDiscovererExists) {
			writeRESTError(w, http.StatusConflict, "ConflictException", "Discoverer already exists for event bus")
			return
		}
		writeRESTError(w, http.StatusBadRequest, "BadRequestException", "failed to create discoverer")
		return
	}
	writeRESTJSON(w, map[string]any{
		"DiscovererId":  d.DiscovererID,
		"DiscovererArn": d.DiscovererARN,
		"SourceArn":     d.SourceARN,
		"Description":   d.Description,
		"State":         d.State,
		"CrossAccount":  d.CrossAccount,
		"tags":          req.Tags,
	})
}

func (h *Handler) describeDiscoverer(w http.ResponseWriter, _ *http.Request, id string) {
	ctx := context.Background()
	d, err := h.Schemas.GetDiscoverer(ctx, id)
	if err != nil {
		if errors.Is(err, state.ErrSchemaDiscovererNotFound) {
			writeRESTError(w, http.StatusNotFound, "NotFoundException", "Discoverer not found")
			return
		}
		writeRESTError(w, http.StatusBadRequest, "BadRequestException", "failed to load discoverer")
		return
	}
	writeRESTJSON(w, discovererJSON(d))
}

func (h *Handler) listDiscoverers(w http.ResponseWriter, _ *http.Request) {
	ctx := context.Background()
	list, err := h.Schemas.ListDiscoverers(ctx)
	if err != nil {
		writeRESTError(w, http.StatusBadRequest, "BadRequestException", "failed to list discoverers")
		return
	}
	items := make([]map[string]any, 0, len(list))
	for _, d := range list {
		items = append(items, discovererJSON(&d))
	}
	writeRESTJSON(w, map[string]any{"Discoverers": items})
}

func (h *Handler) deleteDiscoverer(w http.ResponseWriter, _ *http.Request, id string) {
	ctx := context.Background()
	ok, err := h.Schemas.DeleteDiscoverer(ctx, id)
	if err != nil {
		writeRESTError(w, http.StatusBadRequest, "BadRequestException", "failed to delete discoverer")
		return
	}
	if !ok {
		writeRESTError(w, http.StatusNotFound, "NotFoundException", "Discoverer not found")
		return
	}
	writeRESTJSON(w, map[string]any{})
}

func (h *Handler) startDiscoverer(w http.ResponseWriter, _ *http.Request, id string) {
	h.setDiscovererState(w, id, "STARTED")
}

func (h *Handler) stopDiscoverer(w http.ResponseWriter, _ *http.Request, id string) {
	h.setDiscovererState(w, id, "STOPPED")
}

func (h *Handler) setDiscovererState(w http.ResponseWriter, id, stateVal string) {
	ctx := context.Background()
	d, err := h.Schemas.GetDiscoverer(ctx, id)
	if err != nil {
		if errors.Is(err, state.ErrSchemaDiscovererNotFound) {
			writeRESTError(w, http.StatusNotFound, "NotFoundException", "Discoverer not found")
			return
		}
		writeRESTError(w, http.StatusBadRequest, "BadRequestException", "failed to load discoverer")
		return
	}
	d.State = stateVal
	if err := h.Schemas.UpdateDiscoverer(ctx, *d); err != nil {
		writeRESTError(w, http.StatusBadRequest, "BadRequestException", "failed to update discoverer")
		return
	}
	writeRESTJSON(w, discovererJSON(d))
}

func discovererJSON(d *state.StoredSchemaDiscoverer) map[string]any {
	return map[string]any{
		"DiscovererId":  d.DiscovererID,
		"DiscovererArn": d.DiscovererARN,
		"SourceArn":     d.SourceARN,
		"Description":   d.Description,
		"State":         d.State,
		"CrossAccount":  d.CrossAccount,
	}
}

func parseEventBusARN(arn string) (string, error) {
	arn = strings.TrimSpace(arn)
	if arn == "" {
		return "", errors.New("SourceArn is required")
	}
	const marker = ":event-bus/"
	idx := strings.Index(arn, marker)
	if idx < 0 {
		return "", errors.New("invalid SourceArn")
	}
	bus := strings.TrimSpace(arn[idx+len(marker):])
	if bus == "" {
		return "", errors.New("invalid SourceArn")
	}
	return bus, nil
}

func writeRESTJSON(w http.ResponseWriter, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeRESTError(w http.ResponseWriter, status int, code, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"__type":  code,
		"Code":    code,
		"Message": message,
	})
}
