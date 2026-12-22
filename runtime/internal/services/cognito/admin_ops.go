package cognito

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/simulith/simulith/runtime/internal/contracts"
	"github.com/simulith/simulith/runtime/internal/protocol/awserrors"
	"github.com/simulith/simulith/runtime/internal/state"
)

func (h *Handler) adminCreateUser(w http.ResponseWriter, op contracts.Operation, body []byte) {
	var req struct {
		UserPoolId        string              `json:"UserPoolId"`
		Username          string              `json:"Username"`
		TemporaryPassword string              `json:"TemporaryPassword"`
		MessageAction     string              `json:"MessageAction"`
		UserAttributes    []map[string]string `json:"UserAttributes"`
	}
	if err := json.Unmarshal(body, &req); err != nil || req.UserPoolId == "" || req.Username == "" {
		writeServiceError(w, op.Protocol, awserrors.Validation("UserPoolId and Username are required"))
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
	attrs := req.UserAttributes
	if attrs == nil {
		attrs = []map[string]string{}
	}
	attrsJSON, _ := json.Marshal(attrs)
	now := time.Now().UTC().Format(time.RFC3339)
	status := "FORCE_CHANGE_PASSWORD"
	if strings.EqualFold(req.MessageAction, "SUPPRESS") && req.TemporaryPassword == "" {
		status = "FORCE_CHANGE_PASSWORD"
	}
	user := state.StoredCognitoUser{
		UserPoolID:     req.UserPoolId,
		Username:       req.Username,
		Sub:            uuid.NewString(),
		Enabled:        true,
		UserStatus:     status,
		Password:       req.TemporaryPassword,
		AttributesJSON: string(attrsJSON),
		CreatedAt:      now,
		UpdatedAt:      now,
	}
	ctx := context.Background()
	if fault, err := h.runPreSignUpAdminCreateUser(ctx, pool, "", req.Username, attrs, &user); fault.ShapeName != "" {
		writeServiceError(w, op.Protocol, fault)
		return
	} else if err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("PreSignUp trigger failed"))
		return
	}
	if err := h.Store.CreateUser(ctx, user); err != nil {
		if errors.Is(err, state.ErrCognitoUserExists) {
			writeServiceError(w, op.Protocol, awserrors.ServiceFault("UsernameExistsException", "User account already exists", 400, nil))
			return
		}
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to create user"))
		return
	}
	if user.UserStatus == "CONFIRMED" {
		if fault, err := h.runPostConfirmationForUser(ctx, pool, "", "PostConfirmation_ConfirmSignUp", &user); fault.ShapeName != "" {
			writeServiceError(w, op.Protocol, fault)
			return
		} else if err != nil {
			writeServiceError(w, op.Protocol, awserrors.Validation("PostConfirmation trigger failed"))
			return
		}
	}
	writeJSON(w, op.Protocol, map[string]any{"User": userView(user)})
}

func (h *Handler) adminSetUserPassword(w http.ResponseWriter, op contracts.Operation, body []byte) {
	var req struct {
		UserPoolId string `json:"UserPoolId"`
		Username   string `json:"Username"`
		Password   string `json:"Password"`
		Permanent  bool   `json:"Permanent"`
	}
	if err := json.Unmarshal(body, &req); err != nil || req.UserPoolId == "" || req.Username == "" || req.Password == "" {
		writeServiceError(w, op.Protocol, awserrors.Validation("UserPoolId, Username and Password are required"))
		return
	}
	user, err := h.Store.GetUser(context.Background(), req.UserPoolId, req.Username)
	if err != nil {
		if errors.Is(err, state.ErrCognitoUserNotFound) {
			writeServiceError(w, op.Protocol, resourceNotFound("User does not exist."))
			return
		}
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to load user"))
		return
	}
	pool, err := h.Store.GetUserPool(context.Background(), req.UserPoolId)
	if err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to load user pool"))
		return
	}
	wasConfirmed := user.UserStatus == "CONFIRMED"
	user.Password = req.Password
	if req.Permanent {
		user.UserStatus = "CONFIRMED"
	} else {
		user.UserStatus = "FORCE_CHANGE_PASSWORD"
	}
	user.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
	ctx := context.Background()
	if err := h.Store.UpdateUser(ctx, *user); err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to update user"))
		return
	}
	if !wasConfirmed && user.UserStatus == "CONFIRMED" {
		if fault, err := h.runPostConfirmationForUser(ctx, pool, "", "PostConfirmation_ConfirmSignUp", user); fault.ShapeName != "" {
			writeServiceError(w, op.Protocol, fault)
			return
		} else if err != nil {
			writeServiceError(w, op.Protocol, awserrors.Validation("PostConfirmation trigger failed"))
			return
		}
	}
	writeJSON(w, op.Protocol, map[string]any{})
}

func (h *Handler) adminConfirmSignUp(w http.ResponseWriter, op contracts.Operation, body []byte) {
	var req struct {
		UserPoolId string `json:"UserPoolId"`
		Username   string `json:"Username"`
	}
	if err := json.Unmarshal(body, &req); err != nil || req.UserPoolId == "" || req.Username == "" {
		writeServiceError(w, op.Protocol, awserrors.Validation("UserPoolId and Username are required"))
		return
	}
	user, err := h.Store.GetUser(context.Background(), req.UserPoolId, req.Username)
	if err != nil {
		if errors.Is(err, state.ErrCognitoUserNotFound) {
			writeServiceError(w, op.Protocol, resourceNotFound("User does not exist."))
			return
		}
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to load user"))
		return
	}
	pool, err := h.Store.GetUserPool(context.Background(), req.UserPoolId)
	if err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to load user pool"))
		return
	}
	user.UserStatus = "CONFIRMED"
	user.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
	ctx := context.Background()
	if err := h.Store.UpdateUser(ctx, *user); err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to confirm user"))
		return
	}
	if fault, err := h.runPostConfirmationForUser(ctx, pool, "", "PostConfirmation_ConfirmSignUp", user); fault.ShapeName != "" {
		writeServiceError(w, op.Protocol, fault)
		return
	} else if err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("PostConfirmation trigger failed"))
		return
	}
	writeJSON(w, op.Protocol, map[string]any{})
}

func (h *Handler) adminEnableUser(w http.ResponseWriter, op contracts.Operation, body []byte) {
	h.setUserEnabled(w, op, body, true)
}

func (h *Handler) adminDisableUser(w http.ResponseWriter, op contracts.Operation, body []byte) {
	h.setUserEnabled(w, op, body, false)
}

func (h *Handler) setUserEnabled(w http.ResponseWriter, op contracts.Operation, body []byte, enabled bool) {
	var req struct {
		UserPoolId string `json:"UserPoolId"`
		Username   string `json:"Username"`
	}
	if err := json.Unmarshal(body, &req); err != nil || req.UserPoolId == "" || req.Username == "" {
		writeServiceError(w, op.Protocol, awserrors.Validation("UserPoolId and Username are required"))
		return
	}
	user, err := h.Store.GetUser(context.Background(), req.UserPoolId, req.Username)
	if err != nil {
		if errors.Is(err, state.ErrCognitoUserNotFound) {
			writeServiceError(w, op.Protocol, resourceNotFound("User does not exist."))
			return
		}
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to load user"))
		return
	}
	user.Enabled = enabled
	user.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
	if err := h.Store.UpdateUser(context.Background(), *user); err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to update user"))
		return
	}
	writeJSON(w, op.Protocol, map[string]any{})
}

func (h *Handler) adminGetUser(w http.ResponseWriter, op contracts.Operation, body []byte) {
	var req struct {
		UserPoolId string `json:"UserPoolId"`
		Username   string `json:"Username"`
	}
	if err := json.Unmarshal(body, &req); err != nil || req.UserPoolId == "" || req.Username == "" {
		writeServiceError(w, op.Protocol, awserrors.Validation("UserPoolId and Username are required"))
		return
	}
	user, err := h.Store.GetUser(context.Background(), req.UserPoolId, req.Username)
	if err != nil {
		if errors.Is(err, state.ErrCognitoUserNotFound) {
			writeServiceError(w, op.Protocol, resourceNotFound("User does not exist."))
			return
		}
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to load user"))
		return
	}
	writeJSON(w, op.Protocol, adminUserView(*user))
}

func (h *Handler) adminInitiateAuth(w http.ResponseWriter, op contracts.Operation, body []byte) {
	var req struct {
		UserPoolId     string            `json:"UserPoolId"`
		ClientId       string            `json:"ClientId"`
		AuthFlow       string            `json:"AuthFlow"`
		AuthParameters map[string]string `json:"AuthParameters"`
	}
	if err := json.Unmarshal(body, &req); err != nil || req.UserPoolId == "" || req.ClientId == "" {
		writeServiceError(w, op.Protocol, awserrors.Validation("UserPoolId and ClientId are required"))
		return
	}
	flow := strings.ToUpper(req.AuthFlow)
	if flow != "" && flow != "ADMIN_USER_PASSWORD_AUTH" && flow != "ADMIN_NO_SRP_AUTH" {
		writeServiceError(w, op.Protocol, awserrors.Validation("Unsupported AuthFlow: "+req.AuthFlow))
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
	if _, err := h.Store.GetUserPoolClient(context.Background(), req.UserPoolId, req.ClientId); err != nil {
		if errors.Is(err, state.ErrCognitoClientNotFound) {
			writeServiceError(w, op.Protocol, resourceNotFound("User pool client "+req.ClientId+" does not exist."))
			return
		}
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to load client"))
		return
	}
	username := req.AuthParameters["USERNAME"]
	password := req.AuthParameters["PASSWORD"]
	if username == "" || password == "" {
		writeServiceError(w, op.Protocol, awserrors.Validation("AuthParameters USERNAME and PASSWORD are required"))
		return
	}
	user, err := h.Store.GetUser(context.Background(), req.UserPoolId, username)
	if err != nil {
		if errors.Is(err, state.ErrCognitoUserNotFound) {
			writeServiceError(w, op.Protocol, awserrors.ServiceFault("NotAuthorizedException", "Incorrect username or password.", 400, nil))
			return
		}
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to load user"))
		return
	}
	if !user.Enabled {
		writeServiceError(w, op.Protocol, awserrors.ServiceFault("NotAuthorizedException", "User is disabled.", 400, nil))
		return
	}
	if user.Password == "" || user.Password != password {
		writeServiceError(w, op.Protocol, awserrors.ServiceFault("NotAuthorizedException", "Incorrect username or password.", 400, nil))
		return
	}
	if user.UserStatus == "UNCONFIRMED" {
		writeServiceError(w, op.Protocol, awserrors.ServiceFault("UserNotConfirmedException", "User is not confirmed.", 400, nil))
		return
	}
	if user.UserStatus == "FORCE_CHANGE_PASSWORD" {
		writeServiceError(w, op.Protocol, awserrors.ServiceFault("PasswordResetRequiredException", "Password reset required for the user", 400, nil))
		return
	}
	var attrs []map[string]string
	_ = json.Unmarshal([]byte(user.AttributesJSON), &attrs)
	access, id, refresh, err := h.mintTokens(pool.ID, pool.PrivateKeyPEM, pool.JWKSJSON, req.ClientId, user.Username, user.Sub, attrs)
	if err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to mint tokens"))
		return
	}
	writeJSON(w, op.Protocol, map[string]any{
		"AuthenticationResult": map[string]any{
			"AccessToken":  access,
			"IdToken":      id,
			"RefreshToken": refresh,
			"ExpiresIn":    3600,
			"TokenType":    "Bearer",
		},
	})
}

func userAttributes(u state.StoredCognitoUser) []map[string]string {
	var attrs []map[string]string
	_ = json.Unmarshal([]byte(u.AttributesJSON), &attrs)
	if attrs == nil {
		attrs = []map[string]string{}
	}
	hasSub := false
	for _, a := range attrs {
		if a["Name"] == "sub" {
			hasSub = true
			break
		}
	}
	if !hasSub && u.Sub != "" {
		attrs = append(attrs, map[string]string{"Name": "sub", "Value": u.Sub})
	}
	return attrs
}

func userView(u state.StoredCognitoUser) map[string]any {
	attrs := userAttributes(u)
	out := make([]map[string]string, len(attrs))
	copy(out, attrs)
	return map[string]any{
		"Username":             u.Username,
		"Attributes":           out,
		"UserCreateDate":       parseTime(u.CreatedAt),
		"UserLastModifiedDate": parseTime(u.UpdatedAt),
		"Enabled":              u.Enabled,
		"UserStatus":           u.UserStatus,
	}
}

func adminUserView(u state.StoredCognitoUser) map[string]any {
	attrs := userAttributes(u)
	out := make([]map[string]string, len(attrs))
	copy(out, attrs)
	return map[string]any{
		"Username":             u.Username,
		"UserAttributes":       out,
		"UserCreateDate":       parseTime(u.CreatedAt),
		"UserLastModifiedDate": parseTime(u.UpdatedAt),
		"Enabled":              u.Enabled,
		"UserStatus":           u.UserStatus,
	}
}
