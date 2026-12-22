package cognito

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/simulith/simulith/runtime/internal/protocol/awserrors"
	"github.com/simulith/simulith/runtime/internal/state"
)

// LambdaInvoker invokes a Lambda function synchronously (optional; nil = triggers disabled).
type LambdaInvoker interface {
	InvokeSync(ctx context.Context, functionName string, event []byte) (payload []byte, functionError string, err error)
}

type lambdaConfig struct {
	PreSignUp        string `json:"PreSignUp"`
	PostConfirmation string `json:"PostConfirmation"`
}

type poolConfig struct {
	LambdaConfig lambdaConfig `json:"LambdaConfig"`
}

type triggerCallerContext struct {
	AWSSdkVersion string `json:"awsSdkVersion"`
	ClientID      string `json:"clientId"`
}

type preSignUpRequest struct {
	UserAttributes map[string]string `json:"userAttributes"`
	ValidationData map[string]string `json:"validationData"`
}

type preSignUpResponse struct {
	AutoConfirmUser  bool `json:"autoConfirmUser"`
	AutoVerifyEmail  bool `json:"autoVerifyEmail"`
	AutoVerifyPhone  bool `json:"autoVerifyPhone"`
}

type preSignUpEvent struct {
	Version       string               `json:"version"`
	Region        string               `json:"region"`
	UserPoolID    string               `json:"userPoolId"`
	UserName      string               `json:"userName"`
	CallerContext triggerCallerContext `json:"callerContext"`
	TriggerSource string               `json:"triggerSource"`
	Request       preSignUpRequest       `json:"request"`
	Response      preSignUpResponse      `json:"response"`
}

type postConfirmationRequest struct {
	UserAttributes map[string]string `json:"userAttributes"`
}

type postConfirmationEvent struct {
	Version       string                  `json:"version"`
	Region        string                  `json:"region"`
	UserPoolID    string                  `json:"userPoolId"`
	UserName      string                  `json:"userName"`
	CallerContext triggerCallerContext    `json:"callerContext"`
	TriggerSource string                  `json:"triggerSource"`
	Request       postConfirmationRequest `json:"request"`
}

func parsePoolLambdaConfig(configJSON string) lambdaConfig {
	var cfg poolConfig
	_ = json.Unmarshal([]byte(configJSON), &cfg)
	return cfg.LambdaConfig
}

func functionNameFromLambdaARN(arn string) (string, bool) {
	arn = strings.TrimSpace(arn)
	if arn == "" {
		return "", false
	}
	if !strings.Contains(arn, ":") {
		return arn, true
	}
	parts := strings.Split(arn, ":")
	if len(parts) < 7 || parts[2] != "lambda" || parts[5] != "function" {
		return "", false
	}
	return parts[6], true
}

func attrsToMap(attrs []map[string]string) map[string]string {
	out := map[string]string{}
	for _, a := range attrs {
		name := a["Name"]
		if name == "" {
			continue
		}
		out[name] = a["Value"]
	}
	return out
}

func mapToAttrs(m map[string]string) []map[string]string {
	out := make([]map[string]string, 0, len(m))
	for k, v := range m {
		out = append(out, map[string]string{"Name": k, "Value": v})
	}
	return out
}

func (h *Handler) runPreSignUpAdminCreateUser(
	ctx context.Context,
	pool *state.StoredCognitoUserPool,
	clientID, username string,
	attrs []map[string]string,
	user *state.StoredCognitoUser,
) (awserrors.Fault, error) {
	return h.runPreSignUp(ctx, pool, clientID, username, "PreSignUp_AdminCreateUser", map[string]string{}, attrs, user)
}

func (h *Handler) runPreSignUp(
	ctx context.Context,
	pool *state.StoredCognitoUserPool,
	clientID, username, triggerSource string,
	validationData map[string]string,
	attrs []map[string]string,
	user *state.StoredCognitoUser,
) (awserrors.Fault, error) {
	lc := parsePoolLambdaConfig(pool.ConfigJSON)
	fn, ok := functionNameFromLambdaARN(lc.PreSignUp)
	if !ok || fn == "" || h.Lambda == nil {
		return awserrors.Fault{}, nil
	}
	attrMap := attrsToMap(attrs)
	if validationData == nil {
		validationData = map[string]string{}
	}
	event := preSignUpEvent{
		Version:    "1",
		Region:     h.Region,
		UserPoolID: pool.ID,
		UserName:   username,
		CallerContext: triggerCallerContext{
			AWSSdkVersion: "aws-sdk-unknown-unknown",
			ClientID:      clientID,
		},
		TriggerSource: triggerSource,
		Request: preSignUpRequest{
			UserAttributes: attrMap,
			ValidationData: validationData,
		},
	}
	out, fault, err := h.invokePreSignUp(ctx, fn, event)
	if fault.ShapeName != "" || err != nil {
		return fault, err
	}
	applyPreSignUpResponse(out, attrMap, user)
	attrsJSON, _ := json.Marshal(mapToAttrs(attrMap))
	user.AttributesJSON = string(attrsJSON)
	return awserrors.Fault{}, nil
}

func (h *Handler) invokePreSignUp(ctx context.Context, fn string, event preSignUpEvent) (preSignUpResponse, awserrors.Fault, error) {
	eventJSON, err := json.Marshal(event)
	if err != nil {
		return preSignUpResponse{}, awserrors.Fault{}, err
	}
	payload, fnErr, err := h.Lambda.InvokeSync(ctx, fn, eventJSON)
	if err != nil {
		return preSignUpResponse{}, awserrors.Fault{}, fmt.Errorf("lambda invoke: %w", err)
	}
	if fnErr != "" {
		return preSignUpResponse{}, userLambdaValidation(fnErr), nil
	}
	var out preSignUpEvent
	if err := json.Unmarshal(payload, &out); err != nil {
		return preSignUpResponse{}, userLambdaValidation("invalid PreSignUp response"), nil
	}
	return out.Response, awserrors.Fault{}, nil
}

func applyPreSignUpResponse(resp preSignUpResponse, attrs map[string]string, user *state.StoredCognitoUser) {
	if resp.AutoConfirmUser {
		user.UserStatus = "CONFIRMED"
	}
	if resp.AutoVerifyEmail {
		attrs["email_verified"] = "true"
	}
	if resp.AutoVerifyPhone {
		attrs["phone_number_verified"] = "true"
	}
}

func (h *Handler) runPostConfirmation(
	ctx context.Context,
	pool *state.StoredCognitoUserPool,
	clientID, username, triggerSource string,
	attrs []map[string]string,
) (awserrors.Fault, error) {
	lc := parsePoolLambdaConfig(pool.ConfigJSON)
	fn, ok := functionNameFromLambdaARN(lc.PostConfirmation)
	if !ok || fn == "" || h.Lambda == nil {
		return awserrors.Fault{}, nil
	}
	event := postConfirmationEvent{
		Version:    "1",
		Region:     h.Region,
		UserPoolID: pool.ID,
		UserName:   username,
		CallerContext: triggerCallerContext{
			AWSSdkVersion: "aws-sdk-unknown-unknown",
			ClientID:      clientID,
		},
		TriggerSource: triggerSource,
		Request: postConfirmationRequest{
			UserAttributes: attrsToMap(attrs),
		},
	}
	eventJSON, err := json.Marshal(event)
	if err != nil {
		return awserrors.Fault{}, err
	}
	payload, fnErr, err := h.Lambda.InvokeSync(ctx, fn, eventJSON)
	if err != nil {
		return awserrors.Fault{}, fmt.Errorf("lambda invoke: %w", err)
	}
	if fnErr != "" {
		return userLambdaValidation(fnErr), nil
	}
	_ = payload
	return awserrors.Fault{}, nil
}

func (h *Handler) runPostConfirmationForUser(
	ctx context.Context,
	pool *state.StoredCognitoUserPool,
	clientID, triggerSource string,
	user *state.StoredCognitoUser,
) (awserrors.Fault, error) {
	var attrs []map[string]string
	_ = json.Unmarshal([]byte(user.AttributesJSON), &attrs)
	return h.runPostConfirmation(ctx, pool, clientID, user.Username, triggerSource, attrs)
}

func userLambdaValidation(detail string) awserrors.Fault {
	msg := strings.TrimSpace(detail)
	if msg == "" {
		msg = "PreSignUp failed with error"
	}
	return awserrors.ServiceFault("UserLambdaValidationException", msg, 400, nil)
}
