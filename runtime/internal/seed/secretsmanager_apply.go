package seed

import (
	"context"
	"fmt"
	"time"

	"github.com/simulith/simulith/runtime/internal/state"
)

const (
	seedSecretSuffix    = "seed001"
	seedSecretVersionID = "seedver001"
)

func secretsManagerSecretARN(region, accountID, name string) string {
	return fmt.Sprintf("arn:aws:secretsmanager:%s:%s:secret:%s-%s", region, accountID, name, seedSecretSuffix)
}

func applySecretsManager(ctx context.Context, store *state.SQLiteStore, fixture SecretsManagerFixture, opts ApplyOptions) error {
	if len(fixture.Secrets) == 0 {
		return nil
	}

	region := opts.Region
	if region == "" {
		region = "us-east-1"
	}
	accountID := opts.AccountID
	if accountID == "" {
		accountID = defaultAccountID
	}

	for i, sec := range fixture.Secrets {
		if sec.Name == "" {
			return fmt.Errorf("secretsmanager.secrets[%d].name is required", i)
		}
		if sec.SecretString == "" {
			return fmt.Errorf("secretsmanager.secrets[%d].secretString is required", i)
		}
		if _, err := store.GetSecretByName(ctx, sec.Name); err == nil {
			return fmt.Errorf("secretsmanager.secrets[%d] %q already exists", i, sec.Name)
		} else if err != state.ErrSecretNotFound {
			return fmt.Errorf("secretsmanager.secrets[%d] %q: %w", i, sec.Name, err)
		}

		createdAt := sec.CreatedAt
		if createdAt == "" {
			createdAt = time.Now().UTC().Format(time.RFC3339)
		}

		if err := store.CreateSecret(ctx, state.StoredSecret{
			ARN:          secretsManagerSecretARN(region, accountID, sec.Name),
			Name:         sec.Name,
			SecretString: sec.SecretString,
			Description:  sec.Description,
			VersionID:    seedSecretVersionID,
			CreatedAt:    createdAt,
		}); err != nil {
			return fmt.Errorf("secretsmanager.secrets[%d] %q: %w", i, sec.Name, err)
		}
	}

	return nil
}
