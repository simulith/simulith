package state

import (
	"context"
	"testing"

	"github.com/simulith/simulith/runtime/internal/config"
)

func TestSecretsManagerStore_roundTrip(t *testing.T) {
	t.Parallel()
	store, err := OpenSQLite(config.State{Driver: "sqlite", Path: ":memory:"})
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	ctx := context.Background()
	sec := StoredSecret{
		ARN:          "arn:aws:secretsmanager:us-east-1:123456789012:secret:demo-AbCdEf",
		Name:         "demo",
		SecretString: "value",
		Description:  "test",
		VersionID:    "ver-1",
		CreatedAt:    "2026-07-21T00:00:00Z",
	}
	if err := store.CreateSecret(ctx, sec); err != nil {
		t.Fatalf("CreateSecret: %v", err)
	}

	byName, err := store.GetSecretByName(ctx, "demo")
	if err != nil {
		t.Fatalf("GetSecretByName: %v", err)
	}
	if byName.SecretString != "value" {
		t.Fatalf("unexpected secret string %q", byName.SecretString)
	}

	list, err := store.ListSecrets(ctx)
	if err != nil || len(list) != 1 {
		t.Fatalf("ListSecrets: len=%d err=%v", len(list), err)
	}

	ok, err := store.DeleteSecret(ctx, "demo")
	if err != nil || !ok {
		t.Fatalf("DeleteSecret: ok=%v err=%v", ok, err)
	}
	if err := store.ClearSecretsManager(ctx); err != nil {
		t.Fatalf("ClearSecretsManager: %v", err)
	}
}
