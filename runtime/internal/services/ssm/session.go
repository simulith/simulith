package ssm

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/simulith/simulith/runtime/internal/contracts"
	"github.com/simulith/simulith/runtime/internal/protocol/awserrors"
	"github.com/simulith/simulith/runtime/internal/state"
)

// EC2SessionNodes lists EC2 instances for Session Manager control-plane emulation.
type EC2SessionNodes interface {
	ListEC2Instances(ctx context.Context, instanceIDs, subnetIDs, vpcIDs []string) ([]state.StoredEC2Instance, error)
	GetEC2Instance(ctx context.Context, instanceID string) (*state.StoredEC2Instance, error)
}

type sessionRecord struct {
	ID      string
	Target  string
	Token   string
	Status  string
	Started time.Time
}

func (h *Handler) ensureSessions() {
	if h.sessions == nil {
		h.sessions = make(map[string]*sessionRecord)
	}
}

func (h *Handler) describeInstanceInformation(w http.ResponseWriter, op contracts.Operation, body []byte) {
	if h.EC2 == nil {
		writeJSON(w, op.Protocol, map[string]any{"InstanceInformationList": []any{}})
		return
	}
	var req struct {
		Filters []struct {
			Key    string   `json:"Key"`
			Values []string `json:"Values"`
		} `json:"Filters"`
	}
	_ = json.Unmarshal(body, &req)

	instances, err := h.EC2.ListEC2Instances(context.Background(), nil, nil, nil)
	if err != nil {
		writeServiceError(w, op.Protocol, awserrors.ServiceFault("InternalServerError", err.Error(), http.StatusInternalServerError, nil))
		return
	}

	wantIDs := filterInstanceIDs(req.Filters)
	list := make([]map[string]any, 0)
	for _, inst := range instances {
		if !managedSidecarInstance(inst) {
			continue
		}
		if len(wantIDs) > 0 {
			if _, ok := wantIDs[inst.InstanceID]; !ok {
				continue
			}
		}
		list = append(list, instanceInformationFromEC2(inst))
	}
	writeJSON(w, op.Protocol, map[string]any{"InstanceInformationList": list})
}

func filterInstanceIDs(filters []struct {
	Key    string   `json:"Key"`
	Values []string `json:"Values"`
}) map[string]struct{} {
	out := map[string]struct{}{}
	for _, f := range filters {
		if !strings.EqualFold(f.Key, "InstanceIds") {
			continue
		}
		for _, v := range f.Values {
			v = strings.TrimSpace(v)
			if v != "" {
				out[v] = struct{}{}
			}
		}
	}
	return out
}

func managedSidecarInstance(inst state.StoredEC2Instance) bool {
	if !strings.EqualFold(inst.State, "running") {
		return false
	}
	return inst.SidecarContainer != "" && inst.SSHHostPort > 0
}

func instanceInformationFromEC2(inst state.StoredEC2Instance) map[string]any {
	ip := inst.PrivateIPAddress
	if ip == "" {
		ip = "127.0.0.1"
	}
	return map[string]any{
		"InstanceId":        inst.InstanceID,
		"PingStatus":        "Online",
		"PlatformType":      "Linux",
		"AgentVersion":      "3.3.2299.0",
		"IsLatestVersion":   false,
		"ResourceType":      "EC2Instance",
		"IPAddress":         ip,
		"ComputerName":      inst.InstanceID,
		"SourceId":          inst.InstanceID,
		"LastPingDateTime": float64(time.Now().Unix()),
	}
}

func (h *Handler) getConnectionStatus(w http.ResponseWriter, op contracts.Operation, body []byte) {
	var req struct {
		Target string `json:"Target"`
	}
	if err := json.Unmarshal(body, &req); err != nil || strings.TrimSpace(req.Target) == "" {
		writeServiceError(w, op.Protocol, awserrors.Validation("Target is required"))
		return
	}
	target := strings.TrimSpace(req.Target)
	status, err := h.connectionStatusForTarget(target)
	if err != nil {
		h.writeSessionTargetError(w, op, err)
		return
	}
	writeJSON(w, op.Protocol, map[string]any{
		"Status":     status,
		"Target":     target,
		"TargetStatus": status,
	})
}

func (h *Handler) connectionStatusForTarget(target string) (string, error) {
	if h.EC2 == nil {
		return "", errTargetNotConnected(target)
	}
	inst, err := h.EC2.GetEC2Instance(context.Background(), target)
	if err != nil {
		if err == state.ErrEC2InstanceNotFound {
			return "", errInvalidTarget(target)
		}
		return "", err
	}
	if !managedSidecarInstance(*inst) {
		return "", errTargetNotConnected(target)
	}
	return "connected", nil
}

func (h *Handler) startSession(w http.ResponseWriter, op contracts.Operation, body []byte) {
	var req struct {
		Target       string `json:"Target"`
		DocumentName string `json:"DocumentName"`
	}
	if err := json.Unmarshal(body, &req); err != nil || strings.TrimSpace(req.Target) == "" {
		writeServiceError(w, op.Protocol, awserrors.Validation("Target is required"))
		return
	}
	target := strings.TrimSpace(req.Target)
	if _, err := h.connectionStatusForTarget(target); err != nil {
		h.writeSessionTargetError(w, op, err)
		return
	}
	sessionID, err := newSessionID()
	if err != nil {
		writeServiceError(w, op.Protocol, awserrors.ServiceFault("InternalServerError", "failed to generate session id", http.StatusInternalServerError, nil))
		return
	}
	token, err := newSessionToken()
	if err != nil {
		writeServiceError(w, op.Protocol, awserrors.ServiceFault("InternalServerError", "failed to generate session token", http.StatusInternalServerError, nil))
		return
	}

	h.mu.Lock()
	h.ensureSessions()
	h.sessions[sessionID] = &sessionRecord{ID: sessionID, Target: target, Token: token, Status: "Connected", Started: time.Now()}
	h.mu.Unlock()

	writeJSON(w, op.Protocol, map[string]any{
		"SessionId":   sessionID,
		"TokenValue":  token,
		"StreamUrl":   simulithStreamURL(h.Region, sessionID),
	})
}

// sessionMatchesDescribeState maps AWS DescribeSessions State (Active/History) to in-memory Status.
func sessionMatchesDescribeState(rec *sessionRecord, wantState string) bool {
	switch strings.ToLower(strings.TrimSpace(wantState)) {
	case "active":
		return strings.EqualFold(rec.Status, "Connected")
	case "history":
		return strings.EqualFold(rec.Status, "Terminated")
	default:
		return strings.EqualFold(rec.Status, wantState)
	}
}

func (h *Handler) terminateSession(w http.ResponseWriter, op contracts.Operation, body []byte) {
	var req struct {
		SessionID string `json:"SessionId"`
	}
	if err := json.Unmarshal(body, &req); err != nil || strings.TrimSpace(req.SessionID) == "" {
		writeServiceError(w, op.Protocol, awserrors.Validation("SessionId is required"))
		return
	}
	sid := strings.TrimSpace(req.SessionID)
	h.mu.Lock()
	if rec, ok := h.sessions[sid]; ok {
		rec.Status = "Terminated"
		delete(h.sessions, sid)
	}
	h.mu.Unlock()
	writeJSON(w, op.Protocol, map[string]any{"SessionId": sid})
}

func (h *Handler) describeSessions(w http.ResponseWriter, op contracts.Operation, body []byte) {
	var req struct {
		State string `json:"State"`
	}
	_ = json.Unmarshal(body, &req)
	wantState := strings.TrimSpace(req.State)

	h.mu.Lock()
	sessions := make([]*sessionRecord, 0, len(h.sessions))
	for _, rec := range h.sessions {
		if wantState != "" && !sessionMatchesDescribeState(rec, wantState) {
			continue
		}
		sessions = append(sessions, rec)
	}
	h.mu.Unlock()

	out := make([]map[string]any, 0, len(sessions))
	for _, rec := range sessions {
		out = append(out, map[string]any{
			"SessionId":  rec.ID,
			"Target":     rec.Target,
			"Status":     rec.Status,
			"StartDate":  float64(rec.Started.Unix()) + float64(rec.Started.Nanosecond())/1e9,
			"DocumentName": "SSM-SessionManagerRunShell",
			"Owner":      "simulith",
		})
	}
	writeJSON(w, op.Protocol, map[string]any{"Sessions": out})
}

func (h *Handler) writeSessionTargetError(w http.ResponseWriter, op contracts.Operation, err error) {
	switch {
	case isInvalidTarget(err):
		writeServiceError(w, op.Protocol, awserrors.ServiceFault("InvalidTarget", err.Error(), http.StatusBadRequest, nil))
	case isTargetNotConnected(err):
		writeServiceError(w, op.Protocol, awserrors.ServiceFault("TargetNotConnected", err.Error(), http.StatusBadRequest, nil))
	default:
		writeServiceError(w, op.Protocol, awserrors.ServiceFault("InternalServerError", err.Error(), http.StatusInternalServerError, nil))
	}
}

type targetError struct {
	code string
	msg  string
}

func (e *targetError) Error() string { return e.msg }

func errInvalidTarget(target string) error {
	return &targetError{code: "InvalidTarget", msg: fmt.Sprintf("Target %s is not found.", target)}
}

func errTargetNotConnected(target string) error {
	return &targetError{code: "TargetNotConnected", msg: fmt.Sprintf("Target %s is not connected.", target)}
}

func isInvalidTarget(err error) bool {
	var te *targetError
	return err != nil && errorsAsTarget(err, &te) && te.code == "InvalidTarget"
}

func isTargetNotConnected(err error) bool {
	var te *targetError
	return err != nil && errorsAsTarget(err, &te) && te.code == "TargetNotConnected"
}

func errorsAsTarget(err error, te **targetError) bool {
	e, ok := err.(*targetError)
	if !ok {
		return false
	}
	*te = e
	return true
}

func newSessionID() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return strings.ToLower(hex.EncodeToString(b)), nil
}

func newSessionToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

func simulithStreamURL(region, sessionID string) string {
	host := strings.TrimSpace(os.Getenv("SIMULITH_HOST"))
	if host == "" {
		host = "127.0.0.1"
	}
	port := strings.TrimSpace(os.Getenv("SIMULITH_PORT"))
	if port == "" {
		port = "4566"
	}
	_ = region
	return fmt.Sprintf("ws://%s:%s/v1/ssm/data-channel/%s?stream=input", host, port, sessionID)
}