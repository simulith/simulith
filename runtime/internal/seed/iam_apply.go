package seed

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/simulith/simulith/runtime/internal/state"
)

func applyIAM(ctx context.Context, store *state.SQLiteStore, fixture IAMFixture, opts ApplyOptions) error {
	if len(fixture.Roles) == 0 {
		return nil
	}

	accountID := opts.AccountID
	if accountID == "" {
		accountID = defaultAccountID
	}

	for i, roleFix := range fixture.Roles {
		name := strings.TrimSpace(roleFix.Name)
		if name == "" {
			return fmt.Errorf("iam.roles[%d].name is required", i)
		}
		doc := strings.TrimSpace(roleFix.AssumeRolePolicyDocument)
		if doc == "" {
			return fmt.Errorf("iam.roles[%d].assumeRolePolicyDocument is required", i)
		}
		if _, err := store.GetRole(ctx, name); err == nil {
			return fmt.Errorf("iam.roles[%d] %q already exists", i, name)
		} else if !errors.Is(err, state.ErrIAMRoleNotFound) {
			return fmt.Errorf("iam.roles[%d] %q: %w", i, name, err)
		}

		path := seedNormalizeIAMPath(roleFix.Path)
		roleID, err := seedNewRoleID()
		if err != nil {
			return fmt.Errorf("iam.roles[%d] %q: role id: %w", i, name, err)
		}
		now := time.Now().UTC().Format(time.RFC3339)
		role := state.StoredIAMRole{
			Name:                name,
			Path:                path,
			RoleID:              roleID,
			ARN:                 seedRoleARN(accountID, path, name),
			AssumeRolePolicyDoc: doc,
			Description:         strings.TrimSpace(roleFix.Description),
			CreatedAt:           now,
		}
		if err := store.CreateRole(ctx, role); err != nil {
			return fmt.Errorf("iam.roles[%d] %q: %w", i, name, err)
		}

		for j, policyFix := range roleFix.Policies {
			policyName := strings.TrimSpace(policyFix.Name)
			policyDoc := strings.TrimSpace(policyFix.Document)
			if policyName == "" {
				return fmt.Errorf("iam.roles[%d].policies[%d].name is required", i, j)
			}
			if policyDoc == "" {
				return fmt.Errorf("iam.roles[%d].policies[%d].document is required", i, j)
			}
			policyPath := seedNormalizeIAMPath(policyFix.Path)
			policyARN := seedPolicyARN(accountID, policyPath, policyName)
			if _, err := store.GetPolicyByARN(ctx, policyARN); err == nil {
				return fmt.Errorf("iam.roles[%d].policies[%d] %q already exists", i, j, policyName)
			} else if !errors.Is(err, state.ErrIAMPolicyNotFound) {
				return fmt.Errorf("iam.roles[%d].policies[%d] %q: %w", i, j, policyName, err)
			}
			policyID, err := seedNewPolicyID()
			if err != nil {
				return fmt.Errorf("iam.roles[%d].policies[%d] %q: policy id: %w", i, j, policyName, err)
			}
			policy := state.StoredIAMPolicy{
				Name:             policyName,
				Path:             policyPath,
				PolicyID:         policyID,
				ARN:              policyARN,
				Document:         policyDoc,
				DefaultVersionID: "v1",
				CreatedAt:        now,
				UpdatedAt:        now,
			}
			if err := store.CreatePolicy(ctx, policy); err != nil {
				return fmt.Errorf("iam.roles[%d].policies[%d] %q: %w", i, j, policyName, err)
			}
			att := state.StoredIAMRolePolicyAttachment{RoleName: name, PolicyARN: policyARN}
			if err := store.AttachRolePolicy(ctx, att); err != nil {
				return fmt.Errorf("iam.roles[%d].policies[%d] attach %q: %w", i, j, policyName, err)
			}
		}
	}

	return nil
}

func seedNormalizeIAMPath(path string) string {
	path = strings.TrimSpace(path)
	if path == "" {
		return "/"
	}
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	if !strings.HasSuffix(path, "/") {
		path += "/"
	}
	return path
}

func seedRoleARN(accountID, path, name string) string {
	suffix := strings.Trim(path, "/")
	if suffix == "" {
		return fmt.Sprintf("arn:aws:iam::%s:role/%s", accountID, name)
	}
	return fmt.Sprintf("arn:aws:iam::%s:role/%s/%s", accountID, suffix, name)
}

func seedPolicyARN(accountID, path, name string) string {
	suffix := strings.Trim(path, "/")
	if suffix == "" {
		return fmt.Sprintf("arn:aws:iam::%s:policy/%s", accountID, name)
	}
	return fmt.Sprintf("arn:aws:iam::%s:policy/%s/%s", accountID, suffix, name)
}

func seedNewRoleID() (string, error) {
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return "AROA" + strings.ToUpper(hex.EncodeToString(b)), nil
}

func seedNewPolicyID() (string, error) {
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return "ANPA" + strings.ToUpper(hex.EncodeToString(b)), nil
}
