package cognito

import (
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

// ServeOperation dispatches Cognito IDP JSON operations.
func (h *Handler) ServeOperation(w http.ResponseWriter, op contracts.Operation, body []byte) bool {
	switch op.Name {
	case "CreateUserPool":
		h.createUserPool(w, op, body)
	case "DescribeUserPool":
		h.describeUserPool(w, op, body)
	case "ListUserPools":
		h.listUserPools(w, op, body)
	case "DeleteUserPool":
		h.deleteUserPool(w, op, body)
	case "UpdateUserPool":
		h.updateUserPool(w, op, body)
	case "CreateUserPoolClient":
		h.createUserPoolClient(w, op, body)
	case "DescribeUserPoolClient":
		h.describeUserPoolClient(w, op, body)
	case "ListUserPoolClients":
		h.listUserPoolClients(w, op, body)
	case "DeleteUserPoolClient":
		h.deleteUserPoolClient(w, op, body)
	case "UpdateUserPoolClient":
		h.updateUserPoolClient(w, op, body)
	case "CreateGroup":
		h.createGroup(w, op, body)
	case "GetGroup":
		h.getGroup(w, op, body)
	case "ListGroups":
		h.listGroups(w, op, body)
	case "DeleteGroup":
		h.deleteGroup(w, op, body)
	case "CreateUserPoolDomain":
		h.createUserPoolDomain(w, op, body)
	case "DescribeUserPoolDomain":
		h.describeUserPoolDomain(w, op, body)
	case "DeleteUserPoolDomain":
		h.deleteUserPoolDomain(w, op, body)
	case "AdminCreateUser":
		h.adminCreateUser(w, op, body)
	case "AdminSetUserPassword":
		h.adminSetUserPassword(w, op, body)
	case "AdminConfirmSignUp":
		h.adminConfirmSignUp(w, op, body)
	case "AdminEnableUser":
		h.adminEnableUser(w, op, body)
	case "AdminDisableUser":
		h.adminDisableUser(w, op, body)
	case "AdminGetUser":
		h.adminGetUser(w, op, body)
	case "ListUsers":
		h.listUsers(w, op, body)
	case "AdminInitiateAuth":
		h.adminInitiateAuth(w, op, body)
	case "InitiateAuth":
		h.initiateAuth(w, op, body)
	case "RespondToAuthChallenge":
		h.respondToAuthChallenge(w, op, body)
	case "SignUp":
		h.signUp(w, op, body)
	case "ConfirmSignUp":
		h.confirmSignUp(w, op, body)
	case "ForgotPassword":
		h.forgotPassword(w, op, body)
	case "ConfirmForgotPassword":
		h.confirmForgotPassword(w, op, body)
	case "ChangePassword":
		h.changePassword(w, op, body)
	case "SetUserPoolMfaConfig":
		h.setUserPoolMfaConfig(w, op, body)
	case "GetUserPoolMfaConfig":
		h.getUserPoolMfaConfig(w, op, body)
	case "TagResource":
		h.tagResource(w, op, body)
	case "UntagResource":
		h.untagResource(w, op, body)
	case "ListTagsForResource":
		h.listTagsForResource(w, op, body)
	case "AddCustomAttributes":
		h.addCustomAttributes(w, op, body)
	default:
		writeServiceError(w, op.Protocol, awserrors.Validation("Unsupported operation: "+op.Name))
	}
	return true
}

func (h *Handler) createUserPool(w http.ResponseWriter, op contracts.Operation, body []byte) {
	var req map[string]any
	if err := json.Unmarshal(body, &req); err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("invalid request body"))
		return
	}
	name, _ := req["PoolName"].(string)
	name = strings.TrimSpace(name)
	if name == "" {
		writeServiceError(w, op.Protocol, awserrors.Validation("PoolName is required"))
		return
	}
	id, err := poolID(h.Region)
	if err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to generate pool id"))
		return
	}
	jwks, pem, err := generatePoolKeys("simulith-1")
	if err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to generate signing keys"))
		return
	}
	cfg := cloneMap(req)
	delete(cfg, "PoolName")
	tagsJSON := "{}"
	if rawTags, ok := cfg["UserPoolTags"].(map[string]any); ok {
		tagsJSON = tagsMapJSON(tagsFromAnyMap(rawTags))
		delete(cfg, "UserPoolTags")
	}
	cfgJSON, _ := json.Marshal(cfg)
	now := time.Now().UTC()
	stored := state.StoredCognitoUserPool{
		ID:            id,
		Name:          name,
		ARN:           poolARN(h.Region, h.AccountID, id),
		ConfigJSON:    string(cfgJSON),
		JWKSJSON:      jwks,
		PrivateKeyPEM: pem,
		TagsJSON:      tagsJSON,
		CreatedAt:     now.Format(time.RFC3339),
	}
	if err := h.Store.CreateUserPool(context.Background(), stored); err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to store user pool"))
		return
	}
	writeJSON(w, op.Protocol, map[string]any{
		"UserPool": h.userPoolView(stored),
	})
}

func (h *Handler) describeUserPool(w http.ResponseWriter, op contracts.Operation, body []byte) {
	var req struct {
		UserPoolId string `json:"UserPoolId"`
	}
	if err := json.Unmarshal(body, &req); err != nil || strings.TrimSpace(req.UserPoolId) == "" {
		writeServiceError(w, op.Protocol, awserrors.Validation("UserPoolId is required"))
		return
	}
	pool, err := h.Store.GetUserPool(context.Background(), req.UserPoolId)
	if err != nil {
		if errors.Is(err, state.ErrCognitoPoolNotFound) {
			writeServiceError(w, op.Protocol, resourceNotFound("User pool "+req.UserPoolId+" does not exist."))
			return
		}
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to load user pool"))
		return
	}
	writeJSON(w, op.Protocol, map[string]any{"UserPool": h.userPoolView(*pool)})
}

func (h *Handler) listUserPools(w http.ResponseWriter, op contracts.Operation, _ []byte) {
	pools, err := h.Store.ListUserPools(context.Background())
	if err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to list user pools"))
		return
	}
	out := make([]map[string]any, 0, len(pools))
	for _, p := range pools {
		out = append(out, map[string]any{
			"Id":           p.ID,
			"Name":         p.Name,
			"CreationDate": parseTime(p.CreatedAt),
		})
	}
	writeJSON(w, op.Protocol, map[string]any{"UserPools": out})
}

func (h *Handler) deleteUserPool(w http.ResponseWriter, op contracts.Operation, body []byte) {
	var req struct {
		UserPoolId string `json:"UserPoolId"`
	}
	if err := json.Unmarshal(body, &req); err != nil || strings.TrimSpace(req.UserPoolId) == "" {
		writeServiceError(w, op.Protocol, awserrors.Validation("UserPoolId is required"))
		return
	}
	ok, err := h.Store.DeleteUserPool(context.Background(), req.UserPoolId)
	if err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to delete user pool"))
		return
	}
	if !ok {
		writeServiceError(w, op.Protocol, resourceNotFound("User pool "+req.UserPoolId+" does not exist."))
		return
	}
	writeJSON(w, op.Protocol, map[string]any{})
}

func (h *Handler) updateUserPool(w http.ResponseWriter, op contracts.Operation, body []byte) {
	var req map[string]any
	if err := json.Unmarshal(body, &req); err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("invalid request body"))
		return
	}
	id, _ := req["UserPoolId"].(string)
	id = strings.TrimSpace(id)
	if id == "" {
		writeServiceError(w, op.Protocol, awserrors.Validation("UserPoolId is required"))
		return
	}
	pool, err := h.Store.GetUserPool(context.Background(), id)
	if err != nil {
		if errors.Is(err, state.ErrCognitoPoolNotFound) {
			writeServiceError(w, op.Protocol, resourceNotFound("User pool "+id+" does not exist."))
			return
		}
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to load user pool"))
		return
	}
	cfg := map[string]any{}
	_ = json.Unmarshal([]byte(pool.ConfigJSON), &cfg)
	for k, v := range req {
		if k == "UserPoolId" {
			continue
		}
		cfg[k] = v
	}
	cfgJSON, _ := json.Marshal(cfg)
	if err := h.Store.UpdateUserPoolConfig(context.Background(), id, string(cfgJSON)); err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to update user pool"))
		return
	}
	writeJSON(w, op.Protocol, map[string]any{})
}

var mfaConfigKeys = []string{
	"MfaConfiguration",
	"SoftwareTokenMfaConfiguration",
	"SmsMfaConfiguration",
	"EmailMfaConfiguration",
	"WebAuthnConfiguration",
}

func (h *Handler) setUserPoolMfaConfig(w http.ResponseWriter, op contracts.Operation, body []byte) {
	var req map[string]any
	if err := json.Unmarshal(body, &req); err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("invalid request body"))
		return
	}
	id, _ := req["UserPoolId"].(string)
	id = strings.TrimSpace(id)
	if id == "" {
		writeServiceError(w, op.Protocol, awserrors.Validation("UserPoolId is required"))
		return
	}
	pool, err := h.Store.GetUserPool(context.Background(), id)
	if err != nil {
		if errors.Is(err, state.ErrCognitoPoolNotFound) {
			writeServiceError(w, op.Protocol, resourceNotFound("User pool "+id+" does not exist."))
			return
		}
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to load user pool"))
		return
	}
	cfg := map[string]any{}
	_ = json.Unmarshal([]byte(pool.ConfigJSON), &cfg)
	for _, k := range mfaConfigKeys {
		if v, ok := req[k]; ok {
			cfg[k] = v
		}
	}
	cfgJSON, _ := json.Marshal(cfg)
	if err := h.Store.UpdateUserPoolConfig(context.Background(), id, string(cfgJSON)); err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to update user pool MFA config"))
		return
	}
	writeJSON(w, op.Protocol, mfaConfigView(string(cfgJSON)))
}

func (h *Handler) getUserPoolMfaConfig(w http.ResponseWriter, op contracts.Operation, body []byte) {
	var req struct {
		UserPoolId string `json:"UserPoolId"`
	}
	if err := json.Unmarshal(body, &req); err != nil || strings.TrimSpace(req.UserPoolId) == "" {
		writeServiceError(w, op.Protocol, awserrors.Validation("UserPoolId is required"))
		return
	}
	pool, err := h.Store.GetUserPool(context.Background(), req.UserPoolId)
	if err != nil {
		if errors.Is(err, state.ErrCognitoPoolNotFound) {
			writeServiceError(w, op.Protocol, resourceNotFound("User pool "+req.UserPoolId+" does not exist."))
			return
		}
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to load user pool"))
		return
	}
	writeJSON(w, op.Protocol, mfaConfigView(pool.ConfigJSON))
}

func mfaConfigView(configJSON string) map[string]any {
	view := map[string]any{
		"MfaConfiguration": "OFF",
	}
	cfg := map[string]any{}
	if err := json.Unmarshal([]byte(configJSON), &cfg); err != nil {
		return view
	}
	for _, k := range mfaConfigKeys {
		if v, ok := cfg[k]; ok && v != nil {
			view[k] = v
		}
	}
	return view
}

func (h *Handler) createUserPoolClient(w http.ResponseWriter, op contracts.Operation, body []byte) {
	var req map[string]any
	if err := json.Unmarshal(body, &req); err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("invalid request body"))
		return
	}
	poolID, _ := req["UserPoolId"].(string)
	clientName, _ := req["ClientName"].(string)
	poolID = strings.TrimSpace(poolID)
	clientName = strings.TrimSpace(clientName)
	if poolID == "" || clientName == "" {
		writeServiceError(w, op.Protocol, awserrors.Validation("UserPoolId and ClientName are required"))
		return
	}
	if _, err := h.Store.GetUserPool(context.Background(), poolID); err != nil {
		if errors.Is(err, state.ErrCognitoPoolNotFound) {
			writeServiceError(w, op.Protocol, resourceNotFound("User pool "+poolID+" does not exist."))
			return
		}
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to load user pool"))
		return
	}
	cid, err := clientID()
	if err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to generate client id"))
		return
	}
	cfg := cloneMap(req)
	delete(cfg, "UserPoolId")
	delete(cfg, "ClientName")
	cfgJSON, _ := json.Marshal(cfg)
	now := time.Now().UTC().Format(time.RFC3339)
	stored := state.StoredCognitoUserPoolClient{
		ClientID:   cid,
		UserPoolID: poolID,
		ClientName: clientName,
		ConfigJSON: string(cfgJSON),
		CreatedAt:  now,
	}
	if err := h.Store.CreateUserPoolClient(context.Background(), stored); err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to store user pool client"))
		return
	}
	writeJSON(w, op.Protocol, map[string]any{
		"UserPoolClient": h.clientView(stored),
	})
}

func (h *Handler) updateUserPoolClient(w http.ResponseWriter, op contracts.Operation, body []byte) {
	var req map[string]any
	if err := json.Unmarshal(body, &req); err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("invalid request body"))
		return
	}
	poolID, _ := req["UserPoolId"].(string)
	clientID, _ := req["ClientId"].(string)
	poolID = strings.TrimSpace(poolID)
	clientID = strings.TrimSpace(clientID)
	if poolID == "" || clientID == "" {
		writeServiceError(w, op.Protocol, awserrors.Validation("UserPoolId and ClientId are required"))
		return
	}
	c, err := h.Store.GetUserPoolClient(context.Background(), poolID, clientID)
	if err != nil {
		if errors.Is(err, state.ErrCognitoClientNotFound) {
			writeServiceError(w, op.Protocol, resourceNotFound("User pool client "+clientID+" does not exist."))
			return
		}
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to load user pool client"))
		return
	}
	cfg := map[string]any{}
	_ = json.Unmarshal([]byte(c.ConfigJSON), &cfg)
	for k, v := range req {
		switch k {
		case "UserPoolId", "ClientId":
			continue
		case "ClientName":
			if name, ok := v.(string); ok && strings.TrimSpace(name) != "" {
				c.ClientName = strings.TrimSpace(name)
			}
		default:
			cfg[k] = v
		}
	}
	cfgJSON, _ := json.Marshal(cfg)
	c.ConfigJSON = string(cfgJSON)
	if err := h.Store.UpdateUserPoolClient(context.Background(), *c); err != nil {
		if errors.Is(err, state.ErrCognitoClientNotFound) {
			writeServiceError(w, op.Protocol, resourceNotFound("User pool client "+clientID+" does not exist."))
			return
		}
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to update user pool client"))
		return
	}
	writeJSON(w, op.Protocol, map[string]any{
		"UserPoolClient": h.clientView(*c),
	})
}

func (h *Handler) describeUserPoolClient(w http.ResponseWriter, op contracts.Operation, body []byte) {
	var req struct {
		UserPoolId string `json:"UserPoolId"`
		ClientId   string `json:"ClientId"`
	}
	if err := json.Unmarshal(body, &req); err != nil || req.UserPoolId == "" || req.ClientId == "" {
		writeServiceError(w, op.Protocol, awserrors.Validation("UserPoolId and ClientId are required"))
		return
	}
	c, err := h.Store.GetUserPoolClient(context.Background(), req.UserPoolId, req.ClientId)
	if err != nil {
		if errors.Is(err, state.ErrCognitoClientNotFound) {
			writeServiceError(w, op.Protocol, resourceNotFound("User pool client "+req.ClientId+" does not exist."))
			return
		}
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to load user pool client"))
		return
	}
	writeJSON(w, op.Protocol, map[string]any{"UserPoolClient": h.clientView(*c)})
}

func (h *Handler) listUserPoolClients(w http.ResponseWriter, op contracts.Operation, body []byte) {
	var req struct {
		UserPoolId string `json:"UserPoolId"`
	}
	if err := json.Unmarshal(body, &req); err != nil || req.UserPoolId == "" {
		writeServiceError(w, op.Protocol, awserrors.Validation("UserPoolId is required"))
		return
	}
	clients, err := h.Store.ListUserPoolClients(context.Background(), req.UserPoolId)
	if err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to list clients"))
		return
	}
	out := make([]map[string]any, 0, len(clients))
	for _, c := range clients {
		out = append(out, map[string]any{
			"ClientId":   c.ClientID,
			"ClientName": c.ClientName,
			"UserPoolId": c.UserPoolID,
		})
	}
	writeJSON(w, op.Protocol, map[string]any{"UserPoolClients": out})
}

func (h *Handler) deleteUserPoolClient(w http.ResponseWriter, op contracts.Operation, body []byte) {
	var req struct {
		UserPoolId string `json:"UserPoolId"`
		ClientId   string `json:"ClientId"`
	}
	if err := json.Unmarshal(body, &req); err != nil || req.UserPoolId == "" || req.ClientId == "" {
		writeServiceError(w, op.Protocol, awserrors.Validation("UserPoolId and ClientId are required"))
		return
	}
	ok, err := h.Store.DeleteUserPoolClient(context.Background(), req.UserPoolId, req.ClientId)
	if err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to delete client"))
		return
	}
	if !ok {
		writeServiceError(w, op.Protocol, resourceNotFound("User pool client "+req.ClientId+" does not exist."))
		return
	}
	writeJSON(w, op.Protocol, map[string]any{})
}

func (h *Handler) createGroup(w http.ResponseWriter, op contracts.Operation, body []byte) {
	var req struct {
		UserPoolId  string `json:"UserPoolId"`
		GroupName   string `json:"GroupName"`
		Description string `json:"Description"`
		Precedence  *int64 `json:"Precedence"`
	}
	if err := json.Unmarshal(body, &req); err != nil || req.UserPoolId == "" || req.GroupName == "" {
		writeServiceError(w, op.Protocol, awserrors.Validation("UserPoolId and GroupName are required"))
		return
	}
	if _, err := h.Store.GetUserPool(context.Background(), req.UserPoolId); err != nil {
		if errors.Is(err, state.ErrCognitoPoolNotFound) {
			writeServiceError(w, op.Protocol, resourceNotFound("User pool "+req.UserPoolId+" does not exist."))
			return
		}
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to load user pool"))
		return
	}
	now := time.Now().UTC().Format(time.RFC3339)
	g := state.StoredCognitoGroup{
		UserPoolID:  req.UserPoolId,
		GroupName:   req.GroupName,
		Description: req.Description,
		Precedence:  req.Precedence,
		CreatedAt:   now,
	}
	if err := h.Store.CreateGroup(context.Background(), g); err != nil {
		if strings.Contains(err.Error(), "UNIQUE") {
			writeServiceError(w, op.Protocol, awserrors.ServiceFault(
				"GroupExistsException",
				fmt.Sprintf("Group already exists: %s", req.GroupName),
				http.StatusBadRequest,
				nil,
			))
			return
		}
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to create group"))
		return
	}
	writeJSON(w, op.Protocol, map[string]any{"Group": groupView(g)})
}

func (h *Handler) getGroup(w http.ResponseWriter, op contracts.Operation, body []byte) {
	var req struct {
		UserPoolId string `json:"UserPoolId"`
		GroupName  string `json:"GroupName"`
	}
	if err := json.Unmarshal(body, &req); err != nil || req.UserPoolId == "" || req.GroupName == "" {
		writeServiceError(w, op.Protocol, awserrors.Validation("UserPoolId and GroupName are required"))
		return
	}
	g, err := h.Store.GetGroup(context.Background(), req.UserPoolId, req.GroupName)
	if err != nil {
		if errors.Is(err, state.ErrCognitoGroupNotFound) {
			writeServiceError(w, op.Protocol, resourceNotFound("Group "+req.GroupName+" not found."))
			return
		}
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to load group"))
		return
	}
	writeJSON(w, op.Protocol, map[string]any{"Group": groupView(*g)})
}

func (h *Handler) listGroups(w http.ResponseWriter, op contracts.Operation, body []byte) {
	var req struct {
		UserPoolId string `json:"UserPoolId"`
	}
	if err := json.Unmarshal(body, &req); err != nil || req.UserPoolId == "" {
		writeServiceError(w, op.Protocol, awserrors.Validation("UserPoolId is required"))
		return
	}
	groups, err := h.Store.ListGroups(context.Background(), req.UserPoolId)
	if err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to list groups"))
		return
	}
	out := make([]map[string]any, 0, len(groups))
	for _, g := range groups {
		out = append(out, groupView(g))
	}
	writeJSON(w, op.Protocol, map[string]any{"Groups": out})
}

func (h *Handler) deleteGroup(w http.ResponseWriter, op contracts.Operation, body []byte) {
	var req struct {
		UserPoolId string `json:"UserPoolId"`
		GroupName  string `json:"GroupName"`
	}
	if err := json.Unmarshal(body, &req); err != nil || req.UserPoolId == "" || req.GroupName == "" {
		writeServiceError(w, op.Protocol, awserrors.Validation("UserPoolId and GroupName are required"))
		return
	}
	ok, err := h.Store.DeleteGroup(context.Background(), req.UserPoolId, req.GroupName)
	if err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to delete group"))
		return
	}
	if !ok {
		writeServiceError(w, op.Protocol, resourceNotFound("Group "+req.GroupName+" not found."))
		return
	}
	writeJSON(w, op.Protocol, map[string]any{})
}

func (h *Handler) createUserPoolDomain(w http.ResponseWriter, op contracts.Operation, body []byte) {
	var req struct {
		Domain     string `json:"Domain"`
		UserPoolId string `json:"UserPoolId"`
	}
	if err := json.Unmarshal(body, &req); err != nil || req.Domain == "" || req.UserPoolId == "" {
		writeServiceError(w, op.Protocol, awserrors.Validation("Domain and UserPoolId are required"))
		return
	}
	if _, err := h.Store.GetUserPool(context.Background(), req.UserPoolId); err != nil {
		if errors.Is(err, state.ErrCognitoPoolNotFound) {
			writeServiceError(w, op.Protocol, resourceNotFound("User pool "+req.UserPoolId+" does not exist."))
			return
		}
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to load user pool"))
		return
	}
	d := state.StoredCognitoDomain{
		Domain:     req.Domain,
		UserPoolID: req.UserPoolId,
		CreatedAt:  time.Now().UTC().Format(time.RFC3339),
	}
	if err := h.Store.CreateUserPoolDomain(context.Background(), d); err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to create domain"))
		return
	}
	writeJSON(w, op.Protocol, map[string]any{
		"Domain":           req.Domain,
		"CloudFrontDomain": "localhost",
	})
}

func (h *Handler) describeUserPoolDomain(w http.ResponseWriter, op contracts.Operation, body []byte) {
	var req struct {
		Domain string `json:"Domain"`
	}
	if err := json.Unmarshal(body, &req); err != nil || req.Domain == "" {
		writeServiceError(w, op.Protocol, awserrors.Validation("Domain is required"))
		return
	}
	d, err := h.Store.GetUserPoolDomain(context.Background(), req.Domain)
	if err != nil {
		if errors.Is(err, state.ErrCognitoDomainNotFound) {
			writeServiceError(w, op.Protocol, resourceNotFound("Domain "+req.Domain+" not found."))
			return
		}
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to load domain"))
		return
	}
	writeJSON(w, op.Protocol, map[string]any{
		"DomainDescription": map[string]any{
			"Domain":     d.Domain,
			"UserPoolId": d.UserPoolID,
			"Status":     "ACTIVE",
		},
	})
}

func (h *Handler) deleteUserPoolDomain(w http.ResponseWriter, op contracts.Operation, body []byte) {
	var req struct {
		Domain     string `json:"Domain"`
		UserPoolId string `json:"UserPoolId"`
	}
	if err := json.Unmarshal(body, &req); err != nil || req.Domain == "" {
		writeServiceError(w, op.Protocol, awserrors.Validation("Domain is required"))
		return
	}
	ok, err := h.Store.DeleteUserPoolDomain(context.Background(), req.Domain)
	if err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to delete domain"))
		return
	}
	if !ok {
		writeServiceError(w, op.Protocol, resourceNotFound("Domain "+req.Domain+" not found."))
		return
	}
	writeJSON(w, op.Protocol, map[string]any{})
}

func (h *Handler) serveJWKS(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimSuffix(r.URL.Path, "/")
	const suffix = "/.well-known/jwks.json"
	if !strings.HasSuffix(path, suffix) {
		http.NotFound(w, r)
		return
	}
	poolID := strings.TrimPrefix(strings.TrimSuffix(path, suffix), "/")
	if poolID == "" || strings.Contains(poolID, "/") {
		http.NotFound(w, r)
		return
	}
	pool, err := h.Store.GetUserPool(context.Background(), poolID)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(pool.JWKSJSON))
}

func (h *Handler) addCustomAttributes(w http.ResponseWriter, op contracts.Operation, body []byte) {
	var req struct {
		UserPoolId       string           `json:"UserPoolId"`
		CustomAttributes []map[string]any `json:"CustomAttributes"`
	}
	if err := json.Unmarshal(body, &req); err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("invalid request body"))
		return
	}
	id := strings.TrimSpace(req.UserPoolId)
	if id == "" {
		writeServiceError(w, op.Protocol, awserrors.Validation("UserPoolId is required"))
		return
	}
	if len(req.CustomAttributes) == 0 {
		writeServiceError(w, op.Protocol, awserrors.Validation("CustomAttributes is required"))
		return
	}
	pool, err := h.Store.GetUserPool(context.Background(), id)
	if err != nil {
		if errors.Is(err, state.ErrCognitoPoolNotFound) {
			writeServiceError(w, op.Protocol, resourceNotFound("User pool "+id+" does not exist."))
			return
		}
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to load user pool"))
		return
	}
	cfg := map[string]any{}
	_ = json.Unmarshal([]byte(pool.ConfigJSON), &cfg)
	mergeCustomAttributesIntoConfig(cfg, req.CustomAttributes)
	cfgJSON, _ := json.Marshal(cfg)
	if err := h.Store.UpdateUserPoolConfig(context.Background(), id, string(cfgJSON)); err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to update user pool schema"))
		return
	}
	writeJSON(w, op.Protocol, map[string]any{})
}

func (h *Handler) userPoolView(p state.StoredCognitoUserPool) map[string]any {
	view := map[string]any{
		"Id":               p.ID,
		"Name":             p.Name,
		"Arn":              p.ARN,
		"CreationDate":     parseTime(p.CreatedAt),
		"LastModifiedDate": parseTime(p.CreatedAt),
	}
	var cfg map[string]any
	if err := json.Unmarshal([]byte(p.ConfigJSON), &cfg); err == nil {
		for k, v := range cfg {
			if _, exists := view[k]; !exists {
				view[k] = v
			}
		}
		applySchemaAttributesToView(view, cfg)
	}
	return view
}

func (h *Handler) clientView(c state.StoredCognitoUserPoolClient) map[string]any {
	view := map[string]any{
		"ClientId":         c.ClientID,
		"ClientName":       c.ClientName,
		"UserPoolId":       c.UserPoolID,
		"CreationDate":     parseTime(c.CreatedAt),
		"LastModifiedDate": parseTime(c.CreatedAt),
	}
	var cfg map[string]any
	if err := json.Unmarshal([]byte(c.ConfigJSON), &cfg); err == nil {
		for k, v := range cfg {
			if _, exists := view[k]; !exists {
				view[k] = v
			}
		}
	}
	normalizeClientView(view)
	return view
}

// normalizeClientView fills AWS-default bool fields omitted from stored config so Terraform
// refresh matches prod (e.g. allowed_oauth_flows_user_pool_client=false for non-OAuth SPA clients).
func normalizeClientView(view map[string]any) {
	if v, ok := view["AllowedOAuthFlowsUserPoolClient"]; !ok || v == nil {
		view["AllowedOAuthFlowsUserPoolClient"] = false
	}
}

func groupView(g state.StoredCognitoGroup) map[string]any {
	view := map[string]any{
		"GroupName":        g.GroupName,
		"UserPoolId":       g.UserPoolID,
		"Description":      g.Description,
		"CreationDate":     parseTime(g.CreatedAt),
		"LastModifiedDate": parseTime(g.CreatedAt),
	}
	if g.Precedence != nil {
		view["Precedence"] = *g.Precedence
	}
	return view
}

func cloneMap(in map[string]any) map[string]any {
	out := make(map[string]any, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}

func parseTime(s string) float64 {
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		return float64(time.Now().UTC().Unix())
	}
	return float64(t.Unix())
}

func resourceNotFound(msg string) awserrors.Fault {
	return awserrors.ServiceFault("ResourceNotFoundException", msg, http.StatusBadRequest, nil)
}

func writeJSON(w http.ResponseWriter, protocol contracts.JSONProtocol, payload any) {
	data, err := json.Marshal(payload)
	if err != nil {
		http.Error(w, "failed to encode response", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", protocol.MediaType())
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

func writeServiceError(w http.ResponseWriter, protocol contracts.JSONProtocol, fault awserrors.Fault) {
	awserrors.Write(w, protocol, serviceNS, fault)
}
