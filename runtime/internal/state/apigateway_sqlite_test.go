package state

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/simulith/simulith/runtime/internal/config"
)

func TestAPIGateway_RestAPICRUD(t *testing.T) {
	ctx := context.Background()
	s, err := OpenSQLite(config.State{
		Driver: "sqlite",
		Path:   filepath.Join(t.TempDir(), "state.db"),
	})
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })

	created := time.Date(2026, 7, 16, 12, 0, 0, 0, time.UTC)
	api := RestAPI{ID: "abc123xyz0", Name: "my-api", Description: "demo", CreatedAt: created}
	if err := s.CreateRestAPI(ctx, api); err != nil {
		t.Fatalf("CreateRestAPI: %v", err)
	}

	got, err := s.GetRestAPI(ctx, "abc123xyz0")
	if err != nil {
		t.Fatalf("GetRestAPI: %v", err)
	}
	if got.Name != "my-api" || got.Description != "demo" {
		t.Fatalf("unexpected api: %+v", got)
	}
	if got.RootResourceID == "" {
		t.Fatal("expected root resource id on create")
	}
	root, err := s.GetResource(ctx, "abc123xyz0", got.RootResourceID)
	if err != nil {
		t.Fatalf("GetResource root: %v", err)
	}
	if root.Path != "/" || root.ParentID != got.RootResourceID {
		t.Fatalf("unexpected root: %+v", root)
	}

	list, err := s.ListRestAPIs(ctx)
	if err != nil {
		t.Fatalf("ListRestAPIs: %v", err)
	}
	if len(list) != 1 || list[0].ID != "abc123xyz0" {
		t.Fatalf("list = %+v", list)
	}

	if err := s.DeleteRestAPI(ctx, "abc123xyz0"); err != nil {
		t.Fatalf("DeleteRestAPI: %v", err)
	}
	if _, err := s.GetRestAPI(ctx, "abc123xyz0"); !errors.Is(err, ErrRestAPINotFound) {
		t.Fatalf("want ErrRestAPINotFound, got %v", err)
	}
}

func TestAPIGateway_ClearAPIGateway(t *testing.T) {
	ctx := context.Background()
	s, err := OpenSQLite(config.State{
		Driver: "sqlite",
		Path:   filepath.Join(t.TempDir(), "state.db"),
	})
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })

	if err := s.CreateRestAPI(ctx, RestAPI{ID: "id1", Name: "a", CreatedAt: time.Now().UTC()}); err != nil {
		t.Fatalf("CreateRestAPI: %v", err)
	}
	if err := s.ClearAPIGateway(ctx); err != nil {
		t.Fatalf("ClearAPIGateway: %v", err)
	}
	list, err := s.ListRestAPIs(ctx)
	if err != nil {
		t.Fatalf("ListRestAPIs: %v", err)
	}
	if len(list) != 0 {
		t.Fatalf("expected empty list, got %d", len(list))
	}
}

func TestAPIGateway_ResourceMethodIntegration(t *testing.T) {
	ctx := context.Background()
	s, err := OpenSQLite(config.State{
		Driver: "sqlite",
		Path:   filepath.Join(t.TempDir(), "state.db"),
	})
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })

	apiID := "api001test"
	if err := s.CreateRestAPI(ctx, RestAPI{ID: apiID, Name: "api", CreatedAt: time.Now().UTC()}); err != nil {
		t.Fatalf("CreateRestAPI: %v", err)
	}
	api, err := s.GetRestAPI(ctx, apiID)
	if err != nil {
		t.Fatalf("GetRestAPI: %v", err)
	}

	proxyID := "resproxy01"
	if err := s.CreateResource(ctx, APIGatewayResource{
		ID: proxyID, RestAPIID: apiID, ParentID: api.RootResourceID, PathPart: "{proxy+}",
	}); err != nil {
		t.Fatalf("CreateResource: %v", err)
	}
	proxy, err := s.GetResource(ctx, apiID, proxyID)
	if err != nil {
		t.Fatalf("GetResource: %v", err)
	}
	if proxy.Path != "/{proxy+}" {
		t.Fatalf("path = %q", proxy.Path)
	}

	if err := s.PutMethod(ctx, APIGatewayMethod{
		RestAPIID: apiID, ResourceID: proxyID, HTTPMethod: "ANY", AuthorizationType: "NONE",
	}); err != nil {
		t.Fatalf("PutMethod: %v", err)
	}

	lambdaURI := "arn:aws:apigateway:us-east-1:lambda:path/2015-03-31/functions/arn:aws:lambda:us-east-1:123456789012:function:demo/invocations"
	if err := s.PutIntegration(ctx, APIGatewayIntegration{
		RestAPIID: apiID, ResourceID: proxyID, HTTPMethod: "ANY",
		Type: "AWS_PROXY", IntegrationHTTPMethod: "POST", URI: lambdaURI,
	}); err != nil {
		t.Fatalf("PutIntegration: %v", err)
	}
	integ, err := s.GetIntegration(ctx, apiID, proxyID, "ANY")
	if err != nil {
		t.Fatalf("GetIntegration: %v", err)
	}
	if integ.URI != lambdaURI || integ.Type != "AWS_PROXY" {
		t.Fatalf("integration = %+v", integ)
	}

	if err := s.DeleteRestAPI(ctx, apiID); err != nil {
		t.Fatalf("DeleteRestAPI: %v", err)
	}
	if _, err := s.GetResource(ctx, apiID, proxyID); !errors.Is(err, ErrResourceNotFound) {
		t.Fatalf("want resource gone, got %v", err)
	}
}

func TestAPIGateway_PersistenceAcrossReopen(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	path := filepath.Join(dir, "state.db")

	s1, err := OpenSQLite(config.State{Driver: "sqlite", Path: path})
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	if err := s1.CreateRestAPI(ctx, RestAPI{ID: "persist01", Name: "keep", CreatedAt: time.Now().UTC()}); err != nil {
		t.Fatalf("CreateRestAPI: %v", err)
	}
	if err := s1.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	s2, err := OpenSQLite(config.State{Driver: "sqlite", Path: path})
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	t.Cleanup(func() { _ = s2.Close() })

	got, err := s2.GetRestAPI(ctx, "persist01")
	if err != nil {
		t.Fatalf("GetRestAPI after reopen: %v", err)
	}
	if got.Name != "keep" {
		t.Fatalf("got %+v", got)
	}
}
