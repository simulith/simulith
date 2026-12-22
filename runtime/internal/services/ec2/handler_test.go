package ec2

import (
	"encoding/xml"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/simulith/simulith/runtime/internal/config"
	"github.com/simulith/simulith/runtime/internal/contracts"
	"github.com/simulith/simulith/runtime/internal/state"
)

func testHandler(t *testing.T) *Handler {
	t.Helper()
	store, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: ":memory:"})
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })
	return NewHandler(store, "us-east-1", "000000000000", &MockSidecar{NextHostPort: 18022})
}

func ec2Op(name string) contracts.QueryOperation {
	return contracts.QueryOperation{Name: name, EndpointPrefix: "ec2", APIVersion: contracts.EC2APIVersion}
}

func ec2OK(t *testing.T, h *Handler, op string, values url.Values) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeOperation(rec, httptest.NewRequest(http.MethodPost, "/", nil), ec2Op(op), values)
	if rec.Code != http.StatusOK {
		t.Fatalf("%s status=%d body=%s", op, rec.Code, rec.Body.String())
	}
	return rec
}

func ec2Fault(t *testing.T, h *Handler, op string, values url.Values) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeOperation(rec, httptest.NewRequest(http.MethodPost, "/", nil), ec2Op(op), values)
	if rec.Code == http.StatusOK {
		t.Fatalf("%s expected error status got 200 body=%s", op, rec.Body.String())
	}
	return rec
}

func TestVpc_subnet_securityGroup_greenPath(t *testing.T) {
	t.Parallel()
	h := testHandler(t)

	rec := ec2OK(t, h, "CreateVpc", url.Values{"CidrBlock": {"10.0.0.0/16"}})
	vpcID := extractXML(rec.Body.String(), "vpcId")
	if !strings.HasPrefix(vpcID, "vpc-") {
		t.Fatalf("unexpected vpc id: %q", vpcID)
	}

	rec2 := ec2OK(t, h, "CreateSubnet", url.Values{
		"VpcId":            {vpcID},
		"CidrBlock":        {"10.0.1.0/24"},
		"AvailabilityZone": {"us-east-1a"},
	})
	subnetID := extractXML(rec2.Body.String(), "subnetId")
	if !strings.HasPrefix(subnetID, "subnet-") {
		t.Fatalf("unexpected subnet id: %q", subnetID)
	}

	rec3 := ec2OK(t, h, "CreateSecurityGroup", url.Values{
		"GroupName":   {"demoapp-db"},
		"Description": {"RDS access"},
		"VpcId":       {vpcID},
	})
	groupID := extractXML(rec3.Body.String(), "groupId")

	ec2OK(t, h, "AuthorizeSecurityGroupIngress", url.Values{
		"GroupId":                           {groupID},
		"IpPermissions.1.IpProtocol":        {"tcp"},
		"IpPermissions.1.FromPort":          {"5432"},
		"IpPermissions.1.ToPort":            {"5432"},
		"IpPermissions.1.IpRanges.1.CidrIp": {"10.0.0.0/16"},
	})

	rec5 := ec2OK(t, h, "DescribeSecurityGroups", url.Values{
		"Filter.1.Name":    {"vpc-id"},
		"Filter.1.Value.1": {vpcID},
	})
	if !strings.Contains(rec5.Body.String(), groupID) {
		t.Fatalf("DescribeSecurityGroups missing group: %s", rec5.Body.String())
	}
	if !strings.Contains(rec5.Body.String(), "<groupDescription>RDS access</groupDescription>") {
		t.Fatalf("DescribeSecurityGroups missing groupDescription: %s", rec5.Body.String())
	}
	if !strings.Contains(rec5.Body.String(), "5432") {
		t.Fatalf("DescribeSecurityGroups missing port: %s", rec5.Body.String())
	}
}

func TestCreateSecurityGroup_duplicateName_ReturnsInvalidGroupDuplicate(t *testing.T) {
	t.Parallel()
	h := testHandler(t)

	rec := ec2OK(t, h, "CreateVpc", url.Values{"CidrBlock": {"10.0.0.0/16"}})
	vpcID := extractXML(rec.Body.String(), "vpcId")

	ec2OK(t, h, "CreateSecurityGroup", url.Values{
		"GroupName":        {"dup-sg"},
		"GroupDescription": {"first"},
		"VpcId":            {vpcID},
	})
	recDup := ec2Fault(t, h, "CreateSecurityGroup", url.Values{
		"GroupName":        {"dup-sg"},
		"GroupDescription": {"second"},
		"VpcId":            {vpcID},
	})
	if !strings.Contains(recDup.Body.String(), "InvalidGroup.Duplicate") {
		t.Fatalf("body=%s", recDup.Body.String())
	}
	if !strings.Contains(recDup.Body.String(), "<RequestID>") {
		t.Fatalf("expected EC2 RequestID envelope: %s", recDup.Body.String())
	}
}

func TestInternetGateway_routeTable_vpcEndpoint(t *testing.T) {
	t.Parallel()
	h := testHandler(t)

	rec := ec2OK(t, h, "CreateVpc", url.Values{"CidrBlock": {"10.0.0.0/16"}})
	vpcID := extractXML(rec.Body.String(), "vpcId")

	recIGW := ec2OK(t, h, "CreateInternetGateway", url.Values{})
	igwID := extractXML(recIGW.Body.String(), "internetGatewayId")

	ec2OK(t, h, "AttachInternetGateway", url.Values{
		"InternetGatewayId": {igwID},
		"VpcId":             {vpcID},
	})

	recOther := ec2OK(t, h, "CreateInternetGateway", url.Values{})
	otherIGWID := extractXML(recOther.Body.String(), "internetGatewayId")

	recIGWByID := ec2OK(t, h, "DescribeInternetGateways", url.Values{
		"InternetGatewayId.1": {igwID},
	})
	if !strings.Contains(recIGWByID.Body.String(), igwID) {
		t.Fatalf("DescribeInternetGateways by InternetGatewayId.1 missing target: %s", recIGWByID.Body.String())
	}
	if strings.Contains(recIGWByID.Body.String(), otherIGWID) {
		t.Fatalf("DescribeInternetGateways by InternetGatewayId.1 returned extra igw: %s", recIGWByID.Body.String())
	}

	recRT := ec2OK(t, h, "CreateRouteTable", url.Values{"VpcId": {vpcID}})
	rtID := extractXML(recRT.Body.String(), "routeTableId")

	ec2OK(t, h, "CreateRoute", url.Values{
		"RouteTableId":         {rtID},
		"DestinationCidrBlock": {"0.0.0.0/0"},
		"GatewayId":            {igwID},
	})

	recEP := ec2OK(t, h, "CreateVpcEndpoint", url.Values{
		"VpcId":                 {vpcID},
		"ServiceName":           {"com.amazonaws.us-east-1.s3"},
		"VpcEndpointType":       {"Gateway"},
		"RouteTableId.member.1": {rtID},
	})
	epID := extractXML(recEP.Body.String(), "vpcEndpointId")
	if !strings.HasPrefix(epID, "vpce-") {
		t.Fatalf("missing vpce id: %s", recEP.Body.String())
	}

	recDesc := ec2OK(t, h, "DescribeVpcEndpoints", url.Values{
		"VpcEndpointId.1": {epID},
	})
	if !strings.Contains(recDesc.Body.String(), epID) {
		t.Fatalf("DescribeVpcEndpoints by VpcEndpointId.1: %s", recDesc.Body.String())
	}

	recFilter := ec2OK(t, h, "DescribeVpcEndpoints", url.Values{
		"Filter.1.Name":   {"service-name"},
		"Filter.1.Value.1": {"com.amazonaws.us-east-1.s3"},
		"Filter.2.Name":   {"vpc-id"},
		"Filter.2.Value.1": {vpcID},
	})
	if !strings.Contains(recFilter.Body.String(), epID) {
		t.Fatalf("DescribeVpcEndpoints by service-name filter: %s", recFilter.Body.String())
	}
}

func TestCreateVpcEndpoint_interfaceMetadata(t *testing.T) {
	t.Parallel()
	h := testHandler(t)

	recVPC := ec2OK(t, h, "CreateVpc", url.Values{"CidrBlock": {"10.0.0.0/16"}})
	vpcID := extractXML(recVPC.Body.String(), "vpcId")

	recSubnet := ec2OK(t, h, "CreateSubnet", url.Values{
		"VpcId":            {vpcID},
		"CidrBlock":        {"10.0.1.0/24"},
		"AvailabilityZone": {"us-east-1a"},
	})
	subnetID := extractXML(recSubnet.Body.String(), "subnetId")

	recSG := ec2OK(t, h, "CreateSecurityGroup", url.Values{
		"GroupName":   {"demoapp-dev-secrets-vpce-sg"},
		"Description": {"Interface VPC endpoint"},
		"VpcId":       {vpcID},
	})
	sgID := extractXML(recSG.Body.String(), "groupId")

	recEP := ec2OK(t, h, "CreateVpcEndpoint", url.Values{
		"VpcId":             {vpcID},
		"ServiceName":       {"com.amazonaws.us-east-1.secretsmanager"},
		"VpcEndpointType":   {"Interface"},
		"SubnetId.1":        {subnetID},
		"SecurityGroupId.1": {sgID},
		"PrivateDnsEnabled": {"true"},
	})
	body := recEP.Body.String()
	epID := extractXML(body, "vpcEndpointId")
	if !strings.HasPrefix(epID, "vpce-") {
		t.Fatalf("missing vpce id: %s", body)
	}
	for _, want := range []string{
		"<vpcEndpointType>Interface</vpcEndpointType>",
		"<privateDnsEnabled>true</privateDnsEnabled>",
		subnetID,
		sgID,
		"<dnsEntrySet>",
		"secretsmanager.us-east-1.vpce.amazonaws.com",
		"secretsmanager.us-east-1.amazonaws.com",
		"<networkInterfaceIdSet>",
		"eni-",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("CreateVpcEndpoint missing %q: %s", want, body)
		}
	}

	recDesc := ec2OK(t, h, "DescribeVpcEndpoints", url.Values{
		"VpcEndpointId.1": {epID},
	})
	desc := recDesc.Body.String()
	if !strings.Contains(desc, epID) || !strings.Contains(desc, "<dnsEntrySet>") {
		t.Fatalf("DescribeVpcEndpoints missing interface fields: %s", desc)
	}

	eniID := firstTagAfter(body, "networkInterfaceIdSet", "item")
	if !strings.HasPrefix(eniID, "eni-") {
		t.Fatalf("missing stub ENI: %s", body)
	}
	recENI := ec2OK(t, h, "DescribeNetworkInterfaces", url.Values{"NetworkInterfaceId.1": {eniID}})
	if !strings.Contains(recENI.Body.String(), eniID) || !strings.Contains(recENI.Body.String(), subnetID) {
		t.Fatalf("DescribeNetworkInterfaces missing stub ENI: %s", recENI.Body.String())
	}

	ec2OK(t, h, "DeleteVpcEndpoints", url.Values{"VpcEndpointId.1": {epID}})
}

func TestCreateVpcEndpoint_interfaceRequiresSubnet(t *testing.T) {
	t.Parallel()
	h := testHandler(t)

	recVPC := ec2OK(t, h, "CreateVpc", url.Values{"CidrBlock": {"10.0.0.0/16"}})
	vpcID := extractXML(recVPC.Body.String(), "vpcId")

	rec := httptest.NewRecorder()
	h.ServeOperation(rec, httptest.NewRequest(http.MethodPost, "/", nil), ec2Op("CreateVpcEndpoint"), url.Values{
		"VpcId":           {vpcID},
		"ServiceName":     {"com.amazonaws.us-east-1.secretsmanager"},
		"VpcEndpointType": {"Interface"},
	})
	if rec.Code == http.StatusOK {
		t.Fatalf("expected error without SubnetId, body=%s", rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "MissingParameter") {
		t.Fatalf("expected MissingParameter, body=%s", rec.Body.String())
	}
}

// TestNetworkMinTerraformDestroyGreenPath mirrors destroy order for
// examples/terraform/vpc/network-min/.
func TestNetworkMinTerraformDestroyGreenPath(t *testing.T) {
	t.Parallel()
	h := testHandler(t)

	recVPC := ec2OK(t, h, "CreateVpc", url.Values{"CidrBlock": {"10.0.0.0/16"}})
	vpcID := extractXML(recVPC.Body.String(), "vpcId")

	ec2OK(t, h, "ModifyVpcAttribute", url.Values{
		"VpcId":                    {vpcID},
		"EnableDnsSupport.Value":   {"true"},
		"EnableDnsHostnames.Value": {"true"},
	})

	recIGW := ec2OK(t, h, "CreateInternetGateway", url.Values{})
	igwID := extractXML(recIGW.Body.String(), "internetGatewayId")
	ec2OK(t, h, "AttachInternetGateway", url.Values{
		"InternetGatewayId": {igwID},
		"VpcId":             {vpcID},
	})

	recPubRT := ec2OK(t, h, "CreateRouteTable", url.Values{"VpcId": {vpcID}})
	pubRTID := extractXML(recPubRT.Body.String(), "routeTableId")

	recPrivRT := ec2OK(t, h, "CreateRouteTable", url.Values{"VpcId": {vpcID}})
	privRTID := extractXML(recPrivRT.Body.String(), "routeTableId")

	ec2OK(t, h, "CreateRoute", url.Values{
		"RouteTableId":         {pubRTID},
		"DestinationCidrBlock": {"0.0.0.0/0"},
		"GatewayId":            {igwID},
	})

	recDDBEP := ec2OK(t, h, "CreateVpcEndpoint", url.Values{
		"VpcId":                 {vpcID},
		"ServiceName":           {"com.amazonaws.us-east-1.dynamodb"},
		"VpcEndpointType":       {"Gateway"},
		"RouteTableId.member.1": {privRTID},
		"RouteTableId.member.2": {pubRTID},
	})
	ddbEPID := extractXML(recDDBEP.Body.String(), "vpcEndpointId")

	recS3EP := ec2OK(t, h, "CreateVpcEndpoint", url.Values{
		"VpcId":                 {vpcID},
		"ServiceName":           {"com.amazonaws.us-east-1.s3"},
		"VpcEndpointType":       {"Gateway"},
		"RouteTableId.member.1": {privRTID},
		"RouteTableId.member.2": {pubRTID},
	})
	s3EPID := extractXML(recS3EP.Body.String(), "vpcEndpointId")

	recSubnet := ec2OK(t, h, "CreateSubnet", url.Values{
		"VpcId":            {vpcID},
		"CidrBlock":        {"10.0.1.0/24"},
		"AvailabilityZone": {"us-east-1a"},
	})
	subnetID := extractXML(recSubnet.Body.String(), "subnetId")

	recAssoc := ec2OK(t, h, "AssociateRouteTable", url.Values{
		"SubnetId":     {subnetID},
		"RouteTableId": {pubRTID},
	})
	assocID := extractXML(recAssoc.Body.String(), "associationId")

	recSG := ec2OK(t, h, "CreateSecurityGroup", url.Values{
		"GroupName":   {"demoapp-dev-postgres-sg"},
		"Description": {"RDS Postgres access from VPC"},
		"VpcId":       {vpcID},
	})
	groupID := extractXML(recSG.Body.String(), "groupId")

	ec2OK(t, h, "AuthorizeSecurityGroupIngress", url.Values{
		"GroupId":                           {groupID},
		"IpPermissions.1.IpProtocol":        {"tcp"},
		"IpPermissions.1.FromPort":          {"5432"},
		"IpPermissions.1.ToPort":            {"5432"},
		"IpPermissions.1.IpRanges.1.CidrIp": {"10.0.0.0/16"},
	})
	ec2OK(t, h, "AuthorizeSecurityGroupEgress", url.Values{
		"GroupId":                           {groupID},
		"IpPermissions.1.IpProtocol":        {"-1"},
		"IpPermissions.1.IpRanges.1.CidrIp": {"0.0.0.0/0"},
	})

	// Terraform destroy order (network-min).
	ec2OK(t, h, "DisassociateRouteTable", url.Values{"AssociationId": {assocID}})
	ec2OK(t, h, "DeleteSubnet", url.Values{"SubnetId": {subnetID}})
	ec2OK(t, h, "DeleteSecurityGroup", url.Values{"GroupId": {groupID}})
	ec2OK(t, h, "DeleteVpcEndpoints", url.Values{
		"VpcEndpointId.1": {ddbEPID},
		"VpcEndpointId.2": {s3EPID},
	})
	ec2OK(t, h, "DeleteRoute", url.Values{
		"RouteTableId":         {pubRTID},
		"DestinationCidrBlock": {"0.0.0.0/0"},
	})
	ec2OK(t, h, "DetachInternetGateway", url.Values{
		"InternetGatewayId": {igwID},
		"VpcId":             {vpcID},
	})
	ec2OK(t, h, "DeleteInternetGateway", url.Values{"InternetGatewayId": {igwID}})
	ec2OK(t, h, "DeleteRouteTable", url.Values{"RouteTableId": {pubRTID}})
	ec2OK(t, h, "DeleteRouteTable", url.Values{"RouteTableId": {privRTID}})
	ec2OK(t, h, "DeleteVpc", url.Values{"VpcId": {vpcID}})
}

func TestDescribeVpcs_filtersByIndexedVpcId(t *testing.T) {
	t.Parallel()
	h := testHandler(t)

	recA := ec2OK(t, h, "CreateVpc", url.Values{"CidrBlock": {"10.1.0.0/16"}})
	vpcA := extractXML(recA.Body.String(), "vpcId")
	recB := ec2OK(t, h, "CreateVpc", url.Values{"CidrBlock": {"10.2.0.0/16"}})
	vpcB := extractXML(recB.Body.String(), "vpcId")
	if vpcA == "" || vpcB == "" {
		t.Fatal("missing vpc ids")
	}

	recAll := ec2OK(t, h, "DescribeVpcs", url.Values{})
	if strings.Count(recAll.Body.String(), "<vpcId>") != 2 {
		t.Fatalf("expected 2 vpcs, body=%s", recAll.Body.String())
	}

	recOne := ec2OK(t, h, "DescribeVpcs", url.Values{"VpcId.1": {vpcA}})
	body := recOne.Body.String()
	if strings.Count(body, "<vpcId>") != 1 {
		t.Fatalf("expected 1 vpc, body=%s", body)
	}
	if !strings.Contains(body, vpcA) || strings.Contains(body, vpcB) {
		t.Fatalf("expected only %q, body=%s", vpcA, body)
	}
}

func TestDescribeVpcAttribute_networkAddressUsageMetrics(t *testing.T) {
	t.Parallel()
	h := testHandler(t)

	rec := ec2OK(t, h, "CreateVpc", url.Values{"CidrBlock": {"10.0.0.0/16"}})
	vpcID := extractXML(rec.Body.String(), "vpcId")

	rec2 := ec2OK(t, h, "DescribeVpcAttribute", url.Values{
		"VpcId":     {vpcID},
		"Attribute": {"enableNetworkAddressUsageMetrics"},
	})
	body := rec2.Body.String()
	if !strings.Contains(body, "<enableNetworkAddressUsageMetrics>") || !strings.Contains(body, "<value>false</value>") {
		t.Fatalf("expected stub false metrics attribute, body=%s", body)
	}

	ec2OK(t, h, "ModifyVpcAttribute", url.Values{
		"VpcId":                                  {vpcID},
		"EnableNetworkAddressUsageMetrics.Value": {"true"},
	})
}

func TestDescribeNetworkInterfaces_emptyStub(t *testing.T) {
	t.Parallel()
	h := testHandler(t)
	rec := ec2OK(t, h, "DescribeNetworkInterfaces", url.Values{})
	body := rec.Body.String()
	if !strings.Contains(body, "DescribeNetworkInterfacesResponse") || !strings.Contains(body, "networkInterfaceSet") {
		t.Fatalf("expected empty ENI set, body=%s", body)
	}
}

func TestDescribePrefixLists_emptyStub(t *testing.T) {
	t.Parallel()
	h := testHandler(t)
	rec := ec2OK(t, h, "DescribePrefixLists", url.Values{
		"Filter.1.Name":    {"prefix-list-name"},
		"Filter.1.Value.1": {"com.amazonaws.us-east-1.secretsmanager"},
	})
	body := rec.Body.String()
	if !strings.Contains(body, "DescribePrefixListsResponse") || !strings.Contains(body, "prefixListSet") {
		t.Fatalf("expected empty prefix list set, body=%s", body)
	}
}

func TestNatGateway_eip_route_greenPath(t *testing.T) {
	t.Parallel()
	h := testHandler(t)

	recVPC := ec2OK(t, h, "CreateVpc", url.Values{"CidrBlock": {"10.0.0.0/16"}})
	vpcID := extractXML(recVPC.Body.String(), "vpcId")

	recSubnet := ec2OK(t, h, "CreateSubnet", url.Values{
		"VpcId":            {vpcID},
		"CidrBlock":        {"10.0.1.0/24"},
		"AvailabilityZone": {"us-east-1a"},
	})
	subnetID := extractXML(recSubnet.Body.String(), "subnetId")

	recEIP := ec2OK(t, h, "AllocateAddress", url.Values{"Domain": {"vpc"}})
	allocID := extractXML(recEIP.Body.String(), "allocationId")
	publicIP := extractXML(recEIP.Body.String(), "publicIp")
	if !strings.HasPrefix(allocID, "eipalloc-") || !strings.HasPrefix(publicIP, "192.0.2.") {
		t.Fatalf("unexpected eip: alloc=%q ip=%q body=%s", allocID, publicIP, recEIP.Body.String())
	}
	recAddr := ec2OK(t, h, "DescribeAddresses", url.Values{"AllocationId.1": {allocID}})
	if !strings.Contains(recAddr.Body.String(), allocID) || !strings.Contains(recAddr.Body.String(), publicIP) {
		t.Fatalf("DescribeAddresses missing eip: %s", recAddr.Body.String())
	}

	recNAT := ec2OK(t, h, "CreateNatGateway", url.Values{
		"SubnetId":     {subnetID},
		"AllocationId": {allocID},
	})
	natID := extractXML(recNAT.Body.String(), "natGatewayId")
	if !strings.HasPrefix(natID, "nat-") {
		t.Fatalf("unexpected nat id: %q body=%s", natID, recNAT.Body.String())
	}
	if !strings.Contains(recNAT.Body.String(), "<state>available</state>") || !strings.Contains(recNAT.Body.String(), publicIP) {
		t.Fatalf("nat missing available/public ip: %s", recNAT.Body.String())
	}

	recDesc := ec2OK(t, h, "DescribeNatGateways", url.Values{"NatGatewayId.1": {natID}})
	if !strings.Contains(recDesc.Body.String(), natID) || !strings.Contains(recDesc.Body.String(), allocID) {
		t.Fatalf("DescribeNatGateways missing nat/eip: %s", recDesc.Body.String())
	}

	recENI := ec2OK(t, h, "DescribeNetworkInterfaces", url.Values{})
	if !strings.Contains(recENI.Body.String(), "nat_gateway") {
		t.Fatalf("expected NAT ENI, body=%s", recENI.Body.String())
	}

	recRT := ec2OK(t, h, "CreateRouteTable", url.Values{"VpcId": {vpcID}})
	rtID := extractXML(recRT.Body.String(), "routeTableId")
	ec2OK(t, h, "CreateRoute", url.Values{
		"RouteTableId":         {rtID},
		"DestinationCidrBlock": {"0.0.0.0/0"},
		"NatGatewayId":         {natID},
	})
	recRoutes := ec2OK(t, h, "DescribeRouteTables", url.Values{"RouteTableId.1": {rtID}})
	if !strings.Contains(recRoutes.Body.String(), "<natGatewayId>"+natID+"</natGatewayId>") {
		t.Fatalf("expected natGatewayId on route: %s", recRoutes.Body.String())
	}

	ec2OK(t, h, "DeleteRoute", url.Values{
		"RouteTableId":         {rtID},
		"DestinationCidrBlock": {"0.0.0.0/0"},
	})
	ec2OK(t, h, "DeleteNatGateway", url.Values{"NatGatewayId": {natID}})
	ec2OK(t, h, "DisassociateAddress", url.Values{"AssociationId": {"eipassoc-" + strings.TrimPrefix(natID, "nat-")}})
	ec2OK(t, h, "ReleaseAddress", url.Values{"AllocationId": {allocID}})
}

func TestNetworkAcl_defaultAndCustomGreenPath(t *testing.T) {
	t.Parallel()
	h := testHandler(t)

	recVPC := ec2OK(t, h, "CreateVpc", url.Values{"CidrBlock": {"10.0.0.0/16"}})
	vpcID := extractXML(recVPC.Body.String(), "vpcId")
	defaultACL := extractXML(recVPC.Body.String(), "defaultNetworkAclId")
	if !strings.HasPrefix(defaultACL, "acl-") {
		t.Fatalf("missing defaultNetworkAclId: %s", recVPC.Body.String())
	}

	recSubnet := ec2OK(t, h, "CreateSubnet", url.Values{
		"VpcId":            {vpcID},
		"CidrBlock":        {"10.0.1.0/24"},
		"AvailabilityZone": {"us-east-1a"},
	})
	subnetID := extractXML(recSubnet.Body.String(), "subnetId")

	recDefault := ec2OK(t, h, "DescribeNetworkAcls", url.Values{
		"Filter.1.Name":    {"default"},
		"Filter.1.Value.1": {"true"},
		"Filter.2.Name":    {"vpc-id"},
		"Filter.2.Value.1": {vpcID},
	})
	if !strings.Contains(recDefault.Body.String(), defaultACL) || !strings.Contains(recDefault.Body.String(), subnetID) {
		t.Fatalf("default nacl missing subnet assoc: %s", recDefault.Body.String())
	}
	assocID := extractXML(recDefault.Body.String(), "networkAclAssociationId")
	if !strings.HasPrefix(assocID, "aclassoc-") {
		t.Fatalf("missing association id: %s", recDefault.Body.String())
	}

	recACL := ec2OK(t, h, "CreateNetworkAcl", url.Values{
		"VpcId":                           {vpcID},
		"TagSpecification.1.ResourceType": {"network-acl"},
		"TagSpecification.1.Tag.1.Key":    {"Name"},
		"TagSpecification.1.Tag.1.Value":  {"demo-nacl"},
	})
	aclID := extractXML(recACL.Body.String(), "networkAclId")
	if !strings.HasPrefix(aclID, "acl-") {
		t.Fatalf("unexpected nacl id: %q body=%s", aclID, recACL.Body.String())
	}

	ec2OK(t, h, "CreateNetworkAclEntry", url.Values{
		"NetworkAclId": {aclID},
		"RuleNumber":   {"100"},
		"Protocol":     {"-1"},
		"RuleAction":   {"allow"},
		"Egress":       {"false"},
		"CidrBlock":    {"0.0.0.0/0"},
	})
	ec2OK(t, h, "CreateNetworkAclEntry", url.Values{
		"NetworkAclId": {aclID},
		"RuleNumber":   {"100"},
		"Protocol":     {"-1"},
		"RuleAction":   {"allow"},
		"Egress":       {"true"},
		"CidrBlock":    {"0.0.0.0/0"},
	})

	recReplace := ec2OK(t, h, "ReplaceNetworkAclAssociation", url.Values{
		"AssociationId": {assocID},
		"NetworkAclId":  {aclID},
	})
	newAssoc := extractXML(recReplace.Body.String(), "newAssociationId")
	if !strings.HasPrefix(newAssoc, "aclassoc-") {
		t.Fatalf("missing newAssociationId: %s", recReplace.Body.String())
	}

	recBySubnet := ec2OK(t, h, "DescribeNetworkAcls", url.Values{
		"Filter.1.Name":    {"association.subnet-id"},
		"Filter.1.Value.1": {subnetID},
	})
	if !strings.Contains(recBySubnet.Body.String(), aclID) {
		t.Fatalf("expected custom nacl for subnet: %s", recBySubnet.Body.String())
	}
	if strings.Count(recBySubnet.Body.String(), "<default>") != 1 {
		t.Fatalf("TooManyResults risk: describe by subnet returned extra acls: %s", recBySubnet.Body.String())
	}

	recRestore := ec2OK(t, h, "ReplaceNetworkAclAssociation", url.Values{
		"AssociationId": {newAssoc},
		"NetworkAclId":  {defaultACL},
	})
	if extractXML(recRestore.Body.String(), "newAssociationId") == "" {
		t.Fatalf("restore missing newAssociationId: %s", recRestore.Body.String())
	}
	ec2OK(t, h, "DeleteNetworkAcl", url.Values{"NetworkAclId": {aclID}})
}

func TestDescribeRouteTables_filtersByAssociationID(t *testing.T) {
	t.Parallel()
	h := testHandler(t)

	recVPC := ec2OK(t, h, "CreateVpc", url.Values{"CidrBlock": {"10.0.0.0/16"}})
	vpcID := extractXML(recVPC.Body.String(), "vpcId")
	pubSubnet := extractXML(ec2OK(t, h, "CreateSubnet", url.Values{
		"VpcId":            {vpcID},
		"CidrBlock":        {"10.0.1.0/24"},
		"AvailabilityZone": {"us-east-1a"},
	}).Body.String(), "subnetId")
	privSubnet := extractXML(ec2OK(t, h, "CreateSubnet", url.Values{
		"VpcId":            {vpcID},
		"CidrBlock":        {"10.0.2.0/24"},
		"AvailabilityZone": {"us-east-1a"},
	}).Body.String(), "subnetId")
	pubRT := extractXML(ec2OK(t, h, "CreateRouteTable", url.Values{"VpcId": {vpcID}}).Body.String(), "routeTableId")
	privRT := extractXML(ec2OK(t, h, "CreateRouteTable", url.Values{"VpcId": {vpcID}}).Body.String(), "routeTableId")
	pubAssoc := extractXML(ec2OK(t, h, "AssociateRouteTable", url.Values{
		"SubnetId": {pubSubnet}, "RouteTableId": {pubRT},
	}).Body.String(), "associationId")
	privAssoc := extractXML(ec2OK(t, h, "AssociateRouteTable", url.Values{
		"SubnetId": {privSubnet}, "RouteTableId": {privRT},
	}).Body.String(), "associationId")

	all := ec2OK(t, h, "DescribeRouteTables", url.Values{"Filter.1.Name": {"vpc-id"}, "Filter.1.Value.1": {vpcID}})
	if strings.Count(all.Body.String(), "<routeTableId>") < 3 {
		t.Fatalf("expected at least 3 tables, body=%s", all.Body.String())
	}

	filtered := ec2OK(t, h, "DescribeRouteTables", url.Values{
		"Filter.1.Name":    {"association.route-table-association-id"},
		"Filter.1.Value.1": {privAssoc},
	})
	body := filtered.Body.String()
	if !strings.Contains(body, privAssoc) || !strings.Contains(body, privRT) {
		t.Fatalf("expected private association/table, body=%s", body)
	}
	if strings.Contains(body, pubAssoc) || strings.Contains(body, pubRT) {
		t.Fatalf("filter should exclude public association, body=%s", body)
	}

	byValues := ec2OK(t, h, "DescribeRouteTables", url.Values{
		"Filter.1.Name":     {"association.route-table-association-id"},
		"Filter.1.Values.1": {pubAssoc},
	})
	if !strings.Contains(byValues.Body.String(), pubAssoc) || strings.Contains(byValues.Body.String(), privAssoc) {
		t.Fatalf("Values.N filter failed, body=%s", byValues.Body.String())
	}
}

func TestDescribeAddressesAttribute_emptyStub(t *testing.T) {
	t.Parallel()
	h := testHandler(t)
	rec := ec2OK(t, h, "DescribeAddressesAttribute", url.Values{
		"AllocationId.1": {"eipalloc-test"},
		"Attribute":      {"domain-name"},
	})
	body := rec.Body.String()
	if !strings.Contains(body, "DescribeAddressesAttributeResponse") || !strings.Contains(body, "addressSet") {
		t.Fatalf("expected empty address attribute set, body=%s", body)
	}
}

func TestDescribeAvailabilityZones(t *testing.T) {
	t.Parallel()
	h := testHandler(t)
	rec := ec2OK(t, h, "DescribeAvailabilityZones", url.Values{})
	body := rec.Body.String()
	if !strings.Contains(body, "us-east-1a") || !strings.Contains(body, "availabilityZoneInfo") {
		t.Fatalf("missing AZ data: %s", body)
	}
}

func TestDescribeInstances_empty(t *testing.T) {
	t.Parallel()
	h := testHandler(t)
	rec := ec2OK(t, h, "DescribeInstances", url.Values{})
	body := rec.Body.String()
	if !strings.Contains(body, "reservationSet") {
		t.Fatalf("missing reservationSet: %s", body)
	}
	if strings.Contains(body, "<instanceId>") {
		t.Fatalf("expected no instances: %s", body)
	}
}

func TestRunInstances_describe_terminate(t *testing.T) {
	t.Parallel()
	h := testHandler(t)

	recVpc := ec2OK(t, h, "CreateVpc", url.Values{"CidrBlock": {"10.0.0.0/16"}})
	vpcID := extractXML(recVpc.Body.String(), "vpcId")

	recSub := ec2OK(t, h, "CreateSubnet", url.Values{
		"VpcId":            {vpcID},
		"CidrBlock":        {"10.0.1.0/24"},
		"AvailabilityZone": {"us-east-1a"},
	})
	subnetID := extractXML(recSub.Body.String(), "subnetId")

	recRun := ec2OK(t, h, "RunInstances", url.Values{
		"ImageId":      {"ami-0abcdef0123456789"},
		"InstanceType": {"t3.micro"},
		"MinCount":     {"1"},
		"MaxCount":     {"1"},
		"SubnetId":     {subnetID},
	})
	runBody := recRun.Body.String()
	if !strings.Contains(runBody, "RunInstancesResponse") {
		t.Fatalf("missing RunInstancesResponse: %s", runBody)
	}
	instanceID := extractXML(runBody, "instanceId")
	if !strings.HasPrefix(instanceID, "i-") {
		t.Fatalf("unexpected instance id: %q", instanceID)
	}

	recDesc := ec2OK(t, h, "DescribeInstances", url.Values{"InstanceId.1": {instanceID}})
	descBody := recDesc.Body.String()
	if !strings.Contains(descBody, instanceID) || !strings.Contains(descBody, "10.0.1.10") {
		t.Fatalf("DescribeInstances missing instance or private IP: %s", descBody)
	}
	if !strings.Contains(descBody, "127.0.0.1") || !strings.Contains(descBody, "simulith:ssh-port") {
		t.Fatalf("DescribeInstances missing SSH sidecar public IP or tag: %s", descBody)
	}

	recTerm := ec2OK(t, h, "TerminateInstances", url.Values{"InstanceId.1": {instanceID}})
	if !strings.Contains(recTerm.Body.String(), "shutting-down") {
		t.Fatalf("TerminateInstances: %s", recTerm.Body.String())
	}

	recEmpty := ec2OK(t, h, "DescribeInstances", url.Values{})
	if strings.Contains(recEmpty.Body.String(), instanceID) {
		t.Fatalf("instance still listed after terminate")
	}
}

func TestEBSVolume_attach_detach(t *testing.T) {
	t.Parallel()
	h := testHandler(t)

	recVpc := ec2OK(t, h, "CreateVpc", url.Values{"CidrBlock": {"10.0.0.0/16"}})
	vpcID := extractXML(recVpc.Body.String(), "vpcId")
	recSub := ec2OK(t, h, "CreateSubnet", url.Values{
		"VpcId": {vpcID}, "CidrBlock": {"10.0.1.0/24"}, "AvailabilityZone": {"us-east-1a"},
	})
	subnetID := extractXML(recSub.Body.String(), "subnetId")
	recRun := ec2OK(t, h, "RunInstances", url.Values{
		"ImageId": {"ami-0abcdef0123456789"}, "InstanceType": {"t3.micro"},
		"MinCount": {"1"}, "MaxCount": {"1"}, "SubnetId": {subnetID},
	})
	instanceID := extractXML(recRun.Body.String(), "instanceId")

	recVol := ec2OK(t, h, "CreateVolume", url.Values{
		"Size": {"8"}, "AvailabilityZone": {"us-east-1a"},
	})
	volID := extractXML(recVol.Body.String(), "volumeId")

	ec2OK(t, h, "AttachVolume", url.Values{
		"VolumeId": {volID}, "InstanceId": {instanceID}, "Device": {"/dev/xvdb"},
	})
	recDesc := ec2OK(t, h, "DescribeVolumes", url.Values{"VolumeId.1": {volID}})
	descBody := recDesc.Body.String()
	if !strings.Contains(descBody, "in-use") || !strings.Contains(descBody, instanceID) {
		t.Fatalf("DescribeVolumes after attach: %s", descBody)
	}

	ec2OK(t, h, "DetachVolume", url.Values{"VolumeId": {volID}, "InstanceId": {instanceID}})
	recAvail := ec2OK(t, h, "DescribeVolumes", url.Values{"VolumeId.1": {volID}})
	if strings.Contains(recAvail.Body.String(), instanceID) {
		t.Fatalf("volume still shows instance after detach")
	}

	ec2OK(t, h, "DeleteVolume", url.Values{"VolumeId": {volID}})
}

func TestEBSVolume_create_describe_delete(t *testing.T) {
	t.Parallel()
	h := testHandler(t)

	recCreate := ec2OK(t, h, "CreateVolume", url.Values{
		"Size":             {"8"},
		"AvailabilityZone": {"us-east-1a"},
		"VolumeType":       {"gp3"},
	})
	body := recCreate.Body.String()
	if !strings.Contains(body, "CreateVolumeResponse") {
		t.Fatalf("missing CreateVolumeResponse: %s", body)
	}
	volID := extractXML(body, "volumeId")
	if !strings.HasPrefix(volID, "vol-") {
		t.Fatalf("unexpected volume id: %q", volID)
	}

	recDesc := ec2OK(t, h, "DescribeVolumes", url.Values{"VolumeId.1": {volID}})
	if !strings.Contains(recDesc.Body.String(), volID) || !strings.Contains(recDesc.Body.String(), "gp3") {
		t.Fatalf("DescribeVolumes: %s", recDesc.Body.String())
	}

	ec2OK(t, h, "DeleteVolume", url.Values{"VolumeId": {volID}})
	recEmpty := ec2OK(t, h, "DescribeVolumes", url.Values{"VolumeId.1": {volID}})
	if strings.Contains(recEmpty.Body.String(), volID) {
		t.Fatalf("volume still listed after delete")
	}
}

func extractXML(body, tag string) string {
	type item struct {
		Value string `xml:",chardata"`
	}
	var envelope struct {
		Result xml.Name
		Inner  struct {
			Item struct {
				Nested struct {
					ID item `xml:"vpcId"`
				} `xml:"item"`
			} `xml:"vpcSet"`
		} `xml:"CreateVpcResult"`
	}
	_ = xml.Unmarshal([]byte(body), &envelope)

	start := strings.Index(body, "<"+tag+">")
	if start < 0 {
		return ""
	}
	start += len(tag) + 2
	end := strings.Index(body[start:], "</"+tag+">")
	if end < 0 {
		return ""
	}
	return body[start : start+end]
}

func firstTagAfter(body, section, tag string) string {
	sec := strings.Index(body, "<"+section+">")
	if sec < 0 {
		return ""
	}
	return extractXML(body[sec:], tag)
}
