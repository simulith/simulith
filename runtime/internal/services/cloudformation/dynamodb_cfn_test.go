package cloudformation

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestCreateStackDynamoDBTable(t *testing.T) {
	t.Parallel()
	store, h := testHandler(t)
	template := `{
	  "Resources": {
	    "TasksTable": {
	      "Type": "AWS::DynamoDB::Table",
	      "Properties": {
	        "TableName": "cfn-tasks",
	        "BillingMode": "PAY_PER_REQUEST",
	        "AttributeDefinitions": [
	          {"AttributeName": "pk", "AttributeType": "S"}
	        ],
	        "KeySchema": [
	          {"AttributeName": "pk", "KeyType": "HASH"}
	        ]
	      }
	    }
	  }
	}`

	rec := httptest.NewRecorder()
	h.ServeOperation(rec, httptest.NewRequest(http.MethodPost, "/", nil), cfnOp("CreateStack"), url.Values{
		"StackName":    {"ddb-dev"},
		"TemplateBody": {template},
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("CreateStack status=%d body=%s", rec.Code, rec.Body.String())
	}
	recDesc := httptest.NewRecorder()
	h.ServeOperation(recDesc, httptest.NewRequest(http.MethodPost, "/", nil), cfnOp("DescribeStacks"), url.Values{
		"StackName": {"ddb-dev"},
	})
	if recDesc.Code != http.StatusOK || !strings.Contains(recDesc.Body.String(), "CREATE_COMPLETE") {
		t.Fatalf("DescribeStacks status=%d body=%s", recDesc.Code, recDesc.Body.String())
	}
	if _, err := store.GetTable(context.Background(), "cfn-tasks"); err != nil {
		t.Fatalf("GetTable: %v", err)
	}

	rec = httptest.NewRecorder()
	h.ServeOperation(rec, httptest.NewRequest(http.MethodPost, "/", nil), cfnOp("DeleteStack"), url.Values{
		"StackName": {"ddb-dev"},
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("DeleteStack status=%d body=%s", rec.Code, rec.Body.String())
	}
	if _, err := store.GetTable(context.Background(), "cfn-tasks"); err == nil {
		t.Fatal("table still exists after stack delete")
	}
}