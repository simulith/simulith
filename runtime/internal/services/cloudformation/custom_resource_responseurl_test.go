package cloudformation

import (
	"context"
	"encoding/json"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/simulith/simulith/runtime/internal/config"
	"github.com/simulith/simulith/runtime/internal/state"
)

type emptyPayloadInvoker struct {
	lastEvent []byte
}

func (e *emptyPayloadInvoker) InvokeSync(_ context.Context, _ string, event []byte) ([]byte, string, error) {
	e.lastEvent = append([]byte(nil), event...)
	return nil, "", nil
}

func TestCreateCustomResource_responseURLAsync(t *testing.T) {
	t.Parallel()
	store, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: ":memory:"})
	if err != nil {
		t.Fatalf("sqlite: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })
	inv := &emptyPayloadInvoker{}
	reg := newCfnResponseRegistry()
	engine := &Engine{
		CFN:              store,
		LambdaInvoke:     inv,
		Region:           "us-east-1",
		AccountID:        "123456789012",
		ResponseBaseURL:  "http://127.0.0.1:4566",
		CfnResponses:     reg,
	}
	ctx := context.Background()
	stackName := "cr-async"
	now := time.Now().UTC().Format(time.RFC3339)
	if err := store.CreateStack(ctx, state.StoredCFNStack{
		StackID: "B", StackName: stackName, StackARN: "arn:aws:cloudformation:us-east-1:123456789012:stack/cr-async/B",
		TemplateBody: "{}", Status: "CREATE_COMPLETE", CreationTime: now, LastUpdatedTime: now, RootStackName: stackName,
	}); err != nil {
		t.Fatalf("CreateStack: %v", err)
	}
	var ev customResourceEvent
	done := make(chan struct{})
	go func() {
		eval := engine.evalCtx(ctx, stackName, map[string]string{}, map[string]string{}, map[string]map[string]string{})
		props := map[string]any{"ServiceToken": "provider-fn"}
		physical, attrs, err := engine.createCustomResource(ctx, eval, "Async", "Custom::Test", props)
		if err != nil {
			t.Errorf("createCustomResource: %v", err)
			close(done)
			return
		}
		if physical != "phys-async" || attrs["K"] != "v" {
			t.Errorf("physical=%q attrs=%v", physical, attrs)
		}
		close(done)
	}()
	// Wait until invoke registered ResponseURL
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if len(inv.lastEvent) > 0 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if err := json.Unmarshal(inv.lastEvent, &ev); err != nil {
		t.Fatalf("event: %v", err)
	}
	if ev.ResponseURL == "" || !strings.Contains(ev.ResponseURL, "token=") {
		t.Fatalf("missing ResponseURL: %+v", ev)
	}
	parsed, err := url.Parse(ev.ResponseURL)
	if err != nil {
		t.Fatalf("ResponseURL parse: %v", err)
	}
	token := parsed.Query().Get("token")
	if token == "" {
		t.Fatalf("empty token in %q", ev.ResponseURL)
	}
	if err := reg.deliver(token, cfnResponsePayload{
		Status:             "SUCCESS",
		PhysicalResourceID: "phys-async",
		Data:               map[string]any{"K": "v"},
	}); err != nil {
		t.Fatalf("deliver: %v", err)
	}
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("timeout waiting for async custom resource")
	}
}