package ec2

import (
	"context"
	"testing"
)

func TestMockSidecarStartStop(t *testing.T) {
	t.Parallel()
	mock := &MockSidecar{NextHostPort: 19999}
	port, name, err := mock.Start(context.Background(), StartOptions{InstanceID: "i-abc123"})
	if err != nil || port != 19999 || name != "simulith-ec2-abc123" {
		t.Fatalf("Start: port=%d name=%q err=%v", port, name, err)
	}
	if err := mock.Stop(context.Background(), name); err != nil {
		t.Fatalf("Stop: %v", err)
	}
	if len(mock.Started) != 1 || len(mock.Stopped) != 1 {
		t.Fatalf("recorded calls: start=%d stop=%d", len(mock.Started), len(mock.Stopped))
	}
}