package admin_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/simulith/simulith/runtime/internal/admin"
	"github.com/simulith/simulith/runtime/internal/config"
	"github.com/simulith/simulith/runtime/internal/runtime"
	"github.com/simulith/simulith/runtime/internal/snapshot"
	"github.com/simulith/simulith/runtime/internal/state"
)

func testStore(t *testing.T) *state.SQLiteStore {
	t.Helper()
	store, err := state.OpenSQLite(config.State{
		Driver: "sqlite",
		Path:   filepath.Join(t.TempDir(), "state.db"),
	})
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })
	return store
}

func testCfg() config.Runtime {
	return config.Runtime{
		Host: "127.0.0.1",
		Port: "4566",
		Auth: config.Auth{Region: "us-east-1"},
	}
}

func registerAdmin(t *testing.T) (*http.ServeMux, *state.SQLiteStore) {
	t.Helper()
	store := testStore(t)
	mux := http.NewServeMux()
	admin.Register(mux, store, testCfg())
	return mux, store
}

func TestStatus(t *testing.T) {
	mux, _ := registerAdmin(t)

	req := httptest.NewRequest(http.MethodGet, "/_simulith/v1/status", nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status code = %d, want 200", rec.Code)
	}
	var body map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if body["status"] != "ok" {
		t.Fatalf("status = %q", body["status"])
	}
	if body["listen"] != "127.0.0.1:4566" {
		t.Fatalf("listen = %q", body["listen"])
	}
}

func TestSeedAndReset(t *testing.T) {
	mux, store := registerAdmin(t)

	seedReq := httptest.NewRequest(http.MethodPost, "/_simulith/v1/seed", nil)
	seedRec := httptest.NewRecorder()
	mux.ServeHTTP(seedRec, seedReq)
	if seedRec.Code != http.StatusOK {
		t.Fatalf("seed status = %d body=%s", seedRec.Code, seedRec.Body.String())
	}

	page, err := store.ListTables(t.Context(), state.ListTablesFilter{})
	if err != nil {
		t.Fatalf("list tables: %v", err)
	}
	if len(page.TableNames) == 0 {
		t.Fatal("expected seeded tables")
	}

	resetReq := httptest.NewRequest(http.MethodPost, "/_simulith/v1/reset", nil)
	resetRec := httptest.NewRecorder()
	mux.ServeHTTP(resetRec, resetReq)
	if resetRec.Code != http.StatusOK {
		t.Fatalf("reset status = %d body=%s", resetRec.Code, resetRec.Body.String())
	}

	page, err = store.ListTables(t.Context(), state.ListTablesFilter{})
	if err != nil {
		t.Fatalf("list tables after reset: %v", err)
	}
	if len(page.TableNames) != 0 {
		t.Fatalf("expected no tables after reset, got %d", len(page.TableNames))
	}
}

func TestMethodNotAllowed(t *testing.T) {
	mux, _ := registerAdmin(t)

	req := httptest.NewRequest(http.MethodGet, "/_simulith/v1/seed", nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status = %d", rec.Code)
	}
	body, _ := io.ReadAll(rec.Body)
	if len(body) == 0 {
		t.Fatal("expected error body")
	}
}

func TestSnapshotExportImport(t *testing.T) {
	mux, store := registerAdmin(t)

	seedReq := httptest.NewRequest(http.MethodPost, "/_simulith/v1/seed", nil)
	seedRec := httptest.NewRecorder()
	mux.ServeHTTP(seedRec, seedReq)
	if seedRec.Code != http.StatusOK {
		t.Fatalf("seed: %d", seedRec.Code)
	}

	exportReq := httptest.NewRequest(http.MethodGet, "/_simulith/v1/snapshot", nil)
	exportRec := httptest.NewRecorder()
	mux.ServeHTTP(exportRec, exportReq)
	if exportRec.Code != http.StatusOK {
		t.Fatalf("export: %d %s", exportRec.Code, exportRec.Body.String())
	}

	var doc snapshot.Document
	if err := json.Unmarshal(exportRec.Body.Bytes(), &doc); err != nil {
		t.Fatalf("decode export: %v", err)
	}
	if doc.Kind != snapshot.Kind {
		t.Fatalf("kind = %q", doc.Kind)
	}

	resetReq := httptest.NewRequest(http.MethodPost, "/_simulith/v1/reset", nil)
	resetRec := httptest.NewRecorder()
	mux.ServeHTTP(resetRec, resetReq)

	importReq := httptest.NewRequest(http.MethodPost, "/_simulith/v1/snapshot", bytes.NewReader(exportRec.Body.Bytes()))
	importRec := httptest.NewRecorder()
	mux.ServeHTTP(importRec, importReq)
	if importRec.Code != http.StatusOK {
		t.Fatalf("import: %d %s", importRec.Code, importRec.Body.String())
	}

	page, err := store.ListTables(t.Context(), state.ListTablesFilter{})
	if err != nil {
		t.Fatalf("list tables: %v", err)
	}
	if len(page.TableNames) == 0 {
		t.Fatal("expected tables after import")
	}
}

func TestSQSMessagesPeek(t *testing.T) {
	mux, _ := registerAdmin(t)

	seedReq := httptest.NewRequest(http.MethodPost, "/_simulith/v1/seed", nil)
	seedRec := httptest.NewRecorder()
	mux.ServeHTTP(seedRec, seedReq)
	if seedRec.Code != http.StatusOK {
		t.Fatalf("seed: %d", seedRec.Code)
	}

	req := httptest.NewRequest(http.MethodGet, "/_simulith/v1/sqs/messages?queueName=demo-queue", nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("peek: %d %s", rec.Code, rec.Body.String())
	}

	var body struct {
		Status    string `json:"status"`
		QueueName string `json:"queueName"`
		Messages  []struct {
			Body string `json:"body"`
		} `json:"messages"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if body.QueueName != "demo-queue" {
		t.Fatalf("queueName = %q", body.QueueName)
	}
	if len(body.Messages) == 0 {
		t.Fatal("expected seeded message")
	}
	if !strings.Contains(body.Messages[0].Body, "seed") {
		t.Fatalf("body = %q", body.Messages[0].Body)
	}

	// Peek again — message still present (no ReceiveMessage).
	rec2 := httptest.NewRecorder()
	mux.ServeHTTP(rec2, req)
	if rec2.Code != http.StatusOK {
		t.Fatalf("second peek: %d", rec2.Code)
	}
}

func TestEventBridgeRulesPeek(t *testing.T) {
	mux, store := registerAdmin(t)
	ctx := context.Background()

	if err := store.PutRule(ctx, state.StoredEventBridgeRule{
		Name:               "console-peek-rule",
		ARN:                "arn:aws:events:us-east-1:000000000000:rule/console-peek-rule",
		ScheduleExpression: "rate(5 minutes)",
		State:              "ENABLED",
		Description:        "admin peek test",
		EventBusName:       "default",
		LastInvokedAt:      "2026-07-30T12:00:00Z",
		CreatedAt:          "2026-07-30T11:00:00Z",
	}); err != nil {
		t.Fatalf("PutRule: %v", err)
	}
	if err := store.PutTargets(ctx, "default", "console-peek-rule", []state.StoredEventBridgeTarget{{
		EventBusName: "default",
		RuleName:     "console-peek-rule",
		TargetID:     "1",
		ARN:          "arn:aws:lambda:us-east-1:000000000000:function:demo-fn",
	}}); err != nil {
		t.Fatalf("PutTargets: %v", err)
	}

	req := httptest.NewRequest(http.MethodGet, "/_simulith/v1/eventbridge/rules", nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("peek: %d %s", rec.Code, rec.Body.String())
	}

	var body struct {
		Status string `json:"status"`
		Rules  []struct {
			Name          string `json:"name"`
			LastInvokedAt string `json:"lastInvokedAt"`
			Targets       []struct {
				ID  string `json:"id"`
				ARN string `json:"arn"`
			} `json:"targets"`
		} `json:"rules"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if body.Status != "ok" {
		t.Fatalf("status = %q", body.Status)
	}
	if len(body.Rules) != 1 || body.Rules[0].Name != "console-peek-rule" {
		t.Fatalf("rules = %+v", body.Rules)
	}
	if body.Rules[0].LastInvokedAt != "2026-07-30T12:00:00Z" {
		t.Fatalf("lastInvokedAt = %q", body.Rules[0].LastInvokedAt)
	}
	if len(body.Rules[0].Targets) != 1 || body.Rules[0].Targets[0].ID != "1" {
		t.Fatalf("targets = %+v", body.Rules[0].Targets)
	}
}

func TestSESOutboxPeek(t *testing.T) {
	mux, store := registerAdmin(t)
	ctx := context.Background()

	if err := store.PutOutboxMessage(ctx, state.StoredSESOutboxMessage{
		MessageID:    "msg-console-peek-1",
		Source:       "otp@example.com",
		Destinations: `["user@example.com"]`,
		Subject:      "Your code 123456",
		TextBody:     "Code: 123456",
		TemplateName: "otp",
		TemplateData: `{"code":"123456"}`,
		CreatedAt:    "2026-07-31T12:00:00Z",
	}); err != nil {
		t.Fatalf("PutOutboxMessage: %v", err)
	}

	req := httptest.NewRequest(http.MethodGet, "/_simulith/v1/ses/outbox?limit=10", nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("peek: %d %s", rec.Code, rec.Body.String())
	}

	var body struct {
		Status   string `json:"status"`
		Messages []struct {
			MessageID    string   `json:"messageId"`
			Source       string   `json:"source"`
			Destinations []string `json:"destinations"`
			Subject      string   `json:"subject"`
			TemplateName string   `json:"templateName"`
		} `json:"messages"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if body.Status != "ok" {
		t.Fatalf("status = %q", body.Status)
	}
	if len(body.Messages) != 1 || body.Messages[0].MessageID != "msg-console-peek-1" {
		t.Fatalf("messages = %+v", body.Messages)
	}
	if body.Messages[0].Source != "otp@example.com" || body.Messages[0].TemplateName != "otp" {
		t.Fatalf("message fields = %+v", body.Messages[0])
	}
	if len(body.Messages[0].Destinations) != 1 || body.Messages[0].Destinations[0] != "user@example.com" {
		t.Fatalf("destinations = %+v", body.Messages[0].Destinations)
	}

	delReq := httptest.NewRequest(http.MethodDelete, "/_simulith/v1/ses/outbox?messageId=msg-console-peek-1", nil)
	delRec := httptest.NewRecorder()
	mux.ServeHTTP(delRec, delReq)
	if delRec.Code != http.StatusOK {
		t.Fatalf("delete: %d %s", delRec.Code, delRec.Body.String())
	}

	rec2 := httptest.NewRecorder()
	mux.ServeHTTP(rec2, httptest.NewRequest(http.MethodGet, "/_simulith/v1/ses/outbox?limit=10", nil))
	if rec2.Code != http.StatusOK {
		t.Fatalf("peek after delete: %d", rec2.Code)
	}
	var after struct {
		Messages []struct {
			MessageID string `json:"messageId"`
		} `json:"messages"`
	}
	if err := json.Unmarshal(rec2.Body.Bytes(), &after); err != nil {
		t.Fatalf("decode after delete: %v", err)
	}
	for _, m := range after.Messages {
		if m.MessageID == "msg-console-peek-1" {
			t.Fatal("message should be deleted")
		}
	}
}

func TestSNSMessagesPeek(t *testing.T) {
	mux, store := registerAdmin(t)
	ctx := context.Background()

	topicARN := "arn:aws:sns:us-east-1:000000000000:console-peek-topic"
	if err := store.CreateTopic(ctx, "console-peek-topic", topicARN, "2026-08-01T12:00:00Z"); err != nil {
		t.Fatalf("CreateTopic: %v", err)
	}
	if err := store.PublishMessage(ctx, topicARN, "msg-sns-peek-1", "Alarm fired", `{"state":"ALARM"}`, "2026-08-01T12:01:00Z"); err != nil {
		t.Fatalf("PublishMessage: %v", err)
	}

	req := httptest.NewRequest(http.MethodGet, "/_simulith/v1/sns/messages?limit=10&topicArn="+topicARN, nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("peek: %d %s", rec.Code, rec.Body.String())
	}

	var body struct {
		Status   string `json:"status"`
		Messages []struct {
			TopicARN  string `json:"topicArn"`
			MessageID string `json:"messageId"`
			Subject   string `json:"subject"`
			Body      string `json:"body"`
		} `json:"messages"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if body.Status != "ok" {
		t.Fatalf("status = %q", body.Status)
	}
	if len(body.Messages) != 1 || body.Messages[0].MessageID != "msg-sns-peek-1" {
		t.Fatalf("messages = %+v", body.Messages)
	}
	if body.Messages[0].Subject != "Alarm fired" || body.Messages[0].TopicARN != topicARN {
		t.Fatalf("message fields = %+v", body.Messages[0])
	}
}

func TestAdminRoutesDoNotMatchAWSMux(t *testing.T) {
	mux := http.NewServeMux()
	cfg := testRuntimeConfig(t)
	closeRoutes, err := runtime.RegisterRoutes(mux, cfg, slog.Default())
	if err != nil {
		t.Fatalf("register routes: %v", err)
	}
	t.Cleanup(closeRoutes)

	adminReq := httptest.NewRequest(http.MethodGet, "/_simulith/v1/status", nil)
	adminRec := httptest.NewRecorder()
	mux.ServeHTTP(adminRec, adminReq)
	if adminRec.Code != http.StatusOK {
		t.Fatalf("admin status = %d", adminRec.Code)
	}

	listBody := []byte(`{}`)
	awsReq := httptest.NewRequest(http.MethodPost, "/", bytes.NewReader(listBody))
	awsReq.Header.Set("Content-Type", "application/x-amz-json-1.0")
	awsReq.Header.Set("X-Amz-Target", "DynamoDB_20120810.ListTables")
	awsRec := httptest.NewRecorder()
	mux.ServeHTTP(awsRec, awsReq)
	if awsRec.Code != http.StatusOK {
		t.Fatalf("aws list tables = %d body=%s", awsRec.Code, awsRec.Body.String())
	}
}

func testRuntimeConfig(t *testing.T) config.Runtime {
	t.Helper()
	return config.Runtime{
		State: config.State{
			Driver: "sqlite",
			Path:   filepath.Join(t.TempDir(), "state.db"),
		},
		Auth: config.Auth{Region: "us-east-1"},
	}
}
