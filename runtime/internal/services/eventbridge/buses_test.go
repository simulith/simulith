package eventbridge

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/simulith/simulith/runtime/internal/config"
	"github.com/simulith/simulith/runtime/internal/contracts"
	"github.com/simulith/simulith/runtime/internal/state"
)

func TestCustomBusPutEventsRoutesToMatchingRule(t *testing.T) {
	t.Parallel()

	store, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: ":memory:"})
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	inv := &stubInvoker{}
	h := NewHandler(store, "us-east-1", "")
	h.Lambda = inv
	op := contracts.Operation{EndpointPrefix: "events", Protocol: contracts.JSONProtocol11}

	createBody, _ := json.Marshal(map[string]string{"Name": "orders-bus"})
	rec := httptest.NewRecorder()
	h.ServeOperation(rec, contracts.Operation{Name: "CreateEventBus", EndpointPrefix: "events", Protocol: contracts.JSONProtocol11}, createBody)
	if rec.Code != http.StatusOK {
		t.Fatalf("CreateEventBus status %d body %s", rec.Code, rec.Body.String())
	}

	ruleBody, _ := json.Marshal(map[string]any{
		"Name":         "orders",
		"EventBusName": "orders-bus",
		"EventPattern": `{"source":["my.app"],"detail-type":["OrderCreated"]}`,
		"State":        "ENABLED",
	})
	rec = httptest.NewRecorder()
	h.ServeOperation(rec, contracts.Operation{Name: "PutRule", EndpointPrefix: "events", Protocol: contracts.JSONProtocol11}, ruleBody)
	if rec.Code != http.StatusOK {
		t.Fatalf("PutRule status %d body %s", rec.Code, rec.Body.String())
	}

	targetsBody, _ := json.Marshal(map[string]any{
		"Rule":         "orders",
		"EventBusName": "orders-bus",
		"Targets": []map[string]string{
			{"Id": "1", "Arn": "arn:aws:lambda:us-east-1:000000000000:function:handler"},
		},
	})
	rec = httptest.NewRecorder()
	h.ServeOperation(rec, contracts.Operation{Name: "PutTargets", EndpointPrefix: "events", Protocol: contracts.JSONProtocol11}, targetsBody)
	if rec.Code != http.StatusOK {
		t.Fatalf("PutTargets status %d", rec.Code)
	}

	eventsBody, _ := json.Marshal(map[string]any{
		"Entries": []map[string]string{
			{
				"Source":       "my.app",
				"DetailType":   "OrderCreated",
				"Detail":       `{"orderId":"99"}`,
				"EventBusName": "orders-bus",
			},
		},
	})
	rec = httptest.NewRecorder()
	h.ServeOperation(rec, contracts.Operation{Name: "PutEvents", EndpointPrefix: "events", Protocol: contracts.JSONProtocol11}, eventsBody)
	if rec.Code != http.StatusOK {
		t.Fatalf("PutEvents status %d body %s", rec.Code, rec.Body.String())
	}

	inv.mu.Lock()
	defer inv.mu.Unlock()
	if len(inv.calls) != 1 {
		t.Fatalf("calls=%d want 1", len(inv.calls))
	}
	_ = op
}

func TestDeleteEventBusRejectsNonEmptyBus(t *testing.T) {
	t.Parallel()

	store, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: ":memory:"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })

	h := NewHandler(store, "us-east-1", "")

	createBody, _ := json.Marshal(map[string]string{"Name": "busy-bus"})
	rec := httptest.NewRecorder()
	h.ServeOperation(rec, contracts.Operation{Name: "CreateEventBus", EndpointPrefix: "events", Protocol: contracts.JSONProtocol11}, createBody)
	if rec.Code != http.StatusOK {
		t.Fatalf("CreateEventBus status %d", rec.Code)
	}

	ruleBody, _ := json.Marshal(map[string]any{
		"Name":               "tick",
		"EventBusName":       "busy-bus",
		"ScheduleExpression": "rate(5 minutes)",
	})
	rec = httptest.NewRecorder()
	h.ServeOperation(rec, contracts.Operation{Name: "PutRule", EndpointPrefix: "events", Protocol: contracts.JSONProtocol11}, ruleBody)
	if rec.Code != http.StatusOK {
		t.Fatalf("PutRule status %d", rec.Code)
	}

	delBody, _ := json.Marshal(map[string]string{"Name": "busy-bus"})
	rec = httptest.NewRecorder()
	h.ServeOperation(rec, contracts.Operation{Name: "DeleteEventBus", EndpointPrefix: "events", Protocol: contracts.JSONProtocol11}, delBody)
	if rec.Code == http.StatusOK {
		t.Fatal("expected delete to fail for non-empty bus")
	}
}
