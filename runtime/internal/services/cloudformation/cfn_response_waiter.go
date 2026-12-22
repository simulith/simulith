package cloudformation

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"time"
)

var errCfnResponseTimeout = errors.New("custom resource ResponseURL callback timed out")

// cfnResponsePayload is the JSON body providers PUT to ResponseURL (cfn-response subset).
type cfnResponsePayload struct {
	Status             string         `json:"Status"`
	Reason             string         `json:"Reason"`
	PhysicalResourceID string         `json:"PhysicalResourceId"`
	Data               map[string]any `json:"Data"`
}

type cfnResponseWait struct {
	ch chan cfnResponsePayload
}

// CfnResponseRegistry correlates ResponseURL tokens with in-flight custom-resource requests.
type CfnResponseRegistry struct {
	mu      sync.Mutex
	pending map[string]*cfnResponseWait
}

func newCfnResponseRegistry() *CfnResponseRegistry {
	return &CfnResponseRegistry{pending: map[string]*cfnResponseWait{}}
}

func (r *CfnResponseRegistry) register(token string) *cfnResponseWait {
	r.mu.Lock()
	defer r.mu.Unlock()
	w := &cfnResponseWait{ch: make(chan cfnResponsePayload, 1)}
	r.pending[token] = w
	return w
}

func (r *CfnResponseRegistry) deliver(token string, body cfnResponsePayload) error {
	r.mu.Lock()
	w, ok := r.pending[token]
	if ok {
		delete(r.pending, token)
	}
	r.mu.Unlock()
	if !ok {
		return fmt.Errorf("unknown ResponseURL token %q", token)
	}
	select {
	case w.ch <- body:
		return nil
	default:
		return fmt.Errorf("duplicate ResponseURL callback for token %q", token)
	}
}

func (r *CfnResponseRegistry) cancel(token string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.pending, token)
}

func (r *CfnResponseRegistry) wait(ctx context.Context, token string, w *cfnResponseWait) (customResourceResponse, error) {
	select {
	case <-ctx.Done():
		r.cancel(token)
		return customResourceResponse{}, ctx.Err()
	case body := <-w.ch:
		return cfnPayloadToProviderResp(body)
	}
}

func cfnPayloadToProviderResp(body cfnResponsePayload) (customResourceResponse, error) {
	if body.Status == "FAILED" {
		reason := body.Reason
		if reason == "" {
			reason = "FAILED"
		}
		return customResourceResponse{}, fmt.Errorf("custom resource provider failed: %s", reason)
	}
	if body.Status != "" && body.Status != "SUCCESS" {
		return customResourceResponse{}, fmt.Errorf("custom resource ResponseURL: unsupported Status %q", body.Status)
	}
	if body.PhysicalResourceID == "" {
		return customResourceResponse{}, fmt.Errorf("custom resource ResponseURL: missing PhysicalResourceId")
	}
	attrs := map[string]string{}
	for k, v := range body.Data {
		attrs[k] = fmt.Sprint(v)
	}
	return customResourceResponse{
		PhysicalResourceID: body.PhysicalResourceID,
		Data:               attrs,
	}, nil
}

func parseCfnResponseBody(raw []byte) (cfnResponsePayload, error) {
	var body cfnResponsePayload
	if len(raw) == 0 {
		return body, fmt.Errorf("empty ResponseURL body")
	}
	if err := json.Unmarshal(raw, &body); err != nil {
		return body, fmt.Errorf("invalid ResponseURL JSON: %w", err)
	}
	return body, nil
}

const customResourceResponseURLTimeout = 5 * time.Minute