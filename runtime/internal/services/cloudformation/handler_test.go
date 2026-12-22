package cloudformation

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/simulith/simulith/runtime/internal/config"
	"github.com/simulith/simulith/runtime/internal/contracts"
	"github.com/simulith/simulith/runtime/internal/state"
)

func testHandler(t *testing.T) (*state.SQLiteStore, *Handler) {
	t.Helper()
	store, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: ":memory:"})
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })
	h := NewHandler(store, HandlerDeps{
		IAM:        store,
		Lambda:     store,
		APIGW:      store,
		Events:     store,
		S3:         store,
		Logs:       store,
		DynamoDB:   store,
		EC2:        store,
	}, "us-east-1", "123456789012")
	return store, h
}

func cfnOp(name string) contracts.QueryOperation {
	return contracts.QueryOperation{Name: name, EndpointPrefix: "cloudformation", APIVersion: contracts.CFNAPIVersion}
}

func TestStackLifecycle(t *testing.T) {
	t.Parallel()
	_, h := testHandler(t)

	template := `{"AWSTemplateFormatVersion":"2010-09-09","Resources":{}}`

	create := url.Values{
		"StackName":                          {"hello-serverless-dev"},
		"TemplateBody":                       {template},
		"Capabilities.member.1":              {"CAPABILITY_IAM"},
		"Parameters.member.1.ParameterKey":   {"Stage"},
		"Parameters.member.1.ParameterValue": {"dev"},
	}
	rec := httptest.NewRecorder()
	h.ServeOperation(rec, httptest.NewRequest(http.MethodPost, "/", nil), cfnOp("CreateStack"), create)
	if rec.Code != http.StatusOK {
		t.Fatalf("CreateStack status=%d body=%s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "arn:aws:cloudformation:us-east-1:123456789012:stack/hello-serverless-dev/") {
		t.Fatalf("CreateStack missing stack arn: %s", rec.Body.String())
	}

	rec2 := httptest.NewRecorder()
	h.ServeOperation(rec2, httptest.NewRequest(http.MethodPost, "/", nil), cfnOp("DescribeStacks"), url.Values{"StackName": {"hello-serverless-dev"}})
	if rec2.Code != http.StatusOK {
		t.Fatalf("DescribeStacks status=%d body=%s", rec2.Code, rec2.Body.String())
	}
	body := rec2.Body.String()
	if !strings.Contains(body, "CREATE_COMPLETE") || !strings.Contains(body, "hello-serverless-dev") {
		t.Fatalf("DescribeStacks unexpected body: %s", body)
	}
	if !strings.Contains(body, "<ParameterKey>Stage</ParameterKey>") {
		t.Fatalf("DescribeStacks missing parameter: %s", body)
	}

	rec3 := httptest.NewRecorder()
	h.ServeOperation(rec3, httptest.NewRequest(http.MethodPost, "/", nil), cfnOp("DescribeStackEvents"), url.Values{"StackName": {"hello-serverless-dev"}})
	if rec3.Code != http.StatusOK || !strings.Contains(rec3.Body.String(), "CREATE_COMPLETE") {
		t.Fatalf("DescribeStackEvents status=%d body=%s", rec3.Code, rec3.Body.String())
	}

	updatedTemplate := `{"AWSTemplateFormatVersion":"2010-09-09","Resources":{}}`
	update := url.Values{
		"StackName":    {"hello-serverless-dev"},
		"TemplateBody": {updatedTemplate},
	}
	rec4 := httptest.NewRecorder()
	h.ServeOperation(rec4, httptest.NewRequest(http.MethodPost, "/", nil), cfnOp("UpdateStack"), update)
	if rec4.Code != http.StatusOK {
		t.Fatalf("UpdateStack status=%d body=%s", rec4.Code, rec4.Body.String())
	}

	rec5 := httptest.NewRecorder()
	h.ServeOperation(rec5, httptest.NewRequest(http.MethodPost, "/", nil), cfnOp("DescribeStacks"), url.Values{"StackName": {"hello-serverless-dev"}})
	if rec5.Code != http.StatusOK || !strings.Contains(rec5.Body.String(), "UPDATE_COMPLETE") {
		t.Fatalf("DescribeStacks after update status=%d body=%s", rec5.Code, rec5.Body.String())
	}

	rec6 := httptest.NewRecorder()
	h.ServeOperation(rec6, httptest.NewRequest(http.MethodPost, "/", nil), cfnOp("DeleteStack"), url.Values{"StackName": {"hello-serverless-dev"}})
	if rec6.Code != http.StatusOK {
		t.Fatalf("DeleteStack status=%d body=%s", rec6.Code, rec6.Body.String())
	}

	rec7 := httptest.NewRecorder()
	h.ServeOperation(rec7, httptest.NewRequest(http.MethodPost, "/", nil), cfnOp("DescribeStacks"), url.Values{"StackName": {"hello-serverless-dev"}})
	if rec7.Code != http.StatusBadRequest || !strings.Contains(rec7.Body.String(), "does not exist") {
		t.Fatalf("DescribeStacks after delete should 404: status=%d body=%s", rec7.Code, rec7.Body.String())
	}
}

func TestProvisionIAMLambda(t *testing.T) {
	t.Parallel()
	store, h := testHandler(t)

	// Minimal zip payload (content is not executed in this test).
	zipFile := "UEsDBBQACAgIAIdO51QAAAAAAAAAAAAAAAAJAAAAdGVzdC50eHQAAAAA"

	template := `{
  "AWSTemplateFormatVersion": "2010-09-09",
  "Resources": {
    "HelloRole": {
      "Type": "AWS::IAM::Role",
      "Properties": {
        "RoleName": "hello-cfn-role",
        "AssumeRolePolicyDocument": "{\"Version\":\"2012-10-17\",\"Statement\":[{\"Effect\":\"Allow\",\"Principal\":{\"Service\":\"lambda.amazonaws.com\"},\"Action\":\"sts:AssumeRole\"}]}"
      }
    },
    "HelloFunction": {
      "Type": "AWS::Lambda::Function",
      "DependsOn": ["HelloRole"],
      "Properties": {
        "FunctionName": "hello-cfn-fn",
        "Handler": "index.handler",
        "Role": {"Fn::GetAtt": ["HelloRole", "Arn"]},
        "Runtime": "nodejs20.x",
        "Code": {"ZipFile": "` + zipFile + `"}
      }
    }
  }
}`

	create := url.Values{
		"StackName":             {"hello-provision"},
		"TemplateBody":          {template},
		"Capabilities.member.1": {"CAPABILITY_IAM"},
	}
	rec := httptest.NewRecorder()
	h.ServeOperation(rec, httptest.NewRequest(http.MethodPost, "/", nil), cfnOp("CreateStack"), create)
	if rec.Code != http.StatusOK {
		t.Fatalf("CreateStack status=%d body=%s", rec.Code, rec.Body.String())
	}

	rec2 := httptest.NewRecorder()
	h.ServeOperation(rec2, httptest.NewRequest(http.MethodPost, "/", nil), cfnOp("DescribeStackResources"), url.Values{"StackName": {"hello-provision"}})
	if rec2.Code != http.StatusOK {
		t.Fatalf("DescribeStackResources status=%d body=%s", rec2.Code, rec2.Body.String())
	}
	body := rec2.Body.String()
	if !strings.Contains(body, "HelloRole") || !strings.Contains(body, "AWS::IAM::Role") {
		t.Fatalf("missing IAM role resource: %s", body)
	}
	if !strings.Contains(body, "HelloFunction") || !strings.Contains(body, "AWS::Lambda::Function") {
		t.Fatalf("missing Lambda resource: %s", body)
	}

	ctx := context.Background()
	role, err := store.GetRole(ctx, "hello-cfn-role")
	if err != nil {
		t.Fatalf("GetRole: %v", err)
	}
	if role.ARN == "" {
		t.Fatal("expected IAM role ARN")
	}
	fn, err := store.GetFunction(ctx, "hello-cfn-fn")
	if err != nil {
		t.Fatalf("GetFunction: %v", err)
	}
	if fn.Role != role.ARN {
		t.Fatalf("lambda role=%q want %q", fn.Role, role.ARN)
	}

	rec3 := httptest.NewRecorder()
	h.ServeOperation(rec3, httptest.NewRequest(http.MethodPost, "/", nil), cfnOp("DeleteStack"), url.Values{"StackName": {"hello-provision"}})
	if rec3.Code != http.StatusOK {
		t.Fatalf("DeleteStack status=%d body=%s", rec3.Code, rec3.Body.String())
	}
	if _, err := store.GetRole(ctx, "hello-cfn-role"); err == nil {
		t.Fatal("IAM role should be deleted")
	}
	if _, err := store.GetFunction(ctx, "hello-cfn-fn"); err == nil {
		t.Fatal("Lambda function should be deleted")
	}
}

func TestProvisionS3Bucket(t *testing.T) {
	t.Parallel()
	store, h := testHandler(t)

	template := `{
  "AWSTemplateFormatVersion": "2010-09-09",
  "Resources": {
    "DeployBucket": {
      "Type": "AWS::S3::Bucket",
      "Properties": {
        "BucketName": "hello-cfn-deploy-bucket",
        "PublicAccessBlockConfiguration": {
          "BlockPublicAcls": true,
          "BlockPublicPolicy": true,
          "IgnorePublicAcls": true,
          "RestrictPublicBuckets": true
        }
      }
    }
  }
}`

	create := url.Values{
		"StackName":    {"s3-provision"},
		"TemplateBody": {template},
	}
	rec := httptest.NewRecorder()
	h.ServeOperation(rec, httptest.NewRequest(http.MethodPost, "/", nil), cfnOp("CreateStack"), create)
	if rec.Code != http.StatusOK {
		t.Fatalf("CreateStack status=%d body=%s", rec.Code, rec.Body.String())
	}

	rec2 := httptest.NewRecorder()
	h.ServeOperation(rec2, httptest.NewRequest(http.MethodPost, "/", nil), cfnOp("DescribeStackResources"), url.Values{"StackName": {"s3-provision"}})
	if rec2.Code != http.StatusOK {
		t.Fatalf("DescribeStackResources status=%d body=%s", rec2.Code, rec2.Body.String())
	}
	body := rec2.Body.String()
	if !strings.Contains(body, "DeployBucket") || !strings.Contains(body, "AWS::S3::Bucket") {
		t.Fatalf("missing S3 bucket resource: %s", body)
	}
	if !strings.Contains(body, "hello-cfn-deploy-bucket") {
		t.Fatalf("missing bucket physical id: %s", body)
	}

	ctx := context.Background()
	bucket, err := store.GetBucket(ctx, "hello-cfn-deploy-bucket")
	if err != nil {
		t.Fatalf("GetBucket: %v", err)
	}
	if bucket.Name != "hello-cfn-deploy-bucket" {
		t.Fatalf("bucket name=%q", bucket.Name)
	}

	if _, err := store.PutObject(ctx, "hello-cfn-deploy-bucket", "artifact.zip", []byte("zip"), "application/zip"); err != nil {
		t.Fatalf("PutObject: %v", err)
	}

	rec3 := httptest.NewRecorder()
	h.ServeOperation(rec3, httptest.NewRequest(http.MethodPost, "/", nil), cfnOp("DeleteStack"), url.Values{"StackName": {"s3-provision"}})
	if rec3.Code != http.StatusOK {
		t.Fatalf("DeleteStack status=%d body=%s", rec3.Code, rec3.Body.String())
	}
	if _, err := store.GetBucket(ctx, "hello-cfn-deploy-bucket"); err == nil {
		t.Fatal("S3 bucket should be deleted after stack delete")
	}
}

func TestProvisionS3BucketPolicy(t *testing.T) {
	t.Parallel()
	store, h := testHandler(t)

	template := `{
  "AWSTemplateFormatVersion": "2010-09-09",
  "Resources": {
    "DeployBucket": {
      "Type": "AWS::S3::Bucket",
      "Properties": {
        "BucketName": "hello-cfn-policy-bucket"
      }
    },
    "DeployBucketPolicy": {
      "Type": "AWS::S3::BucketPolicy",
      "Properties": {
        "Bucket": {"Ref": "DeployBucket"},
        "PolicyDocument": {
          "Statement": [{
            "Effect": "Deny",
            "Principal": "*",
            "Action": "s3:*",
            "Resource": {
              "Fn::Join": ["", ["arn:aws:s3:::", {"Ref": "DeployBucket"}, "/*"]]
            },
            "Condition": {
              "Bool": {"aws:SecureTransport": false}
            }
          }]
        }
      }
    }
  }
}`

	create := url.Values{
		"StackName":    {"s3-policy-provision"},
		"TemplateBody": {template},
	}
	rec := httptest.NewRecorder()
	h.ServeOperation(rec, httptest.NewRequest(http.MethodPost, "/", nil), cfnOp("CreateStack"), create)
	if rec.Code != http.StatusOK {
		t.Fatalf("CreateStack status=%d body=%s", rec.Code, rec.Body.String())
	}

	rec2 := httptest.NewRecorder()
	h.ServeOperation(rec2, httptest.NewRequest(http.MethodPost, "/", nil), cfnOp("DescribeStackResources"), url.Values{"StackName": {"s3-policy-provision"}})
	if rec2.Code != http.StatusOK {
		t.Fatalf("DescribeStackResources status=%d body=%s", rec2.Code, rec2.Body.String())
	}
	body := rec2.Body.String()
	if !strings.Contains(body, "DeployBucketPolicy") || !strings.Contains(body, "AWS::S3::BucketPolicy") {
		t.Fatalf("missing bucket policy resource: %s", body)
	}

	recDesc := httptest.NewRecorder()
	h.ServeOperation(recDesc, httptest.NewRequest(http.MethodPost, "/", nil), cfnOp("DescribeStackResource"), url.Values{
		"StackName":         {"s3-policy-provision"},
		"LogicalResourceId": {"DeployBucketPolicy"},
	})
	if recDesc.Code != http.StatusOK {
		t.Fatalf("DescribeStackResource status=%d body=%s", recDesc.Code, recDesc.Body.String())
	}
	if !strings.Contains(recDesc.Body.String(), "AWS::S3::BucketPolicy") {
		t.Fatalf("DescribeStackResource missing type: %s", recDesc.Body.String())
	}

	ctx := context.Background()
	policy, err := store.GetBucketPolicy(ctx, "hello-cfn-policy-bucket")
	if err != nil {
		t.Fatalf("GetBucketPolicy: %v", err)
	}
	if !strings.Contains(policy, "aws:SecureTransport") || !strings.Contains(policy, "hello-cfn-policy-bucket") {
		t.Fatalf("unexpected policy JSON: %s", policy)
	}

	rec3 := httptest.NewRecorder()
	h.ServeOperation(rec3, httptest.NewRequest(http.MethodPost, "/", nil), cfnOp("DeleteStack"), url.Values{"StackName": {"s3-policy-provision"}})
	if rec3.Code != http.StatusOK {
		t.Fatalf("DeleteStack status=%d body=%s", rec3.Code, rec3.Body.String())
	}
	if _, err := store.GetBucketPolicy(ctx, "hello-cfn-policy-bucket"); err == nil {
		t.Fatal("bucket policy should be deleted")
	}
	if _, err := store.GetBucket(ctx, "hello-cfn-policy-bucket"); err == nil {
		t.Fatal("S3 bucket should be deleted after stack delete")
	}
}

func TestProvisionLambdaLayerVersion(t *testing.T) {
	t.Parallel()
	store, h := testHandler(t)

	ctx := context.Background()
	if _, err := store.CreateBucket(ctx, "hello-cfn-layer-bucket"); err != nil {
		t.Fatalf("CreateBucket: %v", err)
	}
	layerZip := []byte("PK\x03\x04fake-layer-zip")
	if _, err := store.PutObject(ctx, "hello-cfn-layer-bucket", "layers/layer.zip", layerZip, "application/zip"); err != nil {
		t.Fatalf("PutObject: %v", err)
	}

	template := `{
  "AWSTemplateFormatVersion": "2010-09-09",
  "Resources": {
    "DeployBucket": {
      "Type": "AWS::S3::Bucket",
      "Properties": {
        "BucketName": "hello-cfn-layer-bucket"
      }
    },
    "SharedLayer": {
      "Type": "AWS::Lambda::LayerVersion",
      "DependsOn": ["DeployBucket"],
      "Properties": {
        "LayerName": "hello-cfn-layer",
        "Description": "CFN layer test",
        "CompatibleRuntimes": ["nodejs20.x"],
        "Content": {
          "S3Bucket": {"Ref": "DeployBucket"},
          "S3Key": "layers/layer.zip"
        }
      }
    }
  }
}`

	create := url.Values{
		"StackName":    {"layer-provision"},
		"TemplateBody": {template},
	}
	rec := httptest.NewRecorder()
	h.ServeOperation(rec, httptest.NewRequest(http.MethodPost, "/", nil), cfnOp("CreateStack"), create)
	if rec.Code != http.StatusOK {
		t.Fatalf("CreateStack status=%d body=%s", rec.Code, rec.Body.String())
	}

	rec2 := httptest.NewRecorder()
	h.ServeOperation(rec2, httptest.NewRequest(http.MethodPost, "/", nil), cfnOp("DescribeStackResources"), url.Values{"StackName": {"layer-provision"}})
	if rec2.Code != http.StatusOK {
		t.Fatalf("DescribeStackResources status=%d body=%s", rec2.Code, rec2.Body.String())
	}
	body := rec2.Body.String()
	if !strings.Contains(body, "SharedLayer") || !strings.Contains(body, "AWS::Lambda::LayerVersion") {
		t.Fatalf("missing layer resource: %s", body)
	}
	if !strings.Contains(body, "arn:aws:lambda:us-east-1:123456789012:layer:hello-cfn-layer:1") {
		t.Fatalf("missing layer ARN physical id: %s", body)
	}

	layer, err := store.GetLayerVersion(ctx, "hello-cfn-layer", 1)
	if err != nil {
		t.Fatalf("GetLayerVersion: %v", err)
	}
	if layer.LayerName != "hello-cfn-layer" {
		t.Fatalf("layer name=%q", layer.LayerName)
	}
	if len(layer.CompatibleRuntimes) != 1 || layer.CompatibleRuntimes[0] != "nodejs20.x" {
		t.Fatalf("compatible runtimes=%v", layer.CompatibleRuntimes)
	}

	rec3 := httptest.NewRecorder()
	h.ServeOperation(rec3, httptest.NewRequest(http.MethodPost, "/", nil), cfnOp("DeleteStack"), url.Values{"StackName": {"layer-provision"}})
	if rec3.Code != http.StatusOK {
		t.Fatalf("DeleteStack status=%d body=%s", rec3.Code, rec3.Body.String())
	}
	if _, err := store.GetLayerVersion(ctx, "hello-cfn-layer", 1); err == nil {
		t.Fatal("layer version should be deleted")
	}
}

func TestUpdateStackPreservesS3DeploymentBucket(t *testing.T) {
	t.Parallel()
	store, h := testHandler(t)
	ctx := context.Background()

	bucketOnlyTemplate := `{
  "AWSTemplateFormatVersion": "2010-09-09",
  "Resources": {
    "ServerlessDeploymentBucket": {
      "Type": "AWS::S3::Bucket",
      "Properties": {
        "PublicAccessBlockConfiguration": {
          "BlockPublicAcls": true,
          "BlockPublicPolicy": true,
          "IgnorePublicAcls": true,
          "RestrictPublicBuckets": true
        }
      }
    }
  }
}`

	create := url.Values{
		"StackName":    {"serverless-update-bucket"},
		"TemplateBody": {bucketOnlyTemplate},
	}
	rec := httptest.NewRecorder()
	h.ServeOperation(rec, httptest.NewRequest(http.MethodPost, "/", nil), cfnOp("CreateStack"), create)
	if rec.Code != http.StatusOK {
		t.Fatalf("CreateStack status=%d body=%s", rec.Code, rec.Body.String())
	}

	recRes := httptest.NewRecorder()
	h.ServeOperation(recRes, httptest.NewRequest(http.MethodPost, "/", nil), cfnOp("DescribeStackResources"), url.Values{"StackName": {"serverless-update-bucket"}})
	if recRes.Code != http.StatusOK {
		t.Fatalf("DescribeStackResources status=%d body=%s", recRes.Code, recRes.Body.String())
	}
	body := recRes.Body.String()
	if !strings.Contains(body, "ServerlessDeploymentBucket") {
		t.Fatalf("missing deployment bucket resource: %s", body)
	}
	bucketName := extractPhysicalID(body, "ServerlessDeploymentBucket")
	if bucketName == "" {
		t.Fatal("could not parse deployment bucket physical id")
	}

	layerZip := []byte("PK\x03\x04fake-layer-zip")
	if _, err := store.PutObject(ctx, bucketName, "serverless/layer.zip", layerZip, "application/zip"); err != nil {
		t.Fatalf("PutObject: %v", err)
	}

	fullTemplate := `{
  "AWSTemplateFormatVersion": "2010-09-09",
  "Resources": {
    "ServerlessDeploymentBucket": {
      "Type": "AWS::S3::Bucket",
      "Properties": {
        "PublicAccessBlockConfiguration": {
          "BlockPublicAcls": true,
          "BlockPublicPolicy": true,
          "IgnorePublicAcls": true,
          "RestrictPublicBuckets": true
        }
      }
    },
    "SharedLayer": {
      "Type": "AWS::Lambda::LayerVersion",
      "DependsOn": ["ServerlessDeploymentBucket"],
      "Properties": {
        "LayerName": "serverless-update-layer",
        "CompatibleRuntimes": ["nodejs20.x"],
        "Content": {
          "S3Bucket": {"Ref": "ServerlessDeploymentBucket"},
          "S3Key": "serverless/layer.zip"
        }
      }
    }
  }
}`

	update := url.Values{
		"StackName":    {"serverless-update-bucket"},
		"TemplateBody": {fullTemplate},
	}
	recUpdate := httptest.NewRecorder()
	h.ServeOperation(recUpdate, httptest.NewRequest(http.MethodPost, "/", nil), cfnOp("UpdateStack"), update)
	if recUpdate.Code != http.StatusOK {
		t.Fatalf("UpdateStack status=%d body=%s", recUpdate.Code, recUpdate.Body.String())
	}

	recAfter := httptest.NewRecorder()
	h.ServeOperation(recAfter, httptest.NewRequest(http.MethodPost, "/", nil), cfnOp("DescribeStackResources"), url.Values{"StackName": {"serverless-update-bucket"}})
	if recAfter.Code != http.StatusOK {
		t.Fatalf("DescribeStackResources after update status=%d body=%s", recAfter.Code, recAfter.Body.String())
	}
	afterBody := recAfter.Body.String()
	if got := extractPhysicalID(afterBody, "ServerlessDeploymentBucket"); got != bucketName {
		t.Fatalf("bucket physical id changed: got %q want %q", got, bucketName)
	}
	if !strings.Contains(afterBody, "SharedLayer") || !strings.Contains(afterBody, "AWS::Lambda::LayerVersion") {
		t.Fatalf("missing layer resource after update: %s", afterBody)
	}

	if _, _, err := store.GetObject(ctx, bucketName, "serverless/layer.zip"); err != nil {
		t.Fatalf("deployment artifact missing after update: %v", err)
	}
	layer, err := store.GetLayerVersion(ctx, "serverless-update-layer", 1)
	if err != nil {
		t.Fatalf("GetLayerVersion: %v", err)
	}
	if layer.LayerName != "serverless-update-layer" {
		t.Fatalf("layer name=%q", layer.LayerName)
	}
}

func extractPhysicalID(describeBody, logicalID string) string {
	marker := "<LogicalResourceId>" + logicalID + "</LogicalResourceId>"
	i := strings.Index(describeBody, marker)
	if i < 0 {
		return ""
	}
	rest := describeBody[i:]
	start := strings.Index(rest, "<PhysicalResourceId>")
	if start < 0 {
		return ""
	}
	start += len("<PhysicalResourceId>")
	end := strings.Index(rest[start:], "</PhysicalResourceId>")
	if end < 0 {
		return ""
	}
	return rest[start : start+end]
}

func TestGetTemplate(t *testing.T) {
	t.Parallel()
	_, h := testHandler(t)
	template := `{"AWSTemplateFormatVersion":"2010-09-09","Resources":{}}`
	stackName := "get-template-stack"
	vals := url.Values{"StackName": {stackName}, "TemplateBody": {template}}
	rec := httptest.NewRecorder()
	h.ServeOperation(rec, httptest.NewRequest(http.MethodPost, "/", nil), cfnOp("CreateStack"), vals)
	if rec.Code != http.StatusOK {
		t.Fatalf("CreateStack: %d %s", rec.Code, rec.Body.String())
	}

	recGet := httptest.NewRecorder()
	h.ServeOperation(recGet, httptest.NewRequest(http.MethodPost, "/", nil), cfnOp("GetTemplate"), url.Values{"StackName": {stackName}})
	if recGet.Code != http.StatusOK {
		t.Fatalf("GetTemplate: %d %s", recGet.Code, recGet.Body.String())
	}
	body := recGet.Body.String()
	if !strings.Contains(body, "<TemplateBody>") || !strings.Contains(body, "AWSTemplateFormatVersion") {
		t.Fatalf("GetTemplate missing body: %s", body)
	}
}

func TestProvisionLogsLogGroup(t *testing.T) {
	t.Parallel()
	store, h := testHandler(t)
	logGroupName := "/aws/lambda/auth-api-auth-dev-auth"
	template := fmt.Sprintf(`{
  "AWSTemplateFormatVersion": "2010-09-09",
  "Resources": {
    "AuthLogGroup": {
      "Type": "AWS::Logs::LogGroup",
      "Properties": {
        "LogGroupName": %q,
        "RetentionInDays": 14
      }
    }
  }
}`, logGroupName)
	stackName := "logs-loggroup-stack"
	vals := url.Values{"StackName": {stackName}, "TemplateBody": {template}}
	rec := httptest.NewRecorder()
	h.ServeOperation(rec, httptest.NewRequest(http.MethodPost, "/", nil), cfnOp("CreateStack"), vals)
	if rec.Code != http.StatusOK {
		t.Fatalf("CreateStack: %d %s", rec.Code, rec.Body.String())
	}

	recDesc := httptest.NewRecorder()
	h.ServeOperation(recDesc, httptest.NewRequest(http.MethodPost, "/", nil), cfnOp("DescribeStackResources"), url.Values{"StackName": {stackName}})
	if recDesc.Code != http.StatusOK {
		t.Fatalf("DescribeStackResources: %d %s", recDesc.Code, recDesc.Body.String())
	}
	descBody := recDesc.Body.String()
	if !strings.Contains(descBody, "AuthLogGroup") || !strings.Contains(descBody, "AWS::Logs::LogGroup") {
		t.Fatalf("missing log group resource: %s", descBody)
	}
	if got := extractPhysicalID(descBody, "AuthLogGroup"); got != logGroupName {
		t.Fatalf("physical ID=%q want %q", got, logGroupName)
	}
	group, err := store.GetLogGroup(context.Background(), logGroupName)
	if err != nil {
		t.Fatalf("GetLogGroup after CreateStack: %v", err)
	}
	if group.Name != logGroupName {
		t.Fatalf("stored group name=%q", group.Name)
	}
	if group.RetentionInDays == nil || *group.RetentionInDays != 14 {
		t.Fatalf("retention=%v want 14", group.RetentionInDays)
	}

	recDel := httptest.NewRecorder()
	h.ServeOperation(recDel, httptest.NewRequest(http.MethodPost, "/", nil), cfnOp("DeleteStack"), url.Values{"StackName": {stackName}})
	if recDel.Code != http.StatusOK {
		t.Fatalf("DeleteStack: %d %s", recDel.Code, recDel.Body.String())
	}
	if _, err := store.GetLogGroup(context.Background(), logGroupName); !errors.Is(err, state.ErrCloudWatchLogGroupNotFound) {
		t.Fatalf("expected log group deleted, got err=%v", err)
	}
}

func TestProvisionLambdaVersion(t *testing.T) {
	t.Parallel()
	store, h := testHandler(t)

	zipFile := "UEsDBBQACAgIAIdO51QAAAAAAAAAAAAAAAAJAAAAdGVzdC50eHQAAAAA"
	template := `{
  "AWSTemplateFormatVersion": "2010-09-09",
  "Resources": {
    "HelloRole": {
      "Type": "AWS::IAM::Role",
      "Properties": {
        "RoleName": "hello-version-role",
        "AssumeRolePolicyDocument": "{\"Version\":\"2012-10-17\",\"Statement\":[{\"Effect\":\"Allow\",\"Principal\":{\"Service\":\"lambda.amazonaws.com\"},\"Action\":\"sts:AssumeRole\"}]}"
      }
    },
    "HelloFunction": {
      "Type": "AWS::Lambda::Function",
      "DependsOn": ["HelloRole"],
      "Properties": {
        "FunctionName": "hello-version-fn",
        "Handler": "index.handler",
        "Role": {"Fn::GetAtt": ["HelloRole", "Arn"]},
        "Runtime": "nodejs20.x",
        "Code": {"ZipFile": "` + zipFile + `"}
      }
    },
    "HelloFunctionVersion": {
      "Type": "AWS::Lambda::Version",
      "DependsOn": ["HelloFunction"],
      "Properties": {
        "FunctionName": {"Ref": "HelloFunction"},
        "Description": "CFN version test"
      }
    }
  }
}`

	create := url.Values{
		"StackName":             {"lambda-version-provision"},
		"TemplateBody":          {template},
		"Capabilities.member.1": {"CAPABILITY_IAM"},
	}
	rec := httptest.NewRecorder()
	h.ServeOperation(rec, httptest.NewRequest(http.MethodPost, "/", nil), cfnOp("CreateStack"), create)
	if rec.Code != http.StatusOK {
		t.Fatalf("CreateStack status=%d body=%s", rec.Code, rec.Body.String())
	}

	recDesc := httptest.NewRecorder()
	h.ServeOperation(recDesc, httptest.NewRequest(http.MethodPost, "/", nil), cfnOp("DescribeStackResources"), url.Values{"StackName": {"lambda-version-provision"}})
	if recDesc.Code != http.StatusOK {
		t.Fatalf("DescribeStackResources status=%d body=%s", recDesc.Code, recDesc.Body.String())
	}
	descBody := recDesc.Body.String()
	if !strings.Contains(descBody, "HelloFunctionVersion") || !strings.Contains(descBody, "AWS::Lambda::Version") {
		t.Fatalf("missing version resource: %s", descBody)
	}
	wantARN := "arn:aws:lambda:us-east-1:123456789012:function:hello-version-fn:1"
	if got := extractPhysicalID(descBody, "HelloFunctionVersion"); got != wantARN {
		t.Fatalf("physical ID=%q want %q", got, wantARN)
	}

	ctx := context.Background()
	versions, err := store.ListFunctionVersions(ctx, "hello-version-fn")
	if err != nil {
		t.Fatalf("ListFunctionVersions: %v", err)
	}
	if len(versions) != 1 || versions[0].Version != 1 {
		t.Fatalf("expected 1 published version, got %+v", versions)
	}

	recDel := httptest.NewRecorder()
	h.ServeOperation(recDel, httptest.NewRequest(http.MethodPost, "/", nil), cfnOp("DeleteStack"), url.Values{"StackName": {"lambda-version-provision"}})
	if recDel.Code != http.StatusOK {
		t.Fatalf("DeleteStack status=%d body=%s", recDel.Code, recDel.Body.String())
	}
	versions, err = store.ListFunctionVersions(ctx, "hello-version-fn")
	if err != nil {
		t.Fatalf("ListFunctionVersions after delete: %v", err)
	}
	if len(versions) != 0 {
		t.Fatalf("expected versions deleted, got %+v", versions)
	}
}

func TestProvisionLambdaUrl(t *testing.T) {
	t.Parallel()
	store, h := testHandler(t)

	zipFile := "UEsDBBQACAgIAIdO51QAAAAAAAAAAAAAAAAJAAAAdGVzdC50eHQAAAAA"
	template := `{
  "AWSTemplateFormatVersion": "2010-09-09",
  "Resources": {
    "HelloRole": {
      "Type": "AWS::IAM::Role",
      "Properties": {
        "RoleName": "hello-url-role",
        "AssumeRolePolicyDocument": "{\"Version\":\"2012-10-17\",\"Statement\":[{\"Effect\":\"Allow\",\"Principal\":{\"Service\":\"lambda.amazonaws.com\"},\"Action\":\"sts:AssumeRole\"}]}"
      }
    },
    "HelloFunction": {
      "Type": "AWS::Lambda::Function",
      "DependsOn": ["HelloRole"],
      "Properties": {
        "FunctionName": "hello-url-fn",
        "Handler": "index.handler",
        "Role": {"Fn::GetAtt": ["HelloRole", "Arn"]},
        "Runtime": "nodejs20.x",
        "Code": {"ZipFile": "` + zipFile + `"}
      }
    },
    "HelloFunctionUrl": {
      "Type": "AWS::Lambda::Url",
      "DependsOn": ["HelloFunction"],
      "Properties": {
        "TargetFunctionArn": {"Ref": "HelloFunction"},
        "AuthType": "NONE"
      }
    }
  }
}`

	create := url.Values{
		"StackName":             {"lambda-url-provision"},
		"TemplateBody":          {template},
		"Capabilities.member.1": {"CAPABILITY_IAM"},
	}
	rec := httptest.NewRecorder()
	h.ServeOperation(rec, httptest.NewRequest(http.MethodPost, "/", nil), cfnOp("CreateStack"), create)
	if rec.Code != http.StatusOK {
		t.Fatalf("CreateStack status=%d body=%s", rec.Code, rec.Body.String())
	}

	ctx := context.Background()
	urlCfg, err := store.GetFunctionURL(ctx, "hello-url-fn")
	if err != nil {
		t.Fatalf("GetFunctionURL: %v", err)
	}
	if urlCfg.AuthType != "NONE" {
		t.Fatalf("AuthType=%q want NONE", urlCfg.AuthType)
	}

	recDel := httptest.NewRecorder()
	h.ServeOperation(recDel, httptest.NewRequest(http.MethodPost, "/", nil), cfnOp("DeleteStack"), url.Values{"StackName": {"lambda-url-provision"}})
	if recDel.Code != http.StatusOK {
		t.Fatalf("DeleteStack status=%d body=%s", recDel.Code, recDel.Body.String())
	}
	if _, err := store.GetFunctionURL(ctx, "hello-url-fn"); !errors.Is(err, state.ErrFunctionURLNotFound) {
		t.Fatalf("expected function url deleted, err=%v", err)
	}
}

func TestProvisionEventsRuleWithoutName(t *testing.T) {
	t.Parallel()
	store, h := testHandler(t)
	template := `{
  "AWSTemplateFormatVersion": "2010-09-09",
  "Resources": {
    "AuthEventsRuleSchedule1": {
      "Type": "AWS::Events::Rule",
      "Properties": {
        "ScheduleExpression": "rate(5 minutes)",
        "State": "ENABLED"
      }
    }
  }
}`
	stackName := "events-rule-noname"
	rec := httptest.NewRecorder()
	h.ServeOperation(rec, httptest.NewRequest(http.MethodPost, "/", nil), cfnOp("CreateStack"), url.Values{
		"StackName": {stackName}, "TemplateBody": {template},
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("CreateStack: %d %s", rec.Code, rec.Body.String())
	}
	recDesc := httptest.NewRecorder()
	h.ServeOperation(recDesc, httptest.NewRequest(http.MethodPost, "/", nil), cfnOp("DescribeStackResources"), url.Values{"StackName": {stackName}})
	if recDesc.Code != http.StatusOK {
		t.Fatalf("DescribeStackResources: %d %s", recDesc.Code, recDesc.Body.String())
	}
	if got := extractPhysicalID(recDesc.Body.String(), "AuthEventsRuleSchedule1"); !strings.Contains(got, "AuthEventsRuleSchedule1") {
		t.Fatalf("physical ID=%q", got)
	}
	ctx := context.Background()
	if _, err := store.GetRule(ctx, "default", "AuthEventsRuleSchedule1"); err != nil {
		t.Fatalf("GetRule: %v", err)
	}
}

func TestProvisionAPIGatewayAuthorizer(t *testing.T) {
	t.Parallel()
	_, h := testHandler(t)
	template := `{
  "AWSTemplateFormatVersion": "2010-09-09",
  "Resources": {
    "ApiGatewayRestApi": {
      "Type": "AWS::ApiGateway::RestApi",
      "Properties": {"Name": "authz-api"}
    },
    "AuthApiGatewayAuthorizer": {
      "Type": "AWS::ApiGateway::Authorizer",
      "DependsOn": ["ApiGatewayRestApi"],
      "Properties": {
        "Name": "AuthApiGatewayAuthorizer",
        "RestApiId": {"Ref": "ApiGatewayRestApi"},
        "Type": "REQUEST",
        "AuthorizerUri": "arn:aws:apigateway:us-east-1:lambda:path/2015-03-31/functions/arn:aws:lambda:us-east-1:000000000000:function:auth-api-auth-dev-auth/invocations",
        "IdentitySource": "method.request.header.Authorization",
        "AuthorizerResultTtlInSeconds": 0
      }
    }
  }
}`
	stackName := "authorizer-provision"
	rec := httptest.NewRecorder()
	h.ServeOperation(rec, httptest.NewRequest(http.MethodPost, "/", nil), cfnOp("CreateStack"), url.Values{
		"StackName": {stackName}, "TemplateBody": {template},
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("CreateStack: %d %s", rec.Code, rec.Body.String())
	}
	recDesc := httptest.NewRecorder()
	h.ServeOperation(recDesc, httptest.NewRequest(http.MethodPost, "/", nil), cfnOp("DescribeStackResources"), url.Values{"StackName": {stackName}})
	body := recDesc.Body.String()
	if !strings.Contains(body, "AuthApiGatewayAuthorizer") || !strings.Contains(body, "AWS::ApiGateway::Authorizer") {
		t.Fatalf("missing authorizer resource: %s", body)
	}
}

func TestProvisionGatewayResponse(t *testing.T) {
	t.Parallel()
	_, h := testHandler(t)
	template := `{
  "AWSTemplateFormatVersion": "2010-09-09",
  "Resources": {
    "ApiGatewayRestApi": {
      "Type": "AWS::ApiGateway::RestApi",
      "Properties": {"Name": "gw-resp-api"}
    },
    "GatewayResponseDefault4XX": {
      "Type": "AWS::ApiGateway::GatewayResponse",
      "DependsOn": ["ApiGatewayRestApi"],
      "Properties": {
        "ResponseType": "DEFAULT_4XX",
        "RestApiId": {"Ref": "ApiGatewayRestApi"}
      }
    }
  }
}`
	stackName := "gateway-response-provision"
	rec := httptest.NewRecorder()
	h.ServeOperation(rec, httptest.NewRequest(http.MethodPost, "/", nil), cfnOp("CreateStack"), url.Values{
		"StackName": {stackName}, "TemplateBody": {template},
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("CreateStack: %d %s", rec.Code, rec.Body.String())
	}
	recDesc := httptest.NewRecorder()
	h.ServeOperation(recDesc, httptest.NewRequest(http.MethodPost, "/", nil), cfnOp("DescribeStackResources"), url.Values{"StackName": {stackName}})
	body := recDesc.Body.String()
	if !strings.Contains(body, "GatewayResponseDefault4XX") || !strings.Contains(body, "AWS::ApiGateway::GatewayResponse") {
		t.Fatalf("missing gateway response resource: %s", body)
	}
}

func TestValidateTemplate_valid(t *testing.T) {
	t.Parallel()
	_, h := testHandler(t)
	template := `{
  "AWSTemplateFormatVersion": "2010-09-09",
  "Description": "hello stack",
  "Parameters": {
    "Stage": {"Type": "String", "Default": "dev", "Description": "Stage name"}
  },
  "Resources": {
    "HelloRole": {
      "Type": "AWS::IAM::Role",
      "Properties": {
        "RoleName": "hello-role",
        "AssumeRolePolicyDocument": {"Version": "2012-10-17", "Statement": []}
      }
    }
  }
}`
	rec := httptest.NewRecorder()
	h.ServeOperation(rec, httptest.NewRequest(http.MethodPost, "/", nil), cfnOp("ValidateTemplate"), url.Values{"TemplateBody": {template}})
	if rec.Code != http.StatusOK {
		t.Fatalf("ValidateTemplate status=%d body=%s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	if !strings.Contains(body, "<Description>hello stack</Description>") {
		t.Fatalf("missing description: %s", body)
	}
	if !strings.Contains(body, "<ParameterKey>Stage</ParameterKey>") || !strings.Contains(body, "<DefaultValue>dev</DefaultValue>") {
		t.Fatalf("missing parameters: %s", body)
	}
	if !strings.Contains(body, "<member>CAPABILITY_NAMED_IAM</member>") {
		t.Fatalf("missing capabilities: %s", body)
	}
	if strings.Contains(body, "<member>CAPABILITY_IAM</member>") {
		t.Fatalf("named role should not also list CAPABILITY_IAM: %s", body)
	}
}

func TestValidateTemplate_invalidJSON(t *testing.T) {
	t.Parallel()
	_, h := testHandler(t)
	rec := httptest.NewRecorder()
	h.ServeOperation(rec, httptest.NewRequest(http.MethodPost, "/", nil), cfnOp("ValidateTemplate"), url.Values{"TemplateBody": {"not-json"}})
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "invalid template JSON") {
		t.Fatalf("ValidateTemplate invalid JSON: status=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestValidateTemplate_unsupportedType(t *testing.T) {
	t.Parallel()
	_, h := testHandler(t)
	template := `{"Resources":{"Vpc":{"Type":"AWS::EC2::VPC","Properties":{"CidrBlock":"10.0.0.0/16"}}}}`
	rec := httptest.NewRecorder()
	h.ServeOperation(rec, httptest.NewRequest(http.MethodPost, "/", nil), cfnOp("ValidateTemplate"), url.Values{"TemplateBody": {template}})
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "AWS::EC2::VPC") {
		t.Fatalf("ValidateTemplate unsupported type: status=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestValidateTemplate_missingBody(t *testing.T) {
	t.Parallel()
	_, h := testHandler(t)
	rec := httptest.NewRecorder()
	h.ServeOperation(rec, httptest.NewRequest(http.MethodPost, "/", nil), cfnOp("ValidateTemplate"), url.Values{})
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "TemplateBody or TemplateURL is required") {
		t.Fatalf("ValidateTemplate missing body: status=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestNestedStackLifecycle(t *testing.T) {
	t.Parallel()
	_, h := testHandler(t)
	childTemplate := `{
  "AWSTemplateFormatVersion": "2010-09-09",
  "Resources": {
    "NestedRole": {
      "Type": "AWS::IAM::Role",
      "Properties": {
        "RoleName": "nested-cfn-role",
        "AssumeRolePolicyDocument": {"Version": "2012-10-17", "Statement": []}
      }
    }
  },
  "Outputs": {
    "RoleArn": {"Value": {"Fn::GetAtt": ["NestedRole", "Arn"]}}
  }
}`
	parentTemplate := fmt.Sprintf(`{
  "AWSTemplateFormatVersion": "2010-09-09",
  "Resources": {
    "ChildStack": {
      "Type": "AWS::CloudFormation::Stack",
      "Properties": {
        "TemplateBody": %q
      }
    }
  }
}`, childTemplate)
	parentName := "parent-nested-test"
	create := url.Values{
		"StackName":             {parentName},
		"TemplateBody":          {parentTemplate},
		"Capabilities.member.1":   {"CAPABILITY_NAMED_IAM"},
	}
	rec := httptest.NewRecorder()
	h.ServeOperation(rec, httptest.NewRequest(http.MethodPost, "/", nil), cfnOp("CreateStack"), create)
	if rec.Code != http.StatusOK {
		t.Fatalf("CreateStack parent: %d %s", rec.Code, rec.Body.String())
	}
	childName := parentName + "-ChildStack"
	recChild := httptest.NewRecorder()
	h.ServeOperation(recChild, httptest.NewRequest(http.MethodPost, "/", nil), cfnOp("DescribeStacks"), url.Values{"StackName": {childName}})
	if recChild.Code != http.StatusOK || !strings.Contains(recChild.Body.String(), "CREATE_COMPLETE") {
		t.Fatalf("child stack missing: %d %s", recChild.Code, recChild.Body.String())
	}
	if !strings.Contains(recChild.Body.String(), "<ParentId>") {
		t.Fatalf("child DescribeStacks missing ParentId: %s", recChild.Body.String())
	}
	recRes := httptest.NewRecorder()
	h.ServeOperation(recRes, httptest.NewRequest(http.MethodPost, "/", nil), cfnOp("DescribeStackResources"), url.Values{"StackName": {parentName}})
	if !strings.Contains(recRes.Body.String(), "AWS::CloudFormation::Stack") {
		t.Fatalf("parent missing nested resource: %s", recRes.Body.String())
	}
	recDel := httptest.NewRecorder()
	h.ServeOperation(recDel, httptest.NewRequest(http.MethodPost, "/", nil), cfnOp("DeleteStack"), url.Values{"StackName": {parentName}})
	if recDel.Code != http.StatusOK {
		t.Fatalf("DeleteStack parent: %d %s", recDel.Code, recDel.Body.String())
	}
	recGone := httptest.NewRecorder()
	h.ServeOperation(recGone, httptest.NewRequest(http.MethodPost, "/", nil), cfnOp("DescribeStacks"), url.Values{"StackName": {childName}})
	if recGone.Code != http.StatusBadRequest {
		t.Fatalf("child stack should be gone: %d %s", recGone.Code, recGone.Body.String())
	}
}

func TestCreateStackDuplicate(t *testing.T) {
	t.Parallel()
	_, h := testHandler(t)
	template := `{"AWSTemplateFormatVersion":"2010-09-09","Resources":{}}`
	vals := url.Values{"StackName": {"dup-stack"}, "TemplateBody": {template}}
	rec := httptest.NewRecorder()
	h.ServeOperation(rec, httptest.NewRequest(http.MethodPost, "/", nil), cfnOp("CreateStack"), vals)
	if rec.Code != http.StatusOK {
		t.Fatalf("first CreateStack: %d %s", rec.Code, rec.Body.String())
	}
	rec2 := httptest.NewRecorder()
	h.ServeOperation(rec2, httptest.NewRequest(http.MethodPost, "/", nil), cfnOp("CreateStack"), vals)
	if rec2.Code != http.StatusBadRequest || !strings.Contains(rec2.Body.String(), "AlreadyExistsException") {
		t.Fatalf("duplicate CreateStack: %d %s", rec2.Code, rec2.Body.String())
	}
}
