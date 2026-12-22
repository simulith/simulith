package dynamodb

import (
	"encoding/json"
	"fmt"
	"strings"
)

// QueryInput is the AWS Query request body subset.
type QueryInput struct {
	TableName                 string                      `json:"TableName"`
	IndexName                 string                      `json:"IndexName,omitempty"`
	KeyConditionExpression    string                      `json:"KeyConditionExpression,omitempty"`
	FilterExpression          string                      `json:"FilterExpression,omitempty"`
	ExpressionAttributeNames  map[string]string           `json:"ExpressionAttributeNames,omitempty"`
	ExpressionAttributeValues map[string]json.RawMessage  `json:"ExpressionAttributeValues,omitempty"`
	Limit                     int                         `json:"Limit,omitempty"`
	ExclusiveStartKey         map[string]json.RawMessage  `json:"ExclusiveStartKey,omitempty"`
	ScanIndexForward          *bool                       `json:"ScanIndexForward,omitempty"`
	ProjectionExpression      string                      `json:"ProjectionExpression,omitempty"`
}

func parseQueryInput(body []byte) (QueryInput, error) {
	var input QueryInput
	if err := json.Unmarshal(body, &input); err != nil {
		return QueryInput{}, fmt.Errorf("invalid Query request")
	}
	return input, nil
}

func executeQuery(input QueryInput, desc TableDescription, items []loadedItem) (map[string]any, error) {
	tableName := normalizeTableName(input.TableName)
	if tableName == "" {
		return nil, fmt.Errorf("TableName is required")
	}
	if strings.TrimSpace(input.KeyConditionExpression) == "" {
		return nil, fmt.Errorf("KeyConditionExpression is required")
	}

	indexName := strings.TrimSpace(input.IndexName)
	tableHash, tableRange, err := partitionAndSortAttrs(desc.KeySchema)
	if err != nil {
		return nil, err
	}

	var hashAttr, rangeAttr string
	var keyAttrs func(loadedItem) map[string]json.RawMessage
	var sparseHashAttr string
	exactResume := false

	if indexName == "" {
		hashAttr, rangeAttr = tableHash, tableRange
		keyAttrs = func(it loadedItem) map[string]json.RawMessage { return it.keys }
	} else {
		idx, err := resolveIndex(desc, indexName)
		if err != nil {
			return nil, err
		}
		hashAttr, rangeAttr, err = partitionAndSortAttrs(idx.keySchema)
		if err != nil {
			return nil, err
		}
		keyAttrs = func(it loadedItem) map[string]json.RawMessage { return it.attrs }
		sparseHashAttr = hashAttr
		exactResume = true
	}

	ctx := newExpressionContext(input.ExpressionAttributeNames, input.ExpressionAttributeValues)
	keyMatch, err := parseKeyConditionExpression(input.KeyConditionExpression, ctx, hashAttr, rangeAttr)
	if err != nil {
		return nil, err
	}
	filterMatch, err := parseFilterExpression(input.FilterExpression, ctx)
	if err != nil {
		return nil, err
	}
	projectNames, err := parseOptionalProjectionExpression(input.ProjectionExpression, input.ExpressionAttributeNames)
	if err != nil {
		return nil, err
	}

	matched := make([]loadedItem, 0, len(items))
	for _, it := range items {
		if sparseHashAttr != "" {
			if _, ok := it.attrs[sparseHashAttr]; !ok {
				continue
			}
		}
		ok, err := keyMatch(keyAttrs(it))
		if err != nil {
			return nil, err
		}
		if ok {
			matched = append(matched, it)
		}
	}

	forward := true
	if input.ScanIndexForward != nil {
		forward = *input.ScanIndexForward
	}
	if indexName == "" {
		if err := sortItemsByRangeKey(matched, rangeAttr, forward); err != nil {
			return nil, err
		}
	} else if rangeAttr != "" {
		if err := sortItemsByAttrKey(matched, keyAttrs, rangeAttr, forward); err != nil {
			return nil, err
		}
	}

	exclusive, err := parseExclusiveStartKey(input.ExclusiveStartKey)
	if err != nil {
		return nil, err
	}

	page, err := paginateItemsWithResume(matched, pageRequest{
		limit:             input.Limit,
		exclusiveStartKey: exclusive,
	}, tableHash, tableRange, exactResume, func(it loadedItem) (bool, error) {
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
