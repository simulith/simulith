package kms

import (
	"fmt"
	"strings"

	"github.com/google/uuid"
)

func newKeyID() string {
	return uuid.NewString()
}

func keyARN(region, accountID, keyID string) string {
	return fmt.Sprintf("arn:aws:kms:%s:%s:key/%s", region, accountID, keyID)
}

func aliasARN(region, accountID, aliasName string) string {
	name := strings.TrimPrefix(strings.TrimSpace(aliasName), "alias/")
	return fmt.Sprintf("arn:aws:kms:%s:%s:alias/%s", region, accountID, name)
}

func normalizeAliasName(name string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return ""
	}
	if !strings.HasPrefix(strings.ToLower(name), "alias/") {
		return "alias/" + name
	}
	return name
}
