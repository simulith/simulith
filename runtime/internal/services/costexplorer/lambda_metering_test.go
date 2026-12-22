package costexplorer

import "testing"

func TestLambdaInvokeFunctionName(t *testing.T) {
	got := LambdaInvokeFunctionName("/2015-03-31/functions/demo-fn/invocations")
	if got != "demo-fn" {
		t.Fatalf("got %q", got)
	}
	if LambdaInvokeFunctionName("/2015-03-31/functions/x/configuration") != "" {
		t.Fatal("expected empty for non-invoke path")
	}
}

func TestBillableGBSeconds(t *testing.T) {
	// 128 MB, 1ms -> 100ms billed = 0.128/1024 * 0.1
	got := BillableGBSeconds(128, 1)
	want := (128.0 / 1024.0) * 0.1
	if got < want-1e-9 || got > want+1e-9 {
		t.Fatalf("got %v want %v", got, want)
	}
}
