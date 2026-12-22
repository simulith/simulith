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

func TestPutEvents_routesToMatchingPatternRule(t *testing.T) {
	t.Parallel()

	store, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: ":memory:"})
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	inv := &stubInvoker{}
	h := NewHandler(store, "us-east-1", "")
	h.Lambda = inv
	op := contracts.Operation{Name: "PutRule", EndpointPrefix: "events", Protocol: contracts.JSONProtocol11}

	ruleBody, _ := json.Marshal(map[string]any{
		"Name":         "orders",
		"EventPattern": `{"source":["my.app"],"detail-type":["OrderCreated"]}`,
		"State":        "ENABLED",
	})
	rec := httptest.NewRecorder()
	h.ServeOperation(rec, op, ruleBody)
	if rec.Code != http.StatusOK {
		t.Fatalf("PutRule status %d body %s", rec.Code, rec.Body.String())
	}

	targetsBody, _ := json.Marshal(map[string]any{
		"Rule": "orders",
		"Targets": []map[string]string{
			{"Id": "1", "Arn": "arn:aws:lambda:us-east-1:000000000000:function:handler"},
		},
	})
	rec2 := httptest.NewRecorder()
	h.ServeOperation(rec2, contracts.Operation{Name: "PutTargets", EndpointPrefix: "events", Protocol: contracts.JSONProtocol11}, targetsBody)
	if rec2.Code != http.StatusOK {
		t.Fatalf("PutTargets status %d", rec2.Code)
	}

	eventsBody, _ := json.Marshal(map[string]any{
		"Entries": []map[string]string{
			{
				"Source":     "my.app",
				"DetailType": "OrderCreated",
				"Detail":     `{"orderId":"42"}`,
			},
		},
	})
	rec3 := httptest.NewRecorder()
	h.ServeOperation(rec3, contracts.Operation{Name: "PutEvents", EndpointPrefix: "events", Protocol: contracts.JSONProtocol11}, eventsBody)
	if rec3.Code != http.StatusOK {
		t.Fatalf("PutEvents status %d body %s", rec3.Code, rec3.Body.String())
	}

	inv.mu.Lock()
	defer inv.mu.Unlock()
	if len(inv.calls) != 1 {
		t.Fatalf("calls=%d want 1", len(inv.calls))
	}
	if inv.calls[0].Name != "handler" {
		t.Fatalf("function=%s", inv.calls[0].Name)
	}
	var ev map[string]any
	if err := json.Unmarshal(inv.calls[0].Event, &ev); err != nil {
		t.Fatal(err)
	}
	if ev["source"] != "my.app" || ev["detail-type"] != "OrderCreated" {
		t.Fatalf("event=%+v", ev)
	}
}

func TestPutRule_eventPatternOrScheduleExclusive(t *testing.T) {
	t.Parallel()
	store, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: ":memory:"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	h := NewHandler(store, "us-east-1", "")
	op := contracts.Operation{Name: "PutRule", EndpointPrefix: "events", Protocol: contracts.JSONProtocol11}

	body, _ := json.Marshal(map[string]any{
		"Name":               "bad",
		"ScheduleExpression": "rate(5 minutes)",
		"EventPattern":       `{"source":["x"]}`,
	})
	rec := httptest.NewRecorder()
	h.ServeOperation(rec, op, body)
	if rec.Code == http.StatusOK {
		t.Fatal("expected validation error")
	}
}
