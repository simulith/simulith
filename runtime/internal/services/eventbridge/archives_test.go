package eventbridge

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/simulith/simulith/runtime/internal/config"
	"github.com/simulith/simulith/runtime/internal/contracts"
	"github.com/simulith/simulith/runtime/internal/state"
)

func TestArchiveCaptureAndReplay(t *testing.T) {
	t.Parallel()

	store, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: ":memory:"})
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	ctx := t.Context()
	if err := store.EnsureDefaultEventBus(ctx, "arn:aws:events:us-east-1:000000000000:event-bus/default", time.Now().UTC().Format(time.RFC3339)); err != nil {
		t.Fatalf("seed default bus: %v", err)
	}

	inv := &stubInvoker{}
	h := NewHandler(store, "us-east-1", "000000000000")
	h.Lambda = inv
	jsonOp := contracts.Operation{EndpointPrefix: "events", Protocol: contracts.JSONProtocol11}

	ruleBody, _ := json.Marshal(map[string]any{
		"Name":         "orders",
		"EventPattern": `{"source":["my.app"],"detail-type":["OrderCreated"]}`,
		"State":        "ENABLED",
	})
	rec := httptest.NewRecorder()
	h.ServeOperation(rec, contracts.Operation{Name: "PutRule", EndpointPrefix: "events", Protocol: contracts.JSONProtocol11}, ruleBody)
	if rec.Code != http.StatusOK {
		t.Fatalf("PutRule: %d %s", rec.Code, rec.Body.String())
	}

	targetsBody, _ := json.Marshal(map[string]any{
		"Rule": "orders",
		"Targets": []map[string]string{
			{"Id": "1", "Arn": "arn:aws:lambda:us-east-1:000000000000:function:handler"},
		},
	})
	rec = httptest.NewRecorder()
	h.ServeOperation(rec, contracts.Operation{Name: "PutTargets", EndpointPrefix: "events", Protocol: contracts.JSONProtocol11}, targetsBody)
	if rec.Code != http.StatusOK {
		t.Fatalf("PutTargets: %d", rec.Code)
	}

	busARN := h.busARN(defaultBusName)
	createArch, _ := json.Marshal(map[string]any{
		"ArchiveName":    "order-archive",
		"EventSourceArn": busARN,
		"EventPattern":   `{"source":["my.app"],"detail-type":["OrderCreated"]}`,
	})
	rec = httptest.NewRecorder()
	h.ServeOperation(rec, contracts.Operation{Name: "CreateArchive", EndpointPrefix: "events", Protocol: contracts.JSONProtocol11}, createArch)
	if rec.Code != http.StatusOK {
		t.Fatalf("CreateArchive: %d %s", rec.Code, rec.Body.String())
	}

	eventsBody, _ := json.Marshal(map[string]any{
		"Entries": []map[string]string{
			{"Source": "my.app", "DetailType": "OrderCreated", "Detail": `{"orderId":"1"}`},
		},
	})
	rec = httptest.NewRecorder()
	h.ServeOperation(rec, contracts.Operation{Name: "PutEvents", EndpointPrefix: "events", Protocol: contracts.JSONProtocol11}, eventsBody)
	if rec.Code != http.StatusOK {
		t.Fatalf("PutEvents: %d %s", rec.Code, rec.Body.String())
	}
	inv.mu.Lock()
	if len(inv.calls) != 1 {
		t.Fatalf("expected 1 invoke, got %d", len(inv.calls))
	}
	inv.mu.Unlock()

	arch, err := store.GetArchive(ctx, "order-archive")
	if err != nil {
		t.Fatalf("GetArchive: %v", err)
	}
	if arch.EventCount != 1 {
		t.Fatalf("EventCount = %d, want 1", arch.EventCount)
	}

	start := time.Now().Add(-time.Hour).Unix()
	replayBody, _ := json.Marshal(map[string]any{
		"ReplayName":     "replay-1",
		"EventSourceArn": arch.ARN,
		"EventStartTime": float64(start),
		"EventEndTime":   float64(time.Now().Add(time.Hour).Unix()),
		"Destination":    map[string]string{"Arn": busARN},
	})
	rec = httptest.NewRecorder()
	h.ServeOperation(rec, contracts.Operation{Name: "StartReplay", EndpointPrefix: "events", Protocol: contracts.JSONProtocol11}, replayBody)
	if rec.Code != http.StatusOK {
		t.Fatalf("StartReplay: %d %s", rec.Code, rec.Body.String())
	}
	inv.mu.Lock()
	if len(inv.calls) != 2 {
		t.Fatalf("expected 2 invokes after replay, got %d", len(inv.calls))
	}
	inv.mu.Unlock()

	descBody, _ := json.Marshal(map[string]string{"ReplayName": "replay-1"})
	rec = httptest.NewRecorder()
	h.ServeOperation(rec, contracts.Operation{Name: "DescribeReplay", EndpointPrefix: "events", Protocol: contracts.JSONProtocol11}, descBody)
	if rec.Code != http.StatusOK {
		t.Fatalf("DescribeReplay: %d %s", rec.Code, rec.Body.String())
	}
	var desc map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &desc); err != nil {
		t.Fatalf("decode describe replay: %v", err)
	}
	if desc["State"] != "COMPLETED" {
		t.Fatalf("replay state %v, want COMPLETED", desc["State"])
	}
	_ = jsonOp
}
