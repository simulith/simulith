package cloudformation

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/simulith/simulith/runtime/internal/config"
	"github.com/simulith/simulith/runtime/internal/state"
)

type stubLambdaInvoker struct {
	lastEvent []byte
	resp      customResourceResponse
}

func (s *stubLambdaInvoker) InvokeSync(_ context.Context, _ string, event []byte) ([]byte, string, error) {
	s.lastEvent = append([]byte(nil), event...)
	b, _ := json.Marshal(s.resp)
	return b, "", nil
}

func TestCreateCustomResource_invokesProvider(t *testing.T) {
	t.Parallel()
	store, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: ":memory:"})
	if err != nil {
		t.Fatalf("sqlite: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })
	inv := &stubLambdaInvoker{resp: customResourceResponse{PhysicalResourceID: "phys-1", Data: map[string]string{"Key": "val"}}}
	engine := &Engine{
		CFN:          store,
		LambdaInvoke: inv,
		Region:       "us-east-1",
		AccountID:    "123456789012",
	}
	ctx := context.Background()
	stackName := "cr-parent"
	now := time.Now().UTC().Format(time.RFC3339)
	if err := store.CreateStack(ctx, state.StoredCFNStack{
		StackID: "A", StackName: stackName, StackARN: "arn:aws:cloudformation:us-east-1:123456789012:stack/cr-parent/A",
		TemplateBody: "{}", Status: "CREATE_COMPLETE", CreationTime: now, LastUpdatedTime: now, RootStackName: stackName,
	}); err != nil {
		t.Fatalf("CreateStack: %v", err)
	}
	eval := engine.evalCtx(ctx, stackName, map[string]string{}, map[string]string{}, map[string]map[string]string{})
	props := map[string]any{
		"ServiceToken": "arn:aws:lambda:us-east-1:123456789012:function:provider",
		"Foo":          "bar",
	}
	physical, attrs, err := engine.createCustomResource(ctx, eval, "MyCustom", "Custom::Test", props)
	if err != nil {
		t.Fatalf("createCustomResource: %v", err)
	}
	if physical != "phys-1" || attrs["Key"] != "val" {
		t.Fatalf("physical=%q attrs=%v", physical, attrs)
	}
	var ev customResourceEvent
	if err := json.Unmarshal(inv.lastEvent, &ev); err != nil {
		t.Fatalf("event: %v", err)
	}
	if ev.RequestType != "Create" || ev.LogicalResourceID != "MyCustom" {
		t.Fatalf("unexpected event: %+v", ev)
	}
}
