package cloudformation

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"github.com/simulith/simulith/runtime/internal/state"
)

// LambdaInvoker invokes a Lambda function during stack provisioning (custom resources).
type LambdaInvoker interface {
	InvokeSync(ctx context.Context, functionName string, event []byte) (payload []byte, functionError string, err error)
}

func isCustomResourceType(resType string) bool {
	return resType == "AWS::CloudFormation::CustomResource" || strings.HasPrefix(resType, "Custom::")
}

type customResourceResponse struct {
	PhysicalResourceID string            `json:"PhysicalResourceId"`
	Data               map[string]string `json:"Data"`
}

type customResourceEvent struct {
	RequestType        string         `json:"RequestType"`
	StackID            string         `json:"StackId"`
	RequestID          string         `json:"RequestId"`
	ResourceType       string         `json:"ResourceType"`
	LogicalResourceID  string         `json:"LogicalResourceId"`
	PhysicalResourceID string         `json:"PhysicalResourceId"`
	ResourceProperties map[string]any `json:"ResourceProperties"`
	ResponseURL        string         `json:"ResponseURL,omitempty"`
}

func (e *Engine) createCustomResource(ctx context.Context, eval *EvalContext, logicalID, resType string, props map[string]any) (string, map[string]string, error) {
	token := stringProp(props, "ServiceToken")
	if token == "" {
		return e.createPermissiveNoOp(eval, logicalID)
	}
	if e.LambdaInvoke == nil {
		return "", nil, fmt.Errorf("custom resource %q: Lambda invoker not configured", logicalID)
	}
	fn := lambdaNameFromARN(token)
	if fn == "" {
		fn = token
	}
	stack, err := e.CFN.GetStack(ctx, eval.Parameters["__StackName"])
	if err != nil {
		return "", nil, err
	}
	reqID, err := newEventID()
	if err != nil {
		return "", nil, err
	}
	event := customResourceEvent{
		RequestType:        "Create",
		StackID:            stack.StackARN,
		RequestID:          reqID,
		ResourceType:       resType,
		LogicalResourceID:  logicalID,
		ResourceProperties: props,
	}
	resp, err := e.invokeCustomResource(ctx, fn, event)
	if err != nil {
		return "", nil, err
	}
	physical := resp.PhysicalResourceID
	if physical == "" {
		physical = "custom-" + logicalID
	}
	attrs := map[string]string{}
	for k, v := range resp.Data {
		attrs[k] = v
	}
	return physical, attrs, nil
}

func (e *Engine) deleteCustomResource(ctx context.Context, res state.StoredCFNStackResource) error {
	var props map[string]any
	_ = json.Unmarshal([]byte(res.PropertiesJSON), &props)
	token := stringProp(props, "ServiceToken")
	if token == "" {
		return nil
	}
	if e.LambdaInvoke == nil {
		return fmt.Errorf("custom resource delete: Lambda invoker not configured")
	}
	fn := lambdaNameFromARN(token)
	if fn == "" {
		fn = token
	}
	stack, err := e.CFN.GetStack(ctx, res.StackName)
	if err != nil {
		return err
	}
	reqID, err := newEventID()
	if err != nil {
		return err
	}
	event := customResourceEvent{
		RequestType:        "Delete",
		StackID:            stack.StackARN,
		RequestID:          reqID,
		ResourceType:       res.ResourceType,
		LogicalResourceID:  res.LogicalResourceID,
		PhysicalResourceID: res.PhysicalResourceID,
		ResourceProperties: props,
	}
	_, err = e.invokeCustomResource(ctx, fn, event)
	return err
}

func (e *Engine) invokeCustomResource(ctx context.Context, functionName string, event customResourceEvent) (customResourceResponse, error) {
	var token string
	var wait *cfnResponseWait
	if e.ResponseBaseURL != "" && e.CfnResponses != nil {
		t, err := newEventID()
		if err != nil {
			return customResourceResponse{}, err
		}
		token = t
		event.ResponseURL = e.ResponseBaseURL + "/_simulith/cloudformation/response?token=" + url.QueryEscape(token)
		wait = e.CfnResponses.register(token)
	}
	eventJSON, err := json.Marshal(event)
	if err != nil {
		if token != "" {
			e.CfnResponses.cancel(token)
		}
		return customResourceResponse{}, err
	}
	payload, fnErr, err := e.LambdaInvoke.InvokeSync(ctx, functionName, eventJSON)
	if err != nil {
		if token != "" {
			e.CfnResponses.cancel(token)
		}
		return customResourceResponse{}, fmt.Errorf("custom resource provider invoke: %w", err)
	}
	if fnErr != "" {
		if token != "" {
			e.CfnResponses.cancel(token)
		}
		return customResourceResponse{}, fmt.Errorf("custom resource provider error: %s", fnErr)
	}
	if len(payload) > 0 {
		if token != "" {
			e.CfnResponses.cancel(token)
		}
		return parseCustomResourceResponse(payload)
	}
	if wait == nil {
		return customResourceResponse{}, fmt.Errorf("custom resource provider returned empty payload")
	}
	waitCtx, cancel := context.WithTimeout(ctx, customResourceResponseURLTimeout)
	defer cancel()
	return e.CfnResponses.wait(waitCtx, token, wait)
}

func parseCustomResourceResponse(payload []byte) (customResourceResponse, error) {
	var resp customResourceResponse
	if len(payload) == 0 {
		return resp, fmt.Errorf("custom resource provider returned empty payload")
	}
	if err := json.Unmarshal(payload, &resp); err != nil {
		return resp, fmt.Errorf("custom resource provider returned invalid JSON: %w", err)
	}
	return resp, nil
}
