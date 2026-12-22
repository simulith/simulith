package lambda

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestRuntimeNodeAvailable_readsHealthLambdaInvoke(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"status": "ok",
			"lambdaInvoke": map[string]bool{
				"node":    false,
				"python3": false,
			},
		})
	}))
	t.Cleanup(srv.Close)

	env := &env{ctx: context.Background(), simulithEndpoint: srv.URL}
	if runtimeNodeAvailable(env) {
		t.Fatal("expected node unavailable when health reports false")
	}
}

func TestRuntimeNodeAvailable_readsHealthNodeTrue(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"status": "ok",
			"lambdaInvoke": map[string]bool{
				"node": true,
			},
		})
	}))
	t.Cleanup(srv.Close)

	env := &env{ctx: context.Background(), simulithEndpoint: srv.URL}
	if !runtimeNodeAvailable(env) {
		t.Fatal("expected node available when health reports true")
	}
}
