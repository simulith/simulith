package lambda

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/simulith/simulith/runtime/internal/state"
)

func TestMergeInvokeLogBytes_excludesResultJSON(t *testing.T) {
	t.Parallel()
	got := string(mergeInvokeLogBytes("hello\n{\"ok\":true}\n", "err line", `{"ok":true}`))
	want := "err line\nhello"
	if got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}

func TestInvokeFunction_publishesCloudWatchLogs_stdout(t *testing.T) {
	if !nodeAvailable() {
		t.Skip("node not on PATH")
	}
	t.Parallel()
	h := newTestHandler(t)
	store := h.Store.(*state.SQLiteStore)

	js := `exports.handler = async () => { console.log("simulith stdout line"); return { ok: true }; };`
	zipB64 := makeZipWithJS(t, js)
	createFunctionWithZip(t, h, "cw-log-stdout-fn", "nodejs20.x", "index.handler", zipB64)

	rec := doRequest(h, http.MethodPost, "/2015-03-31/functions/cw-log-stdout-fn/invocations", `{}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}

	ctx := context.Background()
	group := lambdaLogGroupName("cw-log-stdout-fn")
	streams, err := store.ListLogStreams(ctx, group, "", 10)
	if err != nil || len(streams) == 0 {
		t.Fatalf("ListLogStreams: %v len=%d", err, len(streams))
	}
	events, err := store.ListLogEvents(ctx, group, streams[0].Name, 50)
	if err != nil {
		t.Fatalf("ListLogEvents: %v", err)
	}
	var blob strings.Builder
	for _, ev := range events {
		blob.WriteString(ev.Message)
		blob.WriteByte('\n')
	}
	if !strings.Contains(blob.String(), "simulith stdout line") {
		t.Fatalf("missing stdout line: %q", blob.String())
	}
}

func TestInvokeFunction_publishesCloudWatchLogs(t *testing.T) {
	if !nodeAvailable() {
		t.Skip("node not on PATH")
	}
	t.Parallel()
	h := newTestHandler(t)
	store := h.Store.(*state.SQLiteStore)

	js := `exports.handler = async () => { console.error("simulith cw log line"); return { ok: true }; };`
	zipB64 := makeZipWithJS(t, js)
	createFunctionWithZip(t, h, "cw-log-fn", "nodejs20.x", "index.handler", zipB64)

	rec := doRequest(h, http.MethodPost, "/2015-03-31/functions/cw-log-fn/invocations", `{}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}

	ctx := context.Background()
	group := lambdaLogGroupName("cw-log-fn")
	if _, err := store.GetLogGroup(ctx, group); err != nil {
		t.Fatalf("expected log group %q: %v", group, err)
	}
	streams, err := store.ListLogStreams(ctx, group, "", 10)
	if err != nil || len(streams) == 0 {
		t.Fatalf("ListLogStreams: %v len=%d", err, len(streams))
	}
	events, err := store.ListLogEvents(ctx, group, streams[0].Name, 50)
	if err != nil {
		t.Fatalf("ListLogEvents: %v", err)
	}
	var blob strings.Builder
	for _, ev := range events {
		blob.WriteString(ev.Message)
		blob.WriteByte('\n')
	}
	text := blob.String()
	if !strings.Contains(text, "START RequestId:") {
		t.Fatalf("missing START line: %q", text)
	}
	if !strings.Contains(text, "simulith cw log line") {
		t.Fatalf("missing stderr line: %q", text)
	}
	if !strings.Contains(text, "REPORT RequestId:") {
		t.Fatalf("missing REPORT line: %q", text)
	}
}
