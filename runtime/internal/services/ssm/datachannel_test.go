package ssm

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/simulith/simulith/runtime/internal/contracts"
	"github.com/simulith/simulith/runtime/internal/state"
)

func TestDataChannel_handshake(t *testing.T) {
	t.Parallel()
	h, store := testHandlerWithEC2(t)
	instID := "i-dc001"
	if err := store.CreateEC2Instance(context.Background(), state.StoredEC2Instance{
		InstanceID:       instID,
		State:            "running",
		SidecarContainer: "c",
		SSHHostPort:      2224,
		CreatedAt:        time.Now().UTC().Format(time.RFC3339),
	}); err != nil {
		t.Fatalf("CreateEC2Instance: %v", err)
	}

	startOp := contracts.Operation{Name: "StartSession", Protocol: contracts.JSONProtocol11}
	rec := httptest.NewRecorder()
	h.ServeOperation(rec, startOp, []byte(`{"Target":"`+instID+`"}`))
	if rec.Code != http.StatusOK {
		t.Fatalf("StartSession: %d %s", rec.Code, rec.Body.String())
	}
	var startOut struct {
		SessionID  string `json:"SessionId"`
		TokenValue string `json:"TokenValue"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &startOut); err != nil {
		t.Fatalf("decode: %v", err)
	}

	srv := httptest.NewServer(http.HandlerFunc(h.ServeDataChannel))
	t.Cleanup(srv.Close)

	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http") + "/v1/ssm/data-channel/" + startOut.SessionID + "?stream=input"
	conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer conn.Close()

	handshake, _ := json.Marshal(openDataChannelInput{
		MessageSchemaVersion: dataChannelMessageSchemaVersion,
		RequestID:            "req-1",
		TokenValue:           startOut.TokenValue,
		ClientID:             "client-1",
	})
	if err := conn.WriteMessage(websocket.TextMessage, handshake); err != nil {
		t.Fatalf("write handshake: %v", err)
	}
	_, msg, err := conn.ReadMessage()
	if err != nil {
		t.Fatalf("read ack: %v", err)
	}
	var ack openDataChannelOutput
	if err := json.Unmarshal(msg, &ack); err != nil {
		t.Fatalf("decode ack: %v", err)
	}
	if ack.Status != "Connected" || ack.RequestID != "req-1" {
		t.Fatalf("ack: %+v", ack)
	}
}

func TestDataChannel_rejectsBadToken(t *testing.T) {
	t.Parallel()
	h, _ := testHandlerWithEC2(t)
	srv := httptest.NewServer(http.HandlerFunc(h.ServeDataChannel))
	t.Cleanup(srv.Close)

	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http") + "/v1/ssm/data-channel/nosuch?stream=input"
	conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer conn.Close()

	handshake, _ := json.Marshal(openDataChannelInput{
		MessageSchemaVersion: dataChannelMessageSchemaVersion,
		RequestID:            "req-2",
		TokenValue:           "bad-token",
	})
	_ = conn.WriteMessage(websocket.TextMessage, handshake)
	_, _, err = conn.ReadMessage()
	if err == nil {
		t.Fatal("expected close after bad token")
	}
}