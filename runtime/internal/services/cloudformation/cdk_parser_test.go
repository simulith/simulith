package cloudformation

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/simulith/simulith/runtime/internal/state"
)

func TestCreateStackCDKPermissiveYAML(t *testing.T) {
	t.Parallel()
	store, h := testHandler(t)

	// Minimal zip payload (content is not executed).
	zipFile := "UEsDBBQACAgIAIdO51QAAAAAAAAAAAAAAAAJAAAAdGVzdC50eHQAAAAA"
	template := `
AWSTemplateFormatVersion: "2010-09-09"
Description: cdk-like
Parameters:
  Stage:
    Type: String
    Default: dev
Conditions:
  IncludeExtra: !Equals [!Ref Stage, "prod"]
Resources:
  AppBucket:
    Type: AWS::S3::Bucket
    Properties:
      Tags:
        - Key: stage
          Value: !Ref Stage
  AppRole:
    Type: AWS::IAM::Role
    Properties:
      AssumeRolePolicyDocument:
        Version: "2012-10-17"
        Statement:
          - Effect: Allow
            Principal:
              Service: lambda.amazonaws.com
            Action: sts:AssumeRole
  AppRoleDefaultPolicy:
    Type: AWS::IAM::Policy
    Properties:
      PolicyName: app-default
      Roles:
        - !Ref AppRole
      PolicyDocument:
        Version: "2012-10-17"
        Statement:
          - Effect: Allow
            Action: logs:CreateLogGroup
            Resource: "*"
  AppFunction:
    Type: AWS::Lambda::Function
    Properties:
      Handler: index.handler
      Runtime: nodejs20.x
      Timeout: 3
      Role: !GetAtt AppRole.Arn
      Code:
        ZipFile: "` + zipFile + `"
      Environment:
        Variables:
          STAGE: !If
            - IncludeExtra
            - !Ref Stage
            - !Ref "AWS::NoValue"
  ExtraBucket:
    Type: AWS::S3::Bucket
    Condition: IncludeExtra
  CDKMetadata:
    Type: AWS::CDK::Metadata
    Properties:
      Analytics: v2:deflate64:test
  AutoDelete:
    Type: Custom::S3AutoDeleteObjects
    Properties:
      BucketName: !Ref AppBucket
`

	rec := httptest.NewRecorder()
	h.ServeOperation(rec, httptest.NewRequest(http.MethodPost, "/", nil), cfnOp("ValidateTemplate"), url.Values{
		"TemplateBody": {template},
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("ValidateTemplate status=%d body=%s", rec.Code, rec.Body.String())
	}

	rec = httptest.NewRecorder()
	h.ServeOperation(rec, httptest.NewRequest(http.MethodPost, "/", nil), cfnOp("CreateStack"), url.Values{
		"StackName":    {"cdk-app"},
		"TemplateBody": {template},
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("CreateStack status=%d body=%s", rec.Code, rec.Body.String())
	}

	ctx := context.Background()
	resources, err := store.ListStackResources(ctx, "cdk-app")
	if err != nil {
		t.Fatalf("ListStackResources: %v", err)
	}
	byLogical := map[string]state.StoredCFNStackResource{}
	for _, res := range resources {
		byLogical[res.LogicalResourceID] = res
	}
	for _, id := range []string{"AppBucket", "AppRole", "AppRoleDefaultPolicy", "AppFunction", "CDKMetadata", "AutoDelete"} {
		res, ok := byLogical[id]
		if !ok || res.Status != "CREATE_COMPLETE" {
			t.Fatalf("resource %s: %+v", id, res)
		}
	}
	if _, ok := byLogical["ExtraBucket"]; ok {
		t.Fatal("false condition resource was created")
	}
	if byLogical["CDKMetadata"].PhysicalResourceID != "noop-CDKMetadata" {
		t.Fatalf("metadata physical id: %s", byLogical["CDKMetadata"].PhysicalResourceID)
	}
	if byLogical["AutoDelete"].PhysicalResourceID != "noop-AutoDelete" {
		t.Fatalf("custom physical id: %s", byLogical["AutoDelete"].PhysicalResourceID)
	}

	role, err := store.GetRole(ctx, "AppRole")
	if err != nil || role == nil {
		t.Fatalf("GetRole: %v", err)
	}
	policy, err := store.GetRolePolicy(ctx, "AppRole", "app-default")
	if err != nil || policy == nil || !strings.Contains(policy.Document, "logs:CreateLogGroup") {
		t.Fatalf("GetRolePolicy: %v %+v", err, policy)
	}
	fn, err := store.GetFunction(ctx, "AppFunction")
	if err != nil {
		t.Fatalf("GetFunction: %v", err)
	}
	if _, ok := fn.Environment["STAGE"]; ok {
		t.Fatalf("STAGE should be omitted, env=%v", fn.Environment)
	}
	if fn.Timeout != 3 {
		t.Fatalf("timeout: %d", fn.Timeout)
	}

	rec = httptest.NewRecorder()
	h.ServeOperation(rec, httptest.NewRequest(http.MethodPost, "/", nil), cfnOp("DeleteStack"), url.Values{
		"StackName": {"cdk-app"},
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("DeleteStack status=%d body=%s", rec.Code, rec.Body.String())
	}
	if _, err := store.GetFunction(ctx, "AppFunction"); err == nil {
		t.Fatal("function still exists after delete")
	}
	if _, err := store.GetRole(ctx, "AppRole"); err == nil {
		t.Fatal("role still exists after delete")
	}
}

func TestCreateStackRejectsUnsupportedPrimaryType(t *testing.T) {
	t.Parallel()
	store, h := testHandler(t)
	template := `{"Resources":{"Cluster":{"Type":"AWS::ECS::Cluster","Properties":{"ClusterName":"x"}}}}`

	rec := httptest.NewRecorder()
	h.ServeOperation(rec, httptest.NewRequest(http.MethodPost, "/", nil), cfnOp("ValidateTemplate"), url.Values{
		"TemplateBody": {template},
	})
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "unsupported resource type") {
		t.Fatalf("ValidateTemplate status=%d body=%s", rec.Code, rec.Body.String())
	}

	rec = httptest.NewRecorder()
	h.ServeOperation(rec, httptest.NewRequest(http.MethodPost, "/", nil), cfnOp("CreateStack"), url.Values{
		"StackName":    {"ddb"},
		"TemplateBody": {template},
	})
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "unsupported resource type") {
		t.Fatalf("CreateStack status=%d body=%s", rec.Code, rec.Body.String())
	}
	if _, err := store.GetStack(context.Background(), "ddb"); err == nil {
		t.Fatal("failed stack was kept")
	}
}
