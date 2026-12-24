package ec2

import "testing"

func TestDataChannelWebSocketURL_rewriteHost(t *testing.T) {
	t.Parallel()
	got, err := dataChannelWebSocketURL(
		"http://127.0.0.1:4999",
		"ws://127.0.0.1:4566/v1/ssm/data-channel/abc?stream=input",
		"abc",
	)
	if err != nil {
		t.Fatal(err)
	}
	want := "ws://127.0.0.1:4999/v1/ssm/data-channel/abc?stream=input"
	if got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}

func TestDataChannelWebSocketURL_fallbackPath(t *testing.T) {
	t.Parallel()
	got, err := dataChannelWebSocketURL("http://127.0.0.1:4566", "", "sess-1")
	if err != nil {
		t.Fatal(err)
	}
	want := "ws://127.0.0.1:4566/v1/ssm/data-channel/sess-1?stream=input"
	if got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}
