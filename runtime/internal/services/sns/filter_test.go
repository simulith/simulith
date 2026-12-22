package sns

import "testing"

func TestFilterAllowsExactStrings(t *testing.T) {
	t.Parallel()
	policy := `{"event":["created","updated"],"status":["open"]}`
	if !filterAllows(policy, map[string]string{"event": "created", "status": "open"}) {
		t.Fatal("expected match")
	}
	if filterAllows(policy, map[string]string{"event": "created"}) {
		t.Fatal("missing status should not match")
	}
	if filterAllows(policy, map[string]string{"event": "deleted", "status": "open"}) {
		t.Fatal("wrong event should not match")
	}
	if !filterAllows("", map[string]string{}) {
		t.Fatal("empty policy matches all")
	}
}

func TestNormalizeFilterPolicyRejectsOperators(t *testing.T) {
	t.Parallel()
	if _, err := normalizeFilterPolicy(`{"event":[{"prefix":"cr"}]}`); err == nil {
		t.Fatal("expected unsupported operator")
	}
	got, err := normalizeFilterPolicy(`{"event":["created"]}`)
	if err != nil || got == "" {
		t.Fatalf("exact policy: %q err=%v", got, err)
	}
	if got, err := normalizeFilterPolicy("  "); err != nil || got != "" {
		t.Fatalf("blank policy: %q err=%v", got, err)
	}
}
