package eventbridge

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/simulith/simulith/runtime/internal/config"
	"github.com/simulith/simulith/runtime/internal/contracts"
	"github.com/simulith/simulith/runtime/internal/state"
)

type stubInvoker struct {
	mu    sync.Mutex
	calls []invokeCall
}

type invokeCall struct {
	Name  string
	Event []byte
}

func (s *stubInvoker) InvokeSync(_ context.Context, functionName string, event []byte) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	cp := make([]byte, len(event))
	copy(cp, event)
	s.calls = append(s.calls, invokeCall{Name: functionName, Event: cp})
	return nil
}

func TestPutRuleAndFireDueRules(t *testing.T) {
	t.Parallel()

	store, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: ":memory:"})
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	inv := &stubInvoker{}
	h := NewHandler(store, "us-east-1", "")
	h.Lambda = inv

	body, _ := json.Marshal(map[string]any{
		"Name":               "tick",
		"ScheduleExpression": "rate(1 minute)",
		"State":              "ENABLED",
	})
	rec := httptest.NewRecorder()
	op := contracts.Operation{
		Name:           "PutRule",
		EndpointPrefix: "events",
		Protocol:       contracts.JSONProtocol11,
	}
	h.ServeOperation(rec, op, body)
	if rec.Code != http.StatusOK {
		t.Fatalf("PutRule status %d body %s", rec.Code, rec.Body.String())
	}

	targetsBody, _ := json.Marshal(map[string]any{
		"Rule": "tick",
		"Targets": []map[string]string{
			{"Id": "1", "Arn": "arn:aws:lambda:us-east-1:000000000000:function:demo"},
		},
	})
	rec2 := httptest.NewRecorder()
	h.ServeOperation(rec2, contracts.Operation{
		Name: "PutTargets", EndpointPrefix: "events", Protocol: contracts.JSONProtocol11,
	}, targetsBody)
	if rec2.Code != http.StatusOK {
		t.Fatalf("PutTargets status %d body %s", rec2.Code, rec2.Body.String())
	}

	now := time.Now().UTC()
	if err := h.FireDueRules(context.Background(), now); err != nil {
		t.Fatalf("FireDueRules: %v", err)
	}
	inv.mu.Lock()
	defer inv.mu.Unlock()
	if len(inv.calls) != 1 {
		t.Fatalf("expected 1 invoke, got %d", len(inv.calls))
	}
	if inv.calls[0].Name != "demo" {
		t.Fatalf("function name: %q", inv.calls[0].Name)
	}
	var evt map[string]any
	if err := json.Unmarshal(inv.calls[0].Event, &evt); err != nil {
		t.Fatalf("event json: %v", err)
	}
	if evt["source"] != "aws.events" || evt["detail-type"] != "Scheduled Event" {
		t.Fatalf("unexpected event: %#v", evt)
	}

	// Not due again within the rate window.
	if err := h.FireDueRules(context.Background(), now.Add(10*time.Second)); err != nil {
		t.Fatalf("FireDueRules 2: %v", err)
	}
	if len(inv.calls) != 1 {
		t.Fatalf("expected still 1 invoke, got %d", len(inv.calls))
	}
}

func TestParseScheduleInterval(t *testing.T) {
	t.Parallel()
	d, err := parseScheduleInterval("rate(5 minutes)")
	if err != nil || d != 5*time.Minute {
		t.Fatalf("got %v %v", d, err)
	}
	d, err = parseScheduleInterval("cron(0/5 * * * ? *)")
	if err != nil || d != time.Minute {
		t.Fatalf("cron approx: %v %v", d, err)
	}
}
