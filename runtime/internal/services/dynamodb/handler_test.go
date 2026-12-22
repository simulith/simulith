package dynamodb_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/simulith/simulith/runtime/internal/config"
	"github.com/simulith/simulith/runtime/internal/contracts"
	"github.com/simulith/simulith/runtime/internal/services/dynamodb"
	"github.com/simulith/simulith/runtime/internal/state"
)

func testHandler(t *testing.T) *dynamodb.Handler {
	t.Helper()

	store, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: ":memory:"})
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })
	return dynamodb.NewHandler(store, "us-east-1")
}

func TestHandler_createTableProvisionedThroughputWithoutBillingMode(t *testing.T) {
	t.Parallel()

	h := testHandler(t)
	createBody := []byte(`{
		"TableName":"LegacyProvisioned",
		"KeySchema":[{"AttributeName":"Id","KeyType":"HASH"}],
		"AttributeDefinitions":[{"AttributeName":"Id","AttributeType":"S"}],
		"ProvisionedThroughput":{"ReadCapacityUnits":1,"WriteCapacityUnits":1}
	}`)
	createOp := contracts.Operation{Name: "CreateTable", Protocol: contracts.JSONProtocol10, EndpointPrefix: "dynamodb"}
	rec := httptest.NewRecorder()
	if !h.ServeOperation(rec, createOp, createBody) || rec.Code != http.StatusOK {
		t.Fatalf("create: %d %s", rec.Code, rec.Body.String())
	}

	descRec := httptest.NewRecorder()
	descOp := contracts.Operation{Name: "DescribeTable", Protocol: contracts.JSONProtocol10, EndpointPrefix: "dynamodb"}
	if !h.ServeOperation(descRec, descOp, []byte(`{"TableName":"LegacyProvisioned"}`)) || descRec.Code != http.StatusOK {
		t.Fatalf("describe: %d %s", descRec.Code, descRec.Body.String())
	}
	var out map[string]any
	if err := json.Unmarshal(descRec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode: %v", err)
	}
	table := out["Table"].(map[string]any)
	pt, ok := table["ProvisionedThroughput"].(map[string]any)
	if !ok {
		t.Fatalf("missing ProvisionedThroughput: %v", table)
	}
	if pt["ReadCapacityUnits"].(float64) != 1 || pt["WriteCapacityUnits"].(float64) != 1 {
		t.Fatalf("throughput: %v", pt)
	}
	sum, ok := table["BillingModeSummary"].(map[string]any)
	if !ok || sum["BillingMode"] != "PROVISIONED" {
		t.Fatalf("BillingModeSummary: %v", table["BillingModeSummary"])
	}
}

func TestHandler_describeTablePynamoDBProvisionedGSILSI(t *testing.T) {
	t.Parallel()

	h := testHandler(t)
	createBody := []byte(`{
		"TableName":"PynamoDBIntegration",
		"KeySchema":[
			{"AttributeName":"forum_name","KeyType":"HASH"},
			{"AttributeName":"subject","KeyType":"RANGE"}
		],
		"AttributeDefinitions":[
			{"AttributeName":"forum_name","AttributeType":"S"},
			{"AttributeName":"subject","AttributeType":"S"},
			{"AttributeName":"last_posted","AttributeType":"N"}
		],
		"ProvisionedThroughput":{"ReadCapacityUnits":1,"WriteCapacityUnits":1},
		"GlobalSecondaryIndexes":[{
			"IndexName":"LastPostIndex",
			"KeySchema":[
				{"AttributeName":"forum_name","KeyType":"HASH"},
				{"AttributeName":"last_posted","KeyType":"RANGE"}
			],
			"Projection":{"ProjectionType":"ALL"},
			"ProvisionedThroughput":{"ReadCapacityUnits":1,"WriteCapacityUnits":1}
		}],
		"LocalSecondaryIndexes":[{
			"IndexName":"ThreadIndex",
			"KeySchema":[
				{"AttributeName":"forum_name","KeyType":"HASH"},
				{"AttributeName":"last_posted","KeyType":"RANGE"}
			],
			"Projection":{"ProjectionType":"ALL"}
		}]
	}`)
	createOp := contracts.Operation{Name: "CreateTable", Protocol: contracts.JSONProtocol10, EndpointPrefix: "dynamodb"}
	rec := httptest.NewRecorder()
	if !h.ServeOperation(rec, createOp, createBody) || rec.Code != http.StatusOK {
		t.Fatalf("create: %d %s", rec.Code, rec.Body.String())
	}

	descRec := httptest.NewRecorder()
	descOp := contracts.Operation{Name: "DescribeTable", Protocol: contracts.JSONProtocol10, EndpointPrefix: "dynamodb"}
	if !h.ServeOperation(descRec, descOp, []byte(`{"TableName":"PynamoDBIntegration"}`)) || descRec.Code != http.StatusOK {
		t.Fatalf("describe: %d %s", descRec.Code, descRec.Body.String())
	}
	var out map[string]any
	if err := json.Unmarshal(descRec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode: %v", err)
	}
	table := out["Table"].(map[string]any)
	pt, ok := table["ProvisionedThroughput"].(map[string]any)
	if !ok {
		t.Fatalf("missing table ProvisionedThroughput: %v", table)
	}
	if pt["ReadCapacityUnits"].(float64) != 1 || pt["WriteCapacityUnits"].(float64) != 1 {
		t.Fatalf("table throughput: %v", pt)
	}
	gsis, ok := table["GlobalSecondaryIndexes"].([]any)
	if !ok || len(gsis) != 1 {
		t.Fatalf("GSI: %v", table["GlobalSecondaryIndexes"])
	}
	gsi := gsis[0].(map[string]any)
	gsiPT, ok := gsi["ProvisionedThroughput"].(map[string]any)
	if !ok {
		t.Fatalf("missing GSI ProvisionedThroughput: %v", gsi)
	}
	if gsiPT["ReadCapacityUnits"].(float64) != 1 {
		t.Fatalf("GSI throughput: %v", gsiPT)
	}
	lsis, ok := table["LocalSecondaryIndexes"].([]any)
	if !ok || len(lsis) != 1 {
		t.Fatalf("LSI: %v", table["LocalSecondaryIndexes"])
	}
}

func TestHandler_createAndDescribeTable(t *testing.T) {
	t.Parallel()

	h := testHandler(t)
	createBody := []byte(`{
		"TableName":"Music",
		"KeySchema":[{"AttributeName":"Artist","KeyType":"HASH"}],
		"AttributeDefinitions":[{"AttributeName":"Artist","AttributeType":"S"}],
		"BillingMode":"PAY_PER_REQUEST"
	}`)

	rec := httptest.NewRecorder()
	op := contracts.Operation{Name: "CreateTable", Protocol: contracts.JSONProtocol10, EndpointPrefix: "dynamodb"}
	if !h.ServeOperation(rec, op, createBody) {
		t.Fatal("expected handled CreateTable")
	}
	if rec.Code != http.StatusOK {
		t.Fatalf("create status: got %d body=%s", rec.Code, rec.Body.String())
	}

	var createOut map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &createOut); err != nil {
		t.Fatalf("decode create: %v", err)
	}
	desc, ok := createOut["TableDescription"].(map[string]any)
	if !ok {
		t.Fatalf("missing TableDescription")
	}
	if desc["TableName"] != "Music" || desc["TableStatus"] != "ACTIVE" {
		t.Fatalf("unexpected description: %v", desc)
	}

	descRec := httptest.NewRecorder()
	descOp := contracts.Operation{Name: "DescribeTable", Protocol: contracts.JSONProtocol10, EndpointPrefix: "dynamodb"}
	if !h.ServeOperation(descRec, descOp, []byte(`{"TableName":"Music"}`)) {
		t.Fatal("expected handled DescribeTable")
	}
	if descRec.Code != http.StatusOK {
		t.Fatalf("describe status: got %d body=%s", descRec.Code, descRec.Body.String())
	}

	var describeOut map[string]any
	if err := json.Unmarshal(descRec.Body.Bytes(), &describeOut); err != nil {
		t.Fatalf("decode describe: %v", err)
	}
	table, ok := describeOut["Table"].(map[string]any)
	if !ok || table["TableName"] != "Music" {
		t.Fatalf("unexpected table: %v", describeOut)
	}
}

func TestHandler_createTableDuplicate(t *testing.T) {
	t.Parallel()

	h := testHandler(t)
	body := []byte(`{
		"TableName":"Dup",
		"KeySchema":[{"AttributeName":"Id","KeyType":"HASH"}],
		"AttributeDefinitions":[{"AttributeName":"Id","AttributeType":"S"}]
	}`)
	op := contracts.Operation{Name: "CreateTable", Protocol: contracts.JSONProtocol10, EndpointPrefix: "dynamodb"}

	rec1 := httptest.NewRecorder()
	h.ServeOperation(rec1, op, body)
	if rec1.Code != http.StatusOK {
		t.Fatalf("first create: %d", rec1.Code)
	}

	rec2 := httptest.NewRecorder()
	h.ServeOperation(rec2, op, body)
	if rec2.Code != http.StatusBadRequest {
		t.Fatalf("duplicate: got %d", rec2.Code)
	}
	if got := rec2.Header().Get("x-amzn-errortype"); got != "TableAlreadyExistsException" {
		t.Fatalf("errortype: got %q", got)
	}
}

func TestHandler_describeMissingTable(t *testing.T) {
	t.Parallel()

	h := testHandler(t)
	rec := httptest.NewRecorder()
	op := contracts.Operation{Name: "DescribeTable", Protocol: contracts.JSONProtocol10, EndpointPrefix: "dynamodb"}
	h.ServeOperation(rec, op, []byte(`{"TableName":"Missing"}`))

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status: got %d", rec.Code)
	}
	if got := rec.Header().Get("x-amzn-errortype"); got != "ResourceNotFoundException" {
		t.Fatalf("errortype: got %q", got)
	}
}

func TestHandler_createTableHashRange(t *testing.T) {
	t.Parallel()

	h := testHandler(t)
	body := []byte(`{
		"TableName":"Orders",
		"KeySchema":[
			{"AttributeName":"CustomerId","KeyType":"HASH"},
			{"AttributeName":"OrderId","KeyType":"RANGE"}
		],
		"AttributeDefinitions":[
			{"AttributeName":"CustomerId","AttributeType":"S"},
			{"AttributeName":"OrderId","AttributeType":"N"}
		]
	}`)
	rec := httptest.NewRecorder()
	op := contracts.Operation{Name: "CreateTable", Protocol: contracts.JSONProtocol10}
	h.ServeOperation(rec, op, body)
	if rec.Code != http.StatusOK {
		t.Fatalf("status: got %d body=%s", rec.Code, rec.Body.String())
	}
}

func TestHandler_validationMissingKeySchema(t *testing.T) {
	t.Parallel()

	h := testHandler(t)
	rec := httptest.NewRecorder()
	op := contracts.Operation{Name: "CreateTable", Protocol: contracts.JSONProtocol10}
	h.ServeOperation(rec, op, []byte(`{"TableName":"Bad","AttributeDefinitions":[{"AttributeName":"A","AttributeType":"S"}]}`))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status: got %d", rec.Code)
	}
	if got := rec.Header().Get("x-amzn-errortype"); got != "ValidationException" {
		t.Fatalf("errortype: got %q", got)
	}
}

func TestHandler_unhandledOperationReturnsFalse(t *testing.T) {
	t.Parallel()

	h := testHandler(t)
	rec := httptest.NewRecorder()
	op := contracts.Operation{Name: "ExecuteStatement", Protocol: contracts.JSONProtocol10}
	if h.ServeOperation(rec, op, []byte(`{}`)) {
		t.Fatal("expected ExecuteStatement unhandled")
	}
	if rec.Body.Len() != 0 {
		t.Fatal("expected no response body")
	}
}

func TestHandler_listTables_empty(t *testing.T) {
	t.Parallel()

	h := testHandler(t)
	rec := httptest.NewRecorder()
	op := contracts.Operation{Name: "ListTables", Protocol: contracts.JSONProtocol10, EndpointPrefix: "dynamodb"}
	if !h.ServeOperation(rec, op, []byte(`{}`)) {
		t.Fatal("expected handled ListTables")
	}
	if rec.Code != http.StatusOK {
		t.Fatalf("status: got %d body=%s", rec.Code, rec.Body.String())
	}

	var out map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode: %v", err)
	}
	names, ok := out["TableNames"].([]any)
	if !ok || len(names) != 0 {
		t.Fatalf("TableNames: %v", out["TableNames"])
	}
	if _, ok := out["LastEvaluatedTableName"]; ok {
		t.Fatalf("unexpected LastEvaluatedTableName: %v", out)
	}
}

func TestHandler_listTables_afterCreate(t *testing.T) {
	t.Parallel()

	h := testHandler(t)
	createMusicTable(t, h)

	rec := httptest.NewRecorder()
	op := contracts.Operation{Name: "ListTables", Protocol: contracts.JSONProtocol10, EndpointPrefix: "dynamodb"}
	if !h.ServeOperation(rec, op, []byte(`{}`)) {
		t.Fatal("expected handled ListTables")
	}
	if rec.Code != http.StatusOK {
		t.Fatalf("status: got %d", rec.Code)
	}

	var out map[string]any
	json.Unmarshal(rec.Body.Bytes(), &out)
	names := out["TableNames"].([]any)
	if len(names) != 1 || names[0] != "Music" {
		t.Fatalf("TableNames: %v", out["TableNames"])
	}
}

func TestHandler_listTables_pagination(t *testing.T) {
	t.Parallel()

	h := testHandler(t)
	for _, name := range []string{"Alpha", "Beta"} {
		rec := httptest.NewRecorder()
		op := contracts.Operation{Name: "CreateTable", Protocol: contracts.JSONProtocol10}
		body := []byte(`{
			"TableName":"` + name + `",
			"KeySchema":[{"AttributeName":"Id","KeyType":"HASH"}],
			"AttributeDefinitions":[{"AttributeName":"Id","AttributeType":"S"}]
		}`)
		h.ServeOperation(rec, op, body)
		if rec.Code != http.StatusOK {
			t.Fatalf("create %s: %d", name, rec.Code)
		}
	}

	rec := httptest.NewRecorder()
	listOp := contracts.Operation{Name: "ListTables", Protocol: contracts.JSONProtocol10, EndpointPrefix: "dynamodb"}
	if !h.ServeOperation(rec, listOp, []byte(`{"Limit":1}`)) {
		t.Fatal("expected handled ListTables")
	}

	var page1 map[string]any
	json.Unmarshal(rec.Body.Bytes(), &page1)
	names1 := page1["TableNames"].([]any)
	if len(names1) != 1 || names1[0] != "Alpha" {
		t.Fatalf("page1 names: %v", page1["TableNames"])
	}
	last, ok := page1["LastEvaluatedTableName"].(string)
	if !ok || last != "Alpha" {
		t.Fatalf("page1 last: %v", page1["LastEvaluatedTableName"])
	}

	rec2 := httptest.NewRecorder()
	body2 := []byte(`{"Limit":10,"ExclusiveStartTableName":"Alpha"}`)
	h.ServeOperation(rec2, listOp, body2)
	var page2 map[string]any
	json.Unmarshal(rec2.Body.Bytes(), &page2)
	names2 := page2["TableNames"].([]any)
	if len(names2) != 1 || names2[0] != "Beta" {
		t.Fatalf("page2 names: %v", page2["TableNames"])
	}
}

func TestHandler_listTables_invalidLimit(t *testing.T) {
	t.Parallel()

	h := testHandler(t)
	rec := httptest.NewRecorder()
	op := contracts.Operation{Name: "ListTables", Protocol: contracts.JSONProtocol10, EndpointPrefix: "dynamodb"}
	h.ServeOperation(rec, op, []byte(`{"Limit":101}`))

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status: got %d", rec.Code)
	}
	if got := rec.Header().Get("x-amzn-errortype"); got != "ValidationException" {
		t.Fatalf("errortype: got %q", got)
	}
}

func TestHandler_listTables_afterDelete(t *testing.T) {
	t.Parallel()

	h := testHandler(t)
	createMusicTable(t, h)

	delRec := httptest.NewRecorder()
	delOp := contracts.Operation{Name: "DeleteTable", Protocol: contracts.JSONProtocol10, EndpointPrefix: "dynamodb"}
	h.ServeOperation(delRec, delOp, []byte(`{"TableName":"Music"}`))
	if delRec.Code != http.StatusOK {
		t.Fatalf("delete: %d", delRec.Code)
	}

	rec := httptest.NewRecorder()
	listOp := contracts.Operation{Name: "ListTables", Protocol: contracts.JSONProtocol10, EndpointPrefix: "dynamodb"}
	h.ServeOperation(rec, listOp, []byte(`{}`))
	var out map[string]any
	json.Unmarshal(rec.Body.Bytes(), &out)
	names := out["TableNames"].([]any)
	if len(names) != 0 {
		t.Fatalf("TableNames after delete: %v", names)
	}
}

func createMusicTable(t *testing.T, h *dynamodb.Handler) {
	t.Helper()

	rec := httptest.NewRecorder()
	op := contracts.Operation{Name: "CreateTable", Protocol: contracts.JSONProtocol10, EndpointPrefix: "dynamodb"}
	body := []byte(`{
		"TableName":"Music",
		"KeySchema":[{"AttributeName":"Artist","KeyType":"HASH"}],
		"AttributeDefinitions":[{"AttributeName":"Artist","AttributeType":"S"}]
	}`)
	if !h.ServeOperation(rec, op, body) || rec.Code != http.StatusOK {
		t.Fatalf("create table: status=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestHandler_putAndGetItem(t *testing.T) {
	t.Parallel()

	h := testHandler(t)
	createMusicTable(t, h)

	putRec := httptest.NewRecorder()
	putOp := contracts.Operation{Name: "PutItem", Protocol: contracts.JSONProtocol10, EndpointPrefix: "dynamodb"}
	putBody := []byte(`{
		"Item":{
			"Artist":{"S":"Acme Band"},
			"AlbumTitle":{"S":"Songs About Life"}
		},
		"TableName":"Music"
	}`)
	if !h.ServeOperation(putRec, putOp, putBody) {
		t.Fatal("expected handled PutItem")
	}
	if putRec.Code != http.StatusOK {
		t.Fatalf("put status: got %d body=%s", putRec.Code, putRec.Body.String())
	}

	getRec := httptest.NewRecorder()
	getOp := contracts.Operation{Name: "GetItem", Protocol: contracts.JSONProtocol10, EndpointPrefix: "dynamodb"}
	getBody := []byte(`{
		"TableName":"Music",
		"Key":{"Artist":{"S":"Acme Band"}}
	}`)
	if !h.ServeOperation(getRec, getOp, getBody) {
		t.Fatal("expected handled GetItem")
	}
	if getRec.Code != http.StatusOK {
		t.Fatalf("get status: got %d body=%s", getRec.Code, getRec.Body.String())
	}

	var getOut map[string]any
	if err := json.Unmarshal(getRec.Body.Bytes(), &getOut); err != nil {
		t.Fatalf("decode get: %v", err)
	}
	item, ok := getOut["Item"].(map[string]any)
	if !ok {
		t.Fatalf("missing Item: %v", getOut)
	}
	artist, ok := item["Artist"].(map[string]any)
	if !ok || artist["S"] != "Acme Band" {
		t.Fatalf("unexpected Artist: %v", item["Artist"])
	}
}

func TestHandler_getItemMissingReturnsEmpty(t *testing.T) {
	t.Parallel()

	h := testHandler(t)
	createMusicTable(t, h)

	rec := httptest.NewRecorder()
	op := contracts.Operation{Name: "GetItem", Protocol: contracts.JSONProtocol10}
	body := []byte(`{"TableName":"Music","Key":{"Artist":{"S":"Nobody"}}}`)
	h.ServeOperation(rec, op, body)
	if rec.Code != http.StatusOK {
		t.Fatalf("status: got %d", rec.Code)
	}
	var out map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if _, ok := out["Item"]; ok {
		t.Fatalf("expected no Item, got %v", out)
	}
}

func TestHandler_putItemUnknownTable(t *testing.T) {
	t.Parallel()

	h := testHandler(t)
	rec := httptest.NewRecorder()
	op := contracts.Operation{Name: "PutItem", Protocol: contracts.JSONProtocol10}
	body := []byte(`{"TableName":"Missing","Item":{"Id":{"S":"1"}}}`)
	h.ServeOperation(rec, op, body)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status: got %d", rec.Code)
	}
	if got := rec.Header().Get("x-amzn-errortype"); got != "ResourceNotFoundException" {
		t.Fatalf("errortype: got %q", got)
	}
}

func TestHandler_putItemMissingKeyAttribute(t *testing.T) {
	t.Parallel()

	h := testHandler(t)
	createMusicTable(t, h)

	rec := httptest.NewRecorder()
	op := contracts.Operation{Name: "PutItem", Protocol: contracts.JSONProtocol10}
	body := []byte(`{"TableName":"Music","Item":{"AlbumTitle":{"S":"Only"}}}`)
	h.ServeOperation(rec, op, body)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status: got %d", rec.Code)
	}
	if got := rec.Header().Get("x-amzn-errortype"); got != "ValidationException" {
		t.Fatalf("errortype: got %q", got)
	}
}

func TestHandler_putItemOverwrite(t *testing.T) {
	t.Parallel()

	h := testHandler(t)
	createMusicTable(t, h)
	op := contracts.Operation{Name: "PutItem", Protocol: contracts.JSONProtocol10}

	put1 := httptest.NewRecorder()
	h.ServeOperation(put1, op, []byte(`{
		"TableName":"Music",
		"Item":{"Artist":{"S":"A"},"Title":{"S":"First"}}
	}`))
	if put1.Code != http.StatusOK {
		t.Fatalf("first put: %d", put1.Code)
	}

	put2 := httptest.NewRecorder()
	h.ServeOperation(put2, op, []byte(`{
		"TableName":"Music",
		"Item":{"Artist":{"S":"A"},"Title":{"S":"Second"}}
	}`))
	if put2.Code != http.StatusOK {
		t.Fatalf("second put: %d", put2.Code)
	}

	getRec := httptest.NewRecorder()
	getOp := contracts.Operation{Name: "GetItem", Protocol: contracts.JSONProtocol10}
	h.ServeOperation(getRec, getOp, []byte(`{"TableName":"Music","Key":{"Artist":{"S":"A"}}}`))

	var out map[string]any
	if err := json.Unmarshal(getRec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode: %v", err)
	}
	item := out["Item"].(map[string]any)
	title := item["Title"].(map[string]any)
	if title["S"] != "Second" {
		t.Fatalf("expected overwritten title, got %v", title)
	}
}

func TestHandler_putItemConditionExpressionRejected(t *testing.T) {
	t.Parallel()

	h := testHandler(t)
	createMusicTable(t, h)

	rec := httptest.NewRecorder()
	op := contracts.Operation{Name: "PutItem", Protocol: contracts.JSONProtocol10}
	body := []byte(`{
		"TableName":"Music",
		"Item":{"Artist":{"S":"A"}},
		"ConditionExpression":"attribute_not_exists(Artist)"
	}`)
	h.ServeOperation(rec, op, body)
	if rec.Code != http.StatusOK {
		t.Fatalf("status: got %d body=%s", rec.Code, rec.Body.String())
	}

	rec2 := httptest.NewRecorder()
	h.ServeOperation(rec2, op, body)
	if rec2.Code != http.StatusBadRequest {
		t.Fatalf("duplicate with condition: got %d", rec2.Code)
	}
	if got := rec2.Header().Get("x-amzn-errortype"); got != "ConditionalCheckFailedException" {
		t.Fatalf("errortype: got %q", got)
	}
}

func TestHandler_putItemHashRangeTable(t *testing.T) {
	t.Parallel()

	h := testHandler(t)
	createRec := httptest.NewRecorder()
	createOp := contracts.Operation{Name: "CreateTable", Protocol: contracts.JSONProtocol10}
	createBody := []byte(`{
		"TableName":"Orders",
		"KeySchema":[
			{"AttributeName":"CustomerId","KeyType":"HASH"},
			{"AttributeName":"OrderId","KeyType":"RANGE"}
		],
		"AttributeDefinitions":[
			{"AttributeName":"CustomerId","AttributeType":"S"},
			{"AttributeName":"OrderId","AttributeType":"N"}
		]
	}`)
	h.ServeOperation(createRec, createOp, createBody)

	putRec := httptest.NewRecorder()
	putOp := contracts.Operation{Name: "PutItem", Protocol: contracts.JSONProtocol10}
	putBody := []byte(`{
		"TableName":"Orders",
		"Item":{
			"CustomerId":{"S":"c1"},
			"OrderId":{"N":"42"},
			"Status":{"S":"OPEN"}
		}
	}`)
	h.ServeOperation(putRec, putOp, putBody)
	if putRec.Code != http.StatusOK {
		t.Fatalf("put: %d body=%s", putRec.Code, putRec.Body.String())
	}

	getRec := httptest.NewRecorder()
	getOp := contracts.Operation{Name: "GetItem", Protocol: contracts.JSONProtocol10}
	getBody := []byte(`{
		"TableName":"Orders",
		"Key":{"CustomerId":{"S":"c1"},"OrderId":{"N":"42"}}
	}`)
	h.ServeOperation(getRec, getOp, getBody)
	if getRec.Code != http.StatusOK {
		t.Fatalf("get: %d", getRec.Code)
	}
	var out map[string]any
	if err := json.Unmarshal(getRec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if out["Item"] == nil {
		t.Fatal("expected Item")
	}
}

func TestHandler_putItemWrongKeyType(t *testing.T) {
	t.Parallel()

	h := testHandler(t)
	createMusicTable(t, h)

	rec := httptest.NewRecorder()
	op := contracts.Operation{Name: "PutItem", Protocol: contracts.JSONProtocol10}
	body := []byte(`{"TableName":"Music","Item":{"Artist":{"N":"1"},"AlbumTitle":{"S":"x"}}}`)
	h.ServeOperation(rec, op, body)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status: got %d body=%s", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("x-amzn-errortype"); got != "ValidationException" {
		t.Fatalf("errortype: got %q", got)
	}
}

func TestHandler_putGetItemComplexAttributes(t *testing.T) {
	t.Parallel()

	h := testHandler(t)
	createMusicTable(t, h)

	putRec := httptest.NewRecorder()
	putOp := contracts.Operation{Name: "PutItem", Protocol: contracts.JSONProtocol10}
	putBody := []byte(`{
		"TableName":"Music",
		"Item":{
			"Artist":{"S":"TypesDemo"},
			"Score":{"N":"42.5"},
			"Tags":{"SS":["rock","live"]},
			"Counts":{"NS":["1","2"]},
			"Flags":{"BS":["YQ=="]},
			"Active":{"BOOL":false},
			"Removed":{"NULL":true},
			"Meta":{"M":{"Tier":{"S":"gold"},"History":{"L":[{"S":"2024"}]}}}
		}
	}`)
	if !h.ServeOperation(putRec, putOp, putBody) || putRec.Code != http.StatusOK {
		t.Fatalf("put: status=%d body=%s", putRec.Code, putRec.Body.String())
	}

	getRec := httptest.NewRecorder()
	getOp := contracts.Operation{Name: "GetItem", Protocol: contracts.JSONProtocol10}
	getBody := []byte(`{"TableName":"Music","Key":{"Artist":{"S":"TypesDemo"}}}`)
	if !h.ServeOperation(getRec, getOp, getBody) || getRec.Code != http.StatusOK {
		t.Fatalf("get: status=%d body=%s", getRec.Code, getRec.Body.String())
	}

	var out map[string]any
	if err := json.Unmarshal(getRec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode: %v", err)
	}
	item, ok := out["Item"].(map[string]any)
	if !ok {
		t.Fatalf("missing Item: %v", out)
	}

	assertAttrString(t, item, "Artist", "TypesDemo")
	assertAttrNumber(t, item, "Score", "42.5")
	assertAttrStringSet(t, item, "Tags", []any{"rock", "live"})
	assertAttrNumberSet(t, item, "Counts", []any{"1", "2"})
	assertAttrBinarySet(t, item, "Flags", []any{"YQ=="})
	if flags, ok := item["Active"].(map[string]any); !ok || flags["BOOL"] != false {
		t.Fatalf("Active: got %v", item["Active"])
	}
	if removed, ok := item["Removed"].(map[string]any); !ok || removed["NULL"] != true {
		t.Fatalf("Removed: got %v", item["Removed"])
	}
	meta, ok := item["Meta"].(map[string]any)
	if !ok {
		t.Fatalf("Meta: got %v", item["Meta"])
	}
	metaMap, ok := meta["M"].(map[string]any)
	if !ok {
		t.Fatalf("Meta.M: got %v", meta["M"])
	}
	tier, ok := metaMap["Tier"].(map[string]any)
	if !ok || tier["S"] != "gold" {
		t.Fatalf("Meta.Tier: got %v", metaMap["Tier"])
	}
}

func assertAttrString(t *testing.T, item map[string]any, name, want string) {
	t.Helper()
	attr, ok := item[name].(map[string]any)
	if !ok || attr["S"] != want {
		t.Fatalf("%s: got %v want %q", name, item[name], want)
	}
}

func assertAttrNumber(t *testing.T, item map[string]any, name, want string) {
	t.Helper()
	attr, ok := item[name].(map[string]any)
	if !ok || attr["N"] != want {
		t.Fatalf("%s: got %v want %q", name, item[name], want)
	}
}

func assertAttrStringSet(t *testing.T, item map[string]any, name string, want []any) {
	t.Helper()
	attr, ok := item[name].(map[string]any)
	if !ok {
		t.Fatalf("%s: got %v", name, item[name])
	}
	ss, ok := attr["SS"].([]any)
	if !ok || len(ss) != len(want) {
		t.Fatalf("%s.SS: got %v want %v", name, attr["SS"], want)
	}
	for i := range want {
		if ss[i] != want[i] {
			t.Fatalf("%s.SS[%d]: got %v want %v", name, i, ss[i], want[i])
		}
	}
}

func assertAttrNumberSet(t *testing.T, item map[string]any, name string, want []any) {
	t.Helper()
	attr, ok := item[name].(map[string]any)
	if !ok {
		t.Fatalf("%s: got %v", name, item[name])
	}
	ns, ok := attr["NS"].([]any)
	if !ok || len(ns) != len(want) {
		t.Fatalf("%s.NS: got %v want %v", name, attr["NS"], want)
	}
	for i := range want {
		if ns[i] != want[i] {
			t.Fatalf("%s.NS[%d]: got %v want %v", name, i, ns[i], want[i])
		}
	}
}

func assertAttrBinarySet(t *testing.T, item map[string]any, name string, want []any) {
	t.Helper()
	attr, ok := item[name].(map[string]any)
	if !ok {
		t.Fatalf("%s: got %v", name, item[name])
	}
	bs, ok := attr["BS"].([]any)
	if !ok || len(bs) != len(want) {
		t.Fatalf("%s.BS: got %v want %v", name, attr["BS"], want)
	}
	for i := range want {
		if bs[i] != want[i] {
			t.Fatalf("%s.BS[%d]: got %v want %v", name, i, bs[i], want[i])
		}
	}
}

func TestHandler_createTableResponseIsValidJSON(t *testing.T) {
	t.Parallel()

	h := testHandler(t)
	rec := httptest.NewRecorder()
	op := contracts.Operation{Name: "CreateTable", Protocol: contracts.JSONProtocol10}
	body := bytes.NewBufferString(`{
		"TableName":"T",
		"KeySchema":[{"AttributeName":"K","KeyType":"HASH"}],
		"AttributeDefinitions":[{"AttributeName":"K","AttributeType":"S"}]
	}`)
	h.ServeOperation(rec, op, body.Bytes())
	if !json.Valid(rec.Body.Bytes()) {
		t.Fatalf("invalid json: %s", rec.Body.String())
	}
}

func putItem(t *testing.T, h *dynamodb.Handler, body []byte) {
	t.Helper()
	rec := httptest.NewRecorder()
	op := contracts.Operation{Name: "PutItem", Protocol: contracts.JSONProtocol10, EndpointPrefix: "dynamodb"}
	if !h.ServeOperation(rec, op, body) || rec.Code != http.StatusOK {
		t.Fatalf("put item: status=%d body=%s", rec.Code, rec.Body.String())
	}
}

func createOrdersTable(t *testing.T, h *dynamodb.Handler) {
	t.Helper()
	rec := httptest.NewRecorder()
	op := contracts.Operation{Name: "CreateTable", Protocol: contracts.JSONProtocol10, EndpointPrefix: "dynamodb"}
	body := []byte(`{
		"TableName":"Orders",
		"KeySchema":[
			{"AttributeName":"CustomerId","KeyType":"HASH"},
			{"AttributeName":"OrderId","KeyType":"RANGE"}
		],
		"AttributeDefinitions":[
			{"AttributeName":"CustomerId","AttributeType":"S"},
			{"AttributeName":"OrderId","AttributeType":"N"}
		]
	}`)
	if !h.ServeOperation(rec, op, body) || rec.Code != http.StatusOK {
		t.Fatalf("create orders table: status=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestHandler_queryHashOnly(t *testing.T) {
	t.Parallel()

	h := testHandler(t)
	createMusicTable(t, h)
	putItem(t, h, []byte(`{"TableName":"Music","Item":{"Artist":{"S":"A"},"Title":{"S":"One"}}}`))
	putItem(t, h, []byte(`{"TableName":"Music","Item":{"Artist":{"S":"B"},"Title":{"S":"Two"}}}`))

	rec := httptest.NewRecorder()
	op := contracts.Operation{Name: "Query", Protocol: contracts.JSONProtocol10, EndpointPrefix: "dynamodb"}
	body := []byte(`{
		"TableName":"Music",
		"KeyConditionExpression":"Artist = :a",
		"ExpressionAttributeValues":{":a":{"S":"A"}}
	}`)
	if !h.ServeOperation(rec, op, body) || rec.Code != http.StatusOK {
		t.Fatalf("query: status=%d body=%s", rec.Code, rec.Body.String())
	}

	var out map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode: %v", err)
	}
	items, ok := out["Items"].([]any)
	if !ok || len(items) != 1 {
		t.Fatalf("Items: got %v", out["Items"])
	}
	if out["Count"].(float64) != 1 {
		t.Fatalf("Count: got %v", out["Count"])
	}
}

func TestHandler_queryHashRangeSorted(t *testing.T) {
	t.Parallel()

	h := testHandler(t)
	createOrdersTable(t, h)
	putItem(t, h, []byte(`{"TableName":"Orders","Item":{"CustomerId":{"S":"c1"},"OrderId":{"N":"3"},"Status":{"S":"C"}}}`))
	putItem(t, h, []byte(`{"TableName":"Orders","Item":{"CustomerId":{"S":"c1"},"OrderId":{"N":"1"},"Status":{"S":"A"}}}`))
	putItem(t, h, []byte(`{"TableName":"Orders","Item":{"CustomerId":{"S":"c1"},"OrderId":{"N":"2"},"Status":{"S":"B"}}}`))
	putItem(t, h, []byte(`{"TableName":"Orders","Item":{"CustomerId":{"S":"c2"},"OrderId":{"N":"1"},"Status":{"S":"X"}}}`))

	rec := httptest.NewRecorder()
	op := contracts.Operation{Name: "Query", Protocol: contracts.JSONProtocol10}
	body := []byte(`{
		"TableName":"Orders",
		"KeyConditionExpression":"CustomerId = :c",
		"ExpressionAttributeValues":{":c":{"S":"c1"}}
	}`)
	h.ServeOperation(rec, op, body)
	if rec.Code != http.StatusOK {
		t.Fatalf("query: %d body=%s", rec.Code, rec.Body.String())
	}

	var out map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode: %v", err)
	}
	items := out["Items"].([]any)
	if len(items) != 3 {
		t.Fatalf("expected 3 items, got %d", len(items))
	}
	first := items[0].(map[string]any)
	orderID := first["OrderId"].(map[string]any)
	if orderID["N"] != "1" {
		t.Fatalf("expected ascending sort, first OrderId=%v", orderID)
	}
}

func TestHandler_queryFilterExpression(t *testing.T) {
	t.Parallel()

	h := testHandler(t)
	createOrdersTable(t, h)
	putItem(t, h, []byte(`{"TableName":"Orders","Item":{"CustomerId":{"S":"c1"},"OrderId":{"N":"1"},"Year":{"N":"2020"}}}`))
	putItem(t, h, []byte(`{"TableName":"Orders","Item":{"CustomerId":{"S":"c1"},"OrderId":{"N":"2"},"Year":{"N":"2019"}}}`))

	rec := httptest.NewRecorder()
	op := contracts.Operation{Name: "Query", Protocol: contracts.JSONProtocol10}
	body := []byte(`{
		"TableName":"Orders",
		"KeyConditionExpression":"CustomerId = :c",
		"FilterExpression":"Year = :y",
		"ExpressionAttributeValues":{":c":{"S":"c1"},":y":{"N":"2020"}}
	}`)
	h.ServeOperation(rec, op, body)
	if rec.Code != http.StatusOK {
		t.Fatalf("query: %d body=%s", rec.Code, rec.Body.String())
	}

	var out map[string]any
	json.Unmarshal(rec.Body.Bytes(), &out)
	if out["Count"].(float64) != 1 {
		t.Fatalf("Count: got %v", out["Count"])
	}
	if out["ScannedCount"].(float64) != 2 {
		t.Fatalf("ScannedCount: got %v", out["ScannedCount"])
	}
}

func TestHandler_queryPagination(t *testing.T) {
	t.Parallel()

	h := testHandler(t)
	createOrdersTable(t, h)
	putItem(t, h, []byte(`{"TableName":"Orders","Item":{"CustomerId":{"S":"c1"},"OrderId":{"N":"1"}}}`))
	putItem(t, h, []byte(`{"TableName":"Orders","Item":{"CustomerId":{"S":"c1"},"OrderId":{"N":"2"}}}`))

	page1Rec := httptest.NewRecorder()
	op := contracts.Operation{Name: "Query", Protocol: contracts.JSONProtocol10}
	page1Body := []byte(`{
		"TableName":"Orders",
		"KeyConditionExpression":"CustomerId = :c",
		"ExpressionAttributeValues":{":c":{"S":"c1"}},
		"Limit":1
	}`)
	h.ServeOperation(page1Rec, op, page1Body)
	if page1Rec.Code != http.StatusOK {
		t.Fatalf("page1: %d body=%s", page1Rec.Code, page1Rec.Body.String())
	}
	var page1 map[string]any
	json.Unmarshal(page1Rec.Body.Bytes(), &page1)
	items1 := page1["Items"].([]any)
	if len(items1) != 1 {
		t.Fatalf("page1 items: got %d", len(items1))
	}
	lek, ok := page1["LastEvaluatedKey"].(map[string]any)
	if !ok {
		t.Fatalf("expected LastEvaluatedKey on page1: %v", page1)
	}

	page2Body, _ := json.Marshal(map[string]any{
		"TableName":                 "Orders",
		"KeyConditionExpression":    "CustomerId = :c",
		"ExpressionAttributeValues": map[string]any{":c": map[string]string{"S": "c1"}},
		"Limit":                     10,
		"ExclusiveStartKey":         lek,
	})
	page2Rec := httptest.NewRecorder()
	h.ServeOperation(page2Rec, op, page2Body)
	if page2Rec.Code != http.StatusOK {
		t.Fatalf("page2: %d body=%s", page2Rec.Code, page2Rec.Body.String())
	}
	var page2 map[string]any
	json.Unmarshal(page2Rec.Body.Bytes(), &page2)
	items2 := page2["Items"].([]any)
	if len(items2) != 1 {
		t.Fatalf("page2 items: got %d want 1", len(items2))
	}
	if _, ok := page2["LastEvaluatedKey"]; ok {
		t.Fatalf("expected no LastEvaluatedKey on final page")
	}
}

func TestHandler_queryMissingKeyCondition(t *testing.T) {
	t.Parallel()

	h := testHandler(t)
	createMusicTable(t, h)

	rec := httptest.NewRecorder()
	op := contracts.Operation{Name: "Query", Protocol: contracts.JSONProtocol10}
	h.ServeOperation(rec, op, []byte(`{"TableName":"Music"}`))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status: got %d", rec.Code)
	}
	if got := rec.Header().Get("x-amzn-errortype"); got != "ValidationException" {
		t.Fatalf("errortype: got %q", got)
	}
}

func TestHandler_queryUnknownIndex(t *testing.T) {
	t.Parallel()

	h := testHandler(t)
	createMusicTable(t, h)

	rec := httptest.NewRecorder()
	op := contracts.Operation{Name: "Query", Protocol: contracts.JSONProtocol10}
	body := []byte(`{
		"TableName":"Music",
		"IndexName":"GSI1",
		"KeyConditionExpression":"Artist = :a",
		"ExpressionAttributeValues":{":a":{"S":"A"}}
	}`)
	h.ServeOperation(rec, op, body)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status: got %d", rec.Code)
	}
	if got := rec.Header().Get("x-amzn-errortype"); got != "ValidationException" {
		t.Fatalf("errortype: got %q", got)
	}
}

func createUsersTableWithGSI(t *testing.T, h *dynamodb.Handler) {
	t.Helper()
	rec := httptest.NewRecorder()
	op := contracts.Operation{Name: "CreateTable", Protocol: contracts.JSONProtocol10, EndpointPrefix: "dynamodb"}
	body := []byte(`{
		"TableName":"Users",
		"KeySchema":[{"AttributeName":"cognito_sub","KeyType":"HASH"}],
		"AttributeDefinitions":[
			{"AttributeName":"cognito_sub","AttributeType":"S"},
			{"AttributeName":"groupId","AttributeType":"S"}
		],
		"GlobalSecondaryIndexes":[{
			"IndexName":"groupId-cognito_sub-index",
			"KeySchema":[
				{"AttributeName":"groupId","KeyType":"HASH"},
				{"AttributeName":"cognito_sub","KeyType":"RANGE"}
			],
			"Projection":{"ProjectionType":"ALL"}
		}]
	}`)
	if !h.ServeOperation(rec, op, body) || rec.Code != http.StatusOK {
		t.Fatalf("create users table: status=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestHandler_queryGSIHashRange(t *testing.T) {
	t.Parallel()

	h := testHandler(t)
	createUsersTableWithGSI(t, h)
	putItem(t, h, []byte(`{"TableName":"Users","Item":{"cognito_sub":{"S":"aaa"},"groupId":{"S":"grp-1"},"email":{"S":"a@example.com"}}}`))
	putItem(t, h, []byte(`{"TableName":"Users","Item":{"cognito_sub":{"S":"bbb"},"groupId":{"S":"grp-1"},"email":{"S":"b@example.com"}}}`))
	putItem(t, h, []byte(`{"TableName":"Users","Item":{"cognito_sub":{"S":"ccc"},"groupId":{"S":"grp-2"},"email":{"S":"c@example.com"}}}`))

	rec := httptest.NewRecorder()
	op := contracts.Operation{Name: "Query", Protocol: contracts.JSONProtocol10}
	body := []byte(`{
		"TableName":"Users",
		"IndexName":"groupId-cognito_sub-index",
		"KeyConditionExpression":"groupId = :p",
		"ExpressionAttributeValues":{":p":{"S":"grp-1"}}
	}`)
	h.ServeOperation(rec, op, body)
	if rec.Code != http.StatusOK {
		t.Fatalf("query: %d body=%s", rec.Code, rec.Body.String())
	}

	var out map[string]any
	json.Unmarshal(rec.Body.Bytes(), &out)
	items := out["Items"].([]any)
	if len(items) != 2 {
		t.Fatalf("expected 2 items, got %d", len(items))
	}
	first := items[0].(map[string]any)
	sub := first["cognito_sub"].(map[string]any)
	if sub["S"] != "aaa" {
		t.Fatalf("expected ascending cognito_sub, got %v", sub)
	}
}

func TestHandler_queryGSISparseIndex(t *testing.T) {
	t.Parallel()

	h := testHandler(t)
	createUsersTableWithGSI(t, h)
	putItem(t, h, []byte(`{"TableName":"Users","Item":{"cognito_sub":{"S":"aaa"},"groupId":{"S":"grp-1"}}}`))
	putItem(t, h, []byte(`{"TableName":"Users","Item":{"cognito_sub":{"S":"bbb"}}}`))

	rec := httptest.NewRecorder()
	op := contracts.Operation{Name: "Query", Protocol: contracts.JSONProtocol10}
	body := []byte(`{
		"TableName":"Users",
		"IndexName":"groupId-cognito_sub-index",
		"KeyConditionExpression":"groupId = :p",
		"ExpressionAttributeValues":{":p":{"S":"grp-1"}}
	}`)
	h.ServeOperation(rec, op, body)
	if rec.Code != http.StatusOK {
		t.Fatalf("query: %d body=%s", rec.Code, rec.Body.String())
	}

	var out map[string]any
	json.Unmarshal(rec.Body.Bytes(), &out)
	if out["Count"].(float64) != 1 {
		t.Fatalf("Count: got %v", out["Count"])
	}
}

func TestHandler_scanGSI(t *testing.T) {
	t.Parallel()

	h := testHandler(t)
	createUsersTableWithGSI(t, h)
	putItem(t, h, []byte(`{"TableName":"Users","Item":{"cognito_sub":{"S":"aaa"},"groupId":{"S":"grp-1"}}}`))
	putItem(t, h, []byte(`{"TableName":"Users","Item":{"cognito_sub":{"S":"bbb"}}}`))
	putItem(t, h, []byte(`{"TableName":"Users","Item":{"cognito_sub":{"S":"ccc"},"groupId":{"S":"grp-2"}}}`))

	rec := httptest.NewRecorder()
	op := contracts.Operation{Name: "Scan", Protocol: contracts.JSONProtocol10}
	body := []byte(`{
		"TableName":"Users",
		"IndexName":"groupId-cognito_sub-index"
	}`)
	h.ServeOperation(rec, op, body)
	if rec.Code != http.StatusOK {
		t.Fatalf("scan gsi: %d body=%s", rec.Code, rec.Body.String())
	}

	var out map[string]any
	json.Unmarshal(rec.Body.Bytes(), &out)
	items := out["Items"].([]any)
	if len(items) != 2 {
		t.Fatalf("expected 2 items in gsi scan, got %d", len(items))
	}
}

func TestHandler_queryGSIFilterExpression(t *testing.T) {
	t.Parallel()

	h := testHandler(t)
	createUsersTableWithGSI(t, h)
	putItem(t, h, []byte(`{"TableName":"Users","Item":{"cognito_sub":{"S":"aaa"},"groupId":{"S":"grp-1"},"tier":{"S":"gold"}}}`))
	putItem(t, h, []byte(`{"TableName":"Users","Item":{"cognito_sub":{"S":"bbb"},"groupId":{"S":"grp-1"},"tier":{"S":"silver"}}}`))

	rec := httptest.NewRecorder()
	op := contracts.Operation{Name: "Query", Protocol: contracts.JSONProtocol10}
	body := []byte(`{
		"TableName":"Users",
		"IndexName":"groupId-cognito_sub-index",
		"KeyConditionExpression":"groupId = :p",
		"FilterExpression":"tier = :t",
		"ExpressionAttributeValues":{":p":{"S":"grp-1"},":t":{"S":"gold"}}
	}`)
	h.ServeOperation(rec, op, body)
	if rec.Code != http.StatusOK {
		t.Fatalf("query: %d body=%s", rec.Code, rec.Body.String())
	}

	var out map[string]any
	json.Unmarshal(rec.Body.Bytes(), &out)
	if out["Count"].(float64) != 1 {
		t.Fatalf("Count: got %v", out["Count"])
	}
}

func createOrdersTableWithLSI(t *testing.T, h *dynamodb.Handler) {
	t.Helper()
	rec := httptest.NewRecorder()
	op := contracts.Operation{Name: "CreateTable", Protocol: contracts.JSONProtocol10, EndpointPrefix: "dynamodb"}
	body := []byte(`{
		"TableName":"OrdersLSI",
		"KeySchema":[
			{"AttributeName":"CustomerId","KeyType":"HASH"},
			{"AttributeName":"OrderId","KeyType":"RANGE"}
		],
		"AttributeDefinitions":[
			{"AttributeName":"CustomerId","AttributeType":"S"},
			{"AttributeName":"OrderId","AttributeType":"N"},
			{"AttributeName":"Status","AttributeType":"S"}
		],
		"LocalSecondaryIndexes":[{
			"IndexName":"CustomerId-Status-index",
			"KeySchema":[
				{"AttributeName":"CustomerId","KeyType":"HASH"},
				{"AttributeName":"Status","KeyType":"RANGE"}
			],
			"Projection":{"ProjectionType":"ALL"}
		}]
	}`)
	if !h.ServeOperation(rec, op, body) || rec.Code != http.StatusOK {
		t.Fatalf("create orders lsi table: status=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestHandler_queryLSI(t *testing.T) {
	t.Parallel()

	h := testHandler(t)
	createOrdersTableWithLSI(t, h)
	putItem(t, h, []byte(`{"TableName":"OrdersLSI","Item":{"CustomerId":{"S":"c1"},"OrderId":{"N":"3"},"Status":{"S":"C"}}}`))
	putItem(t, h, []byte(`{"TableName":"OrdersLSI","Item":{"CustomerId":{"S":"c1"},"OrderId":{"N":"1"},"Status":{"S":"A"}}}`))
	putItem(t, h, []byte(`{"TableName":"OrdersLSI","Item":{"CustomerId":{"S":"c1"},"OrderId":{"N":"2"},"Status":{"S":"B"}}}`))
	putItem(t, h, []byte(`{"TableName":"OrdersLSI","Item":{"CustomerId":{"S":"c2"},"OrderId":{"N":"1"},"Status":{"S":"A"}}}`))

	rec := httptest.NewRecorder()
	op := contracts.Operation{Name: "Query", Protocol: contracts.JSONProtocol10}
	body := []byte(`{
		"TableName":"OrdersLSI",
		"IndexName":"CustomerId-Status-index",
		"KeyConditionExpression":"CustomerId = :c",
		"ExpressionAttributeValues":{":c":{"S":"c1"}}
	}`)
	h.ServeOperation(rec, op, body)
	if rec.Code != http.StatusOK {
		t.Fatalf("query: %d body=%s", rec.Code, rec.Body.String())
	}

	var out map[string]any
	json.Unmarshal(rec.Body.Bytes(), &out)
	items := out["Items"].([]any)
	if len(items) != 3 {
		t.Fatalf("expected 3 items, got %d", len(items))
	}
	first := items[0].(map[string]any)
	status := first["Status"].(map[string]any)
	if status["S"] != "A" {
		t.Fatalf("expected ascending Status, got %v", status)
	}
}

func TestHandler_queryGSIPagination(t *testing.T) {
	t.Parallel()

	h := testHandler(t)
	createUsersTableWithGSI(t, h)
	putItem(t, h, []byte(`{"TableName":"Users","Item":{"cognito_sub":{"S":"aaa"},"groupId":{"S":"grp-1"}}}`))
	putItem(t, h, []byte(`{"TableName":"Users","Item":{"cognito_sub":{"S":"bbb"},"groupId":{"S":"grp-1"}}}`))

	page1Rec := httptest.NewRecorder()
	op := contracts.Operation{Name: "Query", Protocol: contracts.JSONProtocol10}
	page1Body := []byte(`{
		"TableName":"Users",
		"IndexName":"groupId-cognito_sub-index",
		"KeyConditionExpression":"groupId = :p",
		"ExpressionAttributeValues":{":p":{"S":"grp-1"}},
		"Limit":1
	}`)
	h.ServeOperation(page1Rec, op, page1Body)
	if page1Rec.Code != http.StatusOK {
		t.Fatalf("page1: %d body=%s", page1Rec.Code, page1Rec.Body.String())
	}
	var page1 map[string]any
	json.Unmarshal(page1Rec.Body.Bytes(), &page1)
	lek, ok := page1["LastEvaluatedKey"].(map[string]any)
	if !ok {
		t.Fatalf("expected LastEvaluatedKey: %v", page1)
	}

	page2Body, _ := json.Marshal(map[string]any{
		"TableName":                 "Users",
		"IndexName":                 "groupId-cognito_sub-index",
		"KeyConditionExpression":    "groupId = :p",
		"ExpressionAttributeValues": map[string]any{":p": map[string]string{"S": "grp-1"}},
		"Limit":                     10,
		"ExclusiveStartKey":         lek,
	})
	page2Rec := httptest.NewRecorder()
	h.ServeOperation(page2Rec, op, page2Body)
	if page2Rec.Code != http.StatusOK {
		t.Fatalf("page2: %d body=%s", page2Rec.Code, page2Rec.Body.String())
	}
	var page2 map[string]any
	json.Unmarshal(page2Rec.Body.Bytes(), &page2)
	items2 := page2["Items"].([]any)
	if len(items2) != 1 {
		t.Fatalf("page2 items: got %d want 1", len(items2))
	}
}

func TestHandler_scanAllItems(t *testing.T) {
	t.Parallel()

	h := testHandler(t)
	createMusicTable(t, h)
	putItem(t, h, []byte(`{"TableName":"Music","Item":{"Artist":{"S":"A"}}}`))
	putItem(t, h, []byte(`{"TableName":"Music","Item":{"Artist":{"S":"B"}}}`))

	rec := httptest.NewRecorder()
	op := contracts.Operation{Name: "Scan", Protocol: contracts.JSONProtocol10}
	h.ServeOperation(rec, op, []byte(`{"TableName":"Music"}`))
	if rec.Code != http.StatusOK {
		t.Fatalf("scan: %d body=%s", rec.Code, rec.Body.String())
	}

	var out map[string]any
	json.Unmarshal(rec.Body.Bytes(), &out)
	items, ok := out["Items"].([]any)
	if !ok {
		t.Fatalf("missing Items array: %v", out)
	}
	if len(items) != 2 {
		t.Fatalf("expected 2 items, got %d", len(items))
	}
}

func TestHandler_scanEmptyTable(t *testing.T) {
	t.Parallel()

	h := testHandler(t)
	createMusicTable(t, h)

	rec := httptest.NewRecorder()
	op := contracts.Operation{Name: "Scan", Protocol: contracts.JSONProtocol10}
	h.ServeOperation(rec, op, []byte(`{"TableName":"Music"}`))

	var out map[string]any
	json.Unmarshal(rec.Body.Bytes(), &out)
	items, ok := out["Items"].([]any)
	if !ok || len(items) != 0 {
		t.Fatalf("expected empty Items, got %v", out["Items"])
	}
}

func TestHandler_queryUnknownTable(t *testing.T) {
	t.Parallel()

	h := testHandler(t)
	rec := httptest.NewRecorder()
	op := contracts.Operation{Name: "Query", Protocol: contracts.JSONProtocol10}
	body := []byte(`{
		"TableName":"Missing",
		"KeyConditionExpression":"Id = :v",
		"ExpressionAttributeValues":{":v":{"S":"1"}}
	}`)
	h.ServeOperation(rec, op, body)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status: got %d", rec.Code)
	}
	if got := rec.Header().Get("x-amzn-errortype"); got != "ResourceNotFoundException" {
		t.Fatalf("errortype: got %q", got)
	}
}

func TestHandler_scanUnknownTable(t *testing.T) {
	t.Parallel()

	h := testHandler(t)
	rec := httptest.NewRecorder()
	op := contracts.Operation{Name: "Scan", Protocol: contracts.JSONProtocol10}
	h.ServeOperation(rec, op, []byte(`{"TableName":"Missing"}`))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status: got %d", rec.Code)
	}
	if got := rec.Header().Get("x-amzn-errortype"); got != "ResourceNotFoundException" {
		t.Fatalf("errortype: got %q", got)
	}
}

func TestHandler_queryEmptyResult(t *testing.T) {
	t.Parallel()

	h := testHandler(t)
	createMusicTable(t, h)
	putItem(t, h, []byte(`{"TableName":"Music","Item":{"Artist":{"S":"A"}}}`))

	rec := httptest.NewRecorder()
	op := contracts.Operation{Name: "Query", Protocol: contracts.JSONProtocol10}
	body := []byte(`{
		"TableName":"Music",
		"KeyConditionExpression":"Artist = :a",
		"ExpressionAttributeValues":{":a":{"S":"Nobody"}}
	}`)
	h.ServeOperation(rec, op, body)
	if rec.Code != http.StatusOK {
		t.Fatalf("query: %d body=%s", rec.Code, rec.Body.String())
	}

	var out map[string]any
	json.Unmarshal(rec.Body.Bytes(), &out)
	items, ok := out["Items"].([]any)
	if !ok || len(items) != 0 {
		t.Fatalf("expected empty Items, got %v", out["Items"])
	}
	if out["Count"].(float64) != 0 {
		t.Fatalf("Count: got %v", out["Count"])
	}
}

func TestHandler_queryScanIndexForwardDescending(t *testing.T) {
	t.Parallel()

	h := testHandler(t)
	createOrdersTable(t, h)
	putItem(t, h, []byte(`{"TableName":"Orders","Item":{"CustomerId":{"S":"c1"},"OrderId":{"N":"1"}}}`))
	putItem(t, h, []byte(`{"TableName":"Orders","Item":{"CustomerId":{"S":"c1"},"OrderId":{"N":"3"}}}`))

	rec := httptest.NewRecorder()
	op := contracts.Operation{Name: "Query", Protocol: contracts.JSONProtocol10}
	body := []byte(`{
		"TableName":"Orders",
		"KeyConditionExpression":"CustomerId = :c",
		"ExpressionAttributeValues":{":c":{"S":"c1"}},
		"ScanIndexForward":false
	}`)
	h.ServeOperation(rec, op, body)
	if rec.Code != http.StatusOK {
		t.Fatalf("query: %d body=%s", rec.Code, rec.Body.String())
	}

	var out map[string]any
	json.Unmarshal(rec.Body.Bytes(), &out)
	items := out["Items"].([]any)
	first := items[0].(map[string]any)
	if first["OrderId"].(map[string]any)["N"] != "3" {
		t.Fatalf("expected descending sort, got %v", first["OrderId"])
	}
}

func TestHandler_scanFilterExpression(t *testing.T) {
	t.Parallel()

	h := testHandler(t)
	createMusicTable(t, h)
	putItem(t, h, []byte(`{"TableName":"Music","Item":{"Artist":{"S":"A"},"Genre":{"S":"Rock"}}}`))
	putItem(t, h, []byte(`{"TableName":"Music","Item":{"Artist":{"S":"B"},"Genre":{"S":"Jazz"}}}`))

	rec := httptest.NewRecorder()
	op := contracts.Operation{Name: "Scan", Protocol: contracts.JSONProtocol10}
	body := []byte(`{
		"TableName":"Music",
		"FilterExpression":"Genre = :g",
		"ExpressionAttributeValues":{":g":{"S":"Rock"}}
	}`)
	h.ServeOperation(rec, op, body)
	if rec.Code != http.StatusOK {
		t.Fatalf("scan: %d body=%s", rec.Code, rec.Body.String())
	}

	var out map[string]any
	json.Unmarshal(rec.Body.Bytes(), &out)
	if out["Count"].(float64) != 1 {
		t.Fatalf("Count: got %v", out["Count"])
	}
	if out["ScannedCount"].(float64) != 2 {
		t.Fatalf("ScannedCount: got %v", out["ScannedCount"])
	}
}

func TestHandler_scanFilterExpression_functions(t *testing.T) {
	t.Parallel()

	h := testHandler(t)
	createMusicTable(t, h)
	putItem(t, h, []byte(`{"TableName":"Music","Item":{"Artist":{"S":"A"},"Title":{"S":"hello-active"}}}`))
	putItem(t, h, []byte(`{"TableName":"Music","Item":{"Artist":{"S":"B"},"Title":{"S":"nope"}}}`))

	rec := httptest.NewRecorder()
	op := contracts.Operation{Name: "Scan", Protocol: contracts.JSONProtocol10}
	body := []byte(`{
		"TableName":"Music",
		"FilterExpression":"contains(Title, :sub) AND attribute_exists(Title)",
		"ExpressionAttributeValues":{":sub":{"S":"active"}}
	}`)
	h.ServeOperation(rec, op, body)
	if rec.Code != http.StatusOK {
		t.Fatalf("scan: %d body=%s", rec.Code, rec.Body.String())
	}

	var out map[string]any
	json.Unmarshal(rec.Body.Bytes(), &out)
	if out["Count"].(float64) != 1 {
		t.Fatalf("Count: got %v", out["Count"])
	}
}

func TestHandler_scanPagination(t *testing.T) {
	t.Parallel()

	h := testHandler(t)
	createMusicTable(t, h)
	putItem(t, h, []byte(`{"TableName":"Music","Item":{"Artist":{"S":"A"}}}`))
	putItem(t, h, []byte(`{"TableName":"Music","Item":{"Artist":{"S":"B"}}}`))

	page1Rec := httptest.NewRecorder()
	op := contracts.Operation{Name: "Scan", Protocol: contracts.JSONProtocol10}
	h.ServeOperation(page1Rec, op, []byte(`{"TableName":"Music","Limit":1}`))
	if page1Rec.Code != http.StatusOK {
		t.Fatalf("page1: %d", page1Rec.Code)
	}
	var page1 map[string]any
	json.Unmarshal(page1Rec.Body.Bytes(), &page1)
	lek, ok := page1["LastEvaluatedKey"].(map[string]any)
	if !ok {
		t.Fatalf("expected LastEvaluatedKey: %v", page1)
	}

	page2Body, _ := json.Marshal(map[string]any{
		"TableName":         "Music",
		"Limit":             10,
		"ExclusiveStartKey": lek,
	})
	page2Rec := httptest.NewRecorder()
	h.ServeOperation(page2Rec, op, page2Body)
	if page2Rec.Code != http.StatusOK {
		t.Fatalf("page2: %d body=%s", page2Rec.Code, page2Rec.Body.String())
	}
	var page2 map[string]any
	json.Unmarshal(page2Rec.Body.Bytes(), &page2)
	if len(page2["Items"].([]any)) != 1 {
		t.Fatalf("page2 items: got %v", page2["Items"])
	}
}

func TestHandler_scanOneMegabytePagination(t *testing.T) {
	t.Parallel()

	h := testHandler(t)
	rec := httptest.NewRecorder()
	createOp := contracts.Operation{Name: "CreateTable", Protocol: contracts.JSONProtocol10}
	createBody := []byte(`{
		"TableName":"LargeItems",
		"KeySchema":[{"AttributeName":"Id","KeyType":"HASH"}],
		"AttributeDefinitions":[{"AttributeName":"Id","AttributeType":"S"}]
	}`)
	if !h.ServeOperation(rec, createOp, createBody) || rec.Code != http.StatusOK {
		t.Fatalf("create: %d", rec.Code)
	}

	blob := strings.Repeat("a", 550<<10)
	putOp := contracts.Operation{Name: "PutItem", Protocol: contracts.JSONProtocol10}
	for _, id := range []string{"1", "2"} {
		putBody, _ := json.Marshal(map[string]any{
			"TableName": "LargeItems",
			"Item": map[string]any{
				"Id":   map[string]string{"S": id},
				"Data": map[string]string{"S": blob},
			},
		})
		putRec := httptest.NewRecorder()
		if !h.ServeOperation(putRec, putOp, putBody) || putRec.Code != http.StatusOK {
			t.Fatalf("put %s: %d", id, putRec.Code)
		}
	}

	scanOp := contracts.Operation{Name: "Scan", Protocol: contracts.JSONProtocol10}
	page1Rec := httptest.NewRecorder()
	if !h.ServeOperation(page1Rec, scanOp, []byte(`{"TableName":"LargeItems","Limit":100}`)) || page1Rec.Code != http.StatusOK {
		t.Fatalf("page1: %d body=%s", page1Rec.Code, page1Rec.Body.String())
	}
	var page1 map[string]any
	json.Unmarshal(page1Rec.Body.Bytes(), &page1)
	if len(page1["Items"].([]any)) != 1 {
		t.Fatalf("page1 items: got %d", len(page1["Items"].([]any)))
	}
	lek, ok := page1["LastEvaluatedKey"].(map[string]any)
	if !ok {
		t.Fatal("expected LastEvaluatedKey on 1 MB page")
	}

	page2Body, _ := json.Marshal(map[string]any{
		"TableName":         "LargeItems",
		"Limit":             100,
		"ExclusiveStartKey": lek,
	})
	page2Rec := httptest.NewRecorder()
	if !h.ServeOperation(page2Rec, scanOp, page2Body) || page2Rec.Code != http.StatusOK {
		t.Fatalf("page2: %d", page2Rec.Code)
	}
	var page2 map[string]any
	json.Unmarshal(page2Rec.Body.Bytes(), &page2)
	if len(page2["Items"].([]any)) != 1 {
		t.Fatalf("page2 items: got %d", len(page2["Items"].([]any)))
	}
	if _, ok := page2["LastEvaluatedKey"]; ok {
		t.Fatal("expected no LastEvaluatedKey on final page")
	}
}

func TestHandler_scanParallelSegments(t *testing.T) {
	t.Parallel()

	h := testHandler(t)
	rec := httptest.NewRecorder()
	createOp := contracts.Operation{Name: "CreateTable", Protocol: contracts.JSONProtocol10}
	createBody := []byte(`{
		"TableName":"ParallelScan",
		"KeySchema":[{"AttributeName":"Id","KeyType":"HASH"}],
		"AttributeDefinitions":[{"AttributeName":"Id","AttributeType":"S"}]
	}`)
	if !h.ServeOperation(rec, createOp, createBody) || rec.Code != http.StatusOK {
		t.Fatalf("create: %d", rec.Code)
	}

	putOp := contracts.Operation{Name: "PutItem", Protocol: contracts.JSONProtocol10}
	for _, id := range []string{"1", "2", "3", "4"} {
		putBody := []byte(`{"TableName":"ParallelScan","Item":{"Id":{"S":"` + id + `"}}}`)
		putRec := httptest.NewRecorder()
		if !h.ServeOperation(putRec, putOp, putBody) || putRec.Code != http.StatusOK {
			t.Fatalf("put %s: %d", id, putRec.Code)
		}
	}

	scanOp := contracts.Operation{Name: "Scan", Protocol: contracts.JSONProtocol10}
	seen := map[string]struct{}{}
	for seg := 0; seg < 2; seg++ {
		body := []byte(`{"TableName":"ParallelScan","Segment":` + fmt.Sprintf("%d", seg) + `,"TotalSegments":2}`)
		scanRec := httptest.NewRecorder()
		if !h.ServeOperation(scanRec, scanOp, body) || scanRec.Code != http.StatusOK {
			t.Fatalf("scan seg %d: %d body=%s", seg, scanRec.Code, scanRec.Body.String())
		}
		var out map[string]any
		json.Unmarshal(scanRec.Body.Bytes(), &out)
		for _, raw := range out["Items"].([]any) {
			item := raw.(map[string]any)
			id := item["Id"].(map[string]any)["S"].(string)
			if _, ok := seen[id]; ok {
				t.Fatalf("duplicate id %q across segments", id)
			}
			seen[id] = struct{}{}
		}
	}
	if len(seen) != 4 {
		t.Fatalf("union cover: got %d items", len(seen))
	}

	badRec := httptest.NewRecorder()
	h.ServeOperation(badRec, scanOp, []byte(`{"TableName":"ParallelScan","Segment":2,"TotalSegments":2}`))
	if badRec.Code != http.StatusBadRequest {
		t.Fatalf("invalid segment: status=%d", badRec.Code)
	}
}

func createMusicHashRangeTable(t *testing.T, h *dynamodb.Handler) {
	t.Helper()
	rec := httptest.NewRecorder()
	op := contracts.Operation{Name: "CreateTable", Protocol: contracts.JSONProtocol10}
	body := []byte(`{
		"TableName":"Music",
		"KeySchema":[
			{"AttributeName":"Artist","KeyType":"HASH"},
			{"AttributeName":"SongTitle","KeyType":"RANGE"}
		],
		"AttributeDefinitions":[
			{"AttributeName":"Artist","AttributeType":"S"},
			{"AttributeName":"SongTitle","AttributeType":"S"}
		]
	}`)
	if !h.ServeOperation(rec, op, body) || rec.Code != http.StatusOK {
		t.Fatalf("create table: %d body=%s", rec.Code, rec.Body.String())
	}
}

func TestHandler_updateItemSmithyExample(t *testing.T) {
	t.Parallel()

	h := testHandler(t)
	createMusicHashRangeTable(t, h)
	putItem(t, h, []byte(`{
		"TableName":"Music",
		"Item":{
			"Artist":{"S":"Acme Band"},
			"SongTitle":{"S":"Happy Day"},
			"AlbumTitle":{"S":"Songs About Life"}
		}
	}`))

	rec := httptest.NewRecorder()
	op := contracts.Operation{Name: "UpdateItem", Protocol: contracts.JSONProtocol10}
	body := []byte(`{
		"TableName":"Music",
		"Key":{"Artist":{"S":"Acme Band"},"SongTitle":{"S":"Happy Day"}},
		"UpdateExpression":"SET #Y = :y, #AT = :t",
		"ExpressionAttributeNames":{"#Y":"Year","#AT":"AlbumTitle"},
		"ExpressionAttributeValues":{":y":{"N":"2015"},":t":{"S":"Louder Than Ever"}},
		"ReturnValues":"ALL_NEW"
	}`)
	if !h.ServeOperation(rec, op, body) || rec.Code != http.StatusOK {
		t.Fatalf("update: status=%d body=%s", rec.Code, rec.Body.String())
	}

	var out map[string]any
	json.Unmarshal(rec.Body.Bytes(), &out)
	attrs, ok := out["Attributes"].(map[string]any)
	if !ok {
		t.Fatalf("Attributes: %v", out)
	}
	year := attrs["Year"].(map[string]any)
	if year["N"] != "2015" {
		t.Fatalf("Year: %v", year)
	}
	album := attrs["AlbumTitle"].(map[string]any)
	if album["S"] != "Louder Than Ever" {
		t.Fatalf("AlbumTitle: %v", album)
	}
}

func TestHandler_updateItemUpsert(t *testing.T) {
	t.Parallel()

	h := testHandler(t)
	createMusicTable(t, h)

	rec := httptest.NewRecorder()
	op := contracts.Operation{Name: "UpdateItem", Protocol: contracts.JSONProtocol10}
	body := []byte(`{
		"TableName":"Music",
		"Key":{"Artist":{"S":"New"}},
		"UpdateExpression":"SET Title = :t",
		"ExpressionAttributeValues":{":t":{"S":"Created"}}
	}`)
	h.ServeOperation(rec, op, body)
	if rec.Code != http.StatusOK {
		t.Fatalf("upsert: %d body=%s", rec.Code, rec.Body.String())
	}

	getRec := httptest.NewRecorder()
	getOp := contracts.Operation{Name: "GetItem", Protocol: contracts.JSONProtocol10}
	h.ServeOperation(getRec, getOp, []byte(`{"TableName":"Music","Key":{"Artist":{"S":"New"}}}`))
	var getOut map[string]any
	json.Unmarshal(getRec.Body.Bytes(), &getOut)
	item := getOut["Item"].(map[string]any)
	title := item["Title"].(map[string]any)
	if title["S"] != "Created" {
		t.Fatalf("Title: %v", title)
	}
}

func TestHandler_updateItemConditionFailed(t *testing.T) {
	t.Parallel()

	h := testHandler(t)
	createMusicTable(t, h)

	rec := httptest.NewRecorder()
	op := contracts.Operation{Name: "UpdateItem", Protocol: contracts.JSONProtocol10}
	body := []byte(`{
		"TableName":"Music",
		"Key":{"Artist":{"S":"Missing"}},
		"UpdateExpression":"SET Title = :t",
		"ConditionExpression":"attribute_exists(Artist)",
		"ExpressionAttributeValues":{":t":{"S":"x"}}
	}`)
	h.ServeOperation(rec, op, body)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status: got %d", rec.Code)
	}
	if got := rec.Header().Get("x-amzn-errortype"); got != "ConditionalCheckFailedException" {
		t.Fatalf("errortype: got %q", got)
	}
}

func TestHandler_deleteItem(t *testing.T) {
	t.Parallel()

	h := testHandler(t)
	createMusicTable(t, h)
	putItem(t, h, []byte(`{"TableName":"Music","Item":{"Artist":{"S":"Gone"}}}`))

	delRec := httptest.NewRecorder()
	delOp := contracts.Operation{Name: "DeleteItem", Protocol: contracts.JSONProtocol10}
	h.ServeOperation(delRec, delOp, []byte(`{"TableName":"Music","Key":{"Artist":{"S":"Gone"}}}`))
	if delRec.Code != http.StatusOK {
		t.Fatalf("delete: %d", delRec.Code)
	}

	getRec := httptest.NewRecorder()
	getOp := contracts.Operation{Name: "GetItem", Protocol: contracts.JSONProtocol10}
	h.ServeOperation(getRec, getOp, []byte(`{"TableName":"Music","Key":{"Artist":{"S":"Gone"}}}`))
	var out map[string]any
	json.Unmarshal(getRec.Body.Bytes(), &out)
	if _, ok := out["Item"]; ok {
		t.Fatalf("expected item deleted")
	}
}

func TestHandler_deleteItemIdempotent(t *testing.T) {
	t.Parallel()

	h := testHandler(t)
	createMusicTable(t, h)

	rec := httptest.NewRecorder()
	op := contracts.Operation{Name: "DeleteItem", Protocol: contracts.JSONProtocol10}
	h.ServeOperation(rec, op, []byte(`{"TableName":"Music","Key":{"Artist":{"S":"Nobody"}}}`))
	if rec.Code != http.StatusOK {
		t.Fatalf("delete missing: %d body=%s", rec.Code, rec.Body.String())
	}
}

func TestHandler_deleteItemConditionFailed(t *testing.T) {
	t.Parallel()

	h := testHandler(t)
	createMusicTable(t, h)
	putItem(t, h, []byte(`{"TableName":"Music","Item":{"Artist":{"S":"A"},"Status":{"S":"open"}}}`))

	rec := httptest.NewRecorder()
	op := contracts.Operation{Name: "DeleteItem", Protocol: contracts.JSONProtocol10}
	body := []byte(`{
		"TableName":"Music",
		"Key":{"Artist":{"S":"A"}},
		"ConditionExpression":"#s = :closed",
		"ExpressionAttributeNames":{"#s":"Status"},
		"ExpressionAttributeValues":{":closed":{"S":"closed"}}
	}`)
	h.ServeOperation(rec, op, body)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status: got %d", rec.Code)
	}
	if got := rec.Header().Get("x-amzn-errortype"); got != "ConditionalCheckFailedException" {
		t.Fatalf("errortype: got %q", got)
	}
}

func TestHandler_updateItemUnknownTable(t *testing.T) {
	t.Parallel()

	h := testHandler(t)
	rec := httptest.NewRecorder()
	op := contracts.Operation{Name: "UpdateItem", Protocol: contracts.JSONProtocol10}
	body := []byte(`{
		"TableName":"Missing",
		"Key":{"Id":{"S":"1"}},
		"UpdateExpression":"SET Title = :t",
		"ExpressionAttributeValues":{":t":{"S":"x"}}
	}`)
	h.ServeOperation(rec, op, body)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status: got %d", rec.Code)
	}
	if got := rec.Header().Get("x-amzn-errortype"); got != "ResourceNotFoundException" {
		t.Fatalf("errortype: got %q", got)
	}
}

func TestHandler_updateItemAddNumber(t *testing.T) {
	t.Parallel()

	h := testHandler(t)
	createMusicTable(t, h)
	putItem(t, h, []byte(`{"TableName":"Music","Item":{"Artist":{"S":"A"},"Score":{"N":"10"}}}`))

	rec := httptest.NewRecorder()
	op := contracts.Operation{Name: "UpdateItem", Protocol: contracts.JSONProtocol10}
	body := []byte(`{
		"TableName":"Music",
		"Key":{"Artist":{"S":"A"}},
		"UpdateExpression":"ADD Score :n",
		"ExpressionAttributeValues":{":n":{"N":"5"}},
		"ReturnValues":"ALL_NEW"
	}`)
	if !h.ServeOperation(rec, op, body) || rec.Code != http.StatusOK {
		t.Fatalf("update: status=%d body=%s", rec.Code, rec.Body.String())
	}
	var out map[string]any
	json.Unmarshal(rec.Body.Bytes(), &out)
	score := out["Attributes"].(map[string]any)["Score"].(map[string]any)["N"].(string)
	if score != "15" {
		t.Fatalf("Score: got %q", score)
	}
}

func TestHandler_updateItemAddDeleteSet(t *testing.T) {
	t.Parallel()

	h := testHandler(t)
	createMusicTable(t, h)
	putItem(t, h, []byte(`{
		"TableName":"Music",
		"Item":{"Artist":{"S":"A"},"Tags":{"SS":["alpha","beta"]}}
	}`))

	rec := httptest.NewRecorder()
	op := contracts.Operation{Name: "UpdateItem", Protocol: contracts.JSONProtocol10}
	body := []byte(`{
		"TableName":"Music",
		"Key":{"Artist":{"S":"A"}},
		"UpdateExpression":"DELETE Tags :drop ADD Tags :add",
		"ExpressionAttributeValues":{
			":drop":{"SS":["alpha"]},
			":add":{"SS":["gamma"]}
		},
		"ReturnValues":"ALL_NEW"
	}`)
	if !h.ServeOperation(rec, op, body) || rec.Code != http.StatusOK {
		t.Fatalf("update: status=%d body=%s", rec.Code, rec.Body.String())
	}
	var out map[string]any
	json.Unmarshal(rec.Body.Bytes(), &out)
	tags := out["Attributes"].(map[string]any)["Tags"].(map[string]any)["SS"].([]any)
	if len(tags) != 2 {
		t.Fatalf("Tags len: got %d", len(tags))
	}
}

func TestHandler_updateItemRemoveAttribute(t *testing.T) {
	t.Parallel()

	h := testHandler(t)
	createMusicTable(t, h)
	putItem(t, h, []byte(`{
		"TableName":"Music",
		"Item":{"Artist":{"S":"A"},"Temp":{"S":"drop"},"Title":{"S":"keep"}}
	}`))

	rec := httptest.NewRecorder()
	op := contracts.Operation{Name: "UpdateItem", Protocol: contracts.JSONProtocol10}
	body := []byte(`{
		"TableName":"Music",
		"Key":{"Artist":{"S":"A"}},
		"UpdateExpression":"REMOVE Temp",
		"ReturnValues":"ALL_NEW"
	}`)
	h.ServeOperation(rec, op, body)
	if rec.Code != http.StatusOK {
		t.Fatalf("update: %d body=%s", rec.Code, rec.Body.String())
	}

	var out map[string]any
	json.Unmarshal(rec.Body.Bytes(), &out)
	attrs := out["Attributes"].(map[string]any)
	if _, ok := attrs["Temp"]; ok {
		t.Fatal("Temp should be removed")
	}
	if attrs["Title"].(map[string]any)["S"] != "keep" {
		t.Fatalf("Title: %v", attrs["Title"])
	}
}

func TestHandler_deleteItemReturnValuesAllOld(t *testing.T) {
	t.Parallel()

	h := testHandler(t)
	createMusicTable(t, h)
	putItem(t, h, []byte(`{"TableName":"Music","Item":{"Artist":{"S":"A"},"Title":{"S":"Before"}}}`))

	rec := httptest.NewRecorder()
	op := contracts.Operation{Name: "DeleteItem", Protocol: contracts.JSONProtocol10}
	body := []byte(`{
		"TableName":"Music",
		"Key":{"Artist":{"S":"A"}},
		"ReturnValues":"ALL_OLD"
	}`)
	h.ServeOperation(rec, op, body)
	if rec.Code != http.StatusOK {
		t.Fatalf("delete: %d body=%s", rec.Code, rec.Body.String())
	}

	var out map[string]any
	json.Unmarshal(rec.Body.Bytes(), &out)
	attrs := out["Attributes"].(map[string]any)
	if attrs["Title"].(map[string]any)["S"] != "Before" {
		t.Fatalf("Attributes: %v", attrs)
	}
}

func TestHandler_deleteTable_successWithItems(t *testing.T) {
	t.Parallel()

	h := testHandler(t)
	createMusicTable(t, h)
	putItem(t, h, []byte(`{"TableName":"Music","Item":{"Artist":{"S":"A"}}}`))
	putItem(t, h, []byte(`{"TableName":"Music","Item":{"Artist":{"S":"B"}}}`))

	rec := httptest.NewRecorder()
	op := contracts.Operation{Name: "DeleteTable", Protocol: contracts.JSONProtocol10, EndpointPrefix: "dynamodb"}
	if !h.ServeOperation(rec, op, []byte(`{"TableName":"Music"}`)) {
		t.Fatal("expected handled DeleteTable")
	}
	if rec.Code != http.StatusOK {
		t.Fatalf("delete status: got %d body=%s", rec.Code, rec.Body.String())
	}

	var deleteOut map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &deleteOut); err != nil {
		t.Fatalf("decode delete: %v", err)
	}
	desc, ok := deleteOut["TableDescription"].(map[string]any)
	if !ok || desc["TableName"] != "Music" {
		t.Fatalf("unexpected TableDescription: %v", deleteOut)
	}

	descRec := httptest.NewRecorder()
	descOp := contracts.Operation{Name: "DescribeTable", Protocol: contracts.JSONProtocol10, EndpointPrefix: "dynamodb"}
	h.ServeOperation(descRec, descOp, []byte(`{"TableName":"Music"}`))
	if descRec.Code != http.StatusBadRequest {
		t.Fatalf("describe after delete: got %d", descRec.Code)
	}
	if got := descRec.Header().Get("x-amzn-errortype"); got != "ResourceNotFoundException" {
		t.Fatalf("errortype: got %q", got)
	}

	putRec := httptest.NewRecorder()
	putOp := contracts.Operation{Name: "PutItem", Protocol: contracts.JSONProtocol10, EndpointPrefix: "dynamodb"}
	h.ServeOperation(putRec, putOp, []byte(`{"TableName":"Music","Item":{"Artist":{"S":"C"}}}`))
	if putRec.Code != http.StatusBadRequest {
		t.Fatalf("put after delete: got %d", putRec.Code)
	}
}

func TestHandler_deleteTable_notFound(t *testing.T) {
	t.Parallel()

	h := testHandler(t)
	rec := httptest.NewRecorder()
	op := contracts.Operation{Name: "DeleteTable", Protocol: contracts.JSONProtocol10, EndpointPrefix: "dynamodb"}
	h.ServeOperation(rec, op, []byte(`{"TableName":"Missing"}`))

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status: got %d", rec.Code)
	}
	if got := rec.Header().Get("x-amzn-errortype"); got != "ResourceNotFoundException" {
		t.Fatalf("errortype: got %q", got)
	}
}

func TestHandler_deleteTable_missingTableName(t *testing.T) {
	t.Parallel()

	h := testHandler(t)
	rec := httptest.NewRecorder()
	op := contracts.Operation{Name: "DeleteTable", Protocol: contracts.JSONProtocol10, EndpointPrefix: "dynamodb"}
	h.ServeOperation(rec, op, []byte(`{}`))

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status: got %d", rec.Code)
	}
	if got := rec.Header().Get("x-amzn-errortype"); got != "ValidationException" {
		t.Fatalf("errortype: got %q", got)
	}
}

func TestHandler_deleteTable_tableArn(t *testing.T) {
	t.Parallel()

	h := testHandler(t)
	createMusicTable(t, h)

	rec := httptest.NewRecorder()
	op := contracts.Operation{Name: "DeleteTable", Protocol: contracts.JSONProtocol10, EndpointPrefix: "dynamodb"}
	arn := "arn:aws:dynamodb:us-east-1:000000000000:table/Music"
	if !h.ServeOperation(rec, op, []byte(`{"TableName":"`+arn+`"}`)) {
		t.Fatal("expected handled DeleteTable")
	}
	if rec.Code != http.StatusOK {
		t.Fatalf("delete status: got %d body=%s", rec.Code, rec.Body.String())
	}

	descRec := httptest.NewRecorder()
	descOp := contracts.Operation{Name: "DescribeTable", Protocol: contracts.JSONProtocol10, EndpointPrefix: "dynamodb"}
	h.ServeOperation(descRec, descOp, []byte(`{"TableName":"Music"}`))
	if descRec.Code != http.StatusBadRequest {
		t.Fatalf("describe after delete: got %d", descRec.Code)
	}
}

func TestHandler_updateTableDeletionProtection(t *testing.T) {
	t.Parallel()

	h := testHandler(t)
	createMusicTable(t, h)

	rec := httptest.NewRecorder()
	op := contracts.Operation{Name: "UpdateTable", Protocol: contracts.JSONProtocol10, EndpointPrefix: "dynamodb"}
	body := []byte(`{"TableName":"Music","DeletionProtectionEnabled":true}`)
	if !h.ServeOperation(rec, op, body) || rec.Code != http.StatusOK {
		t.Fatalf("update: status=%d body=%s", rec.Code, rec.Body.String())
	}

	descRec := httptest.NewRecorder()
	descOp := contracts.Operation{Name: "DescribeTable", Protocol: contracts.JSONProtocol10, EndpointPrefix: "dynamodb"}
	h.ServeOperation(descRec, descOp, []byte(`{"TableName":"Music"}`))
	var descOut map[string]any
	json.Unmarshal(descRec.Body.Bytes(), &descOut)
	table := descOut["Table"].(map[string]any)
	if table["DeletionProtectionEnabled"] != true {
		t.Fatalf("DeletionProtectionEnabled: got %v", table["DeletionProtectionEnabled"])
	}
}

func TestHandler_deleteTableBlockedByDeletionProtection(t *testing.T) {
	t.Parallel()

	h := testHandler(t)
	createMusicTable(t, h)

	upRec := httptest.NewRecorder()
	upOp := contracts.Operation{Name: "UpdateTable", Protocol: contracts.JSONProtocol10, EndpointPrefix: "dynamodb"}
	h.ServeOperation(upRec, upOp, []byte(`{"TableName":"Music","DeletionProtectionEnabled":true}`))
	if upRec.Code != http.StatusOK {
		t.Fatalf("update: %d", upRec.Code)
	}

	delRec := httptest.NewRecorder()
	delOp := contracts.Operation{Name: "DeleteTable", Protocol: contracts.JSONProtocol10, EndpointPrefix: "dynamodb"}
	h.ServeOperation(delRec, delOp, []byte(`{"TableName":"Music"}`))
	if delRec.Code != http.StatusBadRequest {
		t.Fatalf("delete status: got %d body=%s", delRec.Code, delRec.Body.String())
	}
	if got := delRec.Header().Get("x-amzn-errortype"); got != "ValidationException" {
		t.Fatalf("errortype: got %q", got)
	}
}

func TestHandler_updateTableAddGSI(t *testing.T) {
	t.Parallel()

	h := testHandler(t)
	rec := httptest.NewRecorder()
	createOp := contracts.Operation{Name: "CreateTable", Protocol: contracts.JSONProtocol10, EndpointPrefix: "dynamodb"}
	createBody := []byte(`{
		"TableName":"Users",
		"KeySchema":[{"AttributeName":"cognito_sub","KeyType":"HASH"}],
		"AttributeDefinitions":[{"AttributeName":"cognito_sub","AttributeType":"S"}]
	}`)
	if !h.ServeOperation(rec, createOp, createBody) || rec.Code != http.StatusOK {
		t.Fatalf("create: %d body=%s", rec.Code, rec.Body.String())
	}

	upRec := httptest.NewRecorder()
	upOp := contracts.Operation{Name: "UpdateTable", Protocol: contracts.JSONProtocol10, EndpointPrefix: "dynamodb"}
	upBody := []byte(`{
		"TableName":"Users",
		"AttributeDefinitions":[{"AttributeName":"groupId","AttributeType":"S"}],
		"GlobalSecondaryIndexUpdates":[{
			"Create":{
				"IndexName":"groupId-cognito_sub-index",
				"KeySchema":[
					{"AttributeName":"groupId","KeyType":"HASH"},
					{"AttributeName":"cognito_sub","KeyType":"RANGE"}
				],
				"Projection":{"ProjectionType":"ALL"}
			}
		}]
	}`)
	h.ServeOperation(upRec, upOp, upBody)
	if upRec.Code != http.StatusOK {
		t.Fatalf("update: %d body=%s", upRec.Code, upRec.Body.String())
	}

	descRec := httptest.NewRecorder()
	descOp := contracts.Operation{Name: "DescribeTable", Protocol: contracts.JSONProtocol10, EndpointPrefix: "dynamodb"}
	h.ServeOperation(descRec, descOp, []byte(`{"TableName":"Users"}`))
	var descOut map[string]any
	json.Unmarshal(descRec.Body.Bytes(), &descOut)
	table := descOut["Table"].(map[string]any)
	gsis := table["GlobalSecondaryIndexes"].([]any)
	if len(gsis) != 1 {
		t.Fatalf("GSI count: got %v", table["GlobalSecondaryIndexes"])
	}
}

func TestHandler_updateTableUnknownTable(t *testing.T) {
	t.Parallel()

	h := testHandler(t)
	rec := httptest.NewRecorder()
	op := contracts.Operation{Name: "UpdateTable", Protocol: contracts.JSONProtocol10, EndpointPrefix: "dynamodb"}
	h.ServeOperation(rec, op, []byte(`{"TableName":"Missing","DeletionProtectionEnabled":true}`))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status: got %d", rec.Code)
	}
	if got := rec.Header().Get("x-amzn-errortype"); got != "ResourceNotFoundException" {
		t.Fatalf("errortype: got %q", got)
	}
}

func TestHandler_createTableWithTags(t *testing.T) {
	t.Parallel()

	h := testHandler(t)
	createBody := []byte(`{
		"TableName":"Tagged",
		"KeySchema":[{"AttributeName":"Id","KeyType":"HASH"}],
		"AttributeDefinitions":[{"AttributeName":"Id","AttributeType":"S"}],
		"Tags":[
			{"Key":"Environment","Value":"prod"},
			{"Key":"ManagedBy","Value":"terraform"}
		]
	}`)
	createOp := contracts.Operation{Name: "CreateTable", Protocol: contracts.JSONProtocol10, EndpointPrefix: "dynamodb"}
	rec := httptest.NewRecorder()
	if !h.ServeOperation(rec, createOp, createBody) || rec.Code != http.StatusOK {
		t.Fatalf("create: status=%d body=%s", rec.Code, rec.Body.String())
	}

	var createOut map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &createOut); err != nil {
		t.Fatalf("decode create: %v", err)
	}
	desc, ok := createOut["TableDescription"].(map[string]any)
	if !ok {
		t.Fatalf("missing TableDescription")
	}
	arn, ok := desc["TableArn"].(string)
	if !ok || arn == "" {
		t.Fatalf("missing TableArn: %v", desc["TableArn"])
	}

	listRec := httptest.NewRecorder()
	listOp := contracts.Operation{Name: "ListTagsOfResource", Protocol: contracts.JSONProtocol10, EndpointPrefix: "dynamodb"}
	listBody, _ := json.Marshal(map[string]string{"ResourceArn": arn})
	if !h.ServeOperation(listRec, listOp, listBody) || listRec.Code != http.StatusOK {
		t.Fatalf("list tags: status=%d body=%s", listRec.Code, listRec.Body.String())
	}

	var listOut map[string]any
	if err := json.Unmarshal(listRec.Body.Bytes(), &listOut); err != nil {
		t.Fatalf("decode list: %v", err)
	}
	tags, ok := listOut["Tags"].([]any)
	if !ok {
		t.Fatalf("Tags: got %T %v", listOut["Tags"], listOut["Tags"])
	}
	if len(tags) != 2 {
		t.Fatalf("tag count: got %d %v", len(tags), tags)
	}
}

func TestHandler_tagResourceMergeAndUntag(t *testing.T) {
	t.Parallel()

	h := testHandler(t)
	createMusicTable(t, h)

	descRec := httptest.NewRecorder()
	descOp := contracts.Operation{Name: "DescribeTable", Protocol: contracts.JSONProtocol10, EndpointPrefix: "dynamodb"}
	h.ServeOperation(descRec, descOp, []byte(`{"TableName":"Music"}`))
	var descOut map[string]any
	json.Unmarshal(descRec.Body.Bytes(), &descOut)
	arn := descOut["Table"].(map[string]any)["TableArn"].(string)

	tagOp := contracts.Operation{Name: "TagResource", Protocol: contracts.JSONProtocol10, EndpointPrefix: "dynamodb"}
	tagBody, _ := json.Marshal(map[string]any{
		"ResourceArn": arn,
		"Tags": []map[string]string{
			{"Key": "Name", "Value": "MusicTable"},
			{"Key": "Environment", "Value": "dev"},
		},
	})
	tagRec := httptest.NewRecorder()
	if !h.ServeOperation(tagRec, tagOp, tagBody) || tagRec.Code != http.StatusOK {
		t.Fatalf("tag: status=%d body=%s", tagRec.Code, tagRec.Body.String())
	}

	tagBody2, _ := json.Marshal(map[string]any{
		"ResourceArn": arn,
		"Tags":        []map[string]string{{"Key": "Environment", "Value": "prod"}},
	})
	tagRec2 := httptest.NewRecorder()
	h.ServeOperation(tagRec2, tagOp, tagBody2)
	if tagRec2.Code != http.StatusOK {
		t.Fatalf("tag merge: status=%d", tagRec2.Code)
	}

	listOp := contracts.Operation{Name: "ListTagsOfResource", Protocol: contracts.JSONProtocol10, EndpointPrefix: "dynamodb"}
	listBody, _ := json.Marshal(map[string]string{"ResourceArn": arn})
	listRec := httptest.NewRecorder()
	h.ServeOperation(listRec, listOp, listBody)
	var listOut map[string]any
	json.Unmarshal(listRec.Body.Bytes(), &listOut)
	tags := listOut["Tags"].([]any)
	if len(tags) != 2 {
		t.Fatalf("tag count after merge: got %d", len(tags))
	}
	env := tags[1].(map[string]any)
	if env["Key"] != "Environment" || env["Value"] != "prod" {
		t.Fatalf("Environment tag: got %v", env)
	}

	untagOp := contracts.Operation{Name: "UntagResource", Protocol: contracts.JSONProtocol10, EndpointPrefix: "dynamodb"}
	untagBody, _ := json.Marshal(map[string]any{
		"ResourceArn": arn,
		"TagKeys":     []string{"Name"},
	})
	untagRec := httptest.NewRecorder()
	h.ServeOperation(untagRec, untagOp, untagBody)
	if untagRec.Code != http.StatusOK {
		t.Fatalf("untag: status=%d", untagRec.Code)
	}

	listRec2 := httptest.NewRecorder()
	h.ServeOperation(listRec2, listOp, listBody)
	json.Unmarshal(listRec2.Body.Bytes(), &listOut)
	tags = listOut["Tags"].([]any)
	if len(tags) != 1 {
		t.Fatalf("tag count after untag: got %d", len(tags))
	}
}

func TestHandler_listTagsEmpty(t *testing.T) {
	t.Parallel()

	h := testHandler(t)
	createMusicTable(t, h)

	descRec := httptest.NewRecorder()
	descOp := contracts.Operation{Name: "DescribeTable", Protocol: contracts.JSONProtocol10, EndpointPrefix: "dynamodb"}
	h.ServeOperation(descRec, descOp, []byte(`{"TableName":"Music"}`))
	var descOut map[string]any
	json.Unmarshal(descRec.Body.Bytes(), &descOut)
	arn := descOut["Table"].(map[string]any)["TableArn"].(string)

	listRec := httptest.NewRecorder()
	listOp := contracts.Operation{Name: "ListTagsOfResource", Protocol: contracts.JSONProtocol10, EndpointPrefix: "dynamodb"}
	listBody, _ := json.Marshal(map[string]string{"ResourceArn": arn})
	h.ServeOperation(listRec, listOp, listBody)
	if listRec.Code != http.StatusOK {
		t.Fatalf("list: status=%d", listRec.Code)
	}
	var listOut map[string]any
	json.Unmarshal(listRec.Body.Bytes(), &listOut)
	tags, ok := listOut["Tags"].([]any)
	if !ok {
		t.Fatalf("Tags field missing: %v", listOut)
	}
	if len(tags) != 0 {
		t.Fatalf("expected empty tags, got %v", tags)
	}
}

func TestHandler_listTagsUnknownTable(t *testing.T) {
	t.Parallel()

	h := testHandler(t)
	rec := httptest.NewRecorder()
	op := contracts.Operation{Name: "ListTagsOfResource", Protocol: contracts.JSONProtocol10, EndpointPrefix: "dynamodb"}
	body := []byte(`{"ResourceArn":"arn:aws:dynamodb:us-east-1:000000000000:table/Missing"}`)
	h.ServeOperation(rec, op, body)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status: got %d", rec.Code)
	}
	if got := rec.Header().Get("x-amzn-errortype"); got != "ResourceNotFoundException" {
		t.Fatalf("errortype: got %q", got)
	}
}

func TestHandler_tagResourceInvalidARN(t *testing.T) {
	t.Parallel()

	h := testHandler(t)
	rec := httptest.NewRecorder()
	op := contracts.Operation{Name: "TagResource", Protocol: contracts.JSONProtocol10, EndpointPrefix: "dynamodb"}
	body := []byte(`{"ResourceArn":"arn:aws:s3:::bucket","Tags":[{"Key":"A","Value":"B"}]}`)
	h.ServeOperation(rec, op, body)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status: got %d", rec.Code)
	}
	if got := rec.Header().Get("x-amzn-errortype"); got != "ValidationException" {
		t.Fatalf("errortype: got %q", got)
	}
}

func TestHandler_updateTablePreservesTags(t *testing.T) {
	t.Parallel()

	h := testHandler(t)
	createBody := []byte(`{
		"TableName":"KeepTags",
		"KeySchema":[{"AttributeName":"Id","KeyType":"HASH"}],
		"AttributeDefinitions":[{"AttributeName":"Id","AttributeType":"S"}],
		"Tags":[{"Key":"Purpose","Value":"test"}]
	}`)
	createOp := contracts.Operation{Name: "CreateTable", Protocol: contracts.JSONProtocol10, EndpointPrefix: "dynamodb"}
	rec := httptest.NewRecorder()
	h.ServeOperation(rec, createOp, createBody)
	if rec.Code != http.StatusOK {
		t.Fatalf("create: %d", rec.Code)
	}

	upRec := httptest.NewRecorder()
	upOp := contracts.Operation{Name: "UpdateTable", Protocol: contracts.JSONProtocol10, EndpointPrefix: "dynamodb"}
	h.ServeOperation(upRec, upOp, []byte(`{"TableName":"KeepTags","DeletionProtectionEnabled":true}`))
	if upRec.Code != http.StatusOK {
		t.Fatalf("update: %d body=%s", upRec.Code, upRec.Body.String())
	}

	listRec := httptest.NewRecorder()
	listOp := contracts.Operation{Name: "ListTagsOfResource", Protocol: contracts.JSONProtocol10, EndpointPrefix: "dynamodb"}
	listBody := []byte(`{"ResourceArn":"arn:aws:dynamodb:us-east-1:000000000000:table/KeepTags"}`)
	h.ServeOperation(listRec, listOp, listBody)
	var listOut map[string]any
	json.Unmarshal(listRec.Body.Bytes(), &listOut)
	tags := listOut["Tags"].([]any)
	if len(tags) != 1 {
		t.Fatalf("tags after update: got %v", listOut)
	}
}

func TestHandler_describeTableOmitsResourceTags(t *testing.T) {
	t.Parallel()

	h := testHandler(t)
	createBody := []byte(`{
		"TableName":"NoTagsOnDescribe",
		"KeySchema":[{"AttributeName":"Id","KeyType":"HASH"}],
		"AttributeDefinitions":[{"AttributeName":"Id","AttributeType":"S"}],
		"Tags":[{"Key":"Environment","Value":"prod"}]
	}`)
	createOp := contracts.Operation{Name: "CreateTable", Protocol: contracts.JSONProtocol10, EndpointPrefix: "dynamodb"}
	rec := httptest.NewRecorder()
	if !h.ServeOperation(rec, createOp, createBody) || rec.Code != http.StatusOK {
		t.Fatalf("create: %d", rec.Code)
	}

	descRec := httptest.NewRecorder()
	descOp := contracts.Operation{Name: "DescribeTable", Protocol: contracts.JSONProtocol10, EndpointPrefix: "dynamodb"}
	h.ServeOperation(descRec, descOp, []byte(`{"TableName":"NoTagsOnDescribe"}`))
	var descOut map[string]any
	json.Unmarshal(descRec.Body.Bytes(), &descOut)
	table := descOut["Table"].(map[string]any)
	if _, ok := table["Tags"]; ok {
		t.Fatalf("DescribeTable must not include resource Tags: %v", table["Tags"])
	}
}

func TestHandler_batchWriteItem_putAndDelete(t *testing.T) {
	t.Parallel()

	h := testHandler(t)
	createBody := []byte(`{
		"TableName":"BatchWrite",
		"KeySchema":[{"AttributeName":"Id","KeyType":"HASH"}],
		"AttributeDefinitions":[{"AttributeName":"Id","AttributeType":"S"}]
	}`)
	createOp := contracts.Operation{Name: "CreateTable", Protocol: contracts.JSONProtocol10}
	rec := httptest.NewRecorder()
	if !h.ServeOperation(rec, createOp, createBody) || rec.Code != http.StatusOK {
		t.Fatalf("create: %d", rec.Code)
	}

	batchBody := []byte(`{
		"RequestItems":{
			"BatchWrite":[
				{"PutRequest":{"Item":{"Id":{"S":"a"},"Name":{"S":"alpha"}}}},
				{"PutRequest":{"Item":{"Id":{"S":"b"},"Name":{"S":"beta"}}}}
			]
		}
	}`)
	batchRec := httptest.NewRecorder()
	batchOp := contracts.Operation{Name: "BatchWriteItem", Protocol: contracts.JSONProtocol10}
	if !h.ServeOperation(batchRec, batchOp, batchBody) || batchRec.Code != http.StatusOK {
		t.Fatalf("batch put: %d body=%s", batchRec.Code, batchRec.Body.String())
	}

	delBody := []byte(`{
		"RequestItems":{
			"BatchWrite":[
				{"DeleteRequest":{"Key":{"Id":{"S":"a"}}}}
			]
		}
	}`)
	delRec := httptest.NewRecorder()
	h.ServeOperation(delRec, batchOp, delBody)
	if delRec.Code != http.StatusOK {
		t.Fatalf("batch delete: %d", delRec.Code)
	}

	getOp := contracts.Operation{Name: "GetItem", Protocol: contracts.JSONProtocol10}
	getA := httptest.NewRecorder()
	h.ServeOperation(getA, getOp, []byte(`{"TableName":"BatchWrite","Key":{"Id":{"S":"a"}}}`))
	var outA map[string]any
	json.Unmarshal(getA.Body.Bytes(), &outA)
	if _, ok := outA["Item"]; ok {
		t.Fatalf("expected item a deleted")
	}

	getB := httptest.NewRecorder()
	h.ServeOperation(getB, getOp, []byte(`{"TableName":"BatchWrite","Key":{"Id":{"S":"b"}}}`))
	var outB map[string]any
	json.Unmarshal(getB.Body.Bytes(), &outB)
	if outB["Item"] == nil {
		t.Fatalf("expected item b present")
	}
}

func TestHandler_batchWriteItem_tableNotFound(t *testing.T) {
	t.Parallel()

	h := testHandler(t)
	rec := httptest.NewRecorder()
	op := contracts.Operation{Name: "BatchWriteItem", Protocol: contracts.JSONProtocol10}
	body := []byte(`{"RequestItems":{"Missing":[{"PutRequest":{"Item":{"Id":{"S":"x"}}}}]}}`)
	h.ServeOperation(rec, op, body)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status: got %d", rec.Code)
	}
	if got := rec.Header().Get("x-amzn-errortype"); got != "ResourceNotFoundException" {
		t.Fatalf("errortype: got %q", got)
	}
}

func TestHandler_batchWriteItem_tooManyRequests(t *testing.T) {
	t.Parallel()

	h := testHandler(t)
	createMusicTable(t, h)

	var reqs strings.Builder
	reqs.WriteString(`{"RequestItems":{"Music":[`)
	for i := 0; i < 26; i++ {
		if i > 0 {
			reqs.WriteString(",")
		}
		reqs.WriteString(`{"PutRequest":{"Item":{"Artist":{"S":"x"}}}}`)
	}
	reqs.WriteString(`]}}`)

	rec := httptest.NewRecorder()
	op := contracts.Operation{Name: "BatchWriteItem", Protocol: contracts.JSONProtocol10}
	h.ServeOperation(rec, op, []byte(reqs.String()))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status: got %d", rec.Code)
	}
	if got := rec.Header().Get("x-amzn-errortype"); got != "ValidationException" {
		t.Fatalf("errortype: got %q", got)
	}
}

func TestHandler_batchWriteItem_invalidWriteRequest(t *testing.T) {
	t.Parallel()

	h := testHandler(t)
	createMusicTable(t, h)

	rec := httptest.NewRecorder()
	op := contracts.Operation{Name: "BatchWriteItem", Protocol: contracts.JSONProtocol10}
	body := []byte(`{"RequestItems":{"Music":[{"PutRequest":{"Item":{"Artist":{"S":"x"}}},"DeleteRequest":{"Key":{"Artist":{"S":"x"}}}}]}}`)
	h.ServeOperation(rec, op, body)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status: got %d", rec.Code)
	}
	if got := rec.Header().Get("x-amzn-errortype"); got != "ValidationException" {
		t.Fatalf("errortype: got %q", got)
	}
}

func TestHandler_batchGetItem_foundAndMissing(t *testing.T) {
	t.Parallel()

	h := testHandler(t)
	createBody := []byte(`{
		"TableName":"BatchGet",
		"KeySchema":[{"AttributeName":"Id","KeyType":"HASH"}],
		"AttributeDefinitions":[{"AttributeName":"Id","AttributeType":"S"}]
	}`)
	createOp := contracts.Operation{Name: "CreateTable", Protocol: contracts.JSONProtocol10}
	rec := httptest.NewRecorder()
	if !h.ServeOperation(rec, createOp, createBody) || rec.Code != http.StatusOK {
		t.Fatalf("create: %d", rec.Code)
	}

	putOp := contracts.Operation{Name: "PutItem", Protocol: contracts.JSONProtocol10}
	for _, id := range []string{"a", "b"} {
		putRec := httptest.NewRecorder()
		body := []byte(`{"TableName":"BatchGet","Item":{"Id":{"S":"` + id + `"},"Name":{"S":"` + id + `-name"}}}`)
		h.ServeOperation(putRec, putOp, body)
		if putRec.Code != http.StatusOK {
			t.Fatalf("put %s: %d", id, putRec.Code)
		}
	}

	batchBody := []byte(`{
		"RequestItems":{
			"BatchGet":{
				"Keys":[
					{"Id":{"S":"a"}},
					{"Id":{"S":"missing"}},
					{"Id":{"S":"b"}}
				]
			}
		}
	}`)
	batchRec := httptest.NewRecorder()
	batchOp := contracts.Operation{Name: "BatchGetItem", Protocol: contracts.JSONProtocol10}
	if !h.ServeOperation(batchRec, batchOp, batchBody) || batchRec.Code != http.StatusOK {
		t.Fatalf("batch get: %d body=%s", batchRec.Code, batchRec.Body.String())
	}

	var out map[string]any
	if err := json.Unmarshal(batchRec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode: %v", err)
	}
	responses, ok := out["Responses"].(map[string]any)
	if !ok {
		t.Fatalf("Responses: %v", out["Responses"])
	}
	items, ok := responses["BatchGet"].([]any)
	if !ok || len(items) != 2 {
		t.Fatalf("expected 2 items, got %v", responses["BatchGet"])
	}
}

func TestHandler_batchGetItem_tableNotFound(t *testing.T) {
	t.Parallel()

	h := testHandler(t)
	rec := httptest.NewRecorder()
	op := contracts.Operation{Name: "BatchGetItem", Protocol: contracts.JSONProtocol10}
	body := []byte(`{"RequestItems":{"Missing":{"Keys":[{"Id":{"S":"x"}}]}}}`)
	h.ServeOperation(rec, op, body)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status: got %d", rec.Code)
	}
	if got := rec.Header().Get("x-amzn-errortype"); got != "ResourceNotFoundException" {
		t.Fatalf("errortype: got %q", got)
	}
}

func TestHandler_batchGetItem_tooManyKeys(t *testing.T) {
	t.Parallel()

	h := testHandler(t)
	createMusicTable(t, h)

	var keys strings.Builder
	keys.WriteString(`{"RequestItems":{"Music":{"Keys":[`)
	for i := 0; i < 101; i++ {
		if i > 0 {
			keys.WriteString(",")
		}
		keys.WriteString(`{"Artist":{"S":"x"}}`)
	}
	keys.WriteString(`]}}}`)

	rec := httptest.NewRecorder()
	op := contracts.Operation{Name: "BatchGetItem", Protocol: contracts.JSONProtocol10}
	h.ServeOperation(rec, op, []byte(keys.String()))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status: got %d", rec.Code)
	}
	if got := rec.Header().Get("x-amzn-errortype"); got != "ValidationException" {
		t.Fatalf("errortype: got %q", got)
	}
}

func TestHandler_batchGetItem_projectionExpression(t *testing.T) {
	t.Parallel()

	h := testHandler(t)
	createMusicTable(t, h)

	putRec := httptest.NewRecorder()
	putOp := contracts.Operation{Name: "PutItem", Protocol: contracts.JSONProtocol10}
	putBody := []byte(`{"TableName":"Music","Item":{"Artist":{"S":"Acme Band"},"Title":{"S":"Happy Song"},"Year":{"N":"2020"}}}`)
	if !h.ServeOperation(putRec, putOp, putBody) || putRec.Code != http.StatusOK {
		t.Fatalf("put: %d", putRec.Code)
	}

	rec := httptest.NewRecorder()
	op := contracts.Operation{Name: "BatchGetItem", Protocol: contracts.JSONProtocol10}
	body := []byte(`{
		"RequestItems":{
			"Music":{
				"Keys":[{"Artist":{"S":"Acme Band"}}],
				"ProjectionExpression":"Title, Year"
			}
		}
	}`)
	if !h.ServeOperation(rec, op, body) || rec.Code != http.StatusOK {
		t.Fatalf("batch get: status=%d body=%s", rec.Code, rec.Body.String())
	}
	var out map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	responses := out["Responses"].(map[string]any)
	items := responses["Music"].([]any)
	if len(items) != 1 {
		t.Fatalf("items: got %d", len(items))
	}
	item := items[0].(map[string]any)
	if _, ok := item["Artist"]; ok {
		t.Fatal("Artist should be projected out")
	}
	if item["Title"].(map[string]any)["S"] != "Happy Song" {
		t.Fatalf("Title: got %v", item["Title"])
	}
}

func TestHandler_getItem_projectionExpression(t *testing.T) {
	t.Parallel()

	h := testHandler(t)
	createMusicTable(t, h)

	putBody := []byte(`{"TableName":"Music","Item":{"Artist":{"S":"Acme Band"},"Title":{"S":"Happy Song"},"Year":{"N":"2020"}}}`)
	putRec := httptest.NewRecorder()
	putOp := contracts.Operation{Name: "PutItem", Protocol: contracts.JSONProtocol10}
	if !h.ServeOperation(putRec, putOp, putBody) || putRec.Code != http.StatusOK {
		t.Fatalf("put: %d", putRec.Code)
	}

	getRec := httptest.NewRecorder()
	getOp := contracts.Operation{Name: "GetItem", Protocol: contracts.JSONProtocol10}
	getBody := []byte(`{
		"TableName":"Music",
		"Key":{"Artist":{"S":"Acme Band"}},
		"ProjectionExpression":"#T",
		"ExpressionAttributeNames":{"#T":"Title"}
	}`)
	if !h.ServeOperation(getRec, getOp, getBody) || getRec.Code != http.StatusOK {
		t.Fatalf("get: status=%d body=%s", getRec.Code, getRec.Body.String())
	}
	var out map[string]any
	if err := json.Unmarshal(getRec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	item := out["Item"].(map[string]any)
	if len(item) != 1 {
		t.Fatalf("projected item keys: got %d", len(item))
	}
	if item["Title"].(map[string]any)["S"] != "Happy Song" {
		t.Fatalf("Title: got %v", item["Title"])
	}
}

func TestHandler_query_projectionExpression(t *testing.T) {
	t.Parallel()

	h := testHandler(t)
	createMusicTable(t, h)

	putBody := []byte(`{"TableName":"Music","Item":{"Artist":{"S":"Acme"},"Title":{"S":"Song A"},"Year":{"N":"2020"}}}`)
	putRec := httptest.NewRecorder()
	putOp := contracts.Operation{Name: "PutItem", Protocol: contracts.JSONProtocol10}
	if !h.ServeOperation(putRec, putOp, putBody) || putRec.Code != http.StatusOK {
		t.Fatalf("put: %d", putRec.Code)
	}

	rec := httptest.NewRecorder()
	op := contracts.Operation{Name: "Query", Protocol: contracts.JSONProtocol10}
	body := []byte(`{
		"TableName":"Music",
		"KeyConditionExpression":"Artist = :a",
		"ExpressionAttributeValues":{":a":{"S":"Acme"}},
		"ProjectionExpression":"Title"
	}`)
	if !h.ServeOperation(rec, op, body) || rec.Code != http.StatusOK {
		t.Fatalf("query: status=%d body=%s", rec.Code, rec.Body.String())
	}
	var out map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	items := out["Items"].([]any)
	if len(items) != 1 {
		t.Fatalf("items: got %d", len(items))
	}
	item := items[0].(map[string]any)
	if len(item) != 1 {
		t.Fatalf("projected keys: got %v", item)
	}
	if item["Title"].(map[string]any)["S"] != "Song A" {
		t.Fatalf("Title: got %v", item["Title"])
	}
}

func TestHandler_transactWriteItems_putAndDelete(t *testing.T) {
	t.Parallel()

	h := testHandler(t)
	createBody := []byte(`{
		"TableName":"TransactWrite",
		"KeySchema":[{"AttributeName":"Id","KeyType":"HASH"}],
		"AttributeDefinitions":[{"AttributeName":"Id","AttributeType":"S"}]
	}`)
	createOp := contracts.Operation{Name: "CreateTable", Protocol: contracts.JSONProtocol10}
	rec := httptest.NewRecorder()
	if !h.ServeOperation(rec, createOp, createBody) || rec.Code != http.StatusOK {
		t.Fatalf("create: %d", rec.Code)
	}

	writeBody := []byte(`{
		"TransactItems":[
			{"Put":{"TableName":"TransactWrite","Item":{"Id":{"S":"a"},"Name":{"S":"alpha"}}}},
			{"Put":{"TableName":"TransactWrite","Item":{"Id":{"S":"b"},"Name":{"S":"beta"}}}}
		]
	}`)
	writeOp := contracts.Operation{Name: "TransactWriteItems", Protocol: contracts.JSONProtocol10}
	writeRec := httptest.NewRecorder()
	if !h.ServeOperation(writeRec, writeOp, writeBody) || writeRec.Code != http.StatusOK {
		t.Fatalf("transact write: %d body=%s", writeRec.Code, writeRec.Body.String())
	}

	delBody := []byte(`{
		"TransactItems":[
			{"Delete":{"TableName":"TransactWrite","Key":{"Id":{"S":"a"}}}}
		]
	}`)
	delRec := httptest.NewRecorder()
	h.ServeOperation(delRec, writeOp, delBody)
	if delRec.Code != http.StatusOK {
		t.Fatalf("transact delete: %d", delRec.Code)
	}

	getOp := contracts.Operation{Name: "GetItem", Protocol: contracts.JSONProtocol10}
	getA := httptest.NewRecorder()
	h.ServeOperation(getA, getOp, []byte(`{"TableName":"TransactWrite","Key":{"Id":{"S":"a"}}}`))
	var outA map[string]any
	json.Unmarshal(getA.Body.Bytes(), &outA)
	if _, ok := outA["Item"]; ok {
		t.Fatalf("expected item a deleted")
	}
}

func TestHandler_transactWriteItems_conditionalCancel(t *testing.T) {
	t.Parallel()

	h := testHandler(t)
	createBody := []byte(`{
		"TableName":"TransactCond",
		"KeySchema":[{"AttributeName":"Id","KeyType":"HASH"}],
		"AttributeDefinitions":[{"AttributeName":"Id","AttributeType":"S"}]
	}`)
	createOp := contracts.Operation{Name: "CreateTable", Protocol: contracts.JSONProtocol10}
	rec := httptest.NewRecorder()
	h.ServeOperation(rec, createOp, createBody)

	putOp := contracts.Operation{Name: "PutItem", Protocol: contracts.JSONProtocol10}
	h.ServeOperation(httptest.NewRecorder(), putOp, []byte(`{
		"TableName":"TransactCond",
		"Item":{"Id":{"S":"x"},"Version":{"N":"1"}}
	}`))

	failBody := []byte(`{
		"TransactItems":[
			{"ConditionCheck":{
				"TableName":"TransactCond",
				"Key":{"Id":{"S":"x"}},
				"ConditionExpression":"Version = :v",
				"ExpressionAttributeValues":{":v":{"N":"2"}}
			}},
			{"Put":{"TableName":"TransactCond","Item":{"Id":{"S":"y"},"Name":{"S":"new"}}}}
		]
	}`)
	failRec := httptest.NewRecorder()
	writeOp := contracts.Operation{Name: "TransactWriteItems", Protocol: contracts.JSONProtocol10}
	h.ServeOperation(failRec, writeOp, failBody)
	if failRec.Code != http.StatusBadRequest {
		t.Fatalf("status: got %d body=%s", failRec.Code, failRec.Body.String())
	}
	if got := failRec.Header().Get("x-amzn-errortype"); got != "TransactionCanceledException" {
		t.Fatalf("errortype: got %q", got)
	}

	getRec := httptest.NewRecorder()
	getOp := contracts.Operation{Name: "GetItem", Protocol: contracts.JSONProtocol10}
	h.ServeOperation(getRec, getOp, []byte(`{"TableName":"TransactCond","Key":{"Id":{"S":"y"}}}`))
	var out map[string]any
	json.Unmarshal(getRec.Body.Bytes(), &out)
	if _, ok := out["Item"]; ok {
		t.Fatalf("expected item y not written after cancel")
	}
}

func TestHandler_transactWriteItems_duplicateItem(t *testing.T) {
	t.Parallel()

	h := testHandler(t)
	createBody := []byte(`{
		"TableName":"TransactDup",
		"KeySchema":[{"AttributeName":"Id","KeyType":"HASH"}],
		"AttributeDefinitions":[{"AttributeName":"Id","AttributeType":"S"}]
	}`)
	createOp := contracts.Operation{Name: "CreateTable", Protocol: contracts.JSONProtocol10}
	h.ServeOperation(httptest.NewRecorder(), createOp, createBody)

	body := []byte(`{
		"TransactItems":[
			{"Put":{"TableName":"TransactDup","Item":{"Id":{"S":"a"},"Name":{"S":"one"}}}},
			{"Put":{"TableName":"TransactDup","Item":{"Id":{"S":"a"},"Name":{"S":"two"}}}}
		]
	}`)
	rec := httptest.NewRecorder()
	op := contracts.Operation{Name: "TransactWriteItems", Protocol: contracts.JSONProtocol10}
	h.ServeOperation(rec, op, body)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status: got %d", rec.Code)
	}
	if got := rec.Header().Get("x-amzn-errortype"); got != "ValidationException" {
		t.Fatalf("errortype: got %q", got)
	}
}

func TestHandler_transactGetItems_foundAndMissing(t *testing.T) {
	t.Parallel()

	h := testHandler(t)
	createBody := []byte(`{
		"TableName":"TransactGet",
		"KeySchema":[{"AttributeName":"Id","KeyType":"HASH"}],
		"AttributeDefinitions":[{"AttributeName":"Id","AttributeType":"S"}]
	}`)
	createOp := contracts.Operation{Name: "CreateTable", Protocol: contracts.JSONProtocol10}
	h.ServeOperation(httptest.NewRecorder(), createOp, createBody)

	putOp := contracts.Operation{Name: "PutItem", Protocol: contracts.JSONProtocol10}
	h.ServeOperation(httptest.NewRecorder(), putOp, []byte(`{
		"TableName":"TransactGet",
		"Item":{"Id":{"S":"1"},"Name":{"S":"one"}}
	}`))

	getBody := []byte(`{
		"TransactItems":[
			{"Get":{"TableName":"TransactGet","Key":{"Id":{"S":"1"}}}},
			{"Get":{"TableName":"TransactGet","Key":{"Id":{"S":"missing"}}}}
		]
	}`)
	rec := httptest.NewRecorder()
	op := contracts.Operation{Name: "TransactGetItems", Protocol: contracts.JSONProtocol10}
	if !h.ServeOperation(rec, op, getBody) || rec.Code != http.StatusOK {
		t.Fatalf("transact get: %d body=%s", rec.Code, rec.Body.String())
	}

	var out map[string]any
	json.Unmarshal(rec.Body.Bytes(), &out)
	responses, ok := out["Responses"].([]any)
	if !ok || len(responses) != 2 {
		t.Fatalf("Responses: %v", out["Responses"])
	}
	if responses[0] == nil {
		t.Fatal("expected first item found")
	}
	if responses[1] != nil {
		t.Fatalf("expected missing item null, got %v", responses[1])
	}
}

func TestHandler_transactGetItems_tableNotFound(t *testing.T) {
	t.Parallel()

	h := testHandler(t)
	rec := httptest.NewRecorder()
	op := contracts.Operation{Name: "TransactGetItems", Protocol: contracts.JSONProtocol10}
	body := []byte(`{"TransactItems":[{"Get":{"TableName":"Missing","Key":{"Id":{"S":"x"}}}}]}`)
	h.ServeOperation(rec, op, body)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status: got %d", rec.Code)
	}
	if got := rec.Header().Get("x-amzn-errortype"); got != "ResourceNotFoundException" {
		t.Fatalf("errortype: got %q", got)
	}
}

func TestHandler_continuousBackups_defaultAndUpdate(t *testing.T) {
	t.Parallel()

	h := testHandler(t)
	createOp := contracts.Operation{Name: "CreateTable", Protocol: contracts.JSONProtocol10, EndpointPrefix: "dynamodb"}
	createBody := []byte(`{
		"TableName":"Users",
		"AttributeDefinitions":[{"AttributeName":"Id","AttributeType":"S"}],
		"KeySchema":[{"AttributeName":"Id","KeyType":"HASH"}],
		"BillingMode":"PAY_PER_REQUEST"
	}`)
	rec := httptest.NewRecorder()
	if !h.ServeOperation(rec, createOp, createBody) || rec.Code != http.StatusOK {
		t.Fatalf("CreateTable: %d %s", rec.Code, rec.Body.String())
	}

	descOp := contracts.Operation{Name: "DescribeContinuousBackups", Protocol: contracts.JSONProtocol10, EndpointPrefix: "dynamodb"}
	descRec := httptest.NewRecorder()
	if !h.ServeOperation(descRec, descOp, []byte(`{"TableName":"Users"}`)) || descRec.Code != http.StatusOK {
		t.Fatalf("DescribeContinuousBackups: %d %s", descRec.Code, descRec.Body.String())
	}
	var describeOut map[string]any
	if err := json.Unmarshal(descRec.Body.Bytes(), &describeOut); err != nil {
		t.Fatal(err)
	}
	cbd := describeOut["ContinuousBackupsDescription"].(map[string]any)
	if cbd["ContinuousBackupsStatus"] != "ENABLED" {
		t.Fatalf("ContinuousBackupsStatus: %v", cbd["ContinuousBackupsStatus"])
	}
	pitr := cbd["PointInTimeRecoveryDescription"].(map[string]any)
	if pitr["PointInTimeRecoveryStatus"] != "DISABLED" {
		t.Fatalf("PointInTimeRecoveryStatus: %v", pitr["PointInTimeRecoveryStatus"])
	}

	upOp := contracts.Operation{Name: "UpdateContinuousBackups", Protocol: contracts.JSONProtocol10, EndpointPrefix: "dynamodb"}
	upRec := httptest.NewRecorder()
	upBody := []byte(`{"TableName":"Users","PointInTimeRecoverySpecification":{"PointInTimeRecoveryEnabled":true}}`)
	if !h.ServeOperation(upRec, upOp, upBody) || upRec.Code != http.StatusOK {
		t.Fatalf("UpdateContinuousBackups enable: %d %s", upRec.Code, upRec.Body.String())
	}
	var enableOut map[string]any
	if err := json.Unmarshal(upRec.Body.Bytes(), &enableOut); err != nil {
		t.Fatal(err)
	}
	pitrOn := enableOut["ContinuousBackupsDescription"].(map[string]any)["PointInTimeRecoveryDescription"].(map[string]any)
	if pitrOn["PointInTimeRecoveryStatus"] != "ENABLED" {
		t.Fatalf("expected ENABLED, got %v", pitrOn["PointInTimeRecoveryStatus"])
	}
	if pitrOn["EarliestRestorableDateTime"] == nil || pitrOn["LatestRestorableDateTime"] == nil {
		t.Fatalf("missing restore timestamps: %v", pitrOn)
	}

	upRec2 := httptest.NewRecorder()
	if !h.ServeOperation(upRec2, upOp, []byte(`{"TableName":"Users","PointInTimeRecoverySpecification":{"PointInTimeRecoveryEnabled":false}}`)) || upRec2.Code != http.StatusOK {
		t.Fatalf("UpdateContinuousBackups disable: %d %s", upRec2.Code, upRec2.Body.String())
	}
}

func TestHandler_describeContinuousBackups_tableNotFound(t *testing.T) {
	t.Parallel()

	h := testHandler(t)
	rec := httptest.NewRecorder()
	op := contracts.Operation{Name: "DescribeContinuousBackups", Protocol: contracts.JSONProtocol10, EndpointPrefix: "dynamodb"}
	h.ServeOperation(rec, op, []byte(`{"TableName":"Missing"}`))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status: got %d", rec.Code)
	}
}

func TestHandler_describePayPerRequestGSI_terraformThroughputStub(t *testing.T) {
	t.Parallel()

	h := testHandler(t)
	createBody := []byte(`{
		"TableName":"demoapp_user",
		"AttributeDefinitions":[
			{"AttributeName":"cognito_sub","AttributeType":"S"},
			{"AttributeName":"groupId","AttributeType":"S"}
		],
		"KeySchema":[{"AttributeName":"cognito_sub","KeyType":"HASH"}],
		"BillingMode":"PAY_PER_REQUEST",
		"GlobalSecondaryIndexes":[{
			"IndexName":"groupId-cognito_sub-index",
			"KeySchema":[
				{"AttributeName":"groupId","KeyType":"HASH"},
				{"AttributeName":"cognito_sub","KeyType":"RANGE"}
			],
			"Projection":{"ProjectionType":"ALL"}
		}]
	}`)
	createOp := contracts.Operation{Name: "CreateTable", Protocol: contracts.JSONProtocol10, EndpointPrefix: "dynamodb"}
	rec := httptest.NewRecorder()
	if !h.ServeOperation(rec, createOp, createBody) || rec.Code != http.StatusOK {
		t.Fatalf("CreateTable: %d %s", rec.Code, rec.Body.String())
	}

	descRec := httptest.NewRecorder()
	descOp := contracts.Operation{Name: "DescribeTable", Protocol: contracts.JSONProtocol10, EndpointPrefix: "dynamodb"}
	if !h.ServeOperation(descRec, descOp, []byte(`{"TableName":"demoapp_user"}`)) || descRec.Code != http.StatusOK {
		t.Fatalf("DescribeTable: %d %s", descRec.Code, descRec.Body.String())
	}
	var out map[string]any
	if err := json.Unmarshal(descRec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	table := out["Table"].(map[string]any)
	gsis := table["GlobalSecondaryIndexes"].([]any)
	if len(gsis) != 1 {
		t.Fatalf("GSI count: got %d", len(gsis))
	}
	gsi := gsis[0].(map[string]any)
	if gsi["IndexName"] != "groupId-cognito_sub-index" {
		t.Fatalf("IndexName: got %v", gsi["IndexName"])
	}
	if _, ok := gsi["IndexArn"].(string); !ok || gsi["IndexArn"] == "" {
		t.Fatalf("IndexArn: got %v", gsi["IndexArn"])
	}
	pt, ok := gsi["ProvisionedThroughput"].(map[string]any)
	if !ok {
		t.Fatalf("missing ProvisionedThroughput stub: %v", gsi)
	}
	if pt["ReadCapacityUnits"].(float64) != 0 || pt["WriteCapacityUnits"].(float64) != 0 {
		t.Fatalf("unexpected throughput stub: %v", pt)
	}

	sseRec := httptest.NewRecorder()
	sseOp := contracts.Operation{Name: "UpdateTable", Protocol: contracts.JSONProtocol10, EndpointPrefix: "dynamodb"}
	sseBody := []byte(`{"TableName":"demoapp_user","SSESpecification":{"Enabled":true}}`)
	if !h.ServeOperation(sseRec, sseOp, sseBody) || sseRec.Code != http.StatusOK {
		t.Fatalf("UpdateTable SSE: %d %s", sseRec.Code, sseRec.Body.String())
	}

	after := httptest.NewRecorder()
	if !h.ServeOperation(after, descOp, []byte(`{"TableName":"demoapp_user"}`)) || after.Code != http.StatusOK {
		t.Fatalf("DescribeTable after SSE: %d %s", after.Code, after.Body.String())
	}
	json.Unmarshal(after.Body.Bytes(), &out)
	table = out["Table"].(map[string]any)
	gsi = table["GlobalSecondaryIndexes"].([]any)[0].(map[string]any)
	if gsi["IndexName"] != "groupId-cognito_sub-index" {
		t.Fatalf("IndexName after SSE update: got %v", gsi["IndexName"])
	}
}

func TestHandler_createTableWithGSI_indexStatusActive(t *testing.T) {
	t.Parallel()

	h := testHandler(t)
	createBody := []byte(`{
		"TableName":"demoapp_user",
		"AttributeDefinitions":[
			{"AttributeName":"cognito_sub","AttributeType":"S"},
			{"AttributeName":"groupId","AttributeType":"S"},
			{"AttributeName":"memberNumber","AttributeType":"S"}
		],
		"KeySchema":[{"AttributeName":"cognito_sub","KeyType":"HASH"}],
		"BillingMode":"PAY_PER_REQUEST",
		"GlobalSecondaryIndexes":[
			{
				"IndexName":"groupId-cognito_sub-index",
				"KeySchema":[
					{"AttributeName":"groupId","KeyType":"HASH"},
					{"AttributeName":"cognito_sub","KeyType":"RANGE"}
				],
				"Projection":{"ProjectionType":"ALL"}
			},
			{
				"IndexName":"groupId-memberNumber-index",
				"KeySchema":[
					{"AttributeName":"groupId","KeyType":"HASH"},
					{"AttributeName":"memberNumber","KeyType":"RANGE"}
				],
				"Projection":{"ProjectionType":"ALL"}
			}
		]
	}`)
	createOp := contracts.Operation{Name: "CreateTable", Protocol: contracts.JSONProtocol10, EndpointPrefix: "dynamodb"}
	rec := httptest.NewRecorder()
	if !h.ServeOperation(rec, createOp, createBody) || rec.Code != http.StatusOK {
		t.Fatalf("CreateTable: %d %s", rec.Code, rec.Body.String())
	}

	descRec := httptest.NewRecorder()
	descOp := contracts.Operation{Name: "DescribeTable", Protocol: contracts.JSONProtocol10, EndpointPrefix: "dynamodb"}
	if !h.ServeOperation(descRec, descOp, []byte(`{"TableName":"demoapp_user"}`)) || descRec.Code != http.StatusOK {
		t.Fatalf("DescribeTable: %d %s", descRec.Code, descRec.Body.String())
	}
	var out map[string]any
	if err := json.Unmarshal(descRec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	table := out["Table"].(map[string]any)
	gsis := table["GlobalSecondaryIndexes"].([]any)
	if len(gsis) != 2 {
		t.Fatalf("GSI count: got %d", len(gsis))
	}
	for _, raw := range gsis {
		gsi := raw.(map[string]any)
		if gsi["IndexStatus"] != "ACTIVE" {
			t.Fatalf("IndexStatus for %v: got %v", gsi["IndexName"], gsi["IndexStatus"])
		}
	}
}
