package dynamodb

import (
	"encoding/json"
	"fmt"
	"testing"
)

func TestValidateParallelScanParams(t *testing.T) {
	t.Parallel()

	seg0, total0 := 0, 2
	seg, total, enabled, err := validateParallelScanParams(&seg0, &total0)
	if err != nil || !enabled || seg != 0 || total != 2 {
		t.Fatalf("valid params: seg=%d total=%d enabled=%v err=%v", seg, total, enabled, err)
	}

	onlySeg := 0
	if _, _, _, err := validateParallelScanParams(&onlySeg, nil); err == nil {
		t.Fatal("expected error when TotalSegments missing")
	}

	badSeg := 2
	if _, _, _, err := validateParallelScanParams(&badSeg, &total0); err == nil {
		t.Fatal("expected error when Segment out of range")
	}
}

func TestFilterItemsForParallelScan_disjointCover(t *testing.T) {
	t.Parallel()

	items := make([]loadedItem, 0, 20)
	for i := 0; i < 20; i++ {
		id := fmt.Sprintf("item-%02d", i)
		key := map[string]json.RawMessage{
			"Id": json.RawMessage(`{"S":"` + id + `"}`),
		}
		canonical, _ := json.Marshal(key)
		items = append(items, loadedItem{
			canonicalKey: string(canonical),
			keys:         key,
			attrs:        key,
		})
	}

	seen := map[string]struct{}{}
	for seg := 0; seg < 4; seg++ {
		part := filterItemsForParallelScan(items, seg, 4)
		for _, it := range part {
			if _, ok := seen[it.canonicalKey]; ok {
				t.Fatalf("duplicate key in segment %d: %s", seg, it.canonicalKey)
			}
			seen[it.canonicalKey] = struct{}{}
		}
	}
	if len(seen) != len(items) {
		t.Fatalf("union cover: got %d want %d", len(seen), len(items))
	}
}
