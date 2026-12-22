package seed

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/simulith/simulith/runtime/internal/state"
)

func applyKMS(ctx context.Context, store *state.SQLiteStore, fixture KMSFixture, opts ApplyOptions) error {
	if len(fixture.Keys) == 0 {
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

	for i, keyFix := range fixture.Keys {
		keyID := strings.TrimSpace(keyFix.KeyID)
		if keyID == "" {
			return fmt.Errorf("kms.keys[%d].keyId is required for seed stability", i)
		}
		if _, err := store.GetKey(ctx, keyID); err == nil {
			return fmt.Errorf("kms.keys[%d] %q already exists", i, keyID)
		} else if !errors.Is(err, state.ErrKMSKeyNotFound) {
			return fmt.Errorf("kms.keys[%d] %q: %w", i, keyID, err)
		}

		now := time.Now().UTC().Format(time.RFC3339)
		key := state.StoredKMSKey{
			KeyID:       keyID,
			ARN:         seedKMSKeyARN(region, accountID, keyID),
			Description: strings.TrimSpace(keyFix.Description),
			Enabled:     true,
			KeyUsage:    "ENCRYPT_DECRYPT",
			KeySpec:     "SYMMETRIC_DEFAULT",
			CreatedAt:   now,
		}
		if err := store.CreateKey(ctx, key); err != nil {
			return fmt.Errorf("kms.keys[%d] %q: %w", i, keyID, err)
		}

		for j, aliasName := range keyFix.Aliases {
			normalized := seedNormalizeAliasName(aliasName)
			if normalized == "" {
				return fmt.Errorf("kms.keys[%d].aliases[%d] is empty", i, j)
			}
			if _, err := store.GetAlias(ctx, normalized); err == nil {
				return fmt.Errorf("kms.keys[%d].aliases[%d] %q already exists", i, j, normalized)
			} else if !errors.Is(err, state.ErrKMSAliasNotFound) {
				return fmt.Errorf("kms.keys[%d].aliases[%d] %q: %w", i, j, normalized, err)
			}
			alias := state.StoredKMSAlias{
				AliasName:   normalized,
				TargetKeyID: keyID,
				ARN:         seedKMSAliasARN(region, accountID, normalized),
				CreatedAt:   now,
			}
			if err := store.CreateAlias(ctx, alias); err != nil {
				return fmt.Errorf("kms.keys[%d].aliases[%d] %q: %w", i, j, normalized, err)
			}
		}
	}

	return nil
}

func seedKMSKeyARN(region, accountID, keyID string) string {
	return fmt.Sprintf("arn:aws:kms:%s:%s:key/%s", region, accountID, keyID)
}

func seedKMSAliasARN(region, accountID, aliasName string) string {
	name := strings.TrimPrefix(strings.TrimSpace(aliasName), "alias/")
	return fmt.Sprintf("arn:aws:kms:%s:%s:alias/%s", region, accountID, name)
}

func seedNormalizeAliasName(name string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return ""
	}
	if !strings.HasPrefix(strings.ToLower(name), "alias/") {
		return "alias/" + name
	}
	return name
}
