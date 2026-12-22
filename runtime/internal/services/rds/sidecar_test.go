package rds

import (
	"errors"
	"testing"
)

func TestIsDockerBenignStopError(t *testing.T) {
	t.Parallel()

	cases := []struct {
		err  error
		out  string
		want bool
	}{
		{nil, "", true},
		{errors.New("exit status 1"), "Error response from daemon: No such container: simulith-rds-demo-db", true},
		{errors.New("exit status 1"), "Error response from daemon: removal of container simulith-rds-demo-db is already in progress", false},
		{errors.New("exit status 1"), "Error response from daemon: Container simulith-rds-demo-db is not running", true},
		{errors.New("exit status 1"), "permission denied", false},
	}
	for _, tc := range cases {
		if got := isDockerBenignStopError(tc.err, []byte(tc.out)); got != tc.want {
			t.Fatalf("isDockerBenignStopError(%q, %q) = %v, want %v", tc.err, tc.out, got, tc.want)
		}
	}
}

func TestIsDockerContainerNameConflict(t *testing.T) {
	t.Parallel()

	msg := `docker: Error response from daemon: Conflict. The container name "/simulith-rds-demo-db" is already in use`
	if !isDockerContainerNameConflict(errors.New("exit status 125"), []byte(msg)) {
		t.Fatal("expected name conflict")
	}
	if isDockerContainerNameConflict(nil, nil) {
		t.Fatal("nil err is not a conflict")
	}
}

func TestIsDockerRemovalInProgress(t *testing.T) {
	t.Parallel()

	msg := "Error response from daemon: removal of container simulith-rds-demo-db is already in progress"
	if !isDockerRemovalInProgress(errors.New("exit status 1"), []byte(msg)) {
		t.Fatal("expected in-progress removal")
	}
	if isDockerRemovalInProgress(errors.New("exit status 1"), []byte("No such container")) {
		t.Fatal("did not expect in-progress for missing container")
	}
}
