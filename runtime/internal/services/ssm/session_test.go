package ssm

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/simulith/simulith/runtime/internal/config"
	"github.com/simulith/simulith/runtime/internal/contracts"
	"github.com/simulith/simulith/runtime/internal/state"
)

func testHandlerWithEC2(t *testing.T) (*Handler, state.EC2Store) {
	t.Helper()
	store, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: ":memory:"})
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })
	return NewHandler(store, store, "us-east-1", "000000000000"), store
}

func TestDescribeInstanceInformation_sidecarInstance(t *testing.T) {
	t.Parallel()
	h, store := testHandlerWithEC2(t)
	instID := "i-testsession001"
	if err := store.CreateEC2Instance(context.Background(), state.StoredEC2Instance{
		InstanceID:       instID,
		State:            "running",
		SidecarContainer: "simulith-ec2-ssh",
		SSHHostPort:      2222,
		PrivateIPAddress: "10.0.0.5",
		CreatedAt:        time.Now().UTC().Format(time.RFC3339),
	}); err != nil {
		t.Fatalf("CreateEC2Instance: %v", err)
	}

	op := contracts.Operation{Name: "DescribeInstanceInformation", Protocol: contracts.JSONProtocol11}
	rec := httptest.NewRecorder()
	h.ServeOperation(rec, op, []byte(`{"Filters":[{"Key":"InstanceIds","Values":["`+instID+`"]}]}`))
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var out struct {
		List []map[string]any `json:"InstanceInformationList"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(out.List) != 1 {
		t.Fatalf("expected 1 instance, got %d", len(out.List))
	}
	if out.List[0]["InstanceId"] != instID {
		t.Fatalf("instance id: %+v", out.List[0])
	}
}

func TestStartSession_and_terminate(t *testing.T) {
	t.Parallel()
	h, store := testHandlerWithEC2(t)
	instID := "i-testsession002"
	if err := store.CreateEC2Instance(context.Background(), state.StoredEC2Instance{
		InstanceID:       instID,
		State:            "running",
		SidecarContainer: "c",
		SSHHostPort:      2223,
		CreatedAt:        time.Now().UTC().Format(time.RFC3339),
	}); err != nil {
		t.Fatalf("CreateEC2Instance: %v", err)
	}

	startOp := contracts.Operation{Name: "StartSession", Protocol: contracts.JSONProtocol11}
	rec := httptest.NewRecorder()
	h.ServeOperation(rec, startOp, []byte(`{"Target":"`+instID+`"}`))
	if rec.Code != http.StatusOK {
		t.Fatalf("StartSession status=%d body=%s", rec.Code, rec.Body.String())
	}
	var startOut struct {
		SessionID  string `json:"SessionId"`
		TokenValue string `json:"TokenValue"`
		StreamURL  string `json:"StreamUrl"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &startOut); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if startOut.SessionID == "" || startOut.TokenValue == "" || startOut.StreamURL == "" {
		t.Fatalf("start response: %+v", startOut)
	}

	termOp := contracts.Operation{Name: "TerminateSession", Protocol: contracts.JSONProtocol11}
	termRec := httptest.NewRecorder()
	h.ServeOperation(termRec, termOp, []byte(`{"SessionId":"`+startOut.SessionID+`"}`))
	if termRec.Code != http.StatusOK {
		t.Fatalf("TerminateSession: %d %s", termRec.Code, termRec.Body.String())
	}
}

func TestStartSession_targetNotConnected(t *testing.T) {
	t.Parallel()
	h, store := testHandlerWithEC2(t)
	instID := "i-nosidecar"
	if err := store.CreateEC2Instance(context.Background(), state.StoredEC2Instance{
		InstanceID: instID,
		State:      "running",
		CreatedAt:  time.Now().UTC().Format(time.RFC3339),
	}); err != nil {
		t.Fatalf("CreateEC2Instance: %v", err)
	}
	op := contracts.Operation{Name: "StartSession", Protocol: contracts.JSONProtocol11}
	rec := httptest.NewRecorder()
	h.ServeOperation(rec, op, []byte(`{"Target":"`+instID+`"}`))
	if rec.Code == http.StatusOK {
		t.Fatalf("expected error, got %s", rec.Body.String())
	}
}