package dynamodb

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestItemResponseByteSize(t *testing.T) {
	t.Parallel()

	attrs := map[string]json.RawMessage{
		"Id":   json.RawMessage(`{"S":"1"}`),
		"Blob": json.RawMessage(`{"S":"` + strings.Repeat("x", 100) + `"}`),
	}
	if itemResponseByteSize(attrs) <= 100 {
		t.Fatal("expected non-trivial size")
	}
}

func TestPaginateItems_oneMegabyteCap(t *testing.T) {
	t.Parallel()

	blob := strings.Repeat("a", 550<<10) // ~550 KiB
	makeItem := func(id string) loadedItem {
		attrs := map[string]json.RawMessage{
			"Id":   json.RawMessage(`{"S":"` + id + `"}`),
			"Data": json.RawMessage(`{"S":"` + blob + `"}`),
		}
		return loadedItem{
			canonicalKey: id,
			keys:         map[string]json.RawMessage{"Id": attrs["Id"]},
			attrs:        attrs,
		}
	}
	items := []loadedItem{makeItem("1"), makeItem("2")}

	page1, err := paginateItems(items, pageRequest{limit: 100}, "Id", "", passAll)
	if err != nil {
		t.Fatalf("page1: %v", err)
	}
	if page1.count != 1 {
		t.Fatalf("page1 count: got %d want 1", page1.count)
	}
	if page1.lastEvaluatedKey == nil {
		t.Fatal("expected LastEvaluatedKey on 1 MB boundary")
	}

	exclusive, err := parseExclusiveStartKey(map[string]json.RawMessage{
		"Id": json.RawMessage(`{"S":"1"}`),
	})
	if err != nil {
		t.Fatal(err)
	}
	page2, err := paginateItems(items, pageRequest{limit: 100, exclusiveStartKey: exclusive}, "Id", "", passAll)
	if err != nil {
		t.Fatalf("page2: %v", err)
	}
	if page2.count != 1 {
		t.Fatalf("page2 count: got %d want 1", page2.count)
	}
	if page2.lastEvaluatedKey != nil {
		t.Fatal("expected no LastEvaluatedKey on final page")
	}
}

func passAll(loadedItem) (bool, error) { return true, nil }
