package cognito

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"sync"

	"github.com/google/uuid"
	"github.com/simulith/simulith/runtime/internal/contracts"
	"github.com/simulith/simulith/runtime/internal/protocol/awserrors"
	"github.com/simulith/simulith/runtime/internal/state"
)

type storedAuthSession struct {
	srpSession
	UserPoolID string
	ClientID   string
	Username   string
}

func (h *Handler) initiateAuth(w http.ResponseWriter, op contracts.Operation, body []byte) {
	var req struct {
		ClientId       string            `json:"ClientId"`
		AuthFlow       string            `json:"AuthFlow"`
		AuthParameters map[string]string `json:"AuthParameters"`
	}
	if err := json.Unmarshal(body, &req); err != nil || strings.TrimSpace(req.ClientId) == "" {
		writeServiceError(w, op.Protocol, awserrors.Validation("ClientId is required"))
		return
	}
	flow := strings.ToUpper(strings.TrimSpace(req.AuthFlow))
	switch flow {
	case "USER_SRP_AUTH", "USER_PASSWORD_AUTH", "REFRESH_TOKEN_AUTH":
	default:
		writeServiceError(w, op.Protocol, awserrors.Validation("Unsupported AuthFlow: "+req.AuthFlow))
		return
	}

	client, pool, fault := h.loadClientByID(req.ClientId)
	if fault != nil {
		writeServiceError(w, op.Protocol, *fault)
		return
	}

	switch flow {
	case "REFRESH_TOKEN_AUTH":
		writeServiceError(w, op.Protocol, awserrors.Validation("Unsupported AuthFlow: REFRESH_TOKEN_AUTH"))
		return
	case "USER_PASSWORD_AUTH":
		h.initiateAuthPassword(w, op, pool, client, req.AuthParameters)
		return
	case "USER_SRP_AUTH":
		h.initiateAuthSRP(w, op, pool, client, req.AuthParameters)
		return
	}
}

func (h *Handler) initiateAuthPassword(w http.ResponseWriter, op contracts.Operation, pool *state.StoredCognitoUserPool, client *state.StoredCognitoUserPoolClient, params map[string]string) {
	username := params["USERNAME"]
	password := params["PASSWORD"]
	if username == "" || password == "" {
		writeServiceError(w, op.Protocol, awserrors.Validation("AuthParameters USERNAME and PASSWORD are required"))
		return
	}
	if err := h.verifySecretHash(client, params, username); err != nil {
		writeServiceError(w, op.Protocol, *err)
		return
	}
	user, err := h.resolveUser(context.Background(), pool.ID, username)
	if err != nil {
		if errors.Is(err, state.ErrCognitoUserNotFound) {
			writeServiceError(w, op.Protocol, awserrors.ServiceFault("NotAuthorizedException", "Incorrect username or password.", 400, nil))
			return
		}
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to load user"))
		return
	}
	h.completePasswordAuth(w, op, pool, client.ClientID, user, password)
}

func (h *Handler) initiateAuthSRP(w http.ResponseWriter, op contracts.Operation, pool *state.StoredCognitoUserPool, client *state.StoredCognitoUserPoolClient, params map[string]string) {
	username := params["USERNAME"]
	srpA := params["SRP_A"]
	if username == "" || srpA == "" {
		writeServiceError(w, op.Protocol, awserrors.Validation("AuthParameters USERNAME and SRP_A are required"))
		return
	}
	if err := h.verifySecretHash(client, params, username); err != nil {
		writeServiceError(w, op.Protocol, *err)
		return
	}
	user, err := h.resolveUser(context.Background(), pool.ID, username)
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
	if user.UserStatus == "UNCONFIRMED" {
		writeServiceError(w, op.Protocol, awserrors.ServiceFault("UserNotConfirmedException", "User is not confirmed.", 400, nil))
		return
	}
	if user.Password == "" {
		writeServiceError(w, op.Protocol, awserrors.ServiceFault("NotAuthorizedException", "Incorrect username or password.", 400, nil))
		return
	}

	poolName, err := poolNameFromID(pool.ID)
	if err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("invalid user pool id"))
		return
	}
	userIDForSRP := user.Username
	challenge, session, err := newSRPChallenge(poolName, userIDForSRP, user.Password, srpA)
	if err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to start SRP auth"))
		return
	}

	sessionID := uuid.NewString()
	h.storeAuthSession(sessionID, storedAuthSession{
		srpSession: *session,
		UserPoolID: pool.ID,
		ClientID:   client.ClientID,
		Username:   user.Username,
	})

	writeJSON(w, op.Protocol, map[string]any{
		"ChallengeName": "PASSWORD_VERIFIER",
		"ChallengeParameters": map[string]string{
			"USER_ID_FOR_SRP": userIDForSRP,
			"SALT":            challenge.Salt,
			"SRP_B":           challenge.SRPB,
			"SECRET_BLOCK":    challenge.SecretBlock,
			"USERNAME":        user.Username,
		},
		"Session": sessionID,
	})
}

func (h *Handler) respondToAuthChallenge(w http.ResponseWriter, op contracts.Operation, body []byte) {
	var req struct {
		ClientId           string            `json:"ClientId"`
		ChallengeName      string            `json:"ChallengeName"`
		Session            string            `json:"Session"`
		ChallengeResponses map[string]string `json:"ChallengeResponses"`
	}
	if err := json.Unmarshal(body, &req); err != nil || strings.TrimSpace(req.ClientId) == "" {
		writeServiceError(w, op.Protocol, awserrors.Validation("ClientId is required"))
		return
	}
	challenge := strings.ToUpper(strings.TrimSpace(req.ChallengeName))
	if challenge != "PASSWORD_VERIFIER" {
		writeServiceError(w, op.Protocol, awserrors.Validation("Unsupported challenge: "+req.ChallengeName))
		return
	}
	if strings.TrimSpace(req.Session) == "" {
		writeServiceError(w, op.Protocol, awserrors.Validation("Session is required"))
		return
	}

	client, pool, fault := h.loadClientByID(req.ClientId)
	if fault != nil {
		writeServiceError(w, op.Protocol, *fault)
		return
	}

	stored, ok := h.takeAuthSession(req.Session)
	if !ok || stored.ClientID != client.ClientID || stored.UserPoolID != pool.ID {
		writeServiceError(w, op.Protocol, awserrors.ServiceFault("NotAuthorizedException", "Invalid session for the user.", 400, nil))
		return
	}

	responses := req.ChallengeResponses
	username := responses["USERNAME"]
	if username == "" {
		username = stored.Username
	}
	if err := h.verifySecretHash(client, responses, username); err != nil {
		writeServiceError(w, op.Protocol, *err)
		return
	}

	user, err := h.resolveUser(context.Background(), pool.ID, stored.Username)
	if err != nil {
		writeServiceError(w, op.Protocol, awserrors.ServiceFault("NotAuthorizedException", "Incorrect username or password.", 400, nil))
		return
	}
	if !user.Enabled {
		writeServiceError(w, op.Protocol, awserrors.ServiceFault("NotAuthorizedException", "User is disabled.", 400, nil))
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

	timestamp := responses["TIMESTAMP"]
	signature := responses["PASSWORD_CLAIM_SIGNATURE"]
	secretBlock := responses["PASSWORD_CLAIM_SECRET_BLOCK"]
	if timestamp == "" || signature == "" || secretBlock == "" {
		writeServiceError(w, op.Protocol, awserrors.Validation("ChallengeResponses TIMESTAMP, PASSWORD_CLAIM_SIGNATURE and PASSWORD_CLAIM_SECRET_BLOCK are required"))
		return
	}
	if secretBlock != stored.SecretBlock {
		writeServiceError(w, op.Protocol, awserrors.ServiceFault("NotAuthorizedException", "Incorrect username or password.", 400, nil))
		return
	}
	if !verifySRPPasswordClaim(&stored.srpSession, user.Password, timestamp, signature) {
		writeServiceError(w, op.Protocol, awserrors.ServiceFault("NotAuthorizedException", "Incorrect username or password.", 400, nil))
		return
	}

	h.issueAuthTokens(w, op, pool, client.ClientID, user)
}

func (h *Handler) completePasswordAuth(w http.ResponseWriter, op contracts.Operation, pool *state.StoredCognitoUserPool, clientID string, user *state.StoredCognitoUser, password string) {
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
	h.issueAuthTokens(w, op, pool, clientID, user)
}

func (h *Handler) issueAuthTokens(w http.ResponseWriter, op contracts.Operation, pool *state.StoredCognitoUserPool, clientID string, user *state.StoredCognitoUser) {
	var attrs []map[string]string
	_ = json.Unmarshal([]byte(user.AttributesJSON), &attrs)
	access, id, refresh, err := h.mintTokens(pool.ID, pool.PrivateKeyPEM, pool.JWKSJSON, clientID, user.Username, user.Sub, attrs)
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

func (h *Handler) loadClientByID(clientID string) (*state.StoredCognitoUserPoolClient, *state.StoredCognitoUserPool, *awserrors.Fault) {
	pools, err := h.Store.ListUserPools(context.Background())
	if err != nil {
		f := awserrors.Validation("failed to load user pool")
		return nil, nil, &f
	}
	for _, pool := range pools {
		client, err := h.Store.GetUserPoolClient(context.Background(), pool.ID, clientID)
		if err != nil {
			if errors.Is(err, state.ErrCognitoClientNotFound) {
				continue
			}
			f := awserrors.Validation("failed to load client")
			return nil, nil, &f
		}
		p, err := h.Store.GetUserPool(context.Background(), pool.ID)
		if err != nil {
			f := awserrors.Validation("failed to load user pool")
			return nil, nil, &f
		}
		return client, p, nil
	}
	f := resourceNotFound("User pool client " + clientID + " does not exist.")
	return nil, nil, &f
}

func (h *Handler) resolveUser(ctx context.Context, poolID, username string) (*state.StoredCognitoUser, error) {
	user, err := h.Store.GetUser(ctx, poolID, username)
	if err == nil {
		return user, nil
	}
	if !errors.Is(err, state.ErrCognitoUserNotFound) {
		return nil, err
	}
	users, err := h.Store.ListUsers(ctx, poolID, 1000, 0)
	if err != nil {
		return nil, err
	}
	needle := strings.ToLower(strings.TrimSpace(username))
	for i := range users {
		u := &users[i]
		if strings.EqualFold(u.Username, username) {
			return u, nil
		}
		var attrs []map[string]string
		_ = json.Unmarshal([]byte(u.AttributesJSON), &attrs)
		for _, a := range attrs {
			if strings.EqualFold(a["Name"], "email") && strings.EqualFold(strings.TrimSpace(a["Value"]), needle) {
				return u, nil
			}
		}
	}
	return nil, state.ErrCognitoUserNotFound
}

func (h *Handler) verifySecretHash(client *state.StoredCognitoUserPoolClient, params map[string]string, username string) *awserrors.Fault {
	cfg := map[string]any{}
	_ = json.Unmarshal([]byte(client.ConfigJSON), &cfg)
	secret, _ := cfg["ClientSecret"].(string)
	secret = strings.TrimSpace(secret)
	if secret == "" {
		return nil
	}
	got := params["SECRET_HASH"]
	if got == "" {
		f := awserrors.ServiceFault("NotAuthorizedException", "SECRET_HASH was not received", 400, nil)
		return &f
	}
	expected := secretHash(username, client.ClientID, secret)
	if !hmac.Equal([]byte(expected), []byte(got)) {
		f := awserrors.ServiceFault("NotAuthorizedException", "Invalid secret hash", 400, nil)
		return &f
	}
	return nil
}

func secretHash(username, clientID, clientSecret string) string {
	mac := hmac.New(sha256.New, []byte(clientSecret))
	mac.Write([]byte(username + clientID))
	return base64.StdEncoding.EncodeToString(mac.Sum(nil))
}

func (h *Handler) storeAuthSession(id string, session storedAuthSession) {
	if h.authSessions == nil {
		h.authSessions = &sync.Map{}
	}
	h.authSessions.Store(id, session)
}

func (h *Handler) takeAuthSession(id string) (storedAuthSession, bool) {
	if h.authSessions == nil {
		return storedAuthSession{}, false
	}
	v, ok := h.authSessions.LoadAndDelete(id)
	if !ok {
		return storedAuthSession{}, false
	}
	session, ok := v.(storedAuthSession)
	return session, ok
}
