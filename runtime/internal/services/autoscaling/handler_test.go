package autoscaling_test

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/simulith/simulith/runtime/internal/config"
	"github.com/simulith/simulith/runtime/internal/contracts"
	"github.com/simulith/simulith/runtime/internal/services/autoscaling"
	"github.com/simulith/simulith/runtime/internal/services/ec2"
	"github.com/simulith/simulith/runtime/internal/state"
)

func testHandlers(t *testing.T) (*autoscaling.Handler, *ec2.Handler) {
	t.Helper()
	store, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: ":memory:"})
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })
	ec2h := ec2.NewHandler(store, "us-east-1", "000000000000", &ec2.MockSidecar{NextHostPort: 18022})
	return autoscaling.NewHandler(store, "us-east-1", "000000000000", ec2h), ec2h
}

func asgOp(name string) contracts.QueryOperation {
	return contracts.QueryOperation{Name: name, EndpointPrefix: "autoscaling", APIVersion: contracts.AutoScalingAPIVersion}
}

func TestAutoScalingGroup_launchTemplate_greenPath(t *testing.T) {
	t.Parallel()
	asg, ec2h := testHandlers(t)

	vpcRec := httptest.NewRecorder()
	ec2h.ServeOperation(vpcRec, httptest.NewRequest(http.MethodPost, "/", nil),
		contracts.QueryOperation{Name: "CreateVpc", EndpointPrefix: "ec2", APIVersion: contracts.EC2APIVersion},
		url.Values{"CidrBlock": {"10.0.0.0/16"}})
	vpcID := extractTag(vpcRec.Body.String(), "vpcId")

	subRec := httptest.NewRecorder()
	ec2h.ServeOperation(subRec, httptest.NewRequest(http.MethodPost, "/", nil),
		contracts.QueryOperation{Name: "CreateSubnet", EndpointPrefix: "ec2", APIVersion: contracts.EC2APIVersion},
		url.Values{"VpcId": {vpcID}, "CidrBlock": {"10.0.1.0/24"}, "AvailabilityZone": {"us-east-1a"}})
	subnetID := extractTag(subRec.Body.String(), "subnetId")

	sgRec := httptest.NewRecorder()
	ec2h.ServeOperation(sgRec, httptest.NewRequest(http.MethodPost, "/", nil),
		contracts.QueryOperation{Name: "CreateSecurityGroup", EndpointPrefix: "ec2", APIVersion: contracts.EC2APIVersion},
		url.Values{"GroupName": {"asg-demo"}, "Description": {"demo"}, "VpcId": {vpcID}})
	groupID := extractTag(sgRec.Body.String(), "groupId")

	ec2h.ServeOperation(httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/", nil),
		contracts.QueryOperation{Name: "AuthorizeSecurityGroupIngress", EndpointPrefix: "ec2", APIVersion: contracts.EC2APIVersion},
		url.Values{
			"GroupId": {groupID},
			"IpPermissions.1.IpProtocol": {"tcp"}, "IpPermissions.1.FromPort": {"22"}, "IpPermissions.1.ToPort": {"22"},
			"IpPermissions.1.IpRanges.1.CidrIp": {"0.0.0.0/0"},
		})

	ltRec := httptest.NewRecorder()
	ec2h.ServeOperation(ltRec, httptest.NewRequest(http.MethodPost, "/", nil),
		contracts.QueryOperation{Name: "CreateLaunchTemplate", EndpointPrefix: "ec2", APIVersion: contracts.EC2APIVersion},
		url.Values{
			"LaunchTemplateName":                 {"web"},
			"LaunchTemplateData.ImageId":         {"ami-simulith-al2023"},
			"LaunchTemplateData.InstanceType":    {"t3.micro"},
			"LaunchTemplateData.SecurityGroupId.1": {groupID},
		})
	ltID := extractTag(ltRec.Body.String(), "launchTemplateId")

	createRec := httptest.NewRecorder()
	asg.ServeOperation(createRec, httptest.NewRequest(http.MethodPost, "/", nil), asgOp("CreateAutoScalingGroup"), url.Values{
		"AutoScalingGroupName":            {"web-asg"},
		"MinSize":                         {"1"},
		"MaxSize":                         {"3"},
		"DesiredCapacity":                 {"2"},
		"VPCZoneIdentifier":               {subnetID},
		"LaunchTemplate.LaunchTemplateId": {ltID},
		"LaunchTemplate.Version":          {"$Latest"},
	})
	if createRec.Code != http.StatusOK {
		t.Fatalf("CreateAutoScalingGroup status=%d body=%s", createRec.Code, createRec.Body.String())
	}

	descRec := httptest.NewRecorder()
	asg.ServeOperation(descRec, httptest.NewRequest(http.MethodPost, "/", nil), asgOp("DescribeAutoScalingGroups"), url.Values{
		"AutoScalingGroupNames.member.1": {"web-asg"},
	})
	body := descRec.Body.String()
	if !strings.Contains(body, "web-asg") || !strings.Contains(body, "<DesiredCapacity>2</DesiredCapacity>") {
		t.Fatalf("DescribeAutoScalingGroups: %s", body)
	}
	if strings.Count(body, "<InstanceId>i-") < 2 {
		t.Fatalf("expected 2 instances in ASG, got: %s", body)
	}
}

func extractTag(xmlBody, tag string) string {
	open := "<" + tag + ">"
	close := "</" + tag + ">"
	i := strings.Index(xmlBody, open)
	if i < 0 {
		return ""
	}
	j := strings.Index(xmlBody[i:], close)
	if j < 0 {
		return ""
	}
	return xmlBody[i+len(open) : i+j]
}