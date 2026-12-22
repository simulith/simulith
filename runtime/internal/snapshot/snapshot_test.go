package snapshot_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/simulith/simulith/runtime/internal/config"
	"github.com/simulith/simulith/runtime/internal/seed"
	"github.com/simulith/simulith/runtime/internal/services/rds"
	"github.com/simulith/simulith/runtime/internal/services/sqs"
	"github.com/simulith/simulith/runtime/internal/snapshot"
	"github.com/simulith/simulith/runtime/internal/state"
)

func TestExportRestore_roundTrip(t *testing.T) {
	t.Parallel()

	store, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: t.TempDir() + "/state.db"})
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	ctx := context.Background()
	fixture, err := seed.Load("")
	if err != nil {
		t.Fatalf("Load seed: %v", err)
	}
	if err := seed.Apply(ctx, store, fixture, seed.ApplyOptions{
		Region:     "us-east-1",
		RDSSidecar: &rds.MockSidecar{NextHostPort: 15432},
	}); err != nil {
		t.Fatalf("Apply seed: %v", err)
	}

	doc, err := snapshot.Export(ctx, store)
	if err != nil {
		t.Fatalf("Export: %v", err)
	}
	if doc.Kind != snapshot.Kind {
		t.Fatalf("kind = %q", doc.Kind)
	}

	dir := t.TempDir()
	path := filepath.Join(dir, "snap.json")
	if err := snapshot.WriteFile(path, doc); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	if err := store.PutItem(ctx, "Demo", `{"Id":{"S":"99"}}`, []byte(`{"Id":{"S":"99"},"Name":{"S":"Mutated"}}`)); err != nil {
		t.Fatalf("mutate: %v", err)
	}

	loaded, err := snapshot.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	if err := snapshot.Restore(ctx, store, loaded, snapshot.RestoreOptions{}); err != nil {
		t.Fatalf("Restore: %v", err)
	}

	got, err := store.GetItem(ctx, "Demo", `{"Id":{"S":"1"}}`)
	if err != nil {
		t.Fatalf("GetItem Alice: %v", err)
	}
	if string(got) == "" {
		t.Fatal("expected restored item")
	}
	if _, err := store.GetItem(ctx, "Demo", `{"Id":{"S":"99"}}`); err != state.ErrItemNotFound {
		t.Fatalf("expected mutation removed, got %v", err)
	}
}

func TestRestore_preservesSQSMessageFields(t *testing.T) {
	t.Parallel()

	store, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: ":memory:"})
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	ctx := context.Background()
	if err := store.PutQueue(ctx, "q1", "http://127.0.0.1:4566/000000000000/q1", nil); err != nil {
		t.Fatalf("PutQueue: %v", err)
	}
	msg := state.StoredMessage{
		MessageID:       "msg-1",
		QueueName:       "q1",
		Body:            "payload",
		MD5Body:         sqs.MD5OfBody("payload"),
		DelaySeconds:    0,
		VisibleAfter:    "2026-01-01T00:00:00Z",
		ReceiveCount:    2,
		CreatedAt:       "2026-01-01T00:00:00Z",
		ReceiptHandle:   "simulith:msg-1:2:abc",
		FirstReceivedAt: "2026-01-01T00:00:01Z",
	}
	if err := store.PutStoredMessage(ctx, msg); err != nil {
		t.Fatalf("PutStoredMessage: %v", err)
	}

	doc, err := snapshot.Export(ctx, store)
	if err != nil {
		t.Fatalf("Export: %v", err)
	}
	if err := store.ResetLocalState(ctx); err != nil {
		t.Fatalf("ResetLocalState: %v", err)
	}
	if err := snapshot.Restore(ctx, store, doc, snapshot.RestoreOptions{NoReset: true}); err != nil {
		t.Fatalf("Restore: %v", err)
	}

	got, err := store.GetMessage(ctx, "msg-1")
	if err != nil {
		t.Fatalf("GetMessage: %v", err)
	}
	if got.ReceiptHandle != msg.ReceiptHandle || got.ReceiveCount != 2 || got.VisibleAfter != msg.VisibleAfter {
		t.Fatalf("got %+v", got)
	}
}

func TestRestore_preservesSQSMessageAttributes(t *testing.T) {
	t.Parallel()

	store, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: ":memory:"})
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	ctx := context.Background()
	if err := store.PutQueue(ctx, "q1", "http://127.0.0.1:4566/000000000000/q1", nil); err != nil {
		t.Fatalf("PutQueue: %v", err)
	}
	attrsJSON := []byte(`{"TraceId":{"Type":"String","Value":"abc-123"}}`)
	if err := store.PutStoredMessage(ctx, state.StoredMessage{
		MessageID:    "msg-attrs",
		QueueName:    "q1",
		Body:         "payload",
		MD5Body:      sqs.MD5OfBody("payload"),
		Attributes:   attrsJSON,
		VisibleAfter: "2026-01-01T00:00:00Z",
	}); err != nil {
		t.Fatalf("PutStoredMessage: %v", err)
	}

	doc, err := snapshot.Export(ctx, store)
	if err != nil {
		t.Fatalf("Export: %v", err)
	}
	if len(doc.SQS.Messages) != 1 || len(doc.SQS.Messages[0].Attributes) == 0 {
		t.Fatalf("expected exported attributes, got %+v", doc.SQS.Messages)
	}

	if err := store.ResetLocalState(ctx); err != nil {
		t.Fatalf("ResetLocalState: %v", err)
	}
	if err := snapshot.Restore(ctx, store, doc, snapshot.RestoreOptions{NoReset: true}); err != nil {
		t.Fatalf("Restore: %v", err)
	}

	got, err := store.GetMessage(ctx, "msg-attrs")
	if err != nil {
		t.Fatalf("GetMessage: %v", err)
	}
	if string(got.Attributes) != string(attrsJSON) {
		t.Fatalf("attributes = %q, want %q", got.Attributes, attrsJSON)
	}
}

func TestExportRestore_SSMRoundTrip(t *testing.T) {
	t.Parallel()

	store, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: ":memory:"})
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	ctx := context.Background()
	if err := store.PutParameter(ctx, state.StoredParameter{
		Name:  "/app/dev/api-url",
		Type:  "String",
		Value: "http://127.0.0.1:8080",
	}); err != nil {
		t.Fatalf("PutParameter: %v", err)
	}

	doc, err := snapshot.Export(ctx, store)
	if err != nil {
		t.Fatalf("Export: %v", err)
	}
	if len(doc.SSM.Parameters) != 1 || doc.SSM.Parameters[0].Name != "/app/dev/api-url" {
		t.Fatalf("SSM section = %+v", doc.SSM)
	}

	if err := store.ResetLocalState(ctx); err != nil {
		t.Fatalf("ResetLocalState: %v", err)
	}
	if err := snapshot.Restore(ctx, store, doc, snapshot.RestoreOptions{NoReset: true}); err != nil {
		t.Fatalf("Restore: %v", err)
	}

	got, err := store.GetParameter(ctx, "/app/dev/api-url")
	if err != nil {
		t.Fatalf("GetParameter: %v", err)
	}
	if got.Value != "http://127.0.0.1:8080" {
		t.Fatalf("got %+v", got)
	}
}

func TestRestore_legacySnapshotWithoutSSM(t *testing.T) {
	t.Parallel()

	store, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: ":memory:"})
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	ctx := context.Background()
	if err := store.PutParameter(ctx, state.StoredParameter{Name: "/gone", Type: "String", Value: "x"}); err != nil {
		t.Fatalf("PutParameter: %v", err)
	}
	if err := store.PutTable(ctx, "T", []byte(`{"TableName":"T"}`)); err != nil {
		t.Fatalf("PutTable: %v", err)
	}

	doc := snapshot.NewDocument()
	doc.DynamoDB.Tables = []snapshot.TableRow{{Name: "T", Definition: []byte(`{"TableName":"T"}`)}}

	if err := snapshot.Restore(ctx, store, doc, snapshot.RestoreOptions{}); err != nil {
		t.Fatalf("Restore: %v", err)
	}
	if _, err := store.GetParameter(ctx, "/gone"); err != state.ErrParameterNotFound {
		t.Fatalf("expected SSM cleared on restore without ssm section, got %v", err)
	}
	if _, err := store.GetTable(ctx, "T"); err != nil {
		t.Fatalf("GetTable: %v", err)
	}
}

func TestReadFile_rejectsSeedFixture(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	path := filepath.Join(dir, "seed.json")
	if err := os.WriteFile(path, []byte(`{"version":1,"dynamodb":{},"sqs":{}}`), 0o600); err != nil {
		t.Fatalf("write: %v", err)
	}
	if _, err := snapshot.ReadFile(path); err == nil {
		t.Fatal("expected error for seed-like document")
	}
}

func TestListHelpers(t *testing.T) {
	t.Parallel()

	store, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: ":memory:"})
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	ctx := context.Background()
	if err := store.PutTable(ctx, "T1", []byte(`{"TableName":"T1"}`)); err != nil {
		t.Fatalf("PutTable: %v", err)
	}
	if err := store.PutItem(ctx, "T1", "k1", []byte(`{"a":1}`)); err != nil {
		t.Fatalf("PutItem: %v", err)
	}
	if err := store.PutQueue(ctx, "q", "http://example/q", []byte(`{"DelaySeconds":"0"}`)); err != nil {
		t.Fatalf("PutQueue: %v", err)
	}
	if err := store.PutMessage(ctx, state.StoredMessage{
		MessageID: "m1", QueueName: "q", Body: "b", MD5Body: sqs.MD5OfBody("b"),
	}); err != nil {
		t.Fatalf("PutMessage: %v", err)
	}

	tables, err := store.ListAllTables(ctx)
	if err != nil || len(tables) != 1 {
		t.Fatalf("ListAllTables: %+v err=%v", tables, err)
	}
	items, err := store.ListAllItems(ctx)
	if err != nil || len(items) != 1 {
		t.Fatalf("ListAllItems: %+v err=%v", items, err)
	}
	queues, err := store.ListAllQueues(ctx)
	if err != nil || len(queues) != 1 {
		t.Fatalf("ListAllQueues: %+v err=%v", queues, err)
	}
	msgs, err := store.ListAllMessages(ctx)
	if err != nil || len(msgs) != 1 {
		t.Fatalf("ListAllMessages: %+v err=%v", msgs, err)
	}
	if err := store.PutParameter(ctx, state.StoredParameter{Name: "/p", Type: "String", Value: "v"}); err != nil {
		t.Fatalf("PutParameter: %v", err)
	}
	params, err := store.ListAllParameters(ctx)
	if err != nil || len(params) != 1 {
		t.Fatalf("ListAllParameters: %+v err=%v", params, err)
	}
}
