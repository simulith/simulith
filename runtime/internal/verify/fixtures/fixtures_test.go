package fixtures

import (
	"os"
	"path/filepath"
	"testing"
)

func TestStabilizeSQS_stripsRunTimestamp(t *testing.T) {
	in := []byte(`{"QueueUrl":"http://127.0.0.1:4566/000000000000/simulith-verify-1710000000-create-url"}`)
	got := string(StabilizeSQS(in))
	want := `{"QueueUrl":"http://127.0.0.1:4566/000000000000/simulith-verify-create-url"}`
	if got != want {
		t.Fatalf("got %s", got)
	}
}

func TestStabilizeSQS_stripsNanosecondRunID(t *testing.T) {
	in := []byte(`{"QueueUrl":"http://127.0.0.1:4566/000000000000/simulith-verify-1710000000123456789-create-url"}`)
	got := string(StabilizeSQS(in))
	want := `{"QueueUrl":"http://127.0.0.1:4566/000000000000/simulith-verify-create-url"}`
	if got != want {
		t.Fatalf("got %s", got)
	}
}

func TestRecordThenReplay_roundTrip(t *testing.T) {
	dir := t.TempDir()
	rec, err := OpenRecord(dir, "sqs", "stand-in")
	if err != nil {
		t.Fatal(err)
	}
	rec.Begin("create-get-queue-url")
	rec.Add("GetQueueUrl", []byte(`{"QueueUrl":"http://localhost/000000000000/simulith-verify-99-create-url"}`))
	if err := rec.Finish(true); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "create-get-queue-url.json")); err != nil {
		t.Fatal(err)
	}

	play, err := OpenReplay(dir, "sqs")
	if err != nil {
		t.Fatal(err)
	}
	play.Begin("create-get-queue-url")
	if !play.HasFixture() {
		t.Fatal("expected fixture")
	}
	body, err := play.Next("GetQueueUrl")
	if err != nil {
		t.Fatal(err)
	}
	if string(body) != `{"QueueUrl":"http://localhost/000000000000/simulith-verify-create-url"}` {
		t.Fatalf("body %s", body)
	}
	if err := play.Finish(true); err != nil {
		t.Fatal(err)
	}
}

func TestReplay_missingStep(t *testing.T) {
	dir := t.TempDir()
	rec, err := OpenRecord(dir, "sqs", "aws")
	if err != nil {
		t.Fatal(err)
	}
	rec.Begin("purge-queue")
	rec.Add("GetQueueUrl", []byte(`{"QueueUrl":"http://localhost/x"}`))
	if err := rec.Finish(true); err != nil {
		t.Fatal(err)
	}
	play, err := OpenReplay(dir, "sqs")
	if err != nil {
		t.Fatal(err)
	}
	play.Begin("purge-queue")
	if _, err := play.Next("GetQueueUrl"); err != nil {
		t.Fatal(err)
	}
	if _, err := play.Next("GetQueueUrl"); err == nil {
		t.Fatal("expected exhausted fixture")
	}
}

func TestOpenReplay_rejectsWrongSchema(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "bad.json"), []byte(`{"schema":2,"scenario":"x"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenReplay(dir, "sqs"); err == nil {
		t.Fatal("expected schema error")
	}
}
