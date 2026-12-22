package queryresp_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	awsec2 "github.com/aws/aws-sdk-go-v2/service/ec2"
	"github.com/aws/smithy-go"
	"github.com/simulith/simulith/runtime/internal/protocol/queryresp"
)

func TestCreateVpc_AWSSDKParsesSimulithStyleResponse(t *testing.T) {
	const body = `<?xml version="1.0"?>
<CreateVpcResponse xmlns="http://ec2.amazonaws.com/doc/2016-11-15/">
  <vpc>
    <vpcId>vpc-test123</vpcId>
    <cidrBlock>10.0.0.0/16</cidrBlock>
    <state>available</state>
    <ownerId>000000000000</ownerId>
    <instanceTenancy>default</instanceTenancy>
    <dhcpOptionsId>dopt-simulith</dhcpOptionsId>
  </vpc>
  <ResponseMetadata>
    <RequestId>req-1</RequestId>
  </ResponseMetadata>
</CreateVpcResponse>`

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/xml")
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)

	cfg, err := config.LoadDefaultConfig(context.Background(),
		config.WithRegion("us-east-1"),
		config.WithCredentialsProvider(credentials.NewStaticCredentialsProvider("test", "secret", "")),
	)
	if err != nil {
		t.Fatal(err)
	}
	client := awsec2.NewFromConfig(cfg, func(o *awsec2.Options) {
		o.BaseEndpoint = aws.String(srv.URL)
	})
	out, err := client.CreateVpc(context.Background(), &awsec2.CreateVpcInput{
		CidrBlock: aws.String("10.0.0.0/16"),
	})
	if err != nil {
		t.Fatalf("CreateVpc: %v", err)
	}
	if out.Vpc == nil || aws.ToString(out.Vpc.VpcId) != "vpc-test123" {
		t.Fatalf("Vpc=%v", out.Vpc)
	}
}

func TestCreateVpc_AWSSDKParsesResponseWithVpcDirect(t *testing.T) {
	const body = `<?xml version="1.0"?>
<CreateVpcResponse xmlns="http://ec2.amazonaws.com/doc/2016-11-15/">
  <vpc>
    <vpcId>vpc-direct</vpcId>
    <cidrBlock>10.0.0.0/16</cidrBlock>
    <state>available</state>
    <ownerId>000000000000</ownerId>
  </vpc>
  <ResponseMetadata>
    <RequestId>req-1</RequestId>
  </ResponseMetadata>
</CreateVpcResponse>`

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/xml")
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)

	cfg, err := config.LoadDefaultConfig(context.Background(),
		config.WithRegion("us-east-1"),
		config.WithCredentialsProvider(credentials.NewStaticCredentialsProvider("test", "secret", "")),
	)
	if err != nil {
		t.Fatal(err)
	}
	client := awsec2.NewFromConfig(cfg, func(o *awsec2.Options) {
		o.BaseEndpoint = aws.String(srv.URL)
	})
	out, err := client.CreateVpc(context.Background(), &awsec2.CreateVpcInput{
		CidrBlock: aws.String("10.0.0.0/16"),
	})
	if err != nil {
		t.Fatalf("CreateVpc: %v", err)
	}
	if out.Vpc == nil || aws.ToString(out.Vpc.VpcId) != "vpc-direct" {
		t.Fatalf("Vpc=%v", out.Vpc)
	}
}

func TestDescribeSecurityGroups_AWSSDKParsesGroupDescription(t *testing.T) {
	const body = `<?xml version="1.0"?>
<DescribeSecurityGroupsResponse xmlns="http://ec2.amazonaws.com/doc/2016-11-15/">
  <securityGroupInfo>
    <item>
      <groupId>sg-abc</groupId>
      <groupName>demoapp-dev-secrets-manager-sg</groupName>
      <groupDescription>Managed by Terraform</groupDescription>
      <vpcId>vpc-1</vpcId>
      <ownerId>000000000000</ownerId>
      <ipPermissions/>
      <ipPermissionsEgress>
        <item>
          <ipProtocol>-1</ipProtocol>
          <ipRanges>
            <item><cidrIp>0.0.0.0/0</cidrIp></item>
          </ipRanges>
        </item>
      </ipPermissionsEgress>
    </item>
  </securityGroupInfo>
  <ResponseMetadata>
    <RequestId>req-1</RequestId>
  </ResponseMetadata>
</DescribeSecurityGroupsResponse>`

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/xml")
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)

	cfg, err := config.LoadDefaultConfig(context.Background(),
		config.WithRegion("us-east-1"),
		config.WithCredentialsProvider(credentials.NewStaticCredentialsProvider("test", "secret", "")),
	)
	if err != nil {
		t.Fatal(err)
	}
	client := awsec2.NewFromConfig(cfg, func(o *awsec2.Options) {
		o.BaseEndpoint = aws.String(srv.URL)
	})
	out, err := client.DescribeSecurityGroups(context.Background(), &awsec2.DescribeSecurityGroupsInput{
		GroupIds: []string{"sg-abc"},
	})
	if err != nil {
		t.Fatalf("DescribeSecurityGroups: %v", err)
	}
	if len(out.SecurityGroups) != 1 {
		t.Fatalf("groups=%d", len(out.SecurityGroups))
	}
	g := out.SecurityGroups[0]
	if aws.ToString(g.GroupId) != "sg-abc" {
		t.Fatalf("GroupId=%q", aws.ToString(g.GroupId))
	}
	if aws.ToString(g.Description) != "Managed by Terraform" {
		t.Fatalf("Description=%q want Managed by Terraform", aws.ToString(g.Description))
	}
}

func TestWriteEC2Error_InvalidGroupDuplicate_SDKParses(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		queryresp.WriteEC2Error(w, queryresp.SenderFault("InvalidGroup.Duplicate", "Security group already exists"))
	}))
	t.Cleanup(srv.Close)

	cfg, err := config.LoadDefaultConfig(context.Background(),
		config.WithRegion("us-east-1"),
		config.WithCredentialsProvider(credentials.NewStaticCredentialsProvider("test", "secret", "")),
	)
	if err != nil {
		t.Fatal(err)
	}
	client := awsec2.NewFromConfig(cfg, func(o *awsec2.Options) {
		o.BaseEndpoint = aws.String(srv.URL)
	})
	_, err = client.CreateSecurityGroup(context.Background(), &awsec2.CreateSecurityGroupInput{
		GroupName:   aws.String("demoapp-dev-secrets-manager-sg"),
		Description: aws.String("Managed by Terraform"),
		VpcId:       aws.String("vpc-1"),
	})
	if err == nil {
		t.Fatal("expected error")
	}
	var apiErr smithy.APIError
	if !errors.As(err, &apiErr) {
		t.Fatalf("err type %T: %v", err, err)
	}
	if apiErr.ErrorCode() != "InvalidGroup.Duplicate" {
		t.Fatalf("ErrorCode=%q", apiErr.ErrorCode())
	}
	if apiErr.ErrorMessage() != "Security group already exists" {
		t.Fatalf("Message=%q", apiErr.ErrorMessage())
	}
}
