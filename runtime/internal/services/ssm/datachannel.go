package ssm

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"strings"

	"github.com/gorilla/websocket"
)

const dataChannelMessageSchemaVersion = "1.0"

var dataChannelUpgrader = websocket.Upgrader{
	CheckOrigin: func(r *http.Request) bool { return true },
}

type openDataChannelInput struct {
	MessageSchemaVersion string `json:"MessageSchemaVersion"`
	RequestID            string `json:"RequestId"`
	TokenValue           string `json:"TokenValue"`
	ClientID             string `json:"ClientId"`
}

type openDataChannelOutput struct {
	MessageSchemaVersion string `json:"MessageSchemaVersion"`
	RequestID            string `json:"RequestId"`
	SchemaVersion        string `json:"SchemaVersion"`
	Status               string `json:"Status"`
}

// ServeDataChannel handles WebSocket /v1/ssm/data-channel/<session-id>.
func (h *Handler) ServeDataChannel(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	const prefix = "/v1/ssm/data-channel/"
	if !strings.HasPrefix(r.URL.Path, prefix) {
		http.NotFound(w, r)
		return
	}
	sessionID := strings.TrimPrefix(r.URL.Path, prefix)
	if i := strings.IndexByte(sessionID, '/'); i >= 0 {
		sessionID = sessionID[:i]
	}
	sessionID = strings.TrimSpace(sessionID)
	if sessionID == "" {
		http.Error(w, "session id required", http.StatusBadRequest)
		return
	}

	conn, err := dataChannelUpgrader.Upgrade(w, r, nil)
	if err != nil {
		slog.Debug("ssm data-channel upgrade failed", "error", err)
		return
	}
	defer conn.Close()

	_, raw, err := conn.ReadMessage()
	if err != nil {
		return
	}
	var in openDataChannelInput
	if err := json.Unmarshal(raw, &in); err != nil {
		_ = conn.WriteMessage(websocket.CloseMessage, websocket.FormatCloseMessage(websocket.ClosePolicyViolation, "invalid handshake"))
		return
	}
	if strings.TrimSpace(in.TokenValue) == "" {
		_ = conn.WriteMessage(websocket.CloseMessage, websocket.FormatCloseMessage(websocket.ClosePolicyViolation, "TokenValue required"))
		return
	}
	rec, ok := h.sessionByIDAndToken(sessionID, strings.TrimSpace(in.TokenValue))
	if !ok {
		_ = conn.WriteMessage(websocket.CloseMessage, websocket.FormatCloseMessage(websocket.ClosePolicyViolation, "invalid session or token"))
		return
	}
	_ = rec

	out := openDataChannelOutput{
		MessageSchemaVersion: dataChannelMessageSchemaVersion,
		RequestID:            in.RequestID,
		SchemaVersion:        dataChannelMessageSchemaVersion,
		Status:               "Connected",
	}
	outBytes, err := json.Marshal(out)
	if err != nil {
		return
	}
	if err := conn.WriteMessage(websocket.TextMessage, outBytes); err != nil {
		return
	}

	stream := parseStreamKind(r.URL.Query().Get("stream"))
	bridge := h.bridgeForSession(sessionID, rec)
	bridge.attach(stream, conn)
	if bridge.streamsReady() {
		<-bridge.done
		return
	}
	for {
		if _, _, err := conn.ReadMessage(); err != nil {
			return
		}
	}
}

func (h *Handler) sessionByIDAndToken(sessionID, token string) (*sessionRecord, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	rec, ok := h.sessions[sessionID]
	if !ok || !strings.EqualFold(rec.Status, "Connected") {
		return nil, false
	}
	if rec.Token != token {
		return nil, false
	}
	return rec, true
}