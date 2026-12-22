package dynamodb

import (
	"encoding/json"
	"testing"
)

func testExpressionContext(t *testing.T) expressionContext {
	t.Helper()
	return newExpressionContext(
		map[string]string{"#s": "Status"},
		map[string]json.RawMessage{
			":v1": json.RawMessage(`{"S":"open"}`),
			":v2": json.RawMessage(`{"N":"10"}`),
			":v3": json.RawMessage(`{"N":"20"}`),
			":pfx": json.RawMessage(`{"S":"2024"}`),
		},
	)
}

func TestParseKeyConditionExpression_hashOnly(t *testing.T) {
	t.Parallel()

	ctx := testExpressionContext(t)
	match, err := parseKeyConditionExpression("Artist = :v1", ctx, "Artist", "")
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	keys := map[string]json.RawMessage{
		"Artist": json.RawMessage(`{"S":"open"}`),
	}
	ok, err := match(keys)
	if err != nil || !ok {
		t.Fatalf("match: ok=%v err=%v", ok, err)
	}
	keys["Artist"] = json.RawMessage(`{"S":"other"}`)
	ok, err = match(keys)
	if err != nil || ok {
		t.Fatalf("expected no match")
	}
}

func TestParseKeyConditionExpression_pynamoWrappedAndBeginsWith(t *testing.T) {
	t.Parallel()

	ctx := newExpressionContext(
		map[string]string{"#0": "Forum", "#1": "Thread"},
		map[string]json.RawMessage{
			":0": json.RawMessage(`{"S":"FooForum"}`),
			":1": json.RawMessage(`{"S":"thread"}`),
		},
	)
	match, err := parseKeyConditionExpression(
		"(#0 = :0 AND begins_with (#1, :1))",
		ctx,
		"Forum",
		"Thread",
	)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	ok, err := match(map[string]json.RawMessage{
		"Forum":  json.RawMessage(`{"S":"FooForum"}`),
		"Thread": json.RawMessage(`{"S":"thread-1"}`),
	})
	if err != nil || !ok {
		t.Fatalf("expected match, ok=%v err=%v", ok, err)
	}
	ok, err = match(map[string]json.RawMessage{
		"Forum":  json.RawMessage(`{"S":"FooForum"}`),
		"Thread": json.RawMessage(`{"S":"other"}`),
	})
	if err != nil || ok {
		t.Fatalf("expected no match on prefix")
	}
}

func TestParseKeyConditionExpression_rangeBetween(t *testing.T) {
	t.Parallel()

	ctx := testExpressionContext(t)
	match, err := parseKeyConditionExpression(
		"CustomerId = :v1 AND OrderId BETWEEN :v2 AND :v3",
		ctx,
		"CustomerId",
		"OrderId",
	)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	keys := map[string]json.RawMessage{
		"CustomerId": json.RawMessage(`{"S":"open"}`),
		"OrderId":    json.RawMessage(`{"N":"15"}`),
	}
	ok, err := match(keys)
	if err != nil || !ok {
		t.Fatalf("match in range: ok=%v err=%v", ok, err)
	}
	keys["OrderId"] = json.RawMessage(`{"N":"25"}`)
	ok, err = match(keys)
	if err != nil || ok {
		t.Fatalf("expected out of range")
	}
}

func TestParseKeyConditionExpression_beginsWith(t *testing.T) {
	t.Parallel()

	ctx := testExpressionContext(t)
	match, err := parseKeyConditionExpression(
		"Artist = :v1 AND begins_with(SongTitle, :pfx)",
		ctx,
		"Artist",
		"SongTitle",
	)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	keys := map[string]json.RawMessage{
		"Artist":    json.RawMessage(`{"S":"open"}`),
		"SongTitle": json.RawMessage(`{"S":"2024-01"}`),
	}
	ok, err := match(keys)
	if err != nil || !ok {
		t.Fatalf("match prefix: ok=%v err=%v", ok, err)
	}
}

func TestParseFilterExpression_functions(t *testing.T) {
	t.Parallel()

	ctx := newExpressionContext(
		map[string]string{"#t": "Title", "#s": "Status", "#id": "id"},
		map[string]json.RawMessage{
			":sub": json.RawMessage(`{"S":"active"}`),
			":pfx":  json.RawMessage(`{"S":"item"}`),
		},
	)
	match, err := parseFilterExpression(
		"contains(#t, :sub) AND attribute_exists(#s) AND begins_with(#id, :pfx)",
		ctx,
	)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	attrs := map[string]json.RawMessage{
		"Title":  json.RawMessage(`{"S":"hello-active"}`),
		"Status": json.RawMessage(`{"S":"ok"}`),
		"id":     json.RawMessage(`{"S":"item-100"}`),
	}
	ok, err := match(attrs)
	if err != nil || !ok {
		t.Fatalf("filter match: ok=%v err=%v", ok, err)
	}
	attrs["Title"] = json.RawMessage(`{"S":"nope"}`)
	ok, err = match(attrs)
	if err != nil || ok {
		t.Fatalf("expected contains miss")
	}
}

func TestParseFilterExpression_andClauses(t *testing.T) {
	t.Parallel()

	ctx := testExpressionContext(t)
	match, err := parseFilterExpression("#s = :v1 AND Score > :v2", ctx)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	attrs := map[string]json.RawMessage{
		"Status": json.RawMessage(`{"S":"open"}`),
		"Score":  json.RawMessage(`{"N":"15"}`),
	}
	ok, err := match(attrs)
	if err != nil || !ok {
		t.Fatalf("filter match: ok=%v err=%v", ok, err)
	}
	attrs["Score"] = json.RawMessage(`{"N":"5"}`)
	ok, err = match(attrs)
	if err != nil || ok {
		t.Fatalf("expected filter miss")
	}
}

func TestPaginateItems_limitAndResume(t *testing.T) {
	t.Parallel()

	items := []loadedItem{
		{keys: map[string]json.RawMessage{"Id": json.RawMessage(`{"S":"a"}`)}},
		{keys: map[string]json.RawMessage{"Id": json.RawMessage(`{"S":"b"}`)}},
		{keys: map[string]json.RawMessage{"Id": json.RawMessage(`{"S":"c"}`)}},
	}
	passAll := func(loadedItem) (bool, error) { return true, nil }

	page1, err := paginateItems(items, pageRequest{limit: 1}, "Id", "", passAll)
	if err != nil {
		t.Fatalf("page1: %v", err)
	}
	if page1.count != 1 || page1.lastEvaluatedKey == nil {
		t.Fatalf("page1: count=%d lek=%v", page1.count, page1.lastEvaluatedKey)
	}

	exclusive := map[string]json.RawMessage{
		"Id": json.RawMessage(`{"S":"a"}`),
	}
	page2, err := paginateItems(items, pageRequest{limit: 10, exclusiveStartKey: exclusive}, "Id", "", passAll)
	if err != nil {
		t.Fatalf("page2: %v", err)
	}
	if page2.count != 2 {
		t.Fatalf("page2 count: got %d want 2", page2.count)
	}
}
