package rds

import (
	"errors"
	"fmt"
	"testing"
)

func TestWrapSidecarStartError_skipsWhenRuntimeHasNoDocker(t *testing.T) {
	err := wrapSidecarStartError(fmt.Errorf(`simulith create db instance: operation error RDS: CreateDBInstance, body: {"message":"failed to start postgres sidecar: docker run: exec: \"docker\": executable file not found in $PATH"}`))
	var skip *skipError
	if !errors.As(err, &skip) {
		t.Fatalf("expected skipError, got %v", err)
	}
}

func TestWrapSidecarStartError_passesThroughOtherErrors(t *testing.T) {
	inner := fmt.Errorf("simulith create db instance: validation failed")
	if err := wrapSidecarStartError(inner); !errors.Is(err, inner) {
		t.Fatalf("expected original error, got %v", err)
	}
}
