package dynamodb_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/simulith/simulith/runtime/internal/contracts"
	"github.com/simulith/simulith/runtime/internal/services/dynamodb"
)

func TestStreams_putUpdateDeleteAndIterators(t *testing.T) {
	t.Parallel()

	h := testHandler(t)
	create := callOp(t, h, "CreateTable", `{
		"TableName":"Music",
		"KeySchema":[{"AttributeName":"Artist","KeyType":"HASH"}],
		"AttributeDefinitions":[{"AttributeName":"Artist","AttributeType":"S"}],
		"BillingMode":"PAY_PER_REQUEST",
		"StreamSpecification":{"StreamEnabled":true,"StreamViewType":"NEW_AND_OLD_IMAGES"}
	}`)
	desc := create["TableDescription"].(map[string]any)
	arn, _ := desc["LatestStreamArn"].(string)
	if arn == "" {
		t.Fatalf("missing LatestStreamArn: %v", desc)
	}
	spec := desc["StreamSpecification"].(map[string]any)
	if spec["StreamViewType"] != "NEW_AND_OLD_IMAGES" || spec["StreamEnabled"] != true {
		t.Fatalf("stream spec: %v", spec)
	}

	described := callStreams(t, h, "DescribeStream", `{"StreamArn":"`+arn+`"}`)
	sd := described["StreamDescription"].(map[string]any)
	if sd["StreamStatus"] != "ENABLED" || sd["TableName"] != "Music" {
		t.Fatalf("describe stream: %v", sd)
	}
	shards := sd["Shards"].([]any)
	if len(shards) != 1 {
		t.Fatalf("shards: %v", shards)
	}
	shardID := shards[0].(map[string]any)["ShardId"].(string)

	callOp(t, h, "PutItem", `{"TableName":"Music","Item":{"Artist":{"S":"A"},"Title":{"S":"One"}}}`)
	records := readAll(t, h, arn, shardID, "TRIM_HORIZON")
	if len(records) != 1 || records[0]["eventName"] != "INSERT" {
		t.Fatalf("insert records: %v", records)
	}
	ddb := records[0]["dynamodb"].(map[string]any)
	if ddb["NewImage"] == nil || ddb["OldImage"] != nil {
		t.Fatalf("insert images: %v", ddb)
	}

	callOp(t, h, "UpdateItem", `{
		"TableName":"Music",
		"Key":{"Artist":{"S":"A"}},
		"UpdateExpression":"SET Title = :t",
		"ExpressionAttributeValues":{":t":{"S":"Two"}}
	}`)
	records = readAll(t, h, arn, shardID, "TRIM_HORIZON")
	if len(records) != 2 || records[1]["eventName"] != "MODIFY" {
		t.Fatalf("modify records: %v", records)
	}
	mod := records[1]["dynamodb"].(map[string]any)
	if mod["NewImage"] == nil || mod["OldImage"] == nil {
		t.Fatalf("modify images: %v", mod)
	}

	latest := callStreams(t, h, "GetShardIterator", `{
		"StreamArn":"`+arn+`",
		"ShardId":"`+shardID+`",
		"ShardIteratorType":"LATEST"
	}`)
	empty := callStreams(t, h, "GetRecords", `{"ShardIterator":"`+latest["ShardIterator"].(string)+`"}`)
	if got := empty["Records"].([]any); len(got) != 0 {
		t.Fatalf("latest should be empty, got %v", got)
	}
	if empty["NextShardIterator"] == nil {
		t.Fatal("open shard must return NextShardIterator")
	}

	if rec := callOpStatus(t, h, "PutItem", `{
		"TableName":"Music",
		"Item":{"Artist":{"S":"A"},"Title":{"S":"Three"}},
		"ConditionExpression":"attribute_not_exists(Artist)"
	}`); rec.Code == http.StatusOK {
		t.Fatal("expected conditional failure")
	}
	records = readAll(t, h, arn, shardID, "TRIM_HORIZON")
	if len(records) != 2 {
		t.Fatalf("condition failure appended a record: %d", len(records))
	}

	callOp(t, h, "DeleteItem", `{"TableName":"Music","Key":{"Artist":{"S":"missing"}}}`)
	callOp(t, h, "DeleteItem", `{"TableName":"Music","Key":{"Artist":{"S":"A"}}}`)
	records = readAll(t, h, arn, shardID, "TRIM_HORIZON")
	if len(records) != 3 || records[2]["eventName"] != "REMOVE" {
		t.Fatalf("remove records: %v", records)
	}
	if records[2]["dynamodb"].(map[string]any)["OldImage"] == nil {
		t.Fatal("remove missing OldImage")
	}

	seq := records[1]["dynamodb"].(map[string]any)["SequenceNumber"].(string)
	at := callStreams(t, h, "GetShardIterator", `{
		"StreamArn":"`+arn+`",
		"ShardId":"`+shardID+`",
		"ShardIteratorType":"AT_SEQUENCE_NUMBER",
		"SequenceNumber":"`+seq+`"
	}`)
	page := callStreams(t, h, "GetRecords", `{"ShardIterator":"`+at["ShardIterator"].(string)+`","Limit":1}`)
	got := page["Records"].([]any)
	if len(got) != 1 || got[0].(map[string]any)["eventName"] != "MODIFY" {
		t.Fatalf("at sequence: %v", got)
	}
	after := callStreams(t, h, "GetShardIterator", `{
		"StreamArn":"`+arn+`",
		"ShardId":"`+shardID+`",
		"ShardIteratorType":"AFTER_SEQUENCE_NUMBER",
		"SequenceNumber":"`+seq+`"
	}`)
	afterPage := callStreams(t, h, "GetRecords", `{"ShardIterator":"`+after["ShardIterator"].(string)+`","Limit":1}`)
	afterGot := afterPage["Records"].([]any)
	if len(afterGot) != 1 || afterGot[0].(map[string]any)["eventName"] != "REMOVE" {
		t.Fatalf("after sequence: %v", afterGot)
	}

	updated := callOp(t, h, "UpdateTable", `{
		"TableName":"Music",
		"StreamSpecification":{"StreamEnabled":false}
	}`)
	if updated["TableDescription"].(map[string]any)["LatestStreamArn"] != nil {
		t.Fatalf("disabled table still has ARN: %v", updated)
	}
	closed := callStreams(t, h, "DescribeStream", `{"StreamArn":"`+arn+`"}`)
	if closed["StreamDescription"].(map[string]any)["StreamStatus"] != "DISABLED" {
		t.Fatalf("status: %v", closed)
	}
	tail := readAll(t, h, arn, shardID, "TRIM_HORIZON")
	if len(tail) != 3 {
		t.Fatalf("closed shard records: %d", len(tail))
	}
	horizon := callStreams(t, h, "GetShardIterator", `{
		"StreamArn":"`+arn+`",
		"ShardId":"`+shardID+`",
		"ShardIteratorType":"TRIM_HORIZON"
	}`)
	last := callStreams(t, h, "GetRecords", `{"ShardIterator":"`+horizon["ShardIterator"].(string)+`","Limit":100}`)
	if last["NextShardIterator"] != nil {
		t.Fatalf("closed shard still open: %v", last["NextShardIterator"])
	}
}

func TestStreams_keysOnlyBatchTransactListAndErrors(t *testing.T) {
	t.Parallel()

	h := testHandler(t)
	bad := callOpStatus(t, h, "CreateTable", `{
		"TableName":"Bad",
		"KeySchema":[{"AttributeName":"Id","KeyType":"HASH"}],
		"AttributeDefinitions":[{"AttributeName":"Id","AttributeType":"S"}],
		"StreamSpecification":{"StreamEnabled":true}
	}`)
	if bad.Code == http.StatusOK {
		t.Fatalf("expected view type validation, body=%s", bad.Body.String())
	}

	create := callOp(t, h, "CreateTable", `{
		"TableName":"Keys",
		"KeySchema":[{"AttributeName":"Id","KeyType":"HASH"}],
		"AttributeDefinitions":[{"AttributeName":"Id","AttributeType":"S"}],
		"StreamSpecification":{"StreamEnabled":true,"StreamViewType":"KEYS_ONLY"}
	}`)
	arn := create["TableDescription"].(map[string]any)["LatestStreamArn"].(string)
	callOp(t, h, "BatchWriteItem", `{
		"RequestItems":{"Keys":[{"PutRequest":{"Item":{"Id":{"S":"1"},"Name":{"S":"n"}}}}]}
	}`)
	callOp(t, h, "TransactWriteItems", `{
		"TransactItems":[{"Put":{"TableName":"Keys","Item":{"Id":{"S":"2"},"Name":{"S":"m"}}}}]
	}`)
	shardID := streamShardID(t, h, arn)
	records := readAll(t, h, arn, shardID, "TRIM_HORIZON")
	if len(records) != 2 {
		t.Fatalf("batch/transact records: %d", len(records))
	}
	for _, rec := range records {
		ddb := rec["dynamodb"].(map[string]any)
		if ddb["NewImage"] != nil || ddb["Keys"] == nil || ddb["StreamViewType"] != "KEYS_ONLY" {
			t.Fatalf("keys only record: %v", ddb)
		}
	}

	listed := callStreams(t, h, "ListStreams", `{"TableName":"Keys","Limit":1}`)
	streams := listed["Streams"].([]any)
	if len(streams) != 1 || streams[0].(map[string]any)["StreamArn"] != arn {
		t.Fatalf("list: %v", listed)
	}
	other := callStreams(t, h, "ListStreams", `{"TableName":"Missing"}`)
	if len(other["Streams"].([]any)) != 0 {
		t.Fatalf("filter: %v", other)
	}

	missing := callStreamsStatus(t, h, "DescribeStream", `{"StreamArn":"arn:aws:dynamodb:us-east-1:000000000000:table/nope/stream/x"}`)
	if missing.Code == http.StatusOK {
		t.Fatal("expected missing stream")
	}
	var fault map[string]any
	if err := json.Unmarshal(missing.Body.Bytes(), &fault); err != nil {
		t.Fatal(err)
	}
	if fault["__type"] != "com.amazonaws.dynamodbstreams#ResourceNotFoundException" {
		t.Fatalf("error type: %v", fault)
	}

	trimmed := callStreamsStatus(t, h, "GetShardIterator", `{
		"StreamArn":"`+arn+`",
		"ShardId":"`+shardID+`",
		"ShardIteratorType":"AT_SEQUENCE_NUMBER",
		"SequenceNumber":"0"
	}`)
	if trimmed.Code == http.StatusOK {
		t.Fatal("expected trimmed sequence")
	}

	callOp(t, h, "CreateTable", `{
		"TableName":"Keys2",
		"KeySchema":[{"AttributeName":"Id","KeyType":"HASH"}],
		"AttributeDefinitions":[{"AttributeName":"Id","AttributeType":"S"}],
		"StreamSpecification":{"StreamEnabled":true,"StreamViewType":"NEW_IMAGE"}
	}`)
	page := callStreams(t, h, "ListStreams", `{"Limit":1}`)
	if page["LastEvaluatedStreamArn"] == nil || len(page["Streams"].([]any)) != 1 {
		t.Fatalf("pagination: %v", page)
	}
	next := callStreams(t, h, "ListStreams", `{"Limit":1,"ExclusiveStartStreamArn":"`+page["LastEvaluatedStreamArn"].(string)+`"}`)
	if len(next["Streams"].([]any)) != 1 {
		t.Fatalf("second page: %v", next)
	}

	callOp(t, h, "DeleteTable", `{"TableName":"Keys"}`)
	gone := callStreamsStatus(t, h, "DescribeStream", `{"StreamArn":"`+arn+`"}`)
	if gone.Code == http.StatusOK {
		t.Fatal("stream survived DeleteTable")
	}
}

func callOp(t *testing.T, h *dynamodb.Handler, name, body string) map[string]any {
	t.Helper()
	rec := callOpStatus(t, h, name, body)
	if rec.Code != http.StatusOK {
		t.Fatalf("%s status %d body=%s", name, rec.Code, rec.Body.String())
	}
	var out map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode %s: %v", name, err)
	}
	return out
}

func callOpStatus(t *testing.T, h *dynamodb.Handler, name, body string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	op := contracts.Operation{Name: name, Protocol: contracts.JSONProtocol10, EndpointPrefix: "dynamodb"}
	if !h.ServeOperation(rec, op, []byte(body)) {
		t.Fatalf("%s not handled", name)
	}
	return rec
}

func callStreams(t *testing.T, h *dynamodb.Handler, name, body string) map[string]any {
	t.Helper()
	rec := callStreamsStatus(t, h, name, body)
	if rec.Code != http.StatusOK {
		t.Fatalf("%s status %d body=%s", name, rec.Code, rec.Body.String())
	}
	var out map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode %s: %v", name, err)
	}
	return out
}

func callStreamsStatus(t *testing.T, h *dynamodb.Handler, name, body string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	op := contracts.Operation{Name: name, Protocol: contracts.JSONProtocol10, EndpointPrefix: "dynamodb"}
	if !h.ServeStreamsOperation(rec, op, []byte(body)) {
		t.Fatalf("%s not handled", name)
	}
	return rec
}

func streamShardID(t *testing.T, h *dynamodb.Handler, arn string) string {
	t.Helper()
	described := callStreams(t, h, "DescribeStream", `{"StreamArn":"`+arn+`"}`)
	shards := described["StreamDescription"].(map[string]any)["Shards"].([]any)
	return shards[0].(map[string]any)["ShardId"].(string)
}

func readAll(t *testing.T, h *dynamodb.Handler, arn, shardID, kind string) []map[string]any {
	t.Helper()
	iter := callStreams(t, h, "GetShardIterator", `{
		"StreamArn":"`+arn+`",
		"ShardId":"`+shardID+`",
		"ShardIteratorType":"`+kind+`"
	}`)
	page := callStreams(t, h, "GetRecords", `{"ShardIterator":"`+iter["ShardIterator"].(string)+`"}`)
	raw := page["Records"].([]any)
	out := make([]map[string]any, 0, len(raw))
	for _, item := range raw {
		out = append(out, item.(map[string]any))
	}
	return out
}
