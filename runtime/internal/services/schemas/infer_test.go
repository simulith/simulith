package schemas

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestInferJSONSchemaDraft4(t *testing.T) {
	content, err := inferJSONSchemaDraft4(map[string]any{"ok": true, "count": float64(3)})
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal([]byte(content), &doc); err != nil {
		t.Fatal(err)
	}
	props, _ := doc["properties"].(map[string]any)
	if props == nil {
		t.Fatal("expected properties")
	}
	okSchema, _ := props["ok"].(map[string]any)
	if okSchema["type"] != "boolean" {
		t.Fatalf("ok type %v", okSchema["type"])
	}
}

func TestMergeJSONSchemaDraft4_addsKeys(t *testing.T) {
	initial, err := inferJSONSchemaDraft4(map[string]any{"a": "x"})
	if err != nil {
		t.Fatal(err)
	}
	merged, err := mergeJSONSchemaDraft4(initial, map[string]any{"b": float64(1)})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(merged, `"b"`) {
		t.Fatalf("expected b in merged schema: %s", merged)
	}
}
