package protocol_test

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/simulith/simulith/runtime/internal/config"
	"github.com/simulith/simulith/runtime/internal/protocol"
	apigatewaysvc "github.com/simulith/simulith/runtime/internal/services/apigateway"
	lambdasvc "github.com/simulith/simulith/runtime/internal/services/lambda"
	s3svc "github.com/simulith/simulith/runtime/internal/services/s3"
	"github.com/simulith/simulith/runtime/internal/state"
)

func TestRootHandler_lambdaPathsBeforeS3(t *testing.T) {
	t.Parallel()

	store, err := state.OpenSQLite(config.State{
		Driver: "sqlite",
		Path:   filepath.Join(t.TempDir(), "state.db"),
	})
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })
	if err := store.EnsureLambdaLayout(nil); err != nil {
		t.Fatalf("EnsureLambdaLayout: %v", err)
	}

	auth := config.Auth{Region: "us-east-1"}
	root := protocol.NewRootHandler(
		nil, // cognito JWKS
		nil, // cloudfront REST
		nil, // route53 REST
		nil, // schemas REST
		s3svc.NewHandler(nil, auth, store),
		lambdasvc.NewHandler(nil, auth, store, "127.0.0.1", "4566"),
		apigatewaysvc.NewHandler(nil, auth, store),
		http.NotFoundHandler(),
	)

	req := httptest.NewRequest(http.MethodGet, "/2015-03-31/event-source-mappings?FunctionName=fn", nil)
	rec := httptest.NewRecorder()
	root.ServeHTTP(rec, req)

	if rec.Code == http.StatusNotFound {
		t.Fatalf("expected Lambda handler, got 404")
	}
	ct := rec.Header().Get("Content-Type")
	if ct != "application/json" {
		t.Fatalf("expected JSON from Lambda, got content-type %q body=%s", ct, rec.Body.String())
	}
	if rec.Body.String() == "" {
		t.Fatal("expected JSON body from Lambda list ESM")
	}
}
