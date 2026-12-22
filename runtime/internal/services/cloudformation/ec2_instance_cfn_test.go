package cloudformation

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
)

func TestCreateStackEC2Instance(t *testing.T) {
	t.Parallel()
	store, h := testHandler(t)
	template := `{
	  "Resources": {
	    "AppInstance": {
	      "Type": "AWS::EC2::Instance",
	      "Properties": {
	        "ImageId": "ami-0123456789abcdef0",
	        "InstanceType": "t3.micro",
	        "Tags": [{ "Key": "Name", "Value": "cfn-instance" }]
	      }
	    }
	  }
	}`

	rec := httptest.NewRecorder()
	h.ServeOperation(rec, httptest.NewRequest(http.MethodPost, "/", nil), cfnOp("CreateStack"), url.Values{
		"StackName":    {"ec2-inst-cfn"},
		"TemplateBody": {template},
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("CreateStack status=%d body=%s", rec.Code, rec.Body.String())
	}
	list, err := store.ListEC2Instances(context.Background(), nil, nil, nil)
	if err != nil {
		t.Fatalf("ListEC2Instances: %v", err)
	}
	if len(list) != 1 {
		t.Fatalf("expected 1 instance, got %d", len(list))
	}
	if list[0].ImageID != "ami-0123456789abcdef0" || list[0].Tags["Name"] != "cfn-instance" {
		t.Fatalf("instance fields: %+v", list[0])
	}
	instanceID := list[0].InstanceID

	recDel := httptest.NewRecorder()
	h.ServeOperation(recDel, httptest.NewRequest(http.MethodPost, "/", nil), cfnOp("DeleteStack"), url.Values{
		"StackName": {"ec2-inst-cfn"},
	})
	if recDel.Code != http.StatusOK {
		t.Fatalf("DeleteStack status=%d body=%s", recDel.Code, recDel.Body.String())
	}
	list2, err := store.ListEC2Instances(context.Background(), nil, nil, nil)
	if err != nil {
		t.Fatalf("ListEC2Instances after delete: %v", err)
	}
	if len(list2) != 0 {
		t.Fatalf("expected 0 instances after delete, got %d", len(list2))
	}
	_ = instanceID
}