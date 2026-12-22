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

const (
	codePurposeSignUp = "signup"
	codePurposeReset  = "reset"
)

func (h *Handler) signUp(w http.ResponseWriter, op contracts.Operation, body []byte) {
	var req struct {
		ClientId       string              `json:"ClientId"`
		Username       string              `json:"Username"`
		Password       string              `json:"Password"`
		UserAttributes []map[string]string `json:"UserAttributes"`
		ValidationData []map[string]string `json:"ValidationData"`
	}
	if err := json.Unmarshal(body, &req); err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("invalid request body"))
		return
	}
	req.Username = strings.TrimSpace(req.Username)
	if req.ClientId == "" || req.Username == "" || req.Password == "" {
		writeServiceError(w, op.Protocol, awserrors.Validation("ClientId, Username and Password are required"))
		return
	}

	client, pool, fault := h.loadClientByID(req.ClientId)
	if fault != nil {
		writeServiceError(w, op.Protocol, *fault)
		return
	}
	if !poolAllowsSelfSignUp(pool.ConfigJSON) {
		writeServiceError(w, op.Protocol, awserrors.ServiceFault("NotAuthorizedException", "Self-registration is disabled.", 400, nil))
		return
	}

	attrs := req.UserAttributes
	if attrs == nil {
		attrs = []map[string]string{}
	}
	validationData := attrsToMap(req.ValidationData)
	now := time.Now().UTC().Format(time.RFC3339)
	user := state.StoredCognitoUser{
		UserPoolID:     pool.ID,
		Username:       req.Username,
		Sub:            uuid.NewString(),
		Enabled:        true,
		UserStatus:     "UNCONFIRMED",
		Password:       req.Password,
		AttributesJSON: mustJSONAttrs(attrs),
		CreatedAt:      now,
		UpdatedAt:      now,
	}

	ctx := context.Background()
	if fault, err := h.runPreSignUp(ctx, pool, client.ClientID, req.Username, "PreSignUp_SignUp", validationData, attrs, &user); fault.ShapeName != "" {
		writeServiceError(w, op.Protocol, fault)
		return
	} else if err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("PreSignUp trigger failed"))
		return
	}

	if err := h.Store.CreateUser(ctx, user); err != nil {
		if errors.Is(err, state.ErrCognitoUserExists) {
			writeServiceError(w, op.Protocol, awserrors.ServiceFault("UsernameExistsException", "User already exists", 400, nil))
			return
		}
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to create user"))
		return
	}

	out := map[string]any{
		"UserSub": user.Sub,
	}
	if user.UserStatus == "CONFIRMED" {
		out["UserConfirmed"] = true
		if fault, err := h.runPostConfirmationForUser(ctx, pool, client.ClientID, "PostConfirmation_ConfirmSignUp", &user); fault.ShapeName != "" {
			writeServiceError(w, op.Protocol, fault)
			return
		} else if err != nil {
			writeServiceError(w, op.Protocol, awserrors.Validation("PostConfirmation trigger failed"))
			return
		}
		writeJSON(w, op.Protocol, out)
		return
	}

	code, err := randomNumericCode(6)
	if err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to generate confirmation code"))
		return
	}
	h.storeCode(pool.ID, user.Username, codePurposeSignUp, code)
	h.deliverVerificationCode(ctx, codePurposeSignUp, pool.ID, user.Username, attrs, code)

	medium, attrName, destination := deliveryMediumForAttrs(attrs)
	out["UserConfirmed"] = false
	out["CodeDeliveryDetails"] = map[string]string{
		"Destination":    destination,
		"DeliveryMedium": medium,
		"AttributeName":  attrName,
	}
	writeJSON(w, op.Protocol, out)
}

func (h *Handler) confirmSignUp(w http.ResponseWriter, op contracts.Operation, body []byte) {
	var req struct {
		ClientId         string `json:"ClientId"`
		Username         string `json:"Username"`
		ConfirmationCode string `json:"ConfirmationCode"`
		SecretHash       string `json:"SecretHash"`
	}
	if err := json.Unmarshal(body, &req); err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("invalid request body"))
		return
	}
	req.Username = strings.TrimSpace(req.Username)
	if req.ClientId == "" || req.Username == "" || req.ConfirmationCode == "" {
		writeServiceError(w, op.Protocol, awserrors.Validation("ClientId, Username and ConfirmationCode are required"))
		return
	}

	client, pool, fault := h.loadClientByID(req.ClientId)
	if fault != nil {
		writeServiceError(w, op.Protocol, *fault)
		return
	}
	if err := h.verifySecretHash(client, map[string]string{"SECRET_HASH": req.SecretHash}, req.Username); err != nil {
		writeServiceError(w, op.Protocol, *err)
		return
	}

	user, err := h.resolveUser(context.Background(), pool.ID, req.Username)
	if err != nil {
		if errors.Is(err, state.ErrCognitoUserNotFound) {
			writeServiceError(w, op.Protocol, awserrors.ServiceFault("UserNotFoundException", "User does not exist.", 400, nil))
			return
		}
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to load user"))
		return
	}
	if user.UserStatus == "CONFIRMED" {
		writeServiceError(w, op.Protocol, awserrors.ServiceFault("NotAuthorizedException", "User cannot be confirmed. Current status is CONFIRMED", 400, nil))
		return
	}
	if !h.verifyCode(pool.ID, user.Username, codePurposeSignUp, req.ConfirmationCode) {
		writeServiceError(w, op.Protocol, awserrors.ServiceFault("CodeMismatchException", "Invalid verification code provided, please try again.", 400, nil))
		return
	}

	user.UserStatus = "CONFIRMED"
	user.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
	ctx := context.Background()
	if err := h.Store.UpdateUser(ctx, *user); err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to confirm user"))
		return
	}
	if fault, err := h.runPostConfirmationForUser(ctx, pool, client.ClientID, "PostConfirmation_ConfirmSignUp", user); fault.ShapeName != "" {
		writeServiceError(w, op.Protocol, fault)
		return
	} else if err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("PostConfirmation trigger failed"))
		return
	}
	writeJSON(w, op.Protocol, map[string]any{})
}

func (h *Handler) forgotPassword(w http.ResponseWriter, op contracts.Operation, body []byte) {
	var req struct {
		ClientId   string `json:"ClientId"`
		Username   string `json:"Username"`
		SecretHash string `json:"SecretHash"`
	}
	if err := json.Unmarshal(body, &req); err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("invalid request body"))
		return
	}
	req.Username = strings.TrimSpace(req.Username)
	if req.ClientId == "" || req.Username == "" {
		writeServiceError(w, op.Protocol, awserrors.Validation("ClientId and Username are required"))
		return
	}

	client, pool, fault := h.loadClientByID(req.ClientId)
	if fault != nil {
		writeServiceError(w, op.Protocol, *fault)
		return
	}
	if err := h.verifySecretHash(client, map[string]string{"SECRET_HASH": req.SecretHash}, req.Username); err != nil {
		writeServiceError(w, op.Protocol, *err)
		return
	}

	user, err := h.resolveUser(context.Background(), pool.ID, req.Username)
	if err != nil {
		if errors.Is(err, state.ErrCognitoUserNotFound) {
			writeServiceError(w, op.Protocol, awserrors.ServiceFault("UserNotFoundException", "Username/client id combination not found.", 400, nil))
			return
		}
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to load user"))
		return
	}
	if !user.Enabled {
		writeServiceError(w, op.Protocol, awserrors.ServiceFault("UserNotFoundException", "Username/client id combination not found.", 400, nil))
		return
	}
	if user.UserStatus != "CONFIRMED" {
		writeServiceError(w, op.Protocol, awserrors.ServiceFault("InvalidParameterException", "Cannot reset password for the user as there is no registered/verified email or phone_number", 400, nil))
		return
	}

	code, err := randomNumericCode(6)
	if err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to generate confirmation code"))
		return
	}
	h.storeCode(pool.ID, user.Username, codePurposeReset, code)

	var attrs []map[string]string
	_ = json.Unmarshal([]byte(user.AttributesJSON), &attrs)
	h.deliverVerificationCode(context.Background(), codePurposeReset, pool.ID, user.Username, attrs, code)
	medium, attrName, destination := deliveryMediumForAttrs(attrs)
	writeJSON(w, op.Protocol, map[string]any{
		"CodeDeliveryDetails": map[string]string{
			"Destination":    destination,
			"DeliveryMedium": medium,
			"AttributeName":  attrName,
		},
	})
}

func (h *Handler) confirmForgotPassword(w http.ResponseWriter, op contracts.Operation, body []byte) {
	var req struct {
		ClientId         string `json:"ClientId"`
		Username         string `json:"Username"`
		ConfirmationCode string `json:"ConfirmationCode"`
		Password         string `json:"Password"`
		SecretHash       string `json:"SecretHash"`
	}
	if err := json.Unmarshal(body, &req); err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("invalid request body"))
		return
	}
	req.Username = strings.TrimSpace(req.Username)
	if req.ClientId == "" || req.Username == "" || req.ConfirmationCode == "" || req.Password == "" {
		writeServiceError(w, op.Protocol, awserrors.Validation("ClientId, Username, ConfirmationCode and Password are required"))
		return
	}

	client, pool, fault := h.loadClientByID(req.ClientId)
	if fault != nil {
		writeServiceError(w, op.Protocol, *fault)
		return
	}
	if err := h.verifySecretHash(client, map[string]string{"SECRET_HASH": req.SecretHash}, req.Username); err != nil {
		writeServiceError(w, op.Protocol, *err)
		return
	}

	user, err := h.resolveUser(context.Background(), pool.ID, req.Username)
	if err != nil {
		if errors.Is(err, state.ErrCognitoUserNotFound) {
			writeServiceError(w, op.Protocol, awserrors.ServiceFault("UserNotFoundException", "User does not exist.", 400, nil))
			return
		}
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to load user"))
		return
	}
	if !h.verifyCode(pool.ID, user.Username, codePurposeReset, req.ConfirmationCode) {
		writeServiceError(w, op.Protocol, awserrors.ServiceFault("CodeMismatchException", "Invalid verification code provided, please try again.", 400, nil))
		return
	}

	user.Password = req.Password
	user.UserStatus = "CONFIRMED"
	user.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
	if err := h.Store.UpdateUser(context.Background(), *user); err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to update user password"))
		return
	}
	writeJSON(w, op.Protocol, map[string]any{})
}

func (h *Handler) changePassword(w http.ResponseWriter, op contracts.Operation, body []byte) {
	var req struct {
		AccessToken      string `json:"AccessToken"`
		PreviousPassword string `json:"PreviousPassword"`
		ProposedPassword string `json:"ProposedPassword"`
	}
	if err := json.Unmarshal(body, &req); err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("invalid request body"))
		return
	}
	if strings.TrimSpace(req.AccessToken) == "" || req.PreviousPassword == "" || req.ProposedPassword == "" {
		writeServiceError(w, op.Protocol, awserrors.Validation("AccessToken, PreviousPassword and ProposedPassword are required"))
		return
	}

	_, user, fault := h.resolveUserFromAccessToken(req.AccessToken)
	if fault != nil {
		writeServiceError(w, op.Protocol, *fault)
		return
	}
	if !user.Enabled {
		writeServiceError(w, op.Protocol, awserrors.ServiceFault("NotAuthorizedException", "User is disabled.", 400, nil))
		return
	}
	if user.Password == "" || user.Password != req.PreviousPassword {
		writeServiceError(w, op.Protocol, awserrors.ServiceFault("NotAuthorizedException", "Incorrect username or password.", 400, nil))
		return
	}

	user.Password = req.ProposedPassword
	user.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
	if err := h.Store.UpdateUser(context.Background(), *user); err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to update user password"))
		return
	}
	writeJSON(w, op.Protocol, map[string]any{})
}

func (h *Handler) resolveUserFromAccessToken(accessToken string) (*state.StoredCognitoUserPool, *state.StoredCognitoUser, *awserrors.Fault) {
	pools, err := h.Store.ListUserPools(context.Background())
	if err != nil {
		f := awserrors.Validation("failed to load user pool")
		return nil, nil, &f
	}
	for _, pool := range pools {
		claims, err := verifyRS256JWT(accessToken, pool.JWKSJSON, pool.PrivateKeyPEM)
		if err != nil {
			continue
		}
		if tokenUse, _ := claims["token_use"].(string); tokenUse != "access" {
			f := awserrors.ServiceFault("NotAuthorizedException", "Invalid Access Token", 400, nil)
			return nil, nil, &f
		}
		username, _ := claims["username"].(string)
		if username == "" {
			f := awserrors.ServiceFault("NotAuthorizedException", "Invalid Access Token", 400, nil)
			return nil, nil, &f
		}
		p, err := h.Store.GetUserPool(context.Background(), pool.ID)
		if err != nil {
			f := awserrors.Validation("failed to load user pool")
			return nil, nil, &f
		}
		user, err := h.resolveUser(context.Background(), pool.ID, username)
		if err != nil {
			if errors.Is(err, state.ErrCognitoUserNotFound) {
				f := awserrors.ServiceFault("NotAuthorizedException", "Invalid Access Token", 400, nil)
				return nil, nil, &f
			}
			f := awserrors.Validation("failed to load user")
			return nil, nil, &f
		}
		return p, user, nil
	}
	f := awserrors.ServiceFault("NotAuthorizedException", "Invalid Access Token", 400, nil)
	return nil, nil, &f
}

func mustJSONAttrs(attrs []map[string]string) string {
	if attrs == nil {
		attrs = []map[string]string{}
	}
	b, _ := json.Marshal(attrs)
	return string(b)
}
