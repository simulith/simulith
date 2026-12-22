package ssm

import (
	"testing"

	"github.com/simulith/simulith/runtime/internal/state"
)

func TestValidateParameterTier(t *testing.T) {
	t.Parallel()
	cases := []struct {
		tier    string
		wantErr bool
	}{
		{"", false},
		{"Standard", false},
		{"standard", false},
		{"Advanced", false},
		{"advanced", false},
		{"Intelligent-Tiering", false},
		{"invalid-tier", true},
	}
	for _, tc := range cases {
		err := ValidateParameterTier(tc.tier)
		if tc.wantErr && err == nil {
			t.Fatalf("tier %q: expected error", tc.tier)
		}
		if !tc.wantErr && err != nil {
			t.Fatalf("tier %q: unexpected error: %v", tc.tier, err)
		}
	}
}

func TestValidateStandardValueSize(t *testing.T) {
	t.Parallel()
	if err := ValidateStandardValueSize(stringsRepeat("a", 4096)); err != nil {
		t.Fatalf("4096 bytes should pass: %v", err)
	}
	if err := ValidateStandardValueSize(stringsRepeat("a", 4097)); err == nil {
		t.Fatal("4097 bytes should fail")
	}
}

func TestValidateAdvancedValueSize(t *testing.T) {
	t.Parallel()
	if err := ValidateAdvancedValueSize(stringsRepeat("a", 8192)); err != nil {
		t.Fatalf("8192 bytes should pass: %v", err)
	}
	if err := ValidateAdvancedValueSize(stringsRepeat("a", 8193)); err == nil {
		t.Fatal("8193 bytes should fail")
	}
}

func TestResolvePutParameterTier(t *testing.T) {
	t.Parallel()
	tier, err := ResolvePutParameterTier("", nil)
	if err != nil || tier != paramTierStandard {
		t.Fatalf("default tier: got %q err=%v", tier, err)
	}
	tier, err = ResolvePutParameterTier("Standard", &state.StoredParameter{Tier: "Standard"})
	if err != nil || tier != paramTierStandard {
		t.Fatalf("explicit standard: got %q err=%v", tier, err)
	}
	tier, err = ResolvePutParameterTier("Advanced", nil)
	if err != nil || tier != "Advanced" {
		t.Fatalf("explicit advanced: got %q err=%v", tier, err)
	}
	tier, err = ResolvePutParameterTier("Intelligent-Tiering", nil)
	if err != nil || tier != "Intelligent-Tiering" {
		t.Fatalf("explicit intelligent-tiering: got %q err=%v", tier, err)
	}
	_, err = ResolvePutParameterTier("unknown-tier", nil)
	if err == nil {
		t.Fatal("expected unknown tier error")
	}
}

func stringsRepeat(s string, n int) string {
	out := make([]byte, n)
	for i := range out {
		out[i] = s[0]
	}
	return string(out)
}
