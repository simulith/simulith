package ssm

import "testing"

func TestEncryptDecryptSecureString_roundTrip(t *testing.T) {
	t.Parallel()

	plain := "secret-verify-value"
	stored := EncryptSecureString(plain)
	if stored == plain {
		t.Fatal("expected stored value to differ from plaintext")
	}
	got, err := DecryptSecureString(stored)
	if err != nil {
		t.Fatalf("decrypt: %v", err)
	}
	if got != plain {
		t.Fatalf("got %q want %q", got, plain)
	}
}

func TestDecryptSecureString_legacyPlaintext(t *testing.T) {
	t.Parallel()

	plain := "legacy-secret"
	got, err := DecryptSecureString(plain)
	if err != nil {
		t.Fatalf("decrypt legacy: %v", err)
	}
	if got != plain {
		t.Fatalf("got %q want %q", got, plain)
	}
}
