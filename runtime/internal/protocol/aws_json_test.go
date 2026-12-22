package protocol

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/simulith/simulith/runtime/internal/config"
	"github.com/simulith/simulith/runtime/internal/contracts"
	"github.com/simulith/simulith/runtime/internal/protocol/sigv4"
	"github.com/simulith/simulith/runtime/internal/services/dynamodb"
	"github.com/simulith/simulith/runtime/internal/services/ssm"
	"github.com/simulith/simulith/runtime/internal/state"
)

func testRegistry(t *testing.T) *contracts.Registry {
	t.Helper()

	reg, err := contracts.DefaultRegistry()
	if err != nil {
		t.Fatalf("DefaultRegistry: %v", err)
	}
	return reg
}

func testAWSHandler(t *testing.T) *AWSJSONHandler {
	t.Helper()

	store, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: ":memory:"})
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	ddb := dynamodb.NewHandler(store, "us-east-1")
	ssmH := ssm.NewHandler(store, store, "us-east-1", "")
	handler := &AWSJSONHandler{
		Registry: testRegistry(t),
		Logger:   slog.Default(),
		DynamoDB: ddb,
		SSM:      ssmH,
	}
	return handler
}

func TestAWSJSONHandler_sigV4RejectsUnsignedWhenEnabled(t *testing.T) {
	t.Parallel()

	handler := &AWSJSONHandler{
		Registry: testRegistry(t),
		Logger:   slog.Default(),
		SigV4: sigv4.NewVerifier(sigv4.Config{
			ValidateSignatures: true,
			AccessKeyID:        "test",
			SecretAccessKey:    "secret",
		}),
	}

	req := httptest.NewRequest(http.MethodPost, "/", bytes.NewReader([]byte(`{}`)))
	req.Header.Set("Content-Type", contracts.MediaTypeJSON10)
	req.Header.Set("X-Amz-Target", "DynamoDB_20120810.PutItem")

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d body=%s", rec.Code, rec.Body.String())
	}
	assertJSONError(t, rec, contracts.JSONProtocol10, "com.amazonaws.dynamodb#SignatureDoesNotMatch", "SignatureDoesNotMatch")
}

func TestAWSJSONHandler_sigV4AcceptsValidSignature(t *testing.T) {
	t.Parallel()

	handler := &AWSJSONHandler{
		Registry: testRegistry(t),
		Logger:   slog.Default(),
		SigV4: sigv4.NewVerifier(sigv4.Config{
			ValidateSignatures: true,
			AccessKeyID:        "test",
			SecretAccessKey:    "secret",
		}),
	}

	body := []byte(`{"TableName":"demo"}`)
	req := httptest.NewRequest(http.MethodPost, "/", bytes.NewReader(body))
	req.Host = "127.0.0.1:4566"
	req.Header.Set("Host", "127.0.0.1:4566")
	req.Header.Set("Content-Type", contracts.MediaTypeJSON10)
	req.Header.Set("X-Amz-Target", "DynamoDB_20120810.DescribeTable")

	fixed := time.Now().UTC().Truncate(time.Second)
	if err := sigv4.SignRequest(req, body, "test", "secret", "us-east-1", "dynamodb", fixed); err != nil {
		t.Fatalf("SignRequest: %v", err)
	}

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d body=%s", rec.Code, rec.Body.String())
	}
}

func TestNewAWSJSONHandler_defaultAuthValidationOff(t *testing.T) {
	t.Parallel()

	h, err := NewAWSJSONHandler(slog.Default(), config.Auth{}, nil, nil, nil)
	if err != nil {
		t.Fatalf("NewAWSJSONHandler: %v", err)
	}
	if h.SigV4.Enabled() {
		t.Fatal("expected validation disabled by default")
	}
}

func TestAWSJSONHandler_dynamoDBDescribeTable(t *testing.T) {
	t.Parallel()

	handler := testAWSHandler(t)

	createReq := httptest.NewRequest(http.MethodPost, "/", bytes.NewReader([]byte(`{
		"TableName":"demo",
		"KeySchema":[{"AttributeName":"Id","KeyType":"HASH"}],
		"AttributeDefinitions":[{"AttributeName":"Id","AttributeType":"S"}]
	}`)))
	createReq.Header.Set("Content-Type", contracts.MediaTypeJSON10)
	createReq.Header.Set("X-Amz-Target", "DynamoDB_20120810.CreateTable")
	createRec := httptest.NewRecorder()
	handler.ServeHTTP(createRec, createReq)
	if createRec.Code != http.StatusOK {
		t.Fatalf("create expected 200, got %d body=%s", createRec.Code, createRec.Body.String())
	}

	body := []byte(`{"TableName":"demo"}`)
	req := httptest.NewRequest(http.MethodPost, "/", bytes.NewReader(body))
	req.Header.Set("Content-Type", contracts.MediaTypeJSON10)
	req.Header.Set("X-Amz-Target", "DynamoDB_20120810.DescribeTable")

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d body=%s", rec.Code, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); ct != contracts.MediaTypeJSON10 {
		t.Fatalf("expected json 1.0 content type, got %q", ct)
	}

	var payload map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	table, ok := payload["Table"].(map[string]any)
	if !ok {
		t.Fatalf("expected Table object in response")
	}
	if table["TableName"] != "demo" {
		t.Fatalf("unexpected table name %v", table["TableName"])
	}
}

func TestAWSJSONHandler_dynamoDBCreateTableDuplicate(t *testing.T) {
	t.Parallel()

	handler := testAWSHandler(t)

	body := []byte(`{
		"TableName":"dup",
		"KeySchema":[{"AttributeName":"Id","KeyType":"HASH"}],
		"AttributeDefinitions":[{"AttributeName":"Id","AttributeType":"S"}]
	}`)
	for i := 0; i < 2; i++ {
		req := httptest.NewRequest(http.MethodPost, "/", bytes.NewReader(body))
		req.Header.Set("Content-Type", contracts.MediaTypeJSON10)
		req.Header.Set("X-Amz-Target", "DynamoDB_20120810.CreateTable")
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if i == 0 {
			if rec.Code != http.StatusOK {
				t.Fatalf("first create expected 200, got %d body=%s", rec.Code, rec.Body.String())
			}
			continue
		}
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("duplicate create expected 400, got %d body=%s", rec.Code, rec.Body.String())
		}
		if got := rec.Header().Get("x-amzn-errortype"); got != "TableAlreadyExistsException" {
			t.Fatalf("expected TableAlreadyExistsException header, got %q", got)
		}
	}
}

func TestAWSJSONHandler_dynamoDBPutAndGetItem(t *testing.T) {
	t.Parallel()

	handler := testAWSHandler(t)

	createBody := []byte(`{
		"TableName":"demo",
		"KeySchema":[{"AttributeName":"Id","KeyType":"HASH"}],
		"AttributeDefinitions":[{"AttributeName":"Id","AttributeType":"S"}]
	}`)
	createReq := httptest.NewRequest(http.MethodPost, "/", bytes.NewReader(createBody))
	createReq.Header.Set("Content-Type", contracts.MediaTypeJSON10)
	createReq.Header.Set("X-Amz-Target", "DynamoDB_20120810.CreateTable")
	createRec := httptest.NewRecorder()
	handler.ServeHTTP(createRec, createReq)
	if createRec.Code != http.StatusOK {
		t.Fatalf("create expected 200, got %d", createRec.Code)
	}

	putBody := []byte(`{
		"TableName":"demo",
		"Item":{"Id":{"S":"1"},"Name":{"S":"alpha"}}
	}`)
	putReq := httptest.NewRequest(http.MethodPost, "/", bytes.NewReader(putBody))
	putReq.Header.Set("Content-Type", contracts.MediaTypeJSON10)
	putReq.Header.Set("X-Amz-Target", "DynamoDB_20120810.PutItem")
	putRec := httptest.NewRecorder()
	handler.ServeHTTP(putRec, putReq)
	if putRec.Code != http.StatusOK {
		t.Fatalf("put expected 200, got %d body=%s", putRec.Code, putRec.Body.String())
	}

	getBody := []byte(`{"TableName":"demo","Key":{"Id":{"S":"1"}}}`)
	getReq := httptest.NewRequest(http.MethodPost, "/", bytes.NewReader(getBody))
	getReq.Header.Set("Content-Type", contracts.MediaTypeJSON10)
	getReq.Header.Set("X-Amz-Target", "DynamoDB_20120810.GetItem")
	getRec := httptest.NewRecorder()
	handler.ServeHTTP(getRec, getReq)
	if getRec.Code != http.StatusOK {
		t.Fatalf("get expected 200, got %d body=%s", getRec.Code, getRec.Body.String())
	}

	var payload map[string]any
	if err := json.Unmarshal(getRec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode get: %v", err)
	}
	item, ok := payload["Item"].(map[string]any)
	if !ok {
		t.Fatalf("expected Item in response")
	}
	name, ok := item["Name"].(map[string]any)
	if !ok || name["S"] != "alpha" {
		t.Fatalf("unexpected Name: %v", item["Name"])
	}
}

func TestAWSJSONHandler_contentTypeWithCharset(t *testing.T) {
	t.Parallel()

	handler := &AWSJSONHandler{Registry: testRegistry(t), Logger: slog.Default()}

	req := httptest.NewRequest(http.MethodPost, "/", bytes.NewReader([]byte(`{"TableName":"demo"}`)))
	req.Header.Set("Content-Type", "application/x-amz-json-1.0; charset=utf-8")
	req.Header.Set("X-Amz-Target", "DynamoDB_20120810.DescribeTable")

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d body=%s", rec.Code, rec.Body.String())
	}
}

func TestAWSJSONHandler_ssmPutAndGetParameter(t *testing.T) {
	t.Parallel()

	handler := testAWSHandler(t)

	putReq := httptest.NewRequest(http.MethodPost, "/", bytes.NewReader([]byte(`{
		"Name":"/app/demo",
		"Value":"hello",
		"Type":"String",
		"Overwrite":true
	}`)))
	putReq.Header.Set("Content-Type", contracts.MediaTypeJSON11)
	putReq.Header.Set("X-Amz-Target", "AmazonSSM.PutParameter")

	putRec := httptest.NewRecorder()
	handler.ServeHTTP(putRec, putReq)
	if putRec.Code != http.StatusOK {
		t.Fatalf("PutParameter: expected 200, got %d body=%s", putRec.Code, putRec.Body.String())
	}
	var putOut struct {
		Version int64 `json:"Version"`
	}
	if err := json.Unmarshal(putRec.Body.Bytes(), &putOut); err != nil || putOut.Version < 1 {
		t.Fatalf("PutParameter response: %v body=%s", err, putRec.Body.String())
	}

	getReq := httptest.NewRequest(http.MethodPost, "/", bytes.NewReader([]byte(`{"Name":"/app/demo"}`)))
	getReq.Header.Set("Content-Type", contracts.MediaTypeJSON11)
	getReq.Header.Set("X-Amz-Target", "AmazonSSM.GetParameter")

	getRec := httptest.NewRecorder()
	handler.ServeHTTP(getRec, getReq)
	if getRec.Code != http.StatusOK {
		t.Fatalf("GetParameter: expected 200, got %d body=%s", getRec.Code, getRec.Body.String())
	}
	var getOut struct {
		Parameter struct {
			Name  string `json:"Name"`
			Value string `json:"Value"`
			Type  string `json:"Type"`
			ARN   string `json:"ARN"`
		} `json:"Parameter"`
	}
	if err := json.Unmarshal(getRec.Body.Bytes(), &getOut); err != nil {
		t.Fatalf("GetParameter decode: %v", err)
	}
	if getOut.Parameter.Name != "/app/demo" || getOut.Parameter.Value != "hello" {
		t.Fatalf("unexpected parameter: %+v", getOut.Parameter)
	}
	if getOut.Parameter.ARN == "" || !strings.Contains(getOut.Parameter.ARN, "parameter/app/demo") {
		t.Fatalf("expected ARN, got %q", getOut.Parameter.ARN)
	}
}

func TestAWSJSONHandler_ssmDeleteParameter(t *testing.T) {
	t.Parallel()

	handler := testAWSHandler(t)

	putReq := httptest.NewRequest(http.MethodPost, "/", bytes.NewReader([]byte(`{
		"Name":"/app/todelete",
		"Value":"temp",
		"Type":"String",
		"Overwrite":true
	}`)))
	putReq.Header.Set("Content-Type", contracts.MediaTypeJSON11)
	putReq.Header.Set("X-Amz-Target", "AmazonSSM.PutParameter")
	putRec := httptest.NewRecorder()
	handler.ServeHTTP(putRec, putReq)
	if putRec.Code != http.StatusOK {
		t.Fatalf("PutParameter: %d %s", putRec.Code, putRec.Body.String())
	}

	delReq := httptest.NewRequest(http.MethodPost, "/", bytes.NewReader([]byte(`{"Name":"/app/todelete"}`)))
	delReq.Header.Set("Content-Type", contracts.MediaTypeJSON11)
	delReq.Header.Set("X-Amz-Target", "AmazonSSM.DeleteParameter")
	delRec := httptest.NewRecorder()
	handler.ServeHTTP(delRec, delReq)
	if delRec.Code != http.StatusOK {
		t.Fatalf("DeleteParameter: %d %s", delRec.Code, delRec.Body.String())
	}

	getReq := httptest.NewRequest(http.MethodPost, "/", bytes.NewReader([]byte(`{"Name":"/app/todelete"}`)))
	getReq.Header.Set("Content-Type", contracts.MediaTypeJSON11)
	getReq.Header.Set("X-Amz-Target", "AmazonSSM.GetParameter")
	getRec := httptest.NewRecorder()
	handler.ServeHTTP(getRec, getReq)
	assertJSONError(t, getRec, contracts.JSONProtocol11, "ParameterNotFound", "ParameterNotFound")
}

func TestAWSJSONHandler_ssmGetParameters(t *testing.T) {
	t.Parallel()

	handler := testAWSHandler(t)

	for _, body := range []string{
		`{"Name":"/app/batch/a","Value":"a","Type":"String","Overwrite":true}`,
		`{"Name":"/app/batch/b","Value":"b","Type":"String","Overwrite":true}`,
	} {
		putReq := httptest.NewRequest(http.MethodPost, "/", bytes.NewReader([]byte(body)))
		putReq.Header.Set("Content-Type", contracts.MediaTypeJSON11)
		putReq.Header.Set("X-Amz-Target", "AmazonSSM.PutParameter")
		putRec := httptest.NewRecorder()
		handler.ServeHTTP(putRec, putReq)
		if putRec.Code != http.StatusOK {
			t.Fatalf("PutParameter: %d %s", putRec.Code, putRec.Body.String())
		}
	}

	getReq := httptest.NewRequest(http.MethodPost, "/", bytes.NewReader([]byte(`{
		"Names":["/app/batch/b","/app/batch/a","/app/batch/missing"]
	}`)))
	getReq.Header.Set("Content-Type", contracts.MediaTypeJSON11)
	getReq.Header.Set("X-Amz-Target", "AmazonSSM.GetParameters")
	getRec := httptest.NewRecorder()
	handler.ServeHTTP(getRec, getReq)
	if getRec.Code != http.StatusOK {
		t.Fatalf("GetParameters: %d %s", getRec.Code, getRec.Body.String())
	}
	var out struct {
		Parameters []struct {
			Name string `json:"Name"`
		} `json:"Parameters"`
		InvalidParameters []string `json:"InvalidParameters"`
	}
	if err := json.Unmarshal(getRec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(out.Parameters) != 2 || out.Parameters[0].Name != "/app/batch/a" || out.Parameters[1].Name != "/app/batch/b" {
		t.Fatalf("parameters: %+v", out.Parameters)
	}
	if len(out.InvalidParameters) != 1 || out.InvalidParameters[0] != "/app/batch/missing" {
		t.Fatalf("invalid: %v", out.InvalidParameters)
	}

	pathReq := httptest.NewRequest(http.MethodPost, "/", bytes.NewReader([]byte(`{
		"Path":"/app/batch",
		"Recursive":false
	}`)))
	pathReq.Header.Set("Content-Type", contracts.MediaTypeJSON11)
	pathReq.Header.Set("X-Amz-Target", "AmazonSSM.GetParametersByPath")
	pathRec := httptest.NewRecorder()
	handler.ServeHTTP(pathRec, pathReq)
	if pathRec.Code != http.StatusOK {
		t.Fatalf("GetParametersByPath: %d %s", pathRec.Code, pathRec.Body.String())
	}
	var pathOut struct {
		Parameters []struct {
			Name string `json:"Name"`
		} `json:"Parameters"`
	}
	if err := json.Unmarshal(pathRec.Body.Bytes(), &pathOut); err != nil {
		t.Fatalf("decode path: %v", err)
	}
	if len(pathOut.Parameters) != 2 {
		t.Fatalf("path parameters: %+v", pathOut.Parameters)
	}
}

func TestAWSJSONHandler_ssmGetParameter_notFound(t *testing.T) {
	t.Parallel()

	handler := testAWSHandler(t)

	req := httptest.NewRequest(http.MethodPost, "/", bytes.NewReader([]byte(`{"Name":"/missing/param"}`)))
	req.Header.Set("Content-Type", contracts.MediaTypeJSON11)
	req.Header.Set("X-Amz-Target", "AmazonSSM.GetParameter")

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	assertJSONError(t, rec, contracts.JSONProtocol11, "ParameterNotFound", "ParameterNotFound")
}

func TestAWSJSONHandler_dynamoDBQueryAndScan(t *testing.T) {
	t.Parallel()

	handler := testAWSHandler(t)

	createBody := []byte(`{
		"TableName":"demo",
		"KeySchema":[
			{"AttributeName":"Pk","KeyType":"HASH"},
			{"AttributeName":"Sk","KeyType":"RANGE"}
		],
		"AttributeDefinitions":[
			{"AttributeName":"Pk","AttributeType":"S"},
			{"AttributeName":"Sk","AttributeType":"N"}
		]
	}`)
	createReq := httptest.NewRequest(http.MethodPost, "/", bytes.NewReader(createBody))
	createReq.Header.Set("Content-Type", contracts.MediaTypeJSON10)
	createReq.Header.Set("X-Amz-Target", "DynamoDB_20120810.CreateTable")
	createRec := httptest.NewRecorder()
	handler.ServeHTTP(createRec, createReq)
	if createRec.Code != http.StatusOK {
		t.Fatalf("create expected 200, got %d", createRec.Code)
	}

	for _, item := range []string{
		`{"TableName":"demo","Item":{"Pk":{"S":"p1"},"Sk":{"N":"1"},"Val":{"S":"a"}}}`,
		`{"TableName":"demo","Item":{"Pk":{"S":"p1"},"Sk":{"N":"2"},"Val":{"S":"b"}}}`,
	} {
		putReq := httptest.NewRequest(http.MethodPost, "/", bytes.NewReader([]byte(item)))
		putReq.Header.Set("Content-Type", contracts.MediaTypeJSON10)
		putReq.Header.Set("X-Amz-Target", "DynamoDB_20120810.PutItem")
		putRec := httptest.NewRecorder()
		handler.ServeHTTP(putRec, putReq)
		if putRec.Code != http.StatusOK {
			t.Fatalf("put expected 200, got %d body=%s", putRec.Code, putRec.Body.String())
		}
	}

	queryBody := []byte(`{
		"TableName":"demo",
		"KeyConditionExpression":"Pk = :p",
		"ExpressionAttributeValues":{":p":{"S":"p1"}}
	}`)
	queryReq := httptest.NewRequest(http.MethodPost, "/", bytes.NewReader(queryBody))
	queryReq.Header.Set("Content-Type", contracts.MediaTypeJSON10)
	queryReq.Header.Set("X-Amz-Target", "DynamoDB_20120810.Query")
	queryRec := httptest.NewRecorder()
	handler.ServeHTTP(queryRec, queryReq)
	if queryRec.Code != http.StatusOK {
		t.Fatalf("query expected 200, got %d body=%s", queryRec.Code, queryRec.Body.String())
	}
	var queryOut map[string]any
	if err := json.Unmarshal(queryRec.Body.Bytes(), &queryOut); err != nil {
		t.Fatalf("decode query: %v", err)
	}
	if len(queryOut["Items"].([]any)) != 2 {
		t.Fatalf("query items: got %v", queryOut["Items"])
	}

	scanReq := httptest.NewRequest(http.MethodPost, "/", bytes.NewReader([]byte(`{"TableName":"demo"}`)))
	scanReq.Header.Set("Content-Type", contracts.MediaTypeJSON10)
	scanReq.Header.Set("X-Amz-Target", "DynamoDB_20120810.Scan")
	scanRec := httptest.NewRecorder()
	handler.ServeHTTP(scanRec, scanReq)
	if scanRec.Code != http.StatusOK {
		t.Fatalf("scan expected 200, got %d body=%s", scanRec.Code, scanRec.Body.String())
	}
	var scanOut map[string]any
	if err := json.Unmarshal(scanRec.Body.Bytes(), &scanOut); err != nil {
		t.Fatalf("decode scan: %v", err)
	}
	if len(scanOut["Items"].([]any)) != 2 {
		t.Fatalf("scan items: got %v", scanOut["Items"])
	}
}

func TestAWSJSONHandler_dynamoDBUpdateAndDeleteItem(t *testing.T) {
	t.Parallel()

	handler := testAWSHandler(t)

	createBody := []byte(`{
		"TableName":"demo",
		"KeySchema":[{"AttributeName":"Id","KeyType":"HASH"}],
		"AttributeDefinitions":[{"AttributeName":"Id","AttributeType":"S"}]
	}`)
	createReq := httptest.NewRequest(http.MethodPost, "/", bytes.NewReader(createBody))
	createReq.Header.Set("Content-Type", contracts.MediaTypeJSON10)
	createReq.Header.Set("X-Amz-Target", "DynamoDB_20120810.CreateTable")
	createRec := httptest.NewRecorder()
	handler.ServeHTTP(createRec, createReq)
	if createRec.Code != http.StatusOK {
		t.Fatalf("create expected 200, got %d", createRec.Code)
	}

	putBody := []byte(`{"TableName":"demo","Item":{"Id":{"S":"1"},"Val":{"S":"old"}}}`)
	putReq := httptest.NewRequest(http.MethodPost, "/", bytes.NewReader(putBody))
	putReq.Header.Set("Content-Type", contracts.MediaTypeJSON10)
	putReq.Header.Set("X-Amz-Target", "DynamoDB_20120810.PutItem")
	putRec := httptest.NewRecorder()
	handler.ServeHTTP(putRec, putReq)
	if putRec.Code != http.StatusOK {
		t.Fatalf("put expected 200, got %d", putRec.Code)
	}

	updateBody := []byte(`{
		"TableName":"demo",
		"Key":{"Id":{"S":"1"}},
		"UpdateExpression":"SET Val = :v",
		"ExpressionAttributeValues":{":v":{"S":"new"}},
		"ReturnValues":"ALL_NEW"
	}`)
	updateReq := httptest.NewRequest(http.MethodPost, "/", bytes.NewReader(updateBody))
	updateReq.Header.Set("Content-Type", contracts.MediaTypeJSON10)
	updateReq.Header.Set("X-Amz-Target", "DynamoDB_20120810.UpdateItem")
	updateRec := httptest.NewRecorder()
	handler.ServeHTTP(updateRec, updateReq)
	if updateRec.Code != http.StatusOK {
		t.Fatalf("update expected 200, got %d body=%s", updateRec.Code, updateRec.Body.String())
	}

	deleteBody := []byte(`{"TableName":"demo","Key":{"Id":{"S":"1"}}}`)
	deleteReq := httptest.NewRequest(http.MethodPost, "/", bytes.NewReader(deleteBody))
	deleteReq.Header.Set("Content-Type", contracts.MediaTypeJSON10)
	deleteReq.Header.Set("X-Amz-Target", "DynamoDB_20120810.DeleteItem")
	deleteRec := httptest.NewRecorder()
	handler.ServeHTTP(deleteRec, deleteReq)
	if deleteRec.Code != http.StatusOK {
		t.Fatalf("delete expected 200, got %d", deleteRec.Code)
	}
}

func TestAWSJSONHandler_invalidContentType(t *testing.T) {
	t.Parallel()

	handler := &AWSJSONHandler{Registry: testRegistry(t), Logger: slog.Default()}

	req := httptest.NewRequest(http.MethodPost, "/", bytes.NewReader([]byte(`{}`)))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Amz-Target", "DynamoDB_20120810.PutItem")

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", rec.Code)
	}
	assertJSONError(t, rec, contracts.JSONProtocol10, "com.amazonaws.dynamodb#ValidationException", "ValidationException")
}

func TestAWSJSONHandler_missingTarget(t *testing.T) {
	t.Parallel()

	handler := &AWSJSONHandler{Registry: testRegistry(t), Logger: slog.Default()}

	req := httptest.NewRequest(http.MethodPost, "/", bytes.NewReader([]byte(`{}`)))
	req.Header.Set("Content-Type", contracts.MediaTypeJSON10)

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", rec.Code)
	}
	assertJSONError(t, rec, contracts.JSONProtocol10, "com.amazonaws.dynamodb#ValidationException", "ValidationException")
}

func TestAWSJSONHandler_unknownTarget(t *testing.T) {
	t.Parallel()

	handler := &AWSJSONHandler{Registry: testRegistry(t), Logger: slog.Default()}

	req := httptest.NewRequest(http.MethodPost, "/", bytes.NewReader([]byte(`{}`)))
	req.Header.Set("Content-Type", contracts.MediaTypeJSON10)
	req.Header.Set("X-Amz-Target", "DynamoDB_20120810.NotARealOperation")

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", rec.Code)
	}
	assertJSONError(t, rec, contracts.JSONProtocol10, "com.amazonaws.dynamodb#ValidationException", "ValidationException")
}

func TestAWSJSONHandler_invalidJSON(t *testing.T) {
	t.Parallel()

	handler := &AWSJSONHandler{Registry: testRegistry(t), Logger: slog.Default()}

	req := httptest.NewRequest(http.MethodPost, "/", bytes.NewReader([]byte(`not-json`)))
	req.Header.Set("Content-Type", contracts.MediaTypeJSON10)
	req.Header.Set("X-Amz-Target", "DynamoDB_20120810.PutItem")

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", rec.Code)
	}
	assertJSONError(t, rec, contracts.JSONProtocol10, "com.amazonaws.dynamodb#ValidationException", "ValidationException")
}

func TestAWSJSONHandler_ssmValidationErrorEnvelope(t *testing.T) {
	t.Parallel()

	handler := &AWSJSONHandler{Registry: testRegistry(t), Logger: slog.Default()}

	req := httptest.NewRequest(http.MethodPost, "/", bytes.NewReader([]byte(`not-json`)))
	req.Header.Set("Content-Type", contracts.MediaTypeJSON11)
	req.Header.Set("X-Amz-Target", "AmazonSSM.GetParameter")

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", rec.Code)
	}
	assertJSONError(t, rec, contracts.JSONProtocol11, "ValidationException", "ValidationException")
}

func TestAWSJSONHandler_getReturns404(t *testing.T) {
	t.Parallel()

	handler := &AWSJSONHandler{Registry: testRegistry(t), Logger: slog.Default()}

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for GET /, got %d", rec.Code)
	}
}

func TestAWSJSONHandler_protocolMismatch(t *testing.T) {
	t.Parallel()

	handler := &AWSJSONHandler{Registry: testRegistry(t), Logger: slog.Default()}

	req := httptest.NewRequest(http.MethodPost, "/", bytes.NewReader([]byte(`{}`)))
	req.Header.Set("Content-Type", contracts.MediaTypeJSON11)
	req.Header.Set("X-Amz-Target", "DynamoDB_20120810.PutItem")

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d body=%s", rec.Code, rec.Body.String())
	}
	assertJSONError(t, rec, contracts.JSONProtocol11, "ValidationException", "ValidationException")
}

func assertJSONError(t *testing.T, rec *httptest.ResponseRecorder, protocol contracts.JSONProtocol, wantType, wantHeaderType string) {
	t.Helper()

	if ct := rec.Header().Get("Content-Type"); ct != protocol.MediaType() {
		t.Fatalf("content-type: got %q want %q", ct, protocol.MediaType())
	}
	if got := rec.Header().Get("x-amzn-errortype"); got != wantHeaderType {
		t.Fatalf("x-amzn-errortype: got %q want %q", got, wantHeaderType)
	}

	var body map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if body["__type"] != wantType {
		t.Fatalf("__type: got %q want %q", body["__type"], wantType)
	}
	if body["message"] == "" {
		t.Fatal("expected non-empty message")
	}
}

func TestAWSJSONHandler_emptyBodyAllowed(t *testing.T) {
	t.Parallel()

	handler := &AWSJSONHandler{Registry: testRegistry(t), Logger: slog.Default()}

	req := httptest.NewRequest(http.MethodPost, "/", http.NoBody)
	req.Header.Set("Content-Type", contracts.MediaTypeJSON10)
	req.Header.Set("X-Amz-Target", "DynamoDB_20120810.PutItem")

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	if !json.Valid(rec.Body.Bytes()) {
		t.Fatalf("response is not valid json: %s", rec.Body.String())
	}
}

func TestReadRequestBody_nilBody(t *testing.T) {
	t.Parallel()

	req := httptest.NewRequest(http.MethodPost, "/", nil)
	req.Body = nil

	data, err := readRequestBody(req)
	if err != nil {
		t.Fatalf("readRequestBody: %v", err)
	}
	if string(data) != "{}" {
		t.Fatalf("expected {}, got %s", data)
	}
}

func TestReadRequestBody_limit(t *testing.T) {
	t.Parallel()

	large := bytes.Repeat([]byte("a"), int(maxRequestBodyBytes)+1)
	req := httptest.NewRequest(http.MethodPost, "/", io.NopCloser(bytes.NewReader(large)))

	_, err := readRequestBody(req)
	if err == nil {
		t.Fatal("expected error for oversized body")
	}
}

func TestAWSJSONHandler_dynamodbStreamsList(t *testing.T) {
	t.Parallel()

	handler := testAWSHandler(t)
	body := []byte(`{}`)
	req := httptest.NewRequest(http.MethodPost, "/", bytes.NewReader(body))
	req.Header.Set("Content-Type", contracts.MediaTypeJSON10)
	req.Header.Set("X-Amz-Target", "DynamoDBStreams_20120810.ListStreams")

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d body=%s", rec.Code, rec.Body.String())
	}
	var out map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	streams, ok := out["Streams"].([]any)
	if !ok || len(streams) != 0 {
		t.Fatalf("streams: %v", out)
	}
}
