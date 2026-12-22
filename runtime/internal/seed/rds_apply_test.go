package seed

import (
	"context"
	"errors"
	"testing"

	"github.com/simulith/simulith/runtime/internal/config"
	"github.com/simulith/simulith/runtime/internal/state"
)

func TestIsDockerSidecarStartError_rateLimitedPull(t *testing.T) {
	t.Parallel()
	err := errors.New(`docker run: exit status 125: Unable to find image 'postgres:15-alpine' locally
docker: Error response from daemon: 429 Too Many Requests`)
	if !isDockerSidecarStartError(err) {
		t.Fatal("expected docker run pull/rate-limit errors to be treated as sidecar start failures")
	}
}

func TestApply_rdsSkipsInstancesWithoutDocker(t *testing.T) {
	t.Parallel()

	orig := dockerLookPath
	dockerLookPath = func(string) (string, error) {
		return "", execErr("not found")
	}
	t.Cleanup(func() { dockerLookPath = orig })

	store, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: t.TempDir() + "/state.db"})
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	ctx := context.Background()
	fixture := &Fixture{
		Version: 1,
		RDS: RDSFixture{
			Instances: []RDSInstanceFixture{{
				Identifier:         "demo-db",
				MasterUserPassword: "local-dev-password",
			}},
		},
	}
	if err := seedApplyRDSOnly(ctx, store, fixture); err != nil {
		t.Fatalf("Apply: %v", err)
	}
	if _, err := store.GetInstance(ctx, "demo-db"); err != state.ErrRDSInstanceNotFound {
		t.Fatalf("expected demo-db skipped without docker, got %v", err)
	}
}

func seedApplyRDSOnly(ctx context.Context, store *state.SQLiteStore, fixture *Fixture) error {
	return applyRDS(ctx, store, fixture.RDS, ApplyOptions{Region: "us-east-1"})
}

type execErr string

func (e execErr) Error() string { return string(e) }
