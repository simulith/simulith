package rds

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/simulith/simulith/runtime/internal/contracts"
	"github.com/simulith/simulith/runtime/internal/protocol/awserrors"
	"github.com/simulith/simulith/runtime/internal/state"
)

type proxyAuthRequest struct {
	AuthScheme string `json:"AuthScheme"`
	SecretArn  string `json:"SecretArn"`
	IAMAuth    string `json:"IAMAuth"`
}

type createDBProxyRequest struct {
	DBProxyName         string             `json:"DBProxyName"`
	EngineFamily        string             `json:"EngineFamily"`
	Auth                []proxyAuthRequest `json:"Auth"`
	RoleArn             string             `json:"RoleArn"`
	VpcSubnetIds        []string           `json:"VpcSubnetIds"`
	VpcSecurityGroupIds []string           `json:"VpcSecurityGroupIds"`
	RequireTLS          *bool              `json:"RequireTLS"`
	IdleClientTimeout   *int               `json:"IdleClientTimeout"`
	DebugLogging        *bool              `json:"DebugLogging"`
}

type modifyDBProxyRequest struct {
	DBProxyName         string             `json:"DBProxyName"`
	Auth                []proxyAuthRequest `json:"Auth"`
	RoleArn             string             `json:"RoleArn"`
	SecurityGroups      []string           `json:"SecurityGroups"`
	VpcSecurityGroupIds []string           `json:"VpcSecurityGroupIds"`
	RequireTLS          *bool              `json:"RequireTLS"`
	IdleClientTimeout   *int               `json:"IdleClientTimeout"`
	DebugLogging        *bool              `json:"DebugLogging"`
}

type describeDBProxiesRequest struct {
	DBProxyName json.RawMessage `json:"DBProxyName"`
}

type describeDBProxyTargetGroupsRequest struct {
	DBProxyName     string `json:"DBProxyName"`
	TargetGroupName string `json:"TargetGroupName"`
}

type deleteDBProxyRequest struct {
	DBProxyName string `json:"DBProxyName"`
}

type proxyTargetRequest struct {
	RdsResourceId        string `json:"RdsResourceId"`
	Port                 *int   `json:"Port"`
	Type                 string `json:"Type"`
	TrackedClusterId     string `json:"TrackedClusterId"`
	EndpointNetworkType  string `json:"EndpointNetworkType"`
	TargetGroupName      string `json:"TargetGroupName"`
	DBInstanceIdentifier string `json:"DBInstanceIdentifier"`
}

type registerDBProxyTargetsRequest struct {
	DBProxyName           string               `json:"DBProxyName"`
	TargetGroupName       string               `json:"TargetGroupName"`
	Targets               []proxyTargetRequest `json:"Targets"`
	DBInstanceIdentifiers []string             `json:"DBInstanceIdentifiers"`
	DBClusterIdentifiers  []string             `json:"DBClusterIdentifiers"`
}

type deregisterDBProxyTargetsRequest struct {
	DBProxyName           string               `json:"DBProxyName"`
	TargetGroupName       string               `json:"TargetGroupName"`
	Targets               []proxyTargetRequest `json:"Targets"`
	DBInstanceIdentifiers []string             `json:"DBInstanceIdentifiers"`
	DBClusterIdentifiers  []string             `json:"DBClusterIdentifiers"`
}

type connectionPoolConfigInput struct {
	MaxConnectionsPercent     *int     `json:"MaxConnectionsPercent"`
	MaxIdleConnectionsPercent *int     `json:"MaxIdleConnectionsPercent"`
	ConnectionBorrowTimeout   *int     `json:"ConnectionBorrowTimeout"`
	InitQuery                 string   `json:"InitQuery"`
	SessionPinningFilters     []string `json:"SessionPinningFilters"`
}

type modifyDBProxyTargetGroupRequest struct {
	DBProxyName          string                     `json:"DBProxyName"`
	TargetGroupName      string                     `json:"TargetGroupName"`
	ConnectionPoolConfig *connectionPoolConfigInput `json:"ConnectionPoolConfig"`
}

func (h *Handler) createDBProxy(w http.ResponseWriter, op contracts.Operation, body []byte) {
	var req createDBProxyRequest
	if err := json.Unmarshal(body, &req); err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("invalid request body"))
		return
	}
	name := strings.TrimSpace(req.DBProxyName)
	if name == "" {
		writeServiceError(w, op.Protocol, awserrors.Validation("DBProxyName is required"))
		return
	}
	family := strings.ToUpper(strings.TrimSpace(req.EngineFamily))
	if family == "" {
		writeServiceError(w, op.Protocol, awserrors.Validation("EngineFamily is required"))
		return
	}
	if family != "POSTGRESQL" {
		writeServiceError(w, op.Protocol, awserrors.Validation("Only POSTGRESQL engine family is supported locally"))
		return
	}
	roleArn := strings.TrimSpace(req.RoleArn)
	if roleArn == "" {
		writeServiceError(w, op.Protocol, awserrors.Validation("RoleArn is required"))
		return
	}
	if len(req.VpcSubnetIds) == 0 {
		writeServiceError(w, op.Protocol, awserrors.Validation("VpcSubnetIds must contain at least one subnet"))
		return
	}

	ctx := context.Background()
	if _, err := h.Store.GetProxy(ctx, name); err == nil {
		writeServiceError(w, op.Protocol, dbProxyAlreadyExists(name))
		return
	} else if !errors.Is(err, state.ErrRDSProxyNotFound) {
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to load proxy"))
		return
	}

	requireTLS := req.RequireTLS == nil || *req.RequireTLS
	auths := make([]state.StoredRDSProxyAuth, 0, len(req.Auth))
	for _, a := range req.Auth {
		auths = append(auths, state.StoredRDSProxyAuth{
			AuthScheme: strings.TrimSpace(a.AuthScheme),
			SecretArn:  strings.TrimSpace(a.SecretArn),
			IAMAuth:    strings.TrimSpace(a.IAMAuth),
		})
	}

	now := time.Now().UTC().Format(time.RFC3339)
	idle := 1800
	if req.IdleClientTimeout != nil {
		idle = *req.IdleClientTimeout
	}
	debug := false
	if req.DebugLogging != nil {
		debug = *req.DebugLogging
	}
	endpointPort, err := reserveLocalTCPPort()
	if err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to allocate proxy endpoint"))
		return
	}
	proxy := state.StoredRDSProxy{
		Name:                name,
		ARN:                 proxyARN(h.Region, h.AccountID, name),
		EngineFamily:        family,
		RoleArn:             roleArn,
		VpcSubnetIDs:        req.VpcSubnetIds,
		VpcSecurityGroupIDs: req.VpcSecurityGroupIds,
		RequireTLS:          requireTLS,
		Auths:               auths,
		Status:              "available",
		EndpointAddress:     "127.0.0.1",
		EndpointPort:        endpointPort,
		TargetGroupName:     defaultTargetGroupName(name),
		CreatedAt:           now,
		IdleClientTimeout:   idle,
		DebugLogging:        debug,
		ConnectionPoolConfig: state.StoredRDSProxyPoolConfig{
			MaxConnectionsPercent:     100,
			MaxIdleConnectionsPercent: 50,
			ConnectionBorrowTimeout:   120,
			SessionPinningFilters:     []string{},
		},
	}
	if err := h.Store.CreateProxy(ctx, proxy); err != nil {
		if errors.Is(err, state.ErrRDSProxyAlreadyExists) {
			writeServiceError(w, op.Protocol, dbProxyAlreadyExists(name))
			return
		}
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to store proxy"))
		return
	}

	writeJSON(w, op.Protocol, map[string]any{
		"DBProxy": proxyToMap(proxy),
	})
}

func (h *Handler) describeDBProxies(w http.ResponseWriter, op contracts.Operation, body []byte) {
	var req describeDBProxiesRequest
	_ = json.Unmarshal(body, &req)
	names := proxyNamesFromJSON(req.DBProxyName)
	proxies, err := h.Store.ListProxies(context.Background(), names)
	if err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to list proxies"))
		return
	}
	list := make([]map[string]any, 0, len(proxies))
	for _, proxy := range proxies {
		list = append(list, proxyToMap(proxy))
	}
	writeJSON(w, op.Protocol, map[string]any{"DBProxies": list})
}

func (h *Handler) modifyDBProxy(w http.ResponseWriter, op contracts.Operation, body []byte) {
	var req modifyDBProxyRequest
	if err := json.Unmarshal(body, &req); err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("invalid request body"))
		return
	}
	name := strings.TrimSpace(req.DBProxyName)
	if name == "" {
		writeServiceError(w, op.Protocol, awserrors.Validation("DBProxyName is required"))
		return
	}
	ctx := context.Background()
	proxy, err := h.Store.GetProxy(ctx, name)
	if err != nil {
		if errors.Is(err, state.ErrRDSProxyNotFound) {
			writeServiceError(w, op.Protocol, dbProxyNotFound(name))
			return
		}
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to load proxy"))
		return
	}
	if req.IdleClientTimeout != nil {
		proxy.IdleClientTimeout = *req.IdleClientTimeout
	}
	if req.DebugLogging != nil {
		proxy.DebugLogging = *req.DebugLogging
	}
	if req.RequireTLS != nil {
		proxy.RequireTLS = *req.RequireTLS
	}
	if strings.TrimSpace(req.RoleArn) != "" {
		proxy.RoleArn = strings.TrimSpace(req.RoleArn)
	}
	sgs := req.SecurityGroups
	if len(sgs) == 0 {
		sgs = req.VpcSecurityGroupIds
	}
	if len(sgs) > 0 {
		proxy.VpcSecurityGroupIDs = sgs
	}
	if len(req.Auth) > 0 {
		auths := make([]state.StoredRDSProxyAuth, 0, len(req.Auth))
		for _, a := range req.Auth {
			auths = append(auths, state.StoredRDSProxyAuth{
				AuthScheme: strings.TrimSpace(a.AuthScheme),
				SecretArn:  strings.TrimSpace(a.SecretArn),
				IAMAuth:    strings.TrimSpace(a.IAMAuth),
			})
		}
		proxy.Auths = auths
	}
	if err := h.Store.UpdateProxy(ctx, *proxy); err != nil {
		if errors.Is(err, state.ErrRDSProxyNotFound) {
			writeServiceError(w, op.Protocol, dbProxyNotFound(name))
			return
		}
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to update proxy"))
		return
	}
	writeJSON(w, op.Protocol, map[string]any{
		"DBProxy": proxyToMap(*proxy),
	})
}

func (h *Handler) deleteDBProxy(w http.ResponseWriter, op contracts.Operation, body []byte) {
	var req deleteDBProxyRequest
	if err := json.Unmarshal(body, &req); err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("invalid request body"))
		return
	}
	name := strings.TrimSpace(req.DBProxyName)
	if name == "" {
		writeServiceError(w, op.Protocol, awserrors.Validation("DBProxyName is required"))
		return
	}

	ctx := context.Background()
	proxy, err := h.Store.GetProxy(ctx, name)
	if err != nil {
		if errors.Is(err, state.ErrRDSProxyNotFound) {
			writeServiceError(w, op.Protocol, dbProxyNotFound(name))
			return
		}
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to load proxy"))
		return
	}

	if h.Proxy != nil {
		if err := h.Proxy.Stop(ctx, name); err != nil {
			writeServiceError(w, op.Protocol, awserrors.Validation("failed to stop proxy relay: "+err.Error()))
			return
		}
	}
	if err := h.Store.DeleteProxy(ctx, name); err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to delete proxy"))
		return
	}

	writeJSON(w, op.Protocol, map[string]any{
		"DBProxy": proxyToMap(*proxy),
	})
}

func (h *Handler) registerDBProxyTargets(w http.ResponseWriter, op contracts.Operation, body []byte) {
	var req registerDBProxyTargetsRequest
	if err := json.Unmarshal(body, &req); err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("invalid request body"))
		return
	}
	proxyName := strings.TrimSpace(req.DBProxyName)
	if proxyName == "" {
		writeServiceError(w, op.Protocol, awserrors.Validation("DBProxyName is required"))
		return
	}
	req.Targets = expandProxyTargets(req.Targets, req.DBInstanceIdentifiers)
	if len(req.Targets) == 0 {
		writeServiceError(w, op.Protocol, awserrors.Validation("Targets must contain at least one target"))
		return
	}

	ctx := context.Background()
	proxy, err := h.Store.GetProxy(ctx, proxyName)
	if err != nil {
		if errors.Is(err, state.ErrRDSProxyNotFound) {
			writeServiceError(w, op.Protocol, dbProxyNotFound(proxyName))
			return
		}
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to load proxy"))
		return
	}

	targetGroup := strings.TrimSpace(req.TargetGroupName)
	if targetGroup == "" {
		targetGroup = proxy.TargetGroupName
	}

	var relayHost string
	var relayPort int
	registered := make([]map[string]any, 0, len(req.Targets))
	now := time.Now().UTC().Format(time.RFC3339)

	for _, t := range req.Targets {
		instanceID := strings.TrimSpace(t.DBInstanceIdentifier)
		if instanceID == "" {
			writeServiceError(w, op.Protocol, awserrors.Validation("DBInstanceIdentifier is required for RDS_INSTANCE target"))
			return
		}
		inst, err := h.Store.GetInstance(ctx, instanceID)
		if err != nil {
			if errors.Is(err, state.ErrRDSInstanceNotFound) {
				writeServiceError(w, op.Protocol, dbInstanceNotFound(instanceID))
				return
			}
			writeServiceError(w, op.Protocol, awserrors.Validation("failed to load target instance"))
			return
		}
		port := inst.EndpointPort
		if t.Port != nil && *t.Port > 0 {
			port = *t.Port
		}
		targetType := strings.TrimSpace(t.Type)
		if targetType == "" {
			targetType = "RDS_INSTANCE"
		}

		target := state.StoredRDSProxyTarget{
			ProxyName:            proxyName,
			TargetGroupName:      targetGroup,
			DBInstanceIdentifier: instanceID,
			Port:                 port,
			TargetType:           targetType,
			RegisteredAt:         now,
		}
		if err := h.Store.RegisterProxyTarget(ctx, target); err != nil {
			if errors.Is(err, state.ErrRDSProxyTargetExists) {
				writeServiceError(w, op.Protocol, awserrors.Validation(fmt.Sprintf("target %s already registered", instanceID)))
				return
			}
			writeServiceError(w, op.Protocol, awserrors.Validation("failed to register target"))
			return
		}
		relayHost = inst.EndpointAddress
		if relayHost == "" {
			relayHost = "127.0.0.1"
		}
		relayPort = inst.EndpointPort
		registered = append(registered, proxyTargetToMap(target, inst.ResourceID))
	}

	if h.Proxy != nil && relayPort > 0 {
		listenPort := proxy.EndpointPort
		hostPort, err := h.Proxy.Start(ctx, proxyName, relayHost, relayPort, listenPort)
		if err != nil {
			writeServiceError(w, op.Protocol, awserrors.Validation("failed to start proxy relay: "+err.Error()))
			return
		}
		proxy.EndpointAddress = "127.0.0.1"
		proxy.EndpointPort = hostPort
		proxy.Status = "available"
		if err := h.Store.UpdateProxy(ctx, *proxy); err != nil {
			writeServiceError(w, op.Protocol, awserrors.Validation("failed to update proxy endpoint"))
			return
		}
	}

	writeJSON(w, op.Protocol, map[string]any{
		"DBProxyTargets": registered,
	})
}

func (h *Handler) describeDBProxyTargets(w http.ResponseWriter, op contracts.Operation, body []byte) {
	var req describeDBProxyTargetGroupsRequest
	_ = json.Unmarshal(body, &req)
	proxyName := strings.TrimSpace(req.DBProxyName)
	if proxyName == "" {
		writeServiceError(w, op.Protocol, awserrors.Validation("DBProxyName is required"))
		return
	}
	ctx := context.Background()
	proxy, err := h.Store.GetProxy(ctx, proxyName)
	if err != nil {
		if errors.Is(err, state.ErrRDSProxyNotFound) {
			writeServiceError(w, op.Protocol, dbProxyNotFound(proxyName))
			return
		}
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to load proxy"))
		return
	}
	wantGroup := strings.TrimSpace(req.TargetGroupName)
	stored, err := h.Store.ListProxyTargets(ctx, proxyName, "")
	if err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to list proxy targets"))
		return
	}
	list := make([]map[string]any, 0, len(stored))
	for _, t := range stored {
		if !proxyTargetGroupMatches(wantGroup, t.TargetGroupName, proxy.TargetGroupName) {
			continue
		}
		resourceID := ""
		if inst, err := h.Store.GetInstance(ctx, t.DBInstanceIdentifier); err == nil {
			resourceID = inst.ResourceID
		}
		item := proxyTargetToMap(t, resourceID)
		if t.TargetGroupName == "" || t.TargetGroupName == proxy.TargetGroupName {
			item["TargetGroupName"] = "default"
		}
		list = append(list, item)
	}
	writeJSON(w, op.Protocol, map[string]any{"Targets": list})
}

func (h *Handler) deregisterDBProxyTargets(w http.ResponseWriter, op contracts.Operation, body []byte) {
	var req deregisterDBProxyTargetsRequest
	if err := json.Unmarshal(body, &req); err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("invalid request body"))
		return
	}
	proxyName := strings.TrimSpace(req.DBProxyName)
	if proxyName == "" {
		writeServiceError(w, op.Protocol, awserrors.Validation("DBProxyName is required"))
		return
	}

	ctx := context.Background()
	proxy, err := h.Store.GetProxy(ctx, proxyName)
	if err != nil {
		if errors.Is(err, state.ErrRDSProxyNotFound) {
			writeServiceError(w, op.Protocol, dbProxyNotFound(proxyName))
			return
		}
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to load proxy"))
		return
	}

	targetGroup := strings.TrimSpace(req.TargetGroupName)
	if targetGroup == "" {
		targetGroup = proxy.TargetGroupName
	}

	req.Targets = expandProxyTargets(req.Targets, req.DBInstanceIdentifiers)
	for _, t := range req.Targets {
		instanceID := strings.TrimSpace(t.DBInstanceIdentifier)
		if instanceID == "" {
			continue
		}
		if resolved, err := h.resolveInstanceIdentifier(ctx, instanceID); err == nil {
			instanceID = resolved
		}
		err := h.Store.DeregisterProxyTarget(ctx, proxyName, targetGroup, instanceID)
		if errors.Is(err, state.ErrRDSProxyTargetNotFound) && targetGroup != proxy.TargetGroupName {
			err = h.Store.DeregisterProxyTarget(ctx, proxyName, proxy.TargetGroupName, instanceID)
		}
		if err != nil {
			if errors.Is(err, state.ErrRDSProxyTargetNotFound) {
				writeServiceError(w, op.Protocol, awserrors.Validation(fmt.Sprintf("target %s not found", instanceID)))
				return
			}
			writeServiceError(w, op.Protocol, awserrors.Validation("failed to deregister target"))
			return
		}
	}

	remaining, err := h.Store.ListProxyTargets(ctx, proxyName, targetGroup)
	if err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to list proxy targets"))
		return
	}
	if len(remaining) == 0 {
		if h.Proxy != nil {
			_ = h.Proxy.Stop(ctx, proxyName)
		}
		proxy.EndpointAddress = ""
		proxy.EndpointPort = 0
		if err := h.Store.UpdateProxy(ctx, *proxy); err != nil {
			writeServiceError(w, op.Protocol, awserrors.Validation("failed to clear proxy endpoint"))
			return
		}
	}

	writeJSON(w, op.Protocol, map[string]any{})
}

func (h *Handler) modifyDBProxyTargetGroup(w http.ResponseWriter, op contracts.Operation, body []byte) {
	var req modifyDBProxyTargetGroupRequest
	if err := json.Unmarshal(body, &req); err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("invalid request body"))
		return
	}
	proxyName := strings.TrimSpace(req.DBProxyName)
	if proxyName == "" {
		writeServiceError(w, op.Protocol, awserrors.Validation("DBProxyName is required"))
		return
	}

	ctx := context.Background()
	proxy, err := h.Store.GetProxy(ctx, proxyName)
	if err != nil {
		if errors.Is(err, state.ErrRDSProxyNotFound) {
			writeServiceError(w, op.Protocol, dbProxyNotFound(proxyName))
			return
		}
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to load proxy"))
		return
	}

	targetGroup := strings.TrimSpace(req.TargetGroupName)
	if targetGroup == "" {
		targetGroup = "default"
	}
	if req.ConnectionPoolConfig != nil {
		cfg := req.ConnectionPoolConfig
		if cfg.MaxConnectionsPercent != nil {
			proxy.ConnectionPoolConfig.MaxConnectionsPercent = *cfg.MaxConnectionsPercent
		}
		if cfg.MaxIdleConnectionsPercent != nil {
			proxy.ConnectionPoolConfig.MaxIdleConnectionsPercent = *cfg.MaxIdleConnectionsPercent
		}
		if cfg.ConnectionBorrowTimeout != nil {
			proxy.ConnectionPoolConfig.ConnectionBorrowTimeout = *cfg.ConnectionBorrowTimeout
		}
		if cfg.InitQuery != "" {
			proxy.ConnectionPoolConfig.InitQuery = cfg.InitQuery
		}
		if cfg.SessionPinningFilters != nil {
			proxy.ConnectionPoolConfig.SessionPinningFilters = cfg.SessionPinningFilters
		}
		if err := h.Store.UpdateProxy(ctx, *proxy); err != nil {
			writeServiceError(w, op.Protocol, awserrors.Validation("failed to update proxy target group"))
			return
		}
	}

	writeJSON(w, op.Protocol, map[string]any{
		"DBProxyTargetGroup": proxyTargetGroupToMap(*proxy, targetGroup),
	})
}

func (h *Handler) describeDBProxyTargetGroups(w http.ResponseWriter, op contracts.Operation, body []byte) {
	var req describeDBProxyTargetGroupsRequest
	_ = json.Unmarshal(body, &req)
	proxyName := strings.TrimSpace(req.DBProxyName)
	if proxyName == "" {
		writeServiceError(w, op.Protocol, awserrors.Validation("DBProxyName is required"))
		return
	}
	ctx := context.Background()
	proxy, err := h.Store.GetProxy(ctx, proxyName)
	if err != nil {
		if errors.Is(err, state.ErrRDSProxyNotFound) {
			writeServiceError(w, op.Protocol, dbProxyNotFound(proxyName))
			return
		}
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to load proxy"))
		return
	}
	targetGroup := strings.TrimSpace(req.TargetGroupName)
	if targetGroup == "" {
		targetGroup = "default"
	}
	writeJSON(w, op.Protocol, map[string]any{
		"TargetGroups": []any{proxyTargetGroupToMap(*proxy, targetGroup)},
	})
}

func proxyTargetGroupToMap(proxy state.StoredRDSProxy, targetGroupName string) map[string]any {
	name := targetGroupName
	if name == "" || name == proxy.TargetGroupName {
		name = "default"
	}
	pool := proxy.ConnectionPoolConfig
	filters := pool.SessionPinningFilters
	if filters == nil {
		filters = []string{}
	}
	return map[string]any{
		"DBProxyName":     proxy.Name,
		"TargetGroupName": name,
		"TargetGroupArn":  proxy.ARN + "/" + name,
		"IsDefault":       true,
		"Status":          "available",
		"ConnectionPoolConfig": map[string]any{
			"MaxConnectionsPercent":     pool.MaxConnectionsPercent,
			"MaxIdleConnectionsPercent": pool.MaxIdleConnectionsPercent,
			"ConnectionBorrowTimeout":   pool.ConnectionBorrowTimeout,
			"InitQuery":                 pool.InitQuery,
			"SessionPinningFilters":     filters,
		},
	}
}

func proxyToMap(proxy state.StoredRDSProxy) map[string]any {
	created, _ := time.Parse(time.RFC3339, proxy.CreatedAt)
	auths := make([]map[string]any, 0, len(proxy.Auths))
	for _, a := range proxy.Auths {
		entry := map[string]any{
			"AuthScheme": a.AuthScheme,
			"SecretArn":  a.SecretArn,
		}
		if a.IAMAuth != "" {
			entry["IAMAuth"] = a.IAMAuth
		}
		auths = append(auths, entry)
	}
	endpoint := proxy.EndpointAddress
	if endpoint != "" && proxy.EndpointPort > 0 {
		endpoint = fmt.Sprintf("%s:%d", proxy.EndpointAddress, proxy.EndpointPort)
	}
	out := map[string]any{
		"DBProxyName":         proxy.Name,
		"DBProxyArn":          proxy.ARN,
		"Status":              proxy.Status,
		"EngineFamily":        proxy.EngineFamily,
		"RoleArn":             proxy.RoleArn,
		"VpcSubnetIds":        proxy.VpcSubnetIDs,
		"VpcSecurityGroupIds": proxy.VpcSecurityGroupIDs,
		"RequireTLS":          proxy.RequireTLS,
		"IdleClientTimeout":   proxy.IdleClientTimeout,
		"DebugLogging":        proxy.DebugLogging,
		"Auth":                auths,
		"DefaultTargetGroup":  proxy.TargetGroupName,
	}
	if endpoint != "" {
		out["Endpoint"] = endpoint
	}
	if !created.IsZero() {
		out["CreatedDate"] = created.Format(time.RFC3339)
	}
	return out
}

func proxyTargetToMap(target state.StoredRDSProxyTarget, resourceID string) map[string]any {
	registered, _ := time.Parse(time.RFC3339, target.RegisteredAt)
	out := map[string]any{
		"RdsResourceId":        resourceID,
		"Port":                 target.Port,
		"Type":                 target.TargetType,
		"TargetGroupName":      target.TargetGroupName,
		"DBInstanceIdentifier": target.DBInstanceIdentifier,
	}
	if !registered.IsZero() {
		out["RegisteredDate"] = registered.Format(time.RFC3339)
	}
	out["TargetHealth"] = map[string]any{"State": "AVAILABLE"}
	return out
}

func proxyTargetGroupMatches(want, stored, proxyDefault string) bool {
	if want == "" || want == "default" {
		return stored == "" || stored == "default" || stored == proxyDefault
	}
	return want == stored || want == proxyDefault
}

func (h *Handler) resolveInstanceIdentifier(ctx context.Context, nameOrResourceID string) (string, error) {
	if inst, err := h.Store.GetInstance(ctx, nameOrResourceID); err == nil {
		return inst.Identifier, nil
	} else if !errors.Is(err, state.ErrRDSInstanceNotFound) {
		return "", err
	}
	instances, err := h.Store.ListInstances(ctx, nil)
	if err != nil {
		return "", err
	}
	for _, inst := range instances {
		if inst.ResourceID == nameOrResourceID {
			return inst.Identifier, nil
		}
	}
	return "", state.ErrRDSInstanceNotFound
}

func expandProxyTargets(targets []proxyTargetRequest, instanceIDs []string) []proxyTargetRequest {
	if len(targets) > 0 {
		return targets
	}
	out := make([]proxyTargetRequest, 0, len(instanceIDs))
	for _, id := range instanceIDs {
		if n := strings.TrimSpace(id); n != "" {
			out = append(out, proxyTargetRequest{DBInstanceIdentifier: n})
		}
	}
	return out
}

func proxyNamesFromJSON(raw json.RawMessage) []string {
	if len(bytes.TrimSpace(raw)) == 0 {
		return nil
	}
	var one string
	if err := json.Unmarshal(raw, &one); err == nil {
		if n := strings.TrimSpace(one); n != "" {
			return []string{n}
		}
		return nil
	}
	var many []string
	if err := json.Unmarshal(raw, &many); err == nil {
		out := make([]string, 0, len(many))
		for _, n := range many {
			if t := strings.TrimSpace(n); t != "" {
				out = append(out, t)
			}
		}
		return out
	}
	return nil
}

func dbProxyAlreadyExists(name string) awserrors.Fault {
	return awserrors.ServiceFault(
		"DBProxyAlreadyExistsFault",
		fmt.Sprintf("DB proxy %s already exists", name),
		http.StatusBadRequest,
		nil,
	)
}

func dbProxyNotFound(name string) awserrors.Fault {
	return awserrors.ServiceFault(
		"DBProxyNotFoundFault",
		fmt.Sprintf("DBProxy %s not found.", name),
		http.StatusNotFound,
		nil,
	)
}
