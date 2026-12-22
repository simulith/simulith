package cloudformation

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
)

func TestCreateStackEC2LaunchTemplateAndASG(t *testing.T) {
	t.Parallel()
	store, h := testHandler(t)
	template := `{
	  "Resources": {
	    "AppLaunchTemplate": {
	      "Type": "AWS::EC2::LaunchTemplate",
	      "Properties": {
	        "LaunchTemplateName": "cfn-lt",
	        "LaunchTemplateData": {
	          "ImageId": "ami-0123456789abcdef0",
	          "InstanceType": "t3.micro"
	        }
	      }
	    },
	    "AppASG": {
	      "Type": "AWS::AutoScaling::AutoScalingGroup",
	      "DependsOn": "AppLaunchTemplate",
	      "Properties": {
	        "AutoScalingGroupName": "cfn-asg",
	        "LaunchTemplate": {
	          "LaunchTemplateName": { "Ref": "AppLaunchTemplate" },
	          "Version": "$Default"
	        },
	        "MinSize": "0",
	        "MaxSize": "1",
	        "DesiredCapacity": "0"
	      }
	    }
	  }
	}`

	rec := httptest.NewRecorder()
	h.ServeOperation(rec, httptest.NewRequest(http.MethodPost, "/", nil), cfnOp("CreateStack"), url.Values{
		"StackName":    {"asg-cfn"},
		"TemplateBody": {template},
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("CreateStack status=%d body=%s", rec.Code, rec.Body.String())
	}
	if _, err := store.GetEC2LaunchTemplate(context.Background(), "", "cfn-lt"); err != nil {
		t.Fatalf("GetEC2LaunchTemplate: %v", err)
	}
	if _, err := store.GetAutoScalingGroup(context.Background(), "cfn-asg"); err != nil {
		t.Fatalf("GetAutoScalingGroup: %v", err)
	}

	recDel := httptest.NewRecorder()
	h.ServeOperation(recDel, httptest.NewRequest(http.MethodPost, "/", nil), cfnOp("DeleteStack"), url.Values{
		"StackName": {"asg-cfn"},
	})
	if recDel.Code != http.StatusOK {
		t.Fatalf("DeleteStack status=%d body=%s", recDel.Code, recDel.Body.String())
	}
	if _, err := store.GetAutoScalingGroup(context.Background(), "cfn-asg"); err == nil {
		t.Fatal("ASG still exists after stack delete")
	}
	if _, err := store.GetEC2LaunchTemplate(context.Background(), "", "cfn-lt"); err == nil {
		t.Fatal("launch template still exists after stack delete")
	}
}