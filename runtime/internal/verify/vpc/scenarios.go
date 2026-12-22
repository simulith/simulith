package vpc

import (
	"encoding/json"
	"fmt"
	"net"
	"os/exec"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	awsec2 "github.com/aws/aws-sdk-go-v2/service/ec2"
	"github.com/aws/aws-sdk-go-v2/service/ec2/types"
	awslambda "github.com/aws/aws-sdk-go-v2/service/lambda"
	lambdatypes "github.com/aws/aws-sdk-go-v2/service/lambda/types"
	"github.com/simulith/simulith/runtime/internal/verify/compare"
)

type scenario struct {
	name string
	run  func(*env) error
}

var allScenarios = []scenario{
	{name: "vpc-subnet-sg-lifecycle", run: scenarioVPCSubnetSGLifecycle},
	{name: "lambda-vpc-proxy-reachability", run: scenarioLambdaVPCProxyReachability},
	{name: "interface-vpc-endpoint-lifecycle", run: scenarioInterfaceVPCEndpointLifecycle},
	{name: "nat-gateway-lifecycle", run: scenarioNatGatewayLifecycle},
	{name: "network-acl-lifecycle", run: scenarioNetworkAclLifecycle},
	{name: "igw-route-table-gateway-endpoint", run: scenarioIGWRouteTableGatewayEndpoint},
}

const verifyCIDR = "10.42.0.0/16"

func scenarioVPCSubnetSGLifecycle(env *env) error {
	vpcName := env.resourceName("vpc")
	sgName := env.resourceName("sg")
	defer env.cleanupAWSVPCByName(vpcName)

	simVPC, err := env.sim.CreateVpc(env.ctx, &awsec2.CreateVpcInput{
		CidrBlock: aws.String(verifyCIDR),
		TagSpecifications: []types.TagSpecification{
			{
				ResourceType: types.ResourceTypeVpc,
				Tags:         []types.Tag{{Key: aws.String("Name"), Value: aws.String(vpcName)}},
			},
		},
	})
	if err != nil {
		return fmt.Errorf("simulith create vpc: %w", err)
	}
	vpcID := aws.ToString(simVPC.Vpc.VpcId)
	if vpcID == "" {
		return fmt.Errorf("simulith: missing vpc id")
	}
	defer env.deleteSimVPC(vpcID)

	simSubnet, err := env.sim.CreateSubnet(env.ctx, &awsec2.CreateSubnetInput{
		VpcId:     aws.String(vpcID),
		CidrBlock: aws.String("10.42.1.0/24"),
	})
	if err != nil {
		return fmt.Errorf("simulith create subnet: %w", err)
	}
	subnetID := aws.ToString(simSubnet.Subnet.SubnetId)
	if subnetID == "" {
		return fmt.Errorf("simulith: missing subnet id")
	}
	defer env.deleteSimSubnet(subnetID)

	simSG, err := env.sim.CreateSecurityGroup(env.ctx, &awsec2.CreateSecurityGroupInput{
		GroupName:   aws.String(sgName),
		Description: aws.String("simulith verify"),
		VpcId:       aws.String(vpcID),
	})
	if err != nil {
		return fmt.Errorf("simulith create security group: %w", err)
	}
	sgID := aws.ToString(simSG.GroupId)
	if sgID == "" {
		return fmt.Errorf("simulith: missing security group id")
	}
	defer env.deleteSimSecurityGroup(sgID)

	if _, err := env.sim.AuthorizeSecurityGroupIngress(env.ctx, &awsec2.AuthorizeSecurityGroupIngressInput{
		GroupId: aws.String(sgID),
		IpPermissions: []types.IpPermission{
			{
				IpProtocol: aws.String("tcp"),
				FromPort:   aws.Int32(5432),
				ToPort:     aws.Int32(5432),
				IpRanges:   []types.IpRange{{CidrIp: aws.String("10.42.0.0/16")}},
			},
		},
	}); err != nil {
		return fmt.Errorf("simulith authorize sg ingress: %w", err)
	}

	simDesc, err := env.sim.DescribeVpcs(env.ctx, &awsec2.DescribeVpcsInput{
		VpcIds: []string{vpcID},
	})
	if err != nil {
		return fmt.Errorf("simulith describe vpcs: %w", err)
	}
	if len(simDesc.Vpcs) != 1 {
		return fmt.Errorf("simulith: expected one vpc")
	}

	simSubDesc, err := env.sim.DescribeSubnets(env.ctx, &awsec2.DescribeSubnetsInput{
		SubnetIds: []string{subnetID},
	})
	if err != nil {
		return fmt.Errorf("simulith describe subnets: %w", err)
	}
	if len(simSubDesc.Subnets) != 1 {
		return fmt.Errorf("simulith: expected one subnet")
	}

	simSGDesc, err := env.sim.DescribeSecurityGroups(env.ctx, &awsec2.DescribeSecurityGroupsInput{
		GroupIds: []string{sgID},
	})
	if err != nil {
		return fmt.Errorf("simulith describe security groups: %w", err)
	}
	if len(simSGDesc.SecurityGroups) != 1 {
		return fmt.Errorf("simulith: expected one security group")
	}

	if env.skipAWS {
		return nil
	}

	awsVPC, err := env.aws.CreateVpc(env.ctx, &awsec2.CreateVpcInput{
		CidrBlock: aws.String(verifyCIDR),
		TagSpecifications: []types.TagSpecification{
			{
				ResourceType: types.ResourceTypeVpc,
				Tags:         []types.Tag{{Key: aws.String("Name"), Value: aws.String(vpcName)}},
			},
		},
	})
	if err != nil {
		return fmt.Errorf("aws create vpc: %w", err)
	}
	awsVPCID := aws.ToString(awsVPC.Vpc.VpcId)
	env.registerAWSVPC(awsVPCID)

	awsDesc, err := env.aws.DescribeVpcs(env.ctx, &awsec2.DescribeVpcsInput{
		VpcIds: []string{awsVPCID},
	})
	if err != nil {
		return fmt.Errorf("aws describe vpcs: %w", err)
	}
	if err := compareOutputs(awsDesc, simDesc); err != nil {
		return err
	}

	return nil
}

const proxyProbeHandler = `const net = require('net');
exports.handler = async () => {
  const endpoint = process.env.RDS_PROXY_ENDPOINT || '';
  const sep = endpoint.lastIndexOf(':');
  const host = sep >= 0 ? endpoint.slice(0, sep) : endpoint;
  const port = sep >= 0 ? Number(endpoint.slice(sep + 1)) : 5432;
  return new Promise((resolve, reject) => {
    const socket = net.connect(port, host, () => {
      socket.end();
      resolve({ connected: true, endpoint });
    });
    socket.on('error', reject);
    setTimeout(() => reject(new Error('timeout')), 5000);
  });
};
`

func scenarioLambdaVPCProxyReachability(env *env) error {
	if err := requireNode(); err != nil {
		return err
	}

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return fmt.Errorf("listen proxy probe: %w", err)
	}
	defer ln.Close()
	proxyAddr := ln.Addr().String()
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		_ = conn.Close()
	}()

	fnName := env.resourceName("vpc-probe")
	zip, err := makeNodeZip(proxyProbeHandler)
	if err != nil {
		return err
	}
	defer env.deleteSimFunction(fnName)

	if _, err := env.simLambda.CreateFunction(env.ctx, &awslambda.CreateFunctionInput{
		FunctionName: aws.String(fnName),
		Runtime:      lambdatypes.RuntimeNodejs20x,
		Handler:      aws.String("index.handler"),
		Role:         aws.String(verifyLambdaRole),
		Timeout:      aws.Int32(15),
		Code:         &lambdatypes.FunctionCode{ZipFile: zip},
		VpcConfig: &lambdatypes.VpcConfig{
			SubnetIds:        []string{"subnet-verify-a", "subnet-verify-b"},
			SecurityGroupIds: []string{"sg-proxy"},
		},
		Environment: &lambdatypes.Environment{
			Variables: map[string]string{
				"RDS_PROXY_ENDPOINT": proxyAddr,
			},
		},
	}); err != nil {
		return fmt.Errorf("simulith create lambda: %w", err)
	}

	var lastErr error
	var out *awslambda.InvokeOutput
	for attempt := 1; attempt <= 5; attempt++ {
		out, lastErr = env.simLambda.Invoke(env.ctx, &awslambda.InvokeInput{
			FunctionName: aws.String(fnName),
			Payload:      []byte(`{}`),
		})
		if lastErr == nil && aws.ToString(out.FunctionError) == "" {
			break
		}
		if lastErr == nil && aws.ToString(out.FunctionError) != "" {
			lastErr = fmt.Errorf("function error: %s", aws.ToString(out.FunctionError))
		}
		select {
		case <-env.ctx.Done():
			return env.ctx.Err()
		case <-time.After(200 * time.Millisecond):
		}
	}
	if lastErr != nil {
		return fmt.Errorf("simulith invoke vpc lambda: %w", lastErr)
	}

	var payload struct {
		Connected bool   `json:"connected"`
		Endpoint  string `json:"endpoint"`
	}
	if err := json.Unmarshal(out.Payload, &payload); err != nil {
		return fmt.Errorf("decode invoke payload: %w", err)
	}
	if !payload.Connected || payload.Endpoint != proxyAddr {
		return fmt.Errorf("simulith: unexpected invoke result: %+v", payload)
	}

	getOut, err := env.simLambda.GetFunctionConfiguration(env.ctx, &awslambda.GetFunctionConfigurationInput{
		FunctionName: aws.String(fnName),
	})
	if err != nil {
		return fmt.Errorf("simulith get function configuration: %w", err)
	}
	if getOut.VpcConfig == nil || len(getOut.VpcConfig.SubnetIds) == 0 {
		return fmt.Errorf("simulith: missing persisted VpcConfig")
	}

	return nil
}

func scenarioInterfaceVPCEndpointLifecycle(env *env) error {
	vpcName := env.resourceName("vpc-vpce")
	sgName := env.resourceName("vpce-sg")
	defer env.cleanupAWSVPCByName(vpcName)

	simVPC, err := env.sim.CreateVpc(env.ctx, &awsec2.CreateVpcInput{
		CidrBlock: aws.String(verifyCIDR),
		TagSpecifications: []types.TagSpecification{
			{
				ResourceType: types.ResourceTypeVpc,
				Tags:         []types.Tag{{Key: aws.String("Name"), Value: aws.String(vpcName)}},
			},
		},
	})
	if err != nil {
		return fmt.Errorf("simulith create vpc: %w", err)
	}
	vpcID := aws.ToString(simVPC.Vpc.VpcId)
	defer env.deleteSimVPC(vpcID)

	simSubnet, err := env.sim.CreateSubnet(env.ctx, &awsec2.CreateSubnetInput{
		VpcId:     aws.String(vpcID),
		CidrBlock: aws.String("10.42.1.0/24"),
	})
	if err != nil {
		return fmt.Errorf("simulith create subnet: %w", err)
	}
	subnetID := aws.ToString(simSubnet.Subnet.SubnetId)
	defer env.deleteSimSubnet(subnetID)

	simSG, err := env.sim.CreateSecurityGroup(env.ctx, &awsec2.CreateSecurityGroupInput{
		GroupName:   aws.String(sgName),
		Description: aws.String("simulith interface endpoint"),
		VpcId:       aws.String(vpcID),
	})
	if err != nil {
		return fmt.Errorf("simulith create security group: %w", err)
	}
	sgID := aws.ToString(simSG.GroupId)
	defer env.deleteSimSecurityGroup(sgID)

	svc := "com.amazonaws.us-east-1.secretsmanager"
	created, err := env.sim.CreateVpcEndpoint(env.ctx, &awsec2.CreateVpcEndpointInput{
		VpcId:             aws.String(vpcID),
		ServiceName:       aws.String(svc),
		VpcEndpointType:   types.VpcEndpointTypeInterface,
		SubnetIds:         []string{subnetID},
		SecurityGroupIds:  []string{sgID},
		PrivateDnsEnabled: aws.Bool(true),
	})
	if err != nil {
		return fmt.Errorf("simulith create vpc endpoint: %w", err)
	}
	if created.VpcEndpoint == nil || aws.ToString(created.VpcEndpoint.VpcEndpointId) == "" {
		return fmt.Errorf("simulith: missing vpc endpoint id")
	}
	epID := aws.ToString(created.VpcEndpoint.VpcEndpointId)
	defer env.deleteSimVpcEndpoint(epID)

	if created.VpcEndpoint.VpcEndpointType != types.VpcEndpointTypeInterface {
		return fmt.Errorf("simulith: expected Interface type, got %s", created.VpcEndpoint.VpcEndpointType)
	}
	if len(created.VpcEndpoint.SubnetIds) != 1 || created.VpcEndpoint.SubnetIds[0] != subnetID {
		return fmt.Errorf("simulith: expected subnet %s, got %v", subnetID, created.VpcEndpoint.SubnetIds)
	}
	if len(created.VpcEndpoint.NetworkInterfaceIds) != 1 {
		return fmt.Errorf("simulith: expected one stub ENI, got %v", created.VpcEndpoint.NetworkInterfaceIds)
	}
	if len(created.VpcEndpoint.DnsEntries) == 0 {
		return fmt.Errorf("simulith: missing dns entries")
	}
	if aws.ToBool(created.VpcEndpoint.PrivateDnsEnabled) != true {
		return fmt.Errorf("simulith: expected private DNS enabled")
	}

	desc, err := env.sim.DescribeVpcEndpoints(env.ctx, &awsec2.DescribeVpcEndpointsInput{
		VpcEndpointIds: []string{epID},
	})
	if err != nil {
		return fmt.Errorf("simulith describe vpc endpoints: %w", err)
	}
	if len(desc.VpcEndpoints) != 1 {
		return fmt.Errorf("simulith: expected one endpoint")
	}

	if env.skipAWS {
		return nil
	}
	return nil
}

func scenarioNatGatewayLifecycle(env *env) error {
	vpcName := env.resourceName("vpc-nat")
	defer env.cleanupAWSVPCByName(vpcName)

	simVPC, err := env.sim.CreateVpc(env.ctx, &awsec2.CreateVpcInput{
		CidrBlock: aws.String(verifyCIDR),
		TagSpecifications: []types.TagSpecification{
			{
				ResourceType: types.ResourceTypeVpc,
				Tags:         []types.Tag{{Key: aws.String("Name"), Value: aws.String(vpcName)}},
			},
		},
	})
	if err != nil {
		return fmt.Errorf("simulith create vpc: %w", err)
	}
	vpcID := aws.ToString(simVPC.Vpc.VpcId)
	defer env.deleteSimVPC(vpcID)

	simSubnet, err := env.sim.CreateSubnet(env.ctx, &awsec2.CreateSubnetInput{
		VpcId:     aws.String(vpcID),
		CidrBlock: aws.String("10.42.1.0/24"),
	})
	if err != nil {
		return fmt.Errorf("simulith create subnet: %w", err)
	}
	subnetID := aws.ToString(simSubnet.Subnet.SubnetId)
	defer env.deleteSimSubnet(subnetID)

	eip, err := env.sim.AllocateAddress(env.ctx, &awsec2.AllocateAddressInput{
		Domain: types.DomainTypeVpc,
	})
	if err != nil {
		return fmt.Errorf("simulith allocate address: %w", err)
	}
	allocID := aws.ToString(eip.AllocationId)
	if allocID == "" || aws.ToString(eip.PublicIp) == "" {
		return fmt.Errorf("simulith: missing eip allocation")
	}
	defer env.releaseSimAddress(allocID)

	natOut, err := env.sim.CreateNatGateway(env.ctx, &awsec2.CreateNatGatewayInput{
		SubnetId:     aws.String(subnetID),
		AllocationId: aws.String(allocID),
	})
	if err != nil {
		return fmt.Errorf("simulith create nat gateway: %w", err)
	}
	if natOut.NatGateway == nil || aws.ToString(natOut.NatGateway.NatGatewayId) == "" {
		return fmt.Errorf("simulith: missing nat gateway id")
	}
	natID := aws.ToString(natOut.NatGateway.NatGatewayId)
	defer env.deleteSimNatGateway(natID)

	if natOut.NatGateway.State != types.NatGatewayStateAvailable {
		return fmt.Errorf("simulith: expected available nat, got %s", natOut.NatGateway.State)
	}
	if len(natOut.NatGateway.NatGatewayAddresses) == 0 || aws.ToString(natOut.NatGateway.NatGatewayAddresses[0].AllocationId) != allocID {
		return fmt.Errorf("simulith: missing nat eip association")
	}

	rt, err := env.sim.CreateRouteTable(env.ctx, &awsec2.CreateRouteTableInput{VpcId: aws.String(vpcID)})
	if err != nil {
		return fmt.Errorf("simulith create route table: %w", err)
	}
	rtID := aws.ToString(rt.RouteTable.RouteTableId)
	if _, err := env.sim.CreateRoute(env.ctx, &awsec2.CreateRouteInput{
		RouteTableId:         aws.String(rtID),
		DestinationCidrBlock: aws.String("0.0.0.0/0"),
		NatGatewayId:         aws.String(natID),
	}); err != nil {
		return fmt.Errorf("simulith create nat route: %w", err)
	}
	defer func() {
		_, _ = env.sim.DeleteRoute(env.ctx, &awsec2.DeleteRouteInput{
			RouteTableId:         aws.String(rtID),
			DestinationCidrBlock: aws.String("0.0.0.0/0"),
		})
		_, _ = env.sim.DeleteRouteTable(env.ctx, &awsec2.DeleteRouteTableInput{RouteTableId: aws.String(rtID)})
	}()

	tables, err := env.sim.DescribeRouteTables(env.ctx, &awsec2.DescribeRouteTablesInput{
		RouteTableIds: []string{rtID},
	})
	if err != nil {
		return fmt.Errorf("simulith describe route tables: %w", err)
	}
	foundNAT := false
	for _, table := range tables.RouteTables {
		for _, route := range table.Routes {
			if aws.ToString(route.NatGatewayId) == natID {
				foundNAT = true
				break
			}
		}
	}
	if !foundNAT {
		return fmt.Errorf("simulith: expected natGatewayId on default route")
	}

	if env.skipAWS {
		return nil
	}
	return nil
}

func scenarioIGWRouteTableGatewayEndpoint(env *env) error {
	simVPC, err := env.sim.CreateVpc(env.ctx, &awsec2.CreateVpcInput{
		CidrBlock: aws.String(verifyCIDR),
	})
	if err != nil {
		return fmt.Errorf("simulith create vpc: %w", err)
	}
	vpcID := aws.ToString(simVPC.Vpc.VpcId)
	if vpcID == "" {
		return fmt.Errorf("simulith: missing vpc id")
	}

	var igwID, rtID, epID string
	defer func() {
		if epID != "" {
			env.deleteSimVpcEndpoint(epID)
		}
		if rtID != "" {
			_, _ = env.sim.DeleteRoute(env.ctx, &awsec2.DeleteRouteInput{
				RouteTableId:         aws.String(rtID),
				DestinationCidrBlock: aws.String("0.0.0.0/0"),
			})
			_, _ = env.sim.DeleteRouteTable(env.ctx, &awsec2.DeleteRouteTableInput{RouteTableId: aws.String(rtID)})
		}
		if igwID != "" {
			_, _ = env.sim.DetachInternetGateway(env.ctx, &awsec2.DetachInternetGatewayInput{
				InternetGatewayId: aws.String(igwID),
				VpcId:             aws.String(vpcID),
			})
			_, _ = env.sim.DeleteInternetGateway(env.ctx, &awsec2.DeleteInternetGatewayInput{
				InternetGatewayId: aws.String(igwID),
			})
		}
		env.deleteSimVPC(vpcID)
	}()

	igwOut, err := env.sim.CreateInternetGateway(env.ctx, &awsec2.CreateInternetGatewayInput{})
	if err != nil {
		return fmt.Errorf("simulith create internet gateway: %w", err)
	}
	igwID = aws.ToString(igwOut.InternetGateway.InternetGatewayId)
	if igwID == "" {
		return fmt.Errorf("simulith: missing internet gateway id")
	}

	if _, err := env.sim.AttachInternetGateway(env.ctx, &awsec2.AttachInternetGatewayInput{
		InternetGatewayId: aws.String(igwID),
		VpcId:             aws.String(vpcID),
	}); err != nil {
		return fmt.Errorf("simulith attach internet gateway: %w", err)
	}

	igwDesc, err := env.sim.DescribeInternetGateways(env.ctx, &awsec2.DescribeInternetGatewaysInput{
		InternetGatewayIds: []string{igwID},
	})
	if err != nil {
		return fmt.Errorf("simulith describe internet gateways: %w", err)
	}
	if len(igwDesc.InternetGateways) != 1 {
		return fmt.Errorf("simulith: expected 1 igw, got %d", len(igwDesc.InternetGateways))
	}

	rtOut, err := env.sim.CreateRouteTable(env.ctx, &awsec2.CreateRouteTableInput{VpcId: aws.String(vpcID)})
	if err != nil {
		return fmt.Errorf("simulith create route table: %w", err)
	}
	rtID = aws.ToString(rtOut.RouteTable.RouteTableId)
	if rtID == "" {
		return fmt.Errorf("simulith: missing route table id")
	}

	if _, err := env.sim.CreateRoute(env.ctx, &awsec2.CreateRouteInput{
		RouteTableId:         aws.String(rtID),
		DestinationCidrBlock: aws.String("0.0.0.0/0"),
		GatewayId:            aws.String(igwID),
	}); err != nil {
		return fmt.Errorf("simulith create igw route: %w", err)
	}

	rtDesc, err := env.sim.DescribeRouteTables(env.ctx, &awsec2.DescribeRouteTablesInput{
		RouteTableIds: []string{rtID},
	})
	if err != nil {
		return fmt.Errorf("simulith describe route tables: %w", err)
	}
	foundIGW := false
	for _, table := range rtDesc.RouteTables {
		for _, route := range table.Routes {
			if aws.ToString(route.GatewayId) == igwID {
				foundIGW = true
				break
			}
		}
	}
	if !foundIGW {
		return fmt.Errorf("simulith: expected gatewayId on default route")
	}

	s3Service := "com.amazonaws.us-east-1.s3"
	epOut, err := env.sim.CreateVpcEndpoint(env.ctx, &awsec2.CreateVpcEndpointInput{
		VpcId:           aws.String(vpcID),
		ServiceName:     aws.String(s3Service),
		VpcEndpointType: types.VpcEndpointTypeGateway,
		RouteTableIds:   []string{rtID},
	})
	if err != nil {
		return fmt.Errorf("simulith create gateway vpc endpoint: %w", err)
	}
	if epOut.VpcEndpoint == nil || aws.ToString(epOut.VpcEndpoint.VpcEndpointId) == "" {
		return fmt.Errorf("simulith: missing vpc endpoint id")
	}
	epID = aws.ToString(epOut.VpcEndpoint.VpcEndpointId)
	if epOut.VpcEndpoint.VpcEndpointType != types.VpcEndpointTypeGateway {
		return fmt.Errorf("simulith: expected Gateway endpoint type")
	}

	epDesc, err := env.sim.DescribeVpcEndpoints(env.ctx, &awsec2.DescribeVpcEndpointsInput{
		VpcEndpointIds: []string{epID},
	})
	if err != nil {
		return fmt.Errorf("simulith describe vpc endpoints: %w", err)
	}
	if len(epDesc.VpcEndpoints) != 1 || aws.ToString(epDesc.VpcEndpoints[0].ServiceName) != s3Service {
		return fmt.Errorf("simulith: gateway endpoint describe mismatch")
	}

	if env.skipAWS {
		return nil
	}
	return nil
}

func scenarioNetworkAclLifecycle(env *env) error {
	vpcName := env.resourceName("vpc-nacl")
	defer env.cleanupAWSVPCByName(vpcName)

	simVPC, err := env.sim.CreateVpc(env.ctx, &awsec2.CreateVpcInput{
		CidrBlock: aws.String(verifyCIDR),
		TagSpecifications: []types.TagSpecification{
			{
				ResourceType: types.ResourceTypeVpc,
				Tags:         []types.Tag{{Key: aws.String("Name"), Value: aws.String(vpcName)}},
			},
		},
	})
	if err != nil {
		return fmt.Errorf("simulith create vpc: %w", err)
	}
	vpcID := aws.ToString(simVPC.Vpc.VpcId)
	defer env.deleteSimVPC(vpcID)

	simSubnet, err := env.sim.CreateSubnet(env.ctx, &awsec2.CreateSubnetInput{
		VpcId:     aws.String(vpcID),
		CidrBlock: aws.String("10.42.1.0/24"),
	})
	if err != nil {
		return fmt.Errorf("simulith create subnet: %w", err)
	}
	subnetID := aws.ToString(simSubnet.Subnet.SubnetId)
	defer env.deleteSimSubnet(subnetID)

	defaults, err := env.sim.DescribeNetworkAcls(env.ctx, &awsec2.DescribeNetworkAclsInput{
		Filters: []types.Filter{
			{Name: aws.String("vpc-id"), Values: []string{vpcID}},
			{Name: aws.String("default"), Values: []string{"true"}},
		},
	})
	if err != nil {
		return fmt.Errorf("simulith describe default nacl: %w", err)
	}
	if len(defaults.NetworkAcls) != 1 || aws.ToString(defaults.NetworkAcls[0].NetworkAclId) == "" {
		return fmt.Errorf("simulith: missing default network acl")
	}
	defaultACL := aws.ToString(defaults.NetworkAcls[0].NetworkAclId)

	desc, err := env.sim.DescribeNetworkAcls(env.ctx, &awsec2.DescribeNetworkAclsInput{
		Filters: []types.Filter{{
			Name:   aws.String("association.subnet-id"),
			Values: []string{subnetID},
		}},
	})
	if err != nil {
		return fmt.Errorf("simulith describe default nacl: %w", err)
	}
	if len(desc.NetworkAcls) != 1 || aws.ToString(desc.NetworkAcls[0].NetworkAclId) != defaultACL {
		return fmt.Errorf("simulith: expected default nacl associated to subnet")
	}
	var assocID string
	for _, assoc := range desc.NetworkAcls[0].Associations {
		if aws.ToString(assoc.SubnetId) == subnetID {
			assocID = aws.ToString(assoc.NetworkAclAssociationId)
			break
		}
	}
	if assocID == "" {
		return fmt.Errorf("simulith: missing nacl association id")
	}

	created, err := env.sim.CreateNetworkAcl(env.ctx, &awsec2.CreateNetworkAclInput{
		VpcId: aws.String(vpcID),
	})
	if err != nil {
		return fmt.Errorf("simulith create network acl: %w", err)
	}
	aclID := aws.ToString(created.NetworkAcl.NetworkAclId)
	if aclID == "" {
		return fmt.Errorf("simulith: missing network acl id")
	}
	defer env.deleteSimNetworkAcl(aclID)

	for _, egress := range []bool{false, true} {
		if _, err := env.sim.CreateNetworkAclEntry(env.ctx, &awsec2.CreateNetworkAclEntryInput{
			NetworkAclId: aws.String(aclID),
			RuleNumber:   aws.Int32(100),
			Protocol:     aws.String("-1"),
			RuleAction:   types.RuleActionAllow,
			Egress:       aws.Bool(egress),
			CidrBlock:    aws.String("0.0.0.0/0"),
		}); err != nil {
			return fmt.Errorf("simulith create nacl entry egress=%v: %w", egress, err)
		}
	}

	replaced, err := env.sim.ReplaceNetworkAclAssociation(env.ctx, &awsec2.ReplaceNetworkAclAssociationInput{
		AssociationId: aws.String(assocID),
		NetworkAclId:  aws.String(aclID),
	})
	if err != nil {
		return fmt.Errorf("simulith replace nacl association: %w", err)
	}
	newAssoc := aws.ToString(replaced.NewAssociationId)
	if newAssoc == "" {
		return fmt.Errorf("simulith: missing new association id")
	}

	custom, err := env.sim.DescribeNetworkAcls(env.ctx, &awsec2.DescribeNetworkAclsInput{
		Filters: []types.Filter{{
			Name:   aws.String("association.subnet-id"),
			Values: []string{subnetID},
		}},
	})
	if err != nil {
		return fmt.Errorf("simulith describe custom nacl: %w", err)
	}
	if len(custom.NetworkAcls) != 1 || aws.ToString(custom.NetworkAcls[0].NetworkAclId) != aclID {
		return fmt.Errorf("simulith: expected custom nacl associated to subnet")
	}

	if _, err := env.sim.ReplaceNetworkAclAssociation(env.ctx, &awsec2.ReplaceNetworkAclAssociationInput{
		AssociationId: aws.String(newAssoc),
		NetworkAclId:  aws.String(defaultACL),
	}); err != nil {
		return fmt.Errorf("simulith restore default nacl: %w", err)
	}

	if env.skipAWS {
		return nil
	}
	return nil
}

func requireNode() error {
	if _, err := exec.LookPath("node"); err != nil {
		return newSkipError("node not available on host PATH (required for Lambda VPC invoke verify)")
	}
	return nil
}

func (env *env) deleteSimVPC(id string) {
	_, _ = env.sim.DeleteVpc(env.ctx, &awsec2.DeleteVpcInput{VpcId: aws.String(id)})
}

func (env *env) deleteSimSubnet(id string) {
	_, _ = env.sim.DeleteSubnet(env.ctx, &awsec2.DeleteSubnetInput{SubnetId: aws.String(id)})
}

func (env *env) deleteSimSecurityGroup(id string) {
	_, _ = env.sim.DeleteSecurityGroup(env.ctx, &awsec2.DeleteSecurityGroupInput{GroupId: aws.String(id)})
}

func (env *env) deleteSimVpcEndpoint(id string) {
	_, _ = env.sim.DeleteVpcEndpoints(env.ctx, &awsec2.DeleteVpcEndpointsInput{VpcEndpointIds: []string{id}})
}

func (env *env) deleteSimNatGateway(id string) {
	_, _ = env.sim.DeleteNatGateway(env.ctx, &awsec2.DeleteNatGatewayInput{NatGatewayId: aws.String(id)})
}

func (env *env) deleteSimNetworkAcl(id string) {
	_, _ = env.sim.DeleteNetworkAcl(env.ctx, &awsec2.DeleteNetworkAclInput{NetworkAclId: aws.String(id)})
}

func (env *env) releaseSimAddress(id string) {
	_, _ = env.sim.ReleaseAddress(env.ctx, &awsec2.ReleaseAddressInput{AllocationId: aws.String(id)})
}

func (env *env) deleteSimFunction(name string) {
	_, _ = env.simLambda.DeleteFunction(env.ctx, &awslambda.DeleteFunctionInput{FunctionName: aws.String(name)})
}

func (env *env) cleanupAWSVPCByName(name string) {
	if env.skipAWS || env.skipAWSCleanup || env.aws == nil || name == "" {
		return
	}
	desc, err := env.aws.DescribeVpcs(env.ctx, &awsec2.DescribeVpcsInput{
		Filters: []types.Filter{{
			Name:   aws.String("tag:Name"),
			Values: []string{name},
		}},
	})
	if err != nil || len(desc.Vpcs) == 0 {
		return
	}
	for _, vpc := range desc.Vpcs {
		env.cleanupAWSVPC(aws.ToString(vpc.VpcId))
	}
}

func (env *env) cleanupAWSVPC(id string) {
	if env.skipAWS || env.skipAWSCleanup || env.aws == nil || id == "" {
		return
	}
	_, err := env.aws.DeleteVpc(env.ctx, &awsec2.DeleteVpcInput{VpcId: aws.String(id)})
	if err != nil {
		fmt.Fprintf(env.output, "  warn: could not delete AWS vpc %q: %v\n", id, err)
		if env.strictCleanup {
			env.cleanupFailed = append(env.cleanupFailed, id)
		}
		return
	}
	env.untrackAWSVPC(id)
}

func compareOutputs(awsOut, simOut any) error {
	awsJSON, err := compare.MarshalOutput(awsOut)
	if err != nil {
		return fmt.Errorf("marshal aws output: %w", err)
	}
	simJSON, err := compare.MarshalOutput(simOut)
	if err != nil {
		return fmt.Errorf("marshal simulith output: %w", err)
	}
	ok, diff, detail := compare.EqualEC2WithDetail(awsJSON, simJSON)
	if !ok {
		return newDiffError(diff, detail)
	}
	return nil
}
