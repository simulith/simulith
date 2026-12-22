package eventbridge

import "testing"

func TestMatchesEventPattern_sourceAndDetailType(t *testing.T) {
	t.Parallel()
	pattern := `{"source":["my.app"],"detail-type":["OrderCreated"]}`
	ok, err := matchesEventPattern(pattern, "my.app", "OrderCreated", map[string]any{"orderId": "1"})
	if err != nil || !ok {
		t.Fatalf("ok=%v err=%v", ok, err)
	}
	ok, err = matchesEventPattern(pattern, "other.app", "OrderCreated", nil)
	if err != nil || ok {
		t.Fatalf("expected no match, ok=%v err=%v", ok, err)
	}
}

func TestMatchesEventPattern_detailFields(t *testing.T) {
	t.Parallel()
	pattern := `{"source":["my.app"],"detail":{"status":["pending"]}}`
	ok, err := matchesEventPattern(pattern, "my.app", "Any", map[string]any{"status": "pending"})
	if err != nil || !ok {
		t.Fatalf("ok=%v err=%v", ok, err)
	}
	ok, _ = matchesEventPattern(pattern, "my.app", "Any", map[string]any{"status": "done"})
	if ok {
		t.Fatal("expected no match for status done")
	}
}
