package lambda

import (
	"strings"
	"testing"

	"github.com/simulith/simulith/runtime/internal/config"
	"github.com/simulith/simulith/runtime/internal/state"
)

func TestLambdaInvokeEnv_injectsEndpointURL(t *testing.T) {
	h := NewHandler(nil, config.Auth{Region: "us-east-1"}, nil, "0.0.0.0", "4566")
	fn := state.LambdaFunction{
		FunctionName: "demo",
		FunctionArn:  "arn:aws:lambda:us-east-1:000000000000:function:demo",
		MemorySize:   128,
		Runtime:      "nodejs20.x",
		Environment: map[string]string{
			"ENDPOINT":          "https://dynamodb.us-east-1.amazonaws.com",
			"ACCESS_KEY_ID":     "AKIAREAL",
			"SECRET_ACCESS_KEY": "real-secret",
		},
	}
	env := lambdaInvokeEnv(h, fn, "us-east-1")
	want := map[string]string{
		"AWS_ENDPOINT_URL":    "http://127.0.0.1:4566",
		"ENDPOINT":            "http://127.0.0.1:4566",
		"AWS_ACCESS_KEY_ID":   "test",
		"AWS_SECRET_ACCESS_KEY": "test",
		"ACCESS_KEY_ID":       "test",
		"SECRET_ACCESS_KEY":   "test",
	}
	got := map[string]string{}
	for _, e := range env {
		k, v, ok := strings.Cut(e, "=")
		if ok {
			got[k] = v
		}
	}
	for k, v := range want {
		if got[k] != v {
			t.Fatalf("env[%q]=%q want %q; full env=%v", k, got[k], v, env)
		}
	}
}

func TestMergedNodeEnvPaths_format(t *testing.T) {
	paths := mergedNodeEnvPaths(t.TempDir())
	for _, p := range paths {
		if !strings.HasPrefix(p, "NODE_PATH=") {
			t.Fatalf("unexpected env entry: %q", p)
		}
	}
}

