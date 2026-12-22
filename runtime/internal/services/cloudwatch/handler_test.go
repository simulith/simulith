package cloudwatch

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/simulith/simulith/runtime/internal/config"
	"github.com/simulith/simulith/runtime/internal/contracts"
	"github.com/simulith/simulith/runtime/internal/state"
)

func testHandler(t *testing.T) *Handler {
	t.Helper()
	store, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: ":memory:"})
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })
	return NewHandler(store, "us-east-1", "123456789012")
}

func TestCloudWatchLogs_lifecycle(t *testing.T) {
	t.Parallel()
	h := testHandler(t)
	op := contracts.Operation{Name: "CreateLogGroup", Protocol: contracts.JSONProtocol11}

	rec := httptest.NewRecorder()
	h.ServeOperation(rec, op, []byte(`{"logGroupName":"/aws/lambda/demo"}`))
	if rec.Code != http.StatusOK {
		t.Fatalf("CreateLogGroup status=%d body=%s", rec.Code, rec.Body.String())
	}

	streamOp := contracts.Operation{Name: "CreateLogStream", Protocol: contracts.JSONProtocol11}
	streamRec := httptest.NewRecorder()
	h.ServeOperation(streamRec, streamOp, []byte(`{"logGroupName":"/aws/lambda/demo","logStreamName":"2026/09/14/[$LATEST]abc"}`))
	if streamRec.Code != http.StatusOK {
		t.Fatalf("CreateLogStream status=%d body=%s", streamRec.Code, streamRec.Body.String())
	}

	putOp := contracts.Operation{Name: "PutLogEvents", Protocol: contracts.JSONProtocol11}
	putRec := httptest.NewRecorder()
	h.ServeOperation(putRec, putOp, []byte(`{
		"logGroupName":"/aws/lambda/demo",
		"logStreamName":"2026/09/14/[$LATEST]abc",
		"logEvents":[{"timestamp":1726339200000,"message":"hello"}]
	}`))
	if putRec.Code != http.StatusOK {
		t.Fatalf("PutLogEvents status=%d body=%s", putRec.Code, putRec.Body.String())
	}
	var putResp struct {
		NextSequenceToken string `json:"nextSequenceToken"`
	}
	if err := json.Unmarshal(putRec.Body.Bytes(), &putResp); err != nil {
		t.Fatalf("decode put: %v", err)
	}
	if putResp.NextSequenceToken == "" {
		t.Fatalf("expected nextSequenceToken")
	}

	descGroupsOp := contracts.Operation{Name: "DescribeLogGroups", Protocol: contracts.JSONProtocol11}
	descGroupsRec := httptest.NewRecorder()
	h.ServeOperation(descGroupsRec, descGroupsOp, []byte(`{"logGroupNamePrefix":"/aws/lambda/"}`))
	if descGroupsRec.Code != http.StatusOK {
		t.Fatalf("DescribeLogGroups status=%d body=%s", descGroupsRec.Code, descGroupsRec.Body.String())
	}
	if !json.Valid(descGroupsRec.Body.Bytes()) {
		t.Fatalf("invalid DescribeLogGroups JSON")
	}

	descStreamsOp := contracts.Operation{Name: "DescribeLogStreams", Protocol: contracts.JSONProtocol11}
	descStreamsRec := httptest.NewRecorder()
	h.ServeOperation(descStreamsRec, descStreamsOp, []byte(`{"logGroupName":"/aws/lambda/demo"}`))
	if descStreamsRec.Code != http.StatusOK {
		t.Fatalf("DescribeLogStreams status=%d body=%s", descStreamsRec.Code, descStreamsRec.Body.String())
	}

	getOp := contracts.Operation{Name: "GetLogEvents", Protocol: contracts.JSONProtocol11}
	getRec := httptest.NewRecorder()
	h.ServeOperation(getRec, getOp, []byte(`{
		"logGroupName":"/aws/lambda/demo",
		"logStreamName":"2026/09/14/[$LATEST]abc",
		"limit":10,
		"startFromHead":true
	}`))
	if getRec.Code != http.StatusOK {
		t.Fatalf("GetLogEvents status=%d body=%s", getRec.Code, getRec.Body.String())
	}
	var getResp struct {
		Events []struct {
			Timestamp int64  `json:"timestamp"`
			Message   string `json:"message"`
		} `json:"events"`
	}
	if err := json.Unmarshal(getRec.Body.Bytes(), &getResp); err != nil {
		t.Fatalf("decode get: %v", err)
	}
	if len(getResp.Events) != 1 || getResp.Events[0].Message != "hello" {
		t.Fatalf("unexpected GetLogEvents payload: %+v", getResp.Events)
	}

	putRec2 := httptest.NewRecorder()
	h.ServeOperation(putRec2, putOp, []byte(`{
		"logGroupName":"/aws/lambda/demo",
		"logStreamName":"2026/09/14/[$LATEST]abc",
		"sequenceToken":"`+putResp.NextSequenceToken+`",
		"logEvents":[{"timestamp":1726339200001,"message":"error path"}]
	}`))
	if putRec2.Code != http.StatusOK {
		t.Fatalf("PutLogEvents second batch status=%d body=%s", putRec2.Code, putRec2.Body.String())
	}

	filterOp := contracts.Operation{Name: "FilterLogEvents", Protocol: contracts.JSONProtocol11}
	filterRec := httptest.NewRecorder()
	h.ServeOperation(filterRec, filterOp, []byte(`{
		"logGroupName":"/aws/lambda/demo",
		"filterPattern":"error",
		"limit":10
	}`))
	if filterRec.Code != http.StatusOK {
		t.Fatalf("FilterLogEvents status=%d body=%s", filterRec.Code, filterRec.Body.String())
	}
	var filterResp struct {
		Events []struct {
			LogStreamName string `json:"logStreamName"`
			Message       string `json:"message"`
		} `json:"events"`
	}
	if err := json.Unmarshal(filterRec.Body.Bytes(), &filterResp); err != nil {
		t.Fatalf("decode filter: %v", err)
	}
	if len(filterResp.Events) != 1 || filterResp.Events[0].Message != "error path" {
		t.Fatalf("unexpected FilterLogEvents payload: %+v", filterResp.Events)
	}

	delStreamOp := contracts.Operation{Name: "DeleteLogStream", Protocol: contracts.JSONProtocol11}
	delStreamRec := httptest.NewRecorder()
	h.ServeOperation(delStreamRec, delStreamOp, []byte(`{
		"logGroupName":"/aws/lambda/demo",
		"logStreamName":"2026/09/14/[$LATEST]abc"
	}`))
	if delStreamRec.Code != http.StatusOK {
		t.Fatalf("DeleteLogStream status=%d body=%s", delStreamRec.Code, delStreamRec.Body.String())
	}
	descStreamsRec2 := httptest.NewRecorder()
	h.ServeOperation(descStreamsRec2, descStreamsOp, []byte(`{"logGroupName":"/aws/lambda/demo"}`))
	if descStreamsRec2.Code != http.StatusOK {
		t.Fatalf("DescribeLogStreams after delete status=%d body=%s", descStreamsRec2.Code, descStreamsRec2.Body.String())
	}
	var streamsAfter struct {
		LogStreams []any `json:"logStreams"`
	}
	if err := json.Unmarshal(descStreamsRec2.Body.Bytes(), &streamsAfter); err != nil {
		t.Fatalf("decode streams after delete: %v", err)
	}
	if len(streamsAfter.LogStreams) != 0 {
		t.Fatalf("expected 0 streams after DeleteLogStream, got %d", len(streamsAfter.LogStreams))
	}

	delOp := contracts.Operation{Name: "DeleteLogGroup", Protocol: contracts.JSONProtocol11}
	delRec := httptest.NewRecorder()
	h.ServeOperation(delRec, delOp, []byte(`{"logGroupName":"/aws/lambda/demo"}`))
	if delRec.Code != http.StatusOK {
		t.Fatalf("DeleteLogGroup status=%d body=%s", delRec.Code, delRec.Body.String())
	}
}
