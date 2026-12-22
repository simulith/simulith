package runtime

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/simulith/simulith/runtime/internal/config"
)

func testRuntimeConfig(t *testing.T) config.Runtime {
	t.Helper()
	return config.Runtime{
		State: config.State{
			Driver: "sqlite",
			Path:   filepath.Join(t.TempDir(), "state.db"),
		},
		Auth: config.Auth{Region: "us-east-1"},
	}
}

func startTestHTTPServer(t *testing.T) (*http.Server, string) {
	t.Helper()

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}

	mux := http.NewServeMux()
	closeRoutes, err := RegisterRoutes(mux, testRuntimeConfig(t), slog.Default())
	if err != nil {
		t.Fatalf("register routes: %v", err)
	}
	t.Cleanup(closeRoutes)

	server := &http.Server{
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
	}

	go func() {
		if serveErr := server.Serve(listener); serveErr != nil && serveErr != http.ErrServerClosed {
			t.Errorf("serve: %v", serveErr)
		}
	}()

	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		if shutdownErr := server.Shutdown(ctx); shutdownErr != nil {
			t.Errorf("shutdown: %v", shutdownErr)
		}
	})

	return server, "http://" + listener.Addr().String()
}

func TestHTTPServer_acceptsHealthCheck(t *testing.T) {
	t.Parallel()

	_, baseURL := startTestHTTPServer(t)

	resp, err := http.Get(baseURL + "/health")
	if err != nil {
		t.Fatalf("get health: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected status 200, got %d", resp.StatusCode)
	}
	if ct := resp.Header.Get("Content-Type"); ct != "application/json" {
		t.Fatalf("expected application/json, got %q", ct)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}

	var payload map[string]any
	if err := json.Unmarshal(body, &payload); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if payload["status"] != "ok" {
		t.Fatalf("expected status ok, got %q", payload["status"])
	}
	if _, ok := payload["lambdaInvoke"].(map[string]any); !ok {
		t.Fatal("expected lambdaInvoke object in health response")
	}
}

func TestHTTPServer_s3VirtualHostedGetObject(t *testing.T) {
	t.Parallel()

	_, baseURL := startTestHTTPServer(t)
	bucket := "demo-tf-smoke-1787107520255"
	key := "demo-network-state"
	stateJSON := `{"version":4,"serial":1}`

	createReq, err := http.NewRequest(http.MethodPut, baseURL+"/"+bucket, nil)
	if err != nil {
		t.Fatalf("create request: %v", err)
	}
	createResp, err := http.DefaultClient.Do(createReq)
	if err != nil {
		t.Fatalf("create bucket: %v", err)
	}
	createResp.Body.Close()
	if createResp.StatusCode != http.StatusOK {
		t.Fatalf("CreateBucket status = %d", createResp.StatusCode)
	}

	putReq, err := http.NewRequest(http.MethodPut, baseURL+"/"+bucket+"/"+key, strings.NewReader(stateJSON))
	if err != nil {
		t.Fatalf("put request: %v", err)
	}
	putReq.Header.Set("Content-Type", "application/json")
	putResp, err := http.DefaultClient.Do(putReq)
	if err != nil {
		t.Fatalf("put object: %v", err)
	}
	putResp.Body.Close()
	if putResp.StatusCode != http.StatusOK {
		t.Fatalf("PutObject status = %d", putResp.StatusCode)
	}

	getReq, err := http.NewRequest(http.MethodGet, baseURL+"/"+key, nil)
	if err != nil {
		t.Fatalf("get request: %v", err)
	}
	getReq.Host = bucket + ".127.0.0.1.sslip.io"
	getResp, err := http.DefaultClient.Do(getReq)
	if err != nil {
		t.Fatalf("virtual-hosted GetObject: %v", err)
	}
	defer getResp.Body.Close()
	got, err := io.ReadAll(getResp.Body)
	if err != nil {
		t.Fatalf("read GetObject: %v", err)
	}
	if getResp.StatusCode != http.StatusOK {
		t.Fatalf("virtual-hosted GetObject status = %d body=%s", getResp.StatusCode, got)
	}
	if string(got) != stateJSON {
		t.Fatalf("virtual-hosted GetObject body = %q", got)
	}

	headReq, err := http.NewRequest(http.MethodHead, baseURL+"/"+key, nil)
	if err != nil {
		t.Fatalf("head request: %v", err)
	}
	headReq.Host = bucket + ".127.0.0.1.sslip.io"
	headResp, err := http.DefaultClient.Do(headReq)
	if err != nil {
		t.Fatalf("virtual-hosted HeadObject: %v", err)
	}
	headResp.Body.Close()
	if headResp.StatusCode != http.StatusOK {
		t.Fatalf("virtual-hosted HeadObject status = %d", headResp.StatusCode)
	}
	if headResp.Header.Get("Content-Length") != strconv.Itoa(len(stateJSON)) {
		t.Fatalf("virtual-hosted HeadObject Content-Length = %q", headResp.Header.Get("Content-Length"))
	}
}

func TestHTTPServer_gracefulShutdown(t *testing.T) {
	t.Parallel()

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}

	mux := http.NewServeMux()
	closeRoutes, err := RegisterRoutes(mux, testRuntimeConfig(t), slog.Default())
	if err != nil {
		t.Fatalf("register routes: %v", err)
	}
	defer closeRoutes()

	server := &http.Server{
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
	}

	go func() {
		_ = server.Serve(listener)
	}()

	baseURL := "http://" + listener.Addr().String()
	resp, err := http.Get(baseURL + "/health")
	if err != nil {
		t.Fatalf("get health before shutdown: %v", err)
	}
	resp.Body.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	if err := server.Shutdown(ctx); err != nil {
		t.Fatalf("shutdown: %v", err)
	}

	_, err = http.Get(baseURL + "/health")
	if err == nil {
		t.Fatal("expected request error after shutdown")
	}
}

func TestHTTPServer_bindErrorWhenPortInUse(t *testing.T) {
	t.Parallel()

	occupied, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen occupied: %v", err)
	}
	defer occupied.Close()

	mux := http.NewServeMux()
	closeRoutes, err := RegisterRoutes(mux, testRuntimeConfig(t), slog.Default())
	if err != nil {
		t.Fatalf("register routes: %v", err)
	}
	defer closeRoutes()

	server := &http.Server{
		Addr:              occupied.Addr().String(),
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		errCh <- server.ListenAndServe()
	}()

	select {
	case serveErr := <-errCh:
		if serveErr == nil {
			t.Fatal("expected bind error")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for bind error")
	}
}

func TestRegisterRoutes_awsJSONDescribeTable(t *testing.T) {
	t.Parallel()

	_, baseURL := startTestHTTPServer(t)

	createBody := strings.NewReader(`{
		"TableName":"demo",
		"KeySchema":[{"AttributeName":"Id","KeyType":"HASH"}],
		"AttributeDefinitions":[{"AttributeName":"Id","AttributeType":"S"}]
	}`)
	createReq, err := http.NewRequest(http.MethodPost, baseURL+"/", createBody)
	if err != nil {
		t.Fatalf("new create request: %v", err)
	}
	createReq.Header.Set("Content-Type", "application/x-amz-json-1.0")
	createReq.Header.Set("X-Amz-Target", "DynamoDB_20120810.CreateTable")
	createResp, err := http.DefaultClient.Do(createReq)
	if err != nil {
		t.Fatalf("post create table: %v", err)
	}
	createResp.Body.Close()
	if createResp.StatusCode != http.StatusOK {
		t.Fatalf("create expected 200, got %d", createResp.StatusCode)
	}

	body := strings.NewReader(`{"TableName":"demo"}`)
	req, err := http.NewRequest(http.MethodPost, baseURL+"/", body)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	req.Header.Set("Content-Type", "application/x-amz-json-1.0")
	req.Header.Set("X-Amz-Target", "DynamoDB_20120810.DescribeTable")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("post describe table: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected status 200, got %d", resp.StatusCode)
	}
	if ct := resp.Header.Get("Content-Type"); ct != "application/x-amz-json-1.0" {
		t.Fatalf("expected aws json 1.0 content type, got %q", ct)
	}
}

func TestRegisterRoutes_awsJSONPutGetItem(t *testing.T) {
	t.Parallel()

	_, baseURL := startTestHTTPServer(t)

	createBody := strings.NewReader(`{
		"TableName":"demo",
		"KeySchema":[{"AttributeName":"Id","KeyType":"HASH"}],
		"AttributeDefinitions":[{"AttributeName":"Id","AttributeType":"S"}]
	}`)
	createReq, err := http.NewRequest(http.MethodPost, baseURL+"/", createBody)
	if err != nil {
		t.Fatalf("new create request: %v", err)
	}
	createReq.Header.Set("Content-Type", "application/x-amz-json-1.0")
	createReq.Header.Set("X-Amz-Target", "DynamoDB_20120810.CreateTable")
	createResp, err := http.DefaultClient.Do(createReq)
	if err != nil {
		t.Fatalf("post create table: %v", err)
	}
	createResp.Body.Close()
	if createResp.StatusCode != http.StatusOK {
		t.Fatalf("create expected 200, got %d", createResp.StatusCode)
	}

	putBody := strings.NewReader(`{"TableName":"demo","Item":{"Id":{"S":"x"},"Val":{"N":"99"}}}`)
	putReq, err := http.NewRequest(http.MethodPost, baseURL+"/", putBody)
	if err != nil {
		t.Fatalf("new put request: %v", err)
	}
	putReq.Header.Set("Content-Type", "application/x-amz-json-1.0")
	putReq.Header.Set("X-Amz-Target", "DynamoDB_20120810.PutItem")
	putResp, err := http.DefaultClient.Do(putReq)
	if err != nil {
		t.Fatalf("post put item: %v", err)
	}
	putResp.Body.Close()
	if putResp.StatusCode != http.StatusOK {
		t.Fatalf("put expected 200, got %d", putResp.StatusCode)
	}

	getBody := strings.NewReader(`{"TableName":"demo","Key":{"Id":{"S":"x"}}}`)
	getReq, err := http.NewRequest(http.MethodPost, baseURL+"/", getBody)
	if err != nil {
		t.Fatalf("new get request: %v", err)
	}
	getReq.Header.Set("Content-Type", "application/x-amz-json-1.0")
	getReq.Header.Set("X-Amz-Target", "DynamoDB_20120810.GetItem")
	getResp, err := http.DefaultClient.Do(getReq)
	if err != nil {
		t.Fatalf("post get item: %v", err)
	}
	defer getResp.Body.Close()
	if getResp.StatusCode != http.StatusOK {
		t.Fatalf("get expected 200, got %d", getResp.StatusCode)
	}

	var payload map[string]any
	if err := json.NewDecoder(getResp.Body).Decode(&payload); err != nil {
		t.Fatalf("decode get body: %v", err)
	}
	item, ok := payload["Item"].(map[string]any)
	if !ok {
		t.Fatalf("expected Item in response")
	}
	val, ok := item["Val"].(map[string]any)
	if !ok || val["N"] != "99" {
		t.Fatalf("unexpected Val: %v", item["Val"])
	}
}

// TestSmoke_MVP is an end-to-end smoke over the registered HTTP routes (no AWS CLI).
// CI and local validation: go test ./internal/runtime -run TestSmoke_MVP -count=1
func TestSmoke_MVP(t *testing.T) {
	_, baseURL := startTestHTTPServer(t)

	t.Run("health", func(t *testing.T) {
		resp, err := http.Get(baseURL + "/health")
		if err != nil {
			t.Fatalf("get health: %v", err)
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("status: got %d", resp.StatusCode)
		}
	})

	t.Run("ssm_put_get", func(t *testing.T) {
		putBody := strings.NewReader(`{
			"Name":"/smoke/param",
			"Value":"smoke-value",
			"Type":"String",
			"Overwrite":true
		}`)
		putReq, err := http.NewRequest(http.MethodPost, baseURL+"/", putBody)
		if err != nil {
			t.Fatalf("new put request: %v", err)
		}
		putReq.Header.Set("Content-Type", "application/x-amz-json-1.1")
		putReq.Header.Set("X-Amz-Target", "AmazonSSM.PutParameter")
		putResp, err := http.DefaultClient.Do(putReq)
		if err != nil {
			t.Fatalf("put parameter: %v", err)
		}
		putResp.Body.Close()
		if putResp.StatusCode != http.StatusOK {
			t.Fatalf("put expected 200, got %d", putResp.StatusCode)
		}

		getBody := strings.NewReader(`{"Name":"/smoke/param"}`)
		getReq, err := http.NewRequest(http.MethodPost, baseURL+"/", getBody)
		if err != nil {
			t.Fatalf("new get request: %v", err)
		}
		getReq.Header.Set("Content-Type", "application/x-amz-json-1.1")
		getReq.Header.Set("X-Amz-Target", "AmazonSSM.GetParameter")
		getResp, err := http.DefaultClient.Do(getReq)
		if err != nil {
			t.Fatalf("get parameter: %v", err)
		}
		defer getResp.Body.Close()
		if getResp.StatusCode != http.StatusOK {
			t.Fatalf("get expected 200, got %d", getResp.StatusCode)
		}
		var out struct {
			Parameter struct {
				Value string `json:"Value"`
			} `json:"Parameter"`
		}
		if err := json.NewDecoder(getResp.Body).Decode(&out); err != nil {
			t.Fatalf("decode: %v", err)
		}
		if out.Parameter.Value != "smoke-value" {
			t.Fatalf("value: got %q", out.Parameter.Value)
		}

		batchBody := strings.NewReader(`{"Names":["/smoke/param","/smoke/missing"]}`)
		batchReq, err := http.NewRequest(http.MethodPost, baseURL+"/", batchBody)
		if err != nil {
			t.Fatalf("new get-parameters request: %v", err)
		}
		batchReq.Header.Set("Content-Type", "application/x-amz-json-1.1")
		batchReq.Header.Set("X-Amz-Target", "AmazonSSM.GetParameters")
		batchResp, err := http.DefaultClient.Do(batchReq)
		if err != nil {
			t.Fatalf("get parameters: %v", err)
		}
		defer batchResp.Body.Close()
		if batchResp.StatusCode != http.StatusOK {
			t.Fatalf("get parameters expected 200, got %d", batchResp.StatusCode)
		}
		var batchOut struct {
			Parameters []struct {
				Name string `json:"Name"`
			} `json:"Parameters"`
			InvalidParameters []string `json:"InvalidParameters"`
		}
		if err := json.NewDecoder(batchResp.Body).Decode(&batchOut); err != nil {
			t.Fatalf("decode batch: %v", err)
		}
		if len(batchOut.Parameters) != 1 || batchOut.Parameters[0].Name != "/smoke/param" {
			t.Fatalf("batch parameters: %+v", batchOut.Parameters)
		}
		if len(batchOut.InvalidParameters) != 1 {
			t.Fatalf("batch invalid: %v", batchOut.InvalidParameters)
		}

		pathBody := strings.NewReader(`{"Path":"/smoke","Recursive":true}`)
		pathReq, err := http.NewRequest(http.MethodPost, baseURL+"/", pathBody)
		if err != nil {
			t.Fatalf("new get-parameters-by-path request: %v", err)
		}
		pathReq.Header.Set("Content-Type", "application/x-amz-json-1.1")
		pathReq.Header.Set("X-Amz-Target", "AmazonSSM.GetParametersByPath")
		pathResp, err := http.DefaultClient.Do(pathReq)
		if err != nil {
			t.Fatalf("get parameters by path: %v", err)
		}
		defer pathResp.Body.Close()
		if pathResp.StatusCode != http.StatusOK {
			t.Fatalf("get parameters by path expected 200, got %d", pathResp.StatusCode)
		}

		delBody := strings.NewReader(`{"Name":"/smoke/param"}`)
		delReq, err := http.NewRequest(http.MethodPost, baseURL+"/", delBody)
		if err != nil {
			t.Fatalf("new delete request: %v", err)
		}
		delReq.Header.Set("Content-Type", "application/x-amz-json-1.1")
		delReq.Header.Set("X-Amz-Target", "AmazonSSM.DeleteParameter")
		delResp, err := http.DefaultClient.Do(delReq)
		if err != nil {
			t.Fatalf("delete parameter: %v", err)
		}
		delResp.Body.Close()
		if delResp.StatusCode != http.StatusOK {
			t.Fatalf("delete expected 200, got %d", delResp.StatusCode)
		}

		getAfterDelBody := strings.NewReader(`{"Name":"/smoke/param"}`)
		getAfterDelReq, err := http.NewRequest(http.MethodPost, baseURL+"/", getAfterDelBody)
		if err != nil {
			t.Fatalf("new get after delete request: %v", err)
		}
		getAfterDelReq.Header.Set("Content-Type", "application/x-amz-json-1.1")
		getAfterDelReq.Header.Set("X-Amz-Target", "AmazonSSM.GetParameter")
		getAfterDelResp, err := http.DefaultClient.Do(getAfterDelReq)
		if err != nil {
			t.Fatalf("get after delete: %v", err)
		}
		defer getAfterDelResp.Body.Close()
		if getAfterDelResp.StatusCode != http.StatusBadRequest {
			t.Fatalf("get after delete expected 400, got %d", getAfterDelResp.StatusCode)
		}
	})

	t.Run("cloudwatch_logs_put_describe_delete", func(t *testing.T) {
		createGroupBody := strings.NewReader(`{"logGroupName":"/smoke/logs"}`)
		createGroupReq, err := http.NewRequest(http.MethodPost, baseURL+"/", createGroupBody)
		if err != nil {
			t.Fatalf("new create log group request: %v", err)
		}
		createGroupReq.Header.Set("Content-Type", "application/x-amz-json-1.1")
		createGroupReq.Header.Set("X-Amz-Target", "Logs_20140328.CreateLogGroup")
		createGroupResp, err := http.DefaultClient.Do(createGroupReq)
		if err != nil {
			t.Fatalf("create log group: %v", err)
		}
		createGroupResp.Body.Close()
		if createGroupResp.StatusCode != http.StatusOK {
			t.Fatalf("create log group expected 200, got %d", createGroupResp.StatusCode)
		}

		createStreamBody := strings.NewReader(`{"logGroupName":"/smoke/logs","logStreamName":"stream1"}`)
		createStreamReq, err := http.NewRequest(http.MethodPost, baseURL+"/", createStreamBody)
		if err != nil {
			t.Fatalf("new create log stream request: %v", err)
		}
		createStreamReq.Header.Set("Content-Type", "application/x-amz-json-1.1")
		createStreamReq.Header.Set("X-Amz-Target", "Logs_20140328.CreateLogStream")
		createStreamResp, err := http.DefaultClient.Do(createStreamReq)
		if err != nil {
			t.Fatalf("create log stream: %v", err)
		}
		createStreamResp.Body.Close()
		if createStreamResp.StatusCode != http.StatusOK {
			t.Fatalf("create log stream expected 200, got %d", createStreamResp.StatusCode)
		}

		putEventsBody := strings.NewReader(`{"logGroupName":"/smoke/logs","logStreamName":"stream1","logEvents":[{"timestamp":1726339200000,"message":"smoke"}]}`)
		putEventsReq, err := http.NewRequest(http.MethodPost, baseURL+"/", putEventsBody)
		if err != nil {
			t.Fatalf("new put log events request: %v", err)
		}
		putEventsReq.Header.Set("Content-Type", "application/x-amz-json-1.1")
		putEventsReq.Header.Set("X-Amz-Target", "Logs_20140328.PutLogEvents")
		putEventsResp, err := http.DefaultClient.Do(putEventsReq)
		if err != nil {
			t.Fatalf("put log events: %v", err)
		}
		putEventsResp.Body.Close()
		if putEventsResp.StatusCode != http.StatusOK {
			t.Fatalf("put log events expected 200, got %d", putEventsResp.StatusCode)
		}

		delBody := strings.NewReader(`{"logGroupName":"/smoke/logs"}`)
		delReq, err := http.NewRequest(http.MethodPost, baseURL+"/", delBody)
		if err != nil {
			t.Fatalf("new delete log group request: %v", err)
		}
		delReq.Header.Set("Content-Type", "application/x-amz-json-1.1")
		delReq.Header.Set("X-Amz-Target", "Logs_20140328.DeleteLogGroup")
		delResp, err := http.DefaultClient.Do(delReq)
		if err != nil {
			t.Fatalf("delete log group: %v", err)
		}
		delResp.Body.Close()
		if delResp.StatusCode != http.StatusOK {
			t.Fatalf("delete log group expected 200, got %d", delResp.StatusCode)
		}
	})

	t.Run("secretsmanager_create_get_delete", func(t *testing.T) {
		createBody := strings.NewReader(`{"Name":"smoke-secret","SecretString":"smoke-value"}`)
		createReq, err := http.NewRequest(http.MethodPost, baseURL+"/", createBody)
		if err != nil {
			t.Fatalf("new create secret request: %v", err)
		}
		createReq.Header.Set("Content-Type", "application/x-amz-json-1.1")
		createReq.Header.Set("X-Amz-Target", "SecretsManager.CreateSecret")
		createResp, err := http.DefaultClient.Do(createReq)
		if err != nil {
			t.Fatalf("create secret: %v", err)
		}
		createResp.Body.Close()
		if createResp.StatusCode != http.StatusOK {
			t.Fatalf("create secret expected 200, got %d", createResp.StatusCode)
		}

		getBody := strings.NewReader(`{"SecretId":"smoke-secret"}`)
		getReq, err := http.NewRequest(http.MethodPost, baseURL+"/", getBody)
		if err != nil {
			t.Fatalf("new get secret request: %v", err)
		}
		getReq.Header.Set("Content-Type", "application/x-amz-json-1.1")
		getReq.Header.Set("X-Amz-Target", "SecretsManager.GetSecretValue")
		getResp, err := http.DefaultClient.Do(getReq)
		if err != nil {
			t.Fatalf("get secret: %v", err)
		}
		defer getResp.Body.Close()
		if getResp.StatusCode != http.StatusOK {
			t.Fatalf("get secret expected 200, got %d", getResp.StatusCode)
		}

		delBody := strings.NewReader(`{"SecretId":"smoke-secret","ForceDeleteWithoutRecovery":true}`)
		delReq, err := http.NewRequest(http.MethodPost, baseURL+"/", delBody)
		if err != nil {
			t.Fatalf("new delete secret request: %v", err)
		}
		delReq.Header.Set("Content-Type", "application/x-amz-json-1.1")
		delReq.Header.Set("X-Amz-Target", "SecretsManager.DeleteSecret")
		delResp, err := http.DefaultClient.Do(delReq)
		if err != nil {
			t.Fatalf("delete secret: %v", err)
		}
		delResp.Body.Close()
		if delResp.StatusCode != http.StatusOK {
			t.Fatalf("delete secret expected 200, got %d", delResp.StatusCode)
		}
	})

	t.Run("dynamodb_put_get", func(t *testing.T) {
		createBody := strings.NewReader(`{
			"TableName":"smoke",
			"KeySchema":[{"AttributeName":"Id","KeyType":"HASH"}],
			"AttributeDefinitions":[{"AttributeName":"Id","AttributeType":"S"}]
		}`)
		createReq, err := http.NewRequest(http.MethodPost, baseURL+"/", createBody)
		if err != nil {
			t.Fatalf("new create request: %v", err)
		}
		createReq.Header.Set("Content-Type", "application/x-amz-json-1.0")
		createReq.Header.Set("X-Amz-Target", "DynamoDB_20120810.CreateTable")
		createResp, err := http.DefaultClient.Do(createReq)
		if err != nil {
			t.Fatalf("create table: %v", err)
		}
		createResp.Body.Close()
		if createResp.StatusCode != http.StatusOK {
			t.Fatalf("create expected 200, got %d", createResp.StatusCode)
		}

		putBody := strings.NewReader(`{"TableName":"smoke","Item":{"Id":{"S":"1"},"Val":{"S":"ok"}}}`)
		putReq, err := http.NewRequest(http.MethodPost, baseURL+"/", putBody)
		if err != nil {
			t.Fatalf("new put request: %v", err)
		}
		putReq.Header.Set("Content-Type", "application/x-amz-json-1.0")
		putReq.Header.Set("X-Amz-Target", "DynamoDB_20120810.PutItem")
		putResp, err := http.DefaultClient.Do(putReq)
		if err != nil {
			t.Fatalf("put item: %v", err)
		}
		putResp.Body.Close()
		if putResp.StatusCode != http.StatusOK {
			t.Fatalf("put expected 200, got %d", putResp.StatusCode)
		}

		getBody := strings.NewReader(`{"TableName":"smoke","Key":{"Id":{"S":"1"}}}`)
		getReq, err := http.NewRequest(http.MethodPost, baseURL+"/", getBody)
		if err != nil {
			t.Fatalf("new get request: %v", err)
		}
		getReq.Header.Set("Content-Type", "application/x-amz-json-1.0")
		getReq.Header.Set("X-Amz-Target", "DynamoDB_20120810.GetItem")
		getResp, err := http.DefaultClient.Do(getReq)
		if err != nil {
			t.Fatalf("get item: %v", err)
		}
		defer getResp.Body.Close()
		if getResp.StatusCode != http.StatusOK {
			t.Fatalf("get expected 200, got %d", getResp.StatusCode)
		}

		listBody := strings.NewReader(`{}`)
		listReq, err := http.NewRequest(http.MethodPost, baseURL+"/", listBody)
		if err != nil {
			t.Fatalf("new list-tables request: %v", err)
		}
		listReq.Header.Set("Content-Type", "application/x-amz-json-1.0")
		listReq.Header.Set("X-Amz-Target", "DynamoDB_20120810.ListTables")
		listResp, err := http.DefaultClient.Do(listReq)
		if err != nil {
			t.Fatalf("list tables: %v", err)
		}
		defer listResp.Body.Close()
		if listResp.StatusCode != http.StatusOK {
			t.Fatalf("list-tables expected 200, got %d", listResp.StatusCode)
		}
		var listOut struct {
			TableNames []string `json:"TableNames"`
		}
		if err := json.NewDecoder(listResp.Body).Decode(&listOut); err != nil {
			t.Fatalf("decode list-tables: %v", err)
		}
		found := false
		for _, n := range listOut.TableNames {
			if n == "smoke" {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("list-tables missing smoke: %v", listOut.TableNames)
		}

		delTableBody := strings.NewReader(`{"TableName":"smoke"}`)
		delTableReq, err := http.NewRequest(http.MethodPost, baseURL+"/", delTableBody)
		if err != nil {
			t.Fatalf("new delete-table request: %v", err)
		}
		delTableReq.Header.Set("Content-Type", "application/x-amz-json-1.0")
		delTableReq.Header.Set("X-Amz-Target", "DynamoDB_20120810.DeleteTable")
		delTableResp, err := http.DefaultClient.Do(delTableReq)
		if err != nil {
			t.Fatalf("delete table: %v", err)
		}
		delTableResp.Body.Close()
		if delTableResp.StatusCode != http.StatusOK {
			t.Fatalf("delete-table expected 200, got %d", delTableResp.StatusCode)
		}

		descAfterBody := strings.NewReader(`{"TableName":"smoke"}`)
		descAfterReq, err := http.NewRequest(http.MethodPost, baseURL+"/", descAfterBody)
		if err != nil {
			t.Fatalf("new describe after delete request: %v", err)
		}
		descAfterReq.Header.Set("Content-Type", "application/x-amz-json-1.0")
		descAfterReq.Header.Set("X-Amz-Target", "DynamoDB_20120810.DescribeTable")
		descAfterResp, err := http.DefaultClient.Do(descAfterReq)
		if err != nil {
			t.Fatalf("describe after delete: %v", err)
		}
		descAfterResp.Body.Close()
		if descAfterResp.StatusCode != http.StatusBadRequest {
			t.Fatalf("describe after delete expected 400, got %d", descAfterResp.StatusCode)
		}
	})

	t.Run("sqs_create_queue", func(t *testing.T) {
		body := strings.NewReader("Action=CreateQueue&QueueName=smoke-queue&Version=2012-11-05")
		req, err := http.NewRequest(http.MethodPost, baseURL+"/", body)
		if err != nil {
			t.Fatalf("new request: %v", err)
		}
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Host = "127.0.0.1:4566"
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("create queue: %v", err)
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("expected 200, got %d", resp.StatusCode)
		}
		raw, err := io.ReadAll(resp.Body)
		if err != nil {
			t.Fatalf("read body: %v", err)
		}
		if !strings.Contains(string(raw), "CreateQueueResponse") {
			t.Fatalf("unexpected body: %s", raw)
		}
	})
}

func TestRegisterRoutes_unknownPathReturns404(t *testing.T) {
	t.Parallel()

	_, baseURL := startTestHTTPServer(t)

	resp, err := http.Get(baseURL + "/unknown")
	if err != nil {
		t.Fatalf("get unknown: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("expected status 404, got %d", resp.StatusCode)
	}
}
