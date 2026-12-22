package dynamodb

import (
	"encoding/json"
	"fmt"
	"strings"
)

// ScanInput is the AWS Scan request body subset.
type ScanInput struct {
	TableName                 string                      `json:"TableName"`
	IndexName                 string                      `json:"IndexName,omitempty"`
	FilterExpression          string                      `json:"FilterExpression,omitempty"`
	ExpressionAttributeNames  map[string]string           `json:"ExpressionAttributeNames,omitempty"`
	ExpressionAttributeValues map[string]json.RawMessage  `json:"ExpressionAttributeValues,omitempty"`
	Limit                     int                         `json:"Limit,omitempty"`
	ExclusiveStartKey         map[string]json.RawMessage  `json:"ExclusiveStartKey,omitempty"`
	ProjectionExpression      string                      `json:"ProjectionExpression,omitempty"`
	Segment                   *int                        `json:"Segment,omitempty"`
	TotalSegments             *int                        `json:"TotalSegments,omitempty"`
}

func parseScanInput(body []byte) (ScanInput, error) {
	var input ScanInput
	if err := json.Unmarshal(body, &input); err != nil {
		return ScanInput{}, fmt.Errorf("invalid Scan request")
	}
	return input, nil
}

func executeScan(input ScanInput, desc TableDescription, items []loadedItem) (map[string]any, error) {
	tableName := normalizeTableName(input.TableName)
	if tableName == "" {
		return nil, fmt.Errorf("TableName is required")
	}

	tableHash, tableRange, err := partitionAndSortAttrs(desc.KeySchema)
	if err != nil {
		return nil, err
	}

	indexName := strings.TrimSpace(input.IndexName)
	sparseHashAttr := ""
	if indexName != "" {
		idx, err := resolveIndex(desc, indexName)
		if err != nil {
			return nil, err
		}
		hashAttr, _, err := partitionAndSortAttrs(idx.keySchema)
		if err != nil {
			return nil, err
		}
		sparseHashAttr = hashAttr
	}

	ctx := newExpressionContext(input.ExpressionAttributeNames, input.ExpressionAttributeValues)
	filterMatch, err := parseFilterExpression(input.FilterExpression, ctx)
	if err != nil {
		return nil, err
	}
	projectNames, err := parseOptionalProjectionExpression(input.ProjectionExpression, input.ExpressionAttributeNames)
	if err != nil {
		return nil, err
	}

	segment, totalSegments, parallel, err := validateParallelScanParams(input.Segment, input.TotalSegments)
	if err != nil {
		return nil, err
	}

	sorted := append([]loadedItem(nil), items...)
	sortItemsByCanonicalKey(sorted)
	if parallel {
		sorted = filterItemsForParallelScan(sorted, segment, totalSegments)
	}

	exclusive, err := parseExclusiveStartKey(input.ExclusiveStartKey)
	if err != nil {
		return nil, err
	}

	page, err := paginateItems(sorted, pageRequest{
		limit:             input.Limit,
		exclusiveStartKey: exclusive,
	}, tableHash, tableRange, func(it loadedItem) (bool, error) {
		if sparseHashAttr != "" {
			if _, ok := it.attrs[sparseHashAttr]; !ok {
				return false, nil
			}
		}
		return filterMatch(it.attrs)
	})
	if err != nil {
		return nil, err
	}

	itemMaps := make([]map[string]any, 0, len(page.items))
	for _, it := range page.items {
		itemMaps = append(itemMaps, it.projectedItemMap(projectNames))
	}

	out := map[string]any{
		"Items":        itemMaps,
		"Count":        page.count,
		"ScannedCount": page.scannedCount,
	}
	if page.lastEvaluatedKey != nil {
		out["LastEvaluatedKey"] = page.lastEvaluatedKey
	}
	return out, nil
}
