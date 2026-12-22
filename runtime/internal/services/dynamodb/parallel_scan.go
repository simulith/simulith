package dynamodb

import (
	"fmt"
	"hash/fnv"
)

const maxScanTotalSegments = 1_000_000

func validateParallelScanParams(segment, total *int) (seg, totalSeg int, enabled bool, err error) {
	hasSeg := segment != nil
	hasTotal := total != nil
	if hasSeg != hasTotal {
		return 0, 0, false, fmt.Errorf("Segment and TotalSegments must be provided together")
	}
	if !hasSeg {
		return 0, 0, false, nil
	}
	if *total < 1 || *total > maxScanTotalSegments {
		return 0, 0, false, fmt.Errorf("TotalSegments must be between 1 and %d", maxScanTotalSegments)
	}
	if *segment < 0 || *segment >= *total {
		return 0, 0, false, fmt.Errorf("Segment must be between 0 and TotalSegments - 1")
	}
	return *segment, *total, true, nil
}

func scanSegmentForItem(it loadedItem, totalSegments int) int {
	h := fnv.New32a()
	_, _ = h.Write([]byte(it.canonicalKey))
	return int(h.Sum32() % uint32(totalSegments))
}

func filterItemsForParallelScan(items []loadedItem, segment, totalSegments int) []loadedItem {
	if totalSegments <= 1 {
		return items
	}
	out := make([]loadedItem, 0, len(items)/totalSegments+1)
	for _, it := range items {
		if scanSegmentForItem(it, totalSegments) == segment {
			out = append(out, it)
		}
	}
	return out
}
