package ssm

import (
	"fmt"
	"strings"

	"github.com/simulith/simulith/runtime/internal/state"
)

const (
	standardTierMaxBytes = 4096
	advancedTierMaxBytes = 8192
)

// NormalizeParameterTier returns Standard when tier is empty; otherwise trims whitespace.
func NormalizeParameterTier(tier string) string {
	tier = strings.TrimSpace(tier)
	if tier == "" || strings.EqualFold(tier, paramTierStandard) {
		return paramTierStandard
	}
	if strings.EqualFold(tier, "Advanced") {
		return "Advanced"
	}
	if strings.EqualFold(tier, "Intelligent-Tiering") {
		return "Intelligent-Tiering"
	}
	return tier
}

// ValidateParameterTier checks Tier values accepted on PutParameter.
func ValidateParameterTier(tier string) error {
	tier = strings.TrimSpace(tier)
	if tier == "" || strings.EqualFold(tier, paramTierStandard) || strings.EqualFold(tier, "Advanced") || strings.EqualFold(tier, "Intelligent-Tiering") {
		return nil
	}
	return fmt.Errorf("Tier must be Standard, Advanced, or Intelligent-Tiering")
}

// ValidateStandardValueSize enforces the AWS Standard tier 4 KB limit on plaintext value bytes.
func ValidateStandardValueSize(value string) error {
	if len([]byte(value)) > standardTierMaxBytes {
		return fmt.Errorf("Parameter value cannot exceed 4096 characters for Standard tier parameters")
	}
	return nil
}

// ValidateAdvancedValueSize enforces the AWS Advanced tier limit on plaintext value bytes.
func ValidateAdvancedValueSize(value string) error {
	if len([]byte(value)) > advancedTierMaxBytes {
		return fmt.Errorf("Parameter value cannot exceed 8192 characters for Advanced tier parameters")
	}
	return nil
}

// ValidatePutParameterPolicies rejects parameter policies until Advanced tier is implemented.
func ValidatePutParameterPolicies(policies string) error {
	if strings.TrimSpace(policies) == "" {
		return nil
	}
	return fmt.Errorf("Parameter policies are not supported in Simulith local runtime")
}

// ResolvePutParameterTier picks the tier to persist for PutParameter.
func ResolvePutParameterTier(requested string, existing *state.StoredParameter) (string, error) {
	requested = strings.TrimSpace(requested)
	if requested == "" {
		if existing != nil && existing.Tier != "" {
			return NormalizeParameterTier(existing.Tier), nil
		}
		return paramTierStandard, nil
	}
	if err := ValidateParameterTier(requested); err != nil {
		return "", err
	}
	return NormalizeParameterTier(requested), nil
}
