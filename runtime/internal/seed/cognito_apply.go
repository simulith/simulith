package seed

import (
	"context"
	"fmt"
	"time"

	"github.com/simulith/simulith/runtime/internal/services/cognito"
	"github.com/simulith/simulith/runtime/internal/state"
)

const seedCognitoConfigJSON = `{}`

func applyCognito(ctx context.Context, store *state.SQLiteStore, fixture CognitoFixture, opts ApplyOptions) error {
	if len(fixture.UserPools) == 0 {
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

	for i, pool := range fixture.UserPools {
		if pool.ID == "" {
			return fmt.Errorf("cognito.userPools[%d].id is required", i)
		}
		if pool.Name == "" {
			return fmt.Errorf("cognito.userPools[%d].name is required", i)
		}
		if _, err := store.GetUserPool(ctx, pool.ID); err == nil {
			return fmt.Errorf("cognito.userPools[%d] %q already exists", i, pool.ID)
		} else if err != state.ErrCognitoPoolNotFound {
			return fmt.Errorf("cognito.userPools[%d] %q: %w", i, pool.ID, err)
		}

		createdAt := pool.CreatedAt
		if createdAt == "" {
			createdAt = time.Now().UTC().Format(time.RFC3339)
		}
		jwks, pem, err := cognito.GeneratePoolKeys("simulith-1")
		if err != nil {
			return fmt.Errorf("cognito.userPools[%d] %q keys: %w", i, pool.ID, err)
		}

		if err := store.CreateUserPool(ctx, state.StoredCognitoUserPool{
			ID:            pool.ID,
			Name:          pool.Name,
			ARN:           cognito.PoolARN(region, accountID, pool.ID),
			ConfigJSON:    seedCognitoConfigJSON,
			JWKSJSON:      jwks,
			PrivateKeyPEM: pem,
			CreatedAt:     createdAt,
		}); err != nil {
			return fmt.Errorf("cognito.userPools[%d] %q: %w", i, pool.ID, err)
		}

		for j, c := range pool.Clients {
			if c.ClientID == "" || c.ClientName == "" {
				return fmt.Errorf("cognito.userPools[%d].clients[%d]: clientId and clientName required", i, j)
			}
			if err := store.CreateUserPoolClient(ctx, state.StoredCognitoUserPoolClient{
				ClientID:   c.ClientID,
				UserPoolID: pool.ID,
				ClientName: c.ClientName,
				ConfigJSON: seedCognitoConfigJSON,
				CreatedAt:  createdAt,
			}); err != nil {
				return fmt.Errorf("cognito.userPools[%d].clients[%d] %q: %w", i, j, c.ClientID, err)
			}
		}

		for j, g := range pool.Groups {
			if g.GroupName == "" {
				return fmt.Errorf("cognito.userPools[%d].groups[%d].groupName is required", i, j)
			}
			if err := store.CreateGroup(ctx, state.StoredCognitoGroup{
				UserPoolID:  pool.ID,
				GroupName:   g.GroupName,
				Description: g.Description,
				CreatedAt:   createdAt,
			}); err != nil {
				return fmt.Errorf("cognito.userPools[%d].groups[%d] %q: %w", i, j, g.GroupName, err)
			}
		}
	}

	return nil
}
