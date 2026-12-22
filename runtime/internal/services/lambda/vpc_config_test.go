package lambda

import (
	"archive/zip"
	"bytes"
	"encoding/base64"
	"encoding/json"
	"net"
	"net/http"
	"testing"
)

const proxyProbeHandler = `const net = require('net');
exports.handler = async () => {
  const endpoint = process.env.RDS_PROXY_ENDPOINT || '';
  const sep = endpoint.lastIndexOf(':');
  const host = sep >= 0 ? endpoint.slice(0, sep) : endpoint;
  const port = sep >= 0 ? Number(endpoint.slice(sep + 1)) : 5432;
  return new Promise((resolve, reject) => {
    const socket = net.connect(port, host, () => {
      socket.end();
      resolve({ connected: true, endpoint });
    });
    socket.on('error', reject);
    setTimeout(() => reject(new Error('timeout')), 5000);
  });
};
`

func makeProxyProbeZip(t *testing.T) string {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, err := zw.Create("index.js")
	if err != nil {
		t.Fatalf("zip create: %v", err)
	}
	if _, err := w.Write([]byte(proxyProbeHandler)); err != nil {
		t.Fatalf("zip write: %v", err)
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("zip close: %v", err)
	}
	return base64.StdEncoding.EncodeToString(buf.Bytes())
}

func TestUpdateFunctionConfiguration_vpcConfig(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)
	doRequest(h, http.MethodPost, "/2015-03-31/functions", createFunctionBody(t, "vpc-fn"))

	rec := doRequest(h, http.MethodPut, "/2015-03-31/functions/vpc-fn/configuration",
		`{"VpcConfig":{"SubnetIds":["subnet-4","subnet-5","subnet-6"],"SecurityGroupIds":["sg-proxy","sg-secrets"]}}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body=%s", rec.Code, rec.Body.String())
	}
	var resp functionConfiguration
	if err := json.NewDecoder(rec.Body).Decode(&resp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if resp.VpcConfig == nil || len(resp.VpcConfig.SubnetIds) != 3 || len(resp.VpcConfig.SecurityGroupIds) != 2 {
		t.Fatalf("unexpected VpcConfig: %+v", resp.VpcConfig)
	}

	rec = doRequest(h, http.MethodGet, "/2015-03-31/functions/vpc-fn/configuration", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("get status = %d", rec.Code)
	}
	if err := json.NewDecoder(rec.Body).Decode(&resp); err != nil {
		t.Fatalf("decode get: %v", err)
	}
	if resp.VpcConfig == nil || resp.VpcConfig.SubnetIds[0] != "subnet-4" {
		t.Fatalf("persisted VpcConfig: %+v", resp.VpcConfig)
	}
}

func TestCreateFunction_withVpcConfig(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)
	body := createFunctionBody(t, "vpc-create-fn")
	var payload map[string]any
	if err := json.Unmarshal([]byte(body), &payload); err != nil {
		t.Fatalf("unmarshal body: %v", err)
	}
	payload["VpcConfig"] = map[string]any{
		"SubnetIds":        []string{"subnet-a"},
		"SecurityGroupIds": []string{"sg-a"},
	}
	encoded, _ := json.Marshal(payload)

	rec := doRequest(h, http.MethodPost, "/2015-03-31/functions", string(encoded))
	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201; body=%s", rec.Code, rec.Body.String())
	}
	var resp functionConfiguration
	if err := json.NewDecoder(rec.Body).Decode(&resp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if resp.VpcConfig == nil || resp.VpcConfig.SubnetIds[0] != "subnet-a" {
		t.Fatalf("VpcConfig: %+v", resp.VpcConfig)
	}
}

func TestInvoke_vpcFunction_reachesProxyEndpoint(t *testing.T) {
	if !nodeAvailable() {
		t.Skip("node not on PATH")
	}
	t.Parallel()

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer ln.Close()
	proxyAddr := ln.Addr().String()
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		_ = conn.Close()
	}()

	h := newTestHandler(t)
	zipB64 := makeProxyProbeZip(t)
	body := map[string]any{
		"FunctionName": "vpc-probe-fn",
		"Runtime":      "nodejs20.x",
		"Handler":      "index.handler",
		"Role":         "arn:aws:iam::000000000000:role/lambda",
		"Timeout":      10,
		"Code":         map[string]any{"ZipFile": zipB64},
		"VpcConfig": map[string]any{
			"SubnetIds":        []string{"subnet-4"},
			"SecurityGroupIds": []string{"sg-proxy"},
		},
		"Environment": map[string]any{
			"Variables": map[string]string{
				"RDS_PROXY_ENDPOINT": proxyAddr,
			},
		},
	}
	payload, _ := json.Marshal(body)
	createRec := doRequest(h, http.MethodPost, "/2015-03-31/functions", string(payload))
	if createRec.Code != http.StatusCreated {
		t.Fatalf("create status = %d, body=%s", createRec.Code, createRec.Body.String())
	}

	rec := doRequest(h, http.MethodPost, "/2015-03-31/functions/vpc-probe-fn/invocations", `{}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("invoke status = %d, body=%s", rec.Code, rec.Body.String())
	}
	if fnErr := rec.Header().Get(headerFunctionError); fnErr != "" {
		t.Fatalf("function error %s, body=%s, logs=%s", fnErr, rec.Body.String(), rec.Header().Get(headerLogResult))
	}
	var out struct {
		Connected bool   `json:"connected"`
		Endpoint  string `json:"endpoint"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&out); err != nil {
		t.Fatalf("decode invoke: %v body=%s", err, rec.Body.String())
	}
	if !out.Connected || out.Endpoint != proxyAddr {
		t.Fatalf("unexpected invoke result: %+v", out)
	}
}
