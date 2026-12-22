package queryresp

import (
	"fmt"
	"net/http"
	"strings"

	"github.com/simulith/simulith/runtime/internal/state"
)

const ec2XMLNS = "http://ec2.amazonaws.com/doc/2016-11-15/"

// WriteEC2Error writes an EC2 Query API error envelope (Response/Errors/RequestID)
// so aws-sdk-go-v2 ec2 can parse Code and RequestID (not ErrorResponse/UnknownError).
func WriteEC2Error(w http.ResponseWriter, fault Fault) {
	if fault.Status == 0 {
		fault.Status = http.StatusBadRequest
	}
	rid := newRequestID()
	body := fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>`+"\n"+
		`<Response>`+"\n"+
		`  <Errors>`+"\n"+
		`    <Error>`+"\n"+
		`      <Code>%s</Code>`+"\n"+
		`      <Message>%s</Message>`+"\n"+
		`    </Error>`+"\n"+
		`  </Errors>`+"\n"+
		`  <RequestID>%s</RequestID>`+"\n"+
		`</Response>`+"\n",
		escapeXML(fault.Code), escapeXML(fault.Message), rid)
	w.Header().Set("Content-Type", "text/xml")
	w.WriteHeader(fault.Status)
	_, _ = w.Write([]byte(body))
}

// WriteEC2Empty writes an EC2 success response with an empty result element.
func WriteEC2Empty(w http.ResponseWriter, action string) {
	writeEC2(w, action, fmt.Sprintf("  <%sResult/>\n", action))
}

// WriteEC2CreateVpc writes CreateVpc response payload (AWS SDK expects <vpc> under CreateVpcResponse).
func WriteEC2CreateVpc(w http.ResponseWriter, vpc state.StoredEC2VPC) {
	writeEC2(w, "CreateVpc", fmt.Sprintf("  <vpc>\n%s  </vpc>\n", vpcFieldsXML(vpc, "    ")))
}

// WriteEC2DescribeVpcs writes DescribeVpcs response payload.
func WriteEC2DescribeVpcs(w http.ResponseWriter, vpcs []state.StoredEC2VPC) {
	var b strings.Builder
	b.WriteString("  <vpcSet>\n")
	for _, vpc := range vpcs {
		b.WriteString(vpcItemXML(vpc))
	}
	b.WriteString("  </vpcSet>\n")
	writeEC2(w, "DescribeVpcs", b.String())
}

// WriteEC2CreateSubnet writes CreateSubnet response payload.
func WriteEC2CreateSubnet(w http.ResponseWriter, subnet state.StoredEC2Subnet) {
	writeEC2(w, "CreateSubnet", fmt.Sprintf("  <subnet>\n%s  </subnet>\n", subnetFieldsXML(subnet, "    ")))
}

// WriteEC2DescribeSubnets writes DescribeSubnets response payload.
func WriteEC2DescribeSubnets(w http.ResponseWriter, subnets []state.StoredEC2Subnet) {
	var b strings.Builder
	b.WriteString("  <subnetSet>\n")
	for _, subnet := range subnets {
		b.WriteString(subnetItemXML(subnet))
	}
	b.WriteString("  </subnetSet>\n")
	writeEC2(w, "DescribeSubnets", b.String())
}

// WriteEC2CreateSecurityGroup writes CreateSecurityGroup response payload.
func WriteEC2CreateSecurityGroup(w http.ResponseWriter, groupID string) {
	inner := fmt.Sprintf("  <groupId>%s</groupId>\n", escapeXML(groupID))
	writeEC2(w, "CreateSecurityGroup", inner)
}

// WriteEC2DescribeSecurityGroups writes DescribeSecurityGroups response payload.
func WriteEC2DescribeSecurityGroups(w http.ResponseWriter, groups []state.StoredEC2SecurityGroup) {
	var b strings.Builder
	b.WriteString("  <securityGroupInfo>\n")
	for _, sg := range groups {
		b.WriteString(securityGroupItemXML(sg))
	}
	b.WriteString("  </securityGroupInfo>\n")
	writeEC2(w, "DescribeSecurityGroups", b.String())
}

// WriteEC2CreateInternetGateway writes CreateInternetGateway response payload.
func WriteEC2CreateInternetGateway(w http.ResponseWriter, igw state.StoredEC2InternetGateway) {
	writeEC2(w, "CreateInternetGateway", fmt.Sprintf("  <internetGateway>\n%s  </internetGateway>\n", igwFieldsXML(igw, "    ")))
}

// WriteEC2DescribeInternetGateways writes DescribeInternetGateways response payload.
func WriteEC2DescribeInternetGateways(w http.ResponseWriter, igws []state.StoredEC2InternetGateway) {
	var b strings.Builder
	b.WriteString("  <internetGatewaySet>\n")
	for _, igw := range igws {
		b.WriteString(igwItemXML(igw))
	}
	b.WriteString("  </internetGatewaySet>\n")
	writeEC2(w, "DescribeInternetGateways", b.String())
}

// WriteEC2CreateRouteTable writes CreateRouteTable response payload.
func WriteEC2CreateRouteTable(w http.ResponseWriter, rt state.StoredEC2RouteTable) {
	writeEC2(w, "CreateRouteTable", fmt.Sprintf("  <routeTable>\n%s  </routeTable>\n", routeTableFieldsXML(rt, "    ")))
}

// WriteEC2DescribeRouteTables writes DescribeRouteTables response payload.
func WriteEC2DescribeRouteTables(w http.ResponseWriter, tables []state.StoredEC2RouteTable) {
	var b strings.Builder
	b.WriteString("  <routeTableSet>\n")
	for _, rt := range tables {
		b.WriteString(routeTableItemXML(rt))
	}
	b.WriteString("  </routeTableSet>\n")
	writeEC2(w, "DescribeRouteTables", b.String())
}

// WriteEC2AssociateRouteTable writes AssociateRouteTable response payload.
func WriteEC2AssociateRouteTable(w http.ResponseWriter, associationID string) {
	inner := fmt.Sprintf("  <associationId>%s</associationId>\n", escapeXML(associationID))
	writeEC2(w, "AssociateRouteTable", inner)
}

// WriteEC2CreateVpcEndpoint writes CreateVpcEndpoint response payload.
func WriteEC2CreateVpcEndpoint(w http.ResponseWriter, ep state.StoredEC2VpcEndpoint) {
	writeEC2(w, "CreateVpcEndpoint", fmt.Sprintf("  <vpcEndpoint>\n%s  </vpcEndpoint>\n", vpcEndpointFieldsXML(ep, "    ")))
}

// WriteEC2DescribeVpcEndpoints writes DescribeVpcEndpoints response payload.
func WriteEC2DescribeVpcEndpoints(w http.ResponseWriter, endpoints []state.StoredEC2VpcEndpoint) {
	var b strings.Builder
	b.WriteString("  <vpcEndpointSet>\n")
	for _, ep := range endpoints {
		b.WriteString(vpcEndpointItemXML(ep))
	}
	b.WriteString("  </vpcEndpointSet>\n")
	writeEC2(w, "DescribeVpcEndpoints", b.String())
}

// WriteEC2ModifyVpcEndpoint writes ModifyVpcEndpoint response payload.
func WriteEC2ModifyVpcEndpoint(w http.ResponseWriter, ep state.StoredEC2VpcEndpoint) {
	writeEC2(w, "ModifyVpcEndpoint", fmt.Sprintf("  <vpcEndpoint>\n%s  </vpcEndpoint>\n", vpcEndpointFieldsXML(ep, "    ")))
}

// WriteEC2DescribeVpcAttribute writes DescribeVpcAttribute response payload.
func WriteEC2DescribeVpcAttribute(w http.ResponseWriter, attribute string, value bool) {
	val := "false"
	if value {
		val = "true"
	}
	inner := fmt.Sprintf("  <%s>\n    <value>%s</value>\n  </%s>\n", attribute, val, attribute)
	writeEC2(w, "DescribeVpcAttribute", inner)
}

// WriteEC2DescribeTags writes DescribeTags response payload.
func WriteEC2DescribeTags(w http.ResponseWriter, tagMap map[string]map[string]string) {
	var b strings.Builder
	b.WriteString("  <tagSet>\n")
	for resourceID, tags := range tagMap {
		for k, v := range tags {
			b.WriteString("    <item>\n")
			b.WriteString(fmt.Sprintf("      <resourceId>%s</resourceId>\n", escapeXML(resourceID)))
			b.WriteString(fmt.Sprintf("      <key>%s</key>\n", escapeXML(k)))
			b.WriteString(fmt.Sprintf("      <value>%s</value>\n", escapeXML(v)))
			b.WriteString("    </item>\n")
		}
	}
	b.WriteString("  </tagSet>\n")
	writeEC2(w, "DescribeTags", b.String())
}

// WriteEC2DescribeNetworkInterfaces writes stub ENIs for Interface VPC endpoints.
func WriteEC2DescribeNetworkInterfaces(w http.ResponseWriter, items []EC2NetworkInterface) {
	if len(items) == 0 {
		writeEC2(w, "DescribeNetworkInterfaces", "  <networkInterfaceSet/>\n")
		return
	}
	var b strings.Builder
	b.WriteString("  <networkInterfaceSet>\n")
	for _, ni := range items {
		b.WriteString("    <item>\n")
		b.WriteString(fmt.Sprintf("      <networkInterfaceId>%s</networkInterfaceId>\n", escapeXML(ni.ID)))
		b.WriteString(fmt.Sprintf("      <subnetId>%s</subnetId>\n", escapeXML(ni.SubnetID)))
		b.WriteString(fmt.Sprintf("      <vpcId>%s</vpcId>\n", escapeXML(ni.VPCID)))
		b.WriteString(fmt.Sprintf("      <description>%s</description>\n", escapeXML(ni.Description)))
		b.WriteString("      <status>in-use</status>\n")
		b.WriteString("      <requesterManaged>true</requesterManaged>\n")
		ifaceType := ni.InterfaceType
		if ifaceType == "" {
			ifaceType = "vpc_endpoint"
		}
		b.WriteString(fmt.Sprintf("      <interfaceType>%s</interfaceType>\n", escapeXML(ifaceType)))
		if ni.PrivateIP != "" {
			b.WriteString(fmt.Sprintf("      <privateIpAddress>%s</privateIpAddress>\n", escapeXML(ni.PrivateIP)))
			b.WriteString("      <privateIpAddressesSet>\n")
			b.WriteString("        <item>\n")
			b.WriteString(fmt.Sprintf("          <privateIpAddress>%s</privateIpAddress>\n", escapeXML(ni.PrivateIP)))
			b.WriteString("          <primary>true</primary>\n")
			b.WriteString("        </item>\n")
			b.WriteString("      </privateIpAddressesSet>\n")
		}
		if len(ni.GroupIDs) > 0 {
			b.WriteString("      <groupSet>\n")
			for _, gid := range ni.GroupIDs {
				b.WriteString("        <item>\n")
				b.WriteString(fmt.Sprintf("          <groupId>%s</groupId>\n", escapeXML(gid)))
				b.WriteString("        </item>\n")
			}
			b.WriteString("      </groupSet>\n")
		}
		b.WriteString("    </item>\n")
	}
	b.WriteString("  </networkInterfaceSet>\n")
	writeEC2(w, "DescribeNetworkInterfaces", b.String())
}

// EC2NetworkInterface is a stub ENI attached to an Interface VPC endpoint.
type EC2NetworkInterface struct {
	ID            string
	SubnetID      string
	VPCID         string
	PrivateIP     string
	Description   string
	GroupIDs      []string
	InterfaceType string
}

// WriteEC2DescribePrefixLists writes an empty prefix-list set.
// Terraform aws_vpc_endpoint Read treats NotFound as "no cidr_blocks" (Interface endpoints).
func WriteEC2DescribePrefixLists(w http.ResponseWriter) {
	writeEC2(w, "DescribePrefixLists", "  <prefixListSet/>\n")
}

// WriteEC2AllocateAddress writes AllocateAddress response payload.
func WriteEC2AllocateAddress(w http.ResponseWriter, addr state.StoredEC2Address) {
	var b strings.Builder
	b.WriteString(fmt.Sprintf("  <publicIp>%s</publicIp>\n", escapeXML(addr.PublicIP)))
	b.WriteString(fmt.Sprintf("  <allocationId>%s</allocationId>\n", escapeXML(addr.AllocationID)))
	b.WriteString(fmt.Sprintf("  <domain>%s</domain>\n", escapeXML(addr.Domain)))
	writeEC2(w, "AllocateAddress", b.String())
}

// WriteEC2DescribeAddresses writes DescribeAddresses response payload.
func WriteEC2DescribeAddresses(w http.ResponseWriter, addrs []state.StoredEC2Address) {
	if len(addrs) == 0 {
		writeEC2(w, "DescribeAddresses", "  <addressesSet/>\n")
		return
	}
	var b strings.Builder
	b.WriteString("  <addressesSet>\n")
	for _, addr := range addrs {
		b.WriteString("    <item>\n")
		b.WriteString(fmt.Sprintf("      <publicIp>%s</publicIp>\n", escapeXML(addr.PublicIP)))
		b.WriteString(fmt.Sprintf("      <allocationId>%s</allocationId>\n", escapeXML(addr.AllocationID)))
		b.WriteString(fmt.Sprintf("      <domain>%s</domain>\n", escapeXML(addr.Domain)))
		if addr.AssociationID != "" {
			b.WriteString(fmt.Sprintf("      <associationId>%s</associationId>\n", escapeXML(addr.AssociationID)))
		}
		if addr.NetworkInterfaceID != "" {
			b.WriteString(fmt.Sprintf("      <networkInterfaceId>%s</networkInterfaceId>\n", escapeXML(addr.NetworkInterfaceID)))
		}
		if addr.PrivateIP != "" {
			b.WriteString(fmt.Sprintf("      <privateIpAddress>%s</privateIpAddress>\n", escapeXML(addr.PrivateIP)))
		}
		b.WriteString("      <publicIpv4Pool>amazon</publicIpv4Pool>\n")
		b.WriteString("      <networkBorderGroup>us-east-1</networkBorderGroup>\n")
		b.WriteString(tagSetXML(addr.Tags))
		b.WriteString("    </item>\n")
	}
	b.WriteString("  </addressesSet>\n")
	writeEC2(w, "DescribeAddresses", b.String())
}

// WriteEC2DescribeAddressesAttribute writes a stub domain-name attribute set.
// Terraform aws_eip Read treats an empty set as no ptr_record.
func WriteEC2DescribeAddressesAttribute(w http.ResponseWriter) {
	writeEC2(w, "DescribeAddressesAttribute", "  <addressSet/>\n")
}

// WriteEC2CreateNatGateway writes CreateNatGateway response payload.
func WriteEC2CreateNatGateway(w http.ResponseWriter, nat state.StoredEC2NatGateway) {
	writeEC2(w, "CreateNatGateway", fmt.Sprintf("  <natGateway>\n%s  </natGateway>\n", natGatewayFieldsXML(nat, "    ")))
}

// WriteEC2DescribeNatGateways writes DescribeNatGateways response payload.
func WriteEC2DescribeNatGateways(w http.ResponseWriter, nats []state.StoredEC2NatGateway) {
	if len(nats) == 0 {
		writeEC2(w, "DescribeNatGateways", "  <natGatewaySet/>\n")
		return
	}
	var b strings.Builder
	b.WriteString("  <natGatewaySet>\n")
	for _, nat := range nats {
		b.WriteString("    <item>\n")
		b.WriteString(natGatewayFieldsXML(nat, "      "))
		b.WriteString("    </item>\n")
	}
	b.WriteString("  </natGatewaySet>\n")
	writeEC2(w, "DescribeNatGateways", b.String())
}

func natGatewayFieldsXML(nat state.StoredEC2NatGateway, indent string) string {
	var b strings.Builder
	b.WriteString(fmt.Sprintf("%s<natGatewayId>%s</natGatewayId>\n", indent, escapeXML(nat.NatGatewayID)))
	b.WriteString(fmt.Sprintf("%s<subnetId>%s</subnetId>\n", indent, escapeXML(nat.SubnetID)))
	b.WriteString(fmt.Sprintf("%s<vpcId>%s</vpcId>\n", indent, escapeXML(nat.VPCID)))
	b.WriteString(fmt.Sprintf("%s<state>%s</state>\n", indent, escapeXML(nat.State)))
	b.WriteString(fmt.Sprintf("%s<createTime>%s</createTime>\n", indent, escapeXML(nat.CreatedAt)))
	conn := nat.ConnectivityType
	if conn == "" {
		conn = "public"
	}
	b.WriteString(fmt.Sprintf("%s<connectivityType>%s</connectivityType>\n", indent, escapeXML(conn)))
	b.WriteString(indent + "<natGatewayAddressSet>\n")
	b.WriteString(indent + "  <item>\n")
	if nat.AllocationID != "" {
		b.WriteString(fmt.Sprintf("%s    <allocationId>%s</allocationId>\n", indent, escapeXML(nat.AllocationID)))
	}
	if nat.NetworkInterfaceID != "" {
		b.WriteString(fmt.Sprintf("%s    <networkInterfaceId>%s</networkInterfaceId>\n", indent, escapeXML(nat.NetworkInterfaceID)))
	}
	if nat.PrivateIP != "" {
		b.WriteString(fmt.Sprintf("%s    <privateIp>%s</privateIp>\n", indent, escapeXML(nat.PrivateIP)))
	}
	if nat.PublicIP != "" {
		b.WriteString(fmt.Sprintf("%s    <publicIp>%s</publicIp>\n", indent, escapeXML(nat.PublicIP)))
	}
	b.WriteString(indent + "  </item>\n")
	b.WriteString(indent + "</natGatewayAddressSet>\n")
	b.WriteString(tagSetXML(nat.Tags))
	return b.String()
}

// WriteEC2CreateNetworkAcl writes CreateNetworkAcl response payload.
func WriteEC2CreateNetworkAcl(w http.ResponseWriter, acl state.StoredEC2NetworkAcl) {
	writeEC2(w, "CreateNetworkAcl", fmt.Sprintf("  <networkAcl>\n%s  </networkAcl>\n", networkAclFieldsXML(acl, "    ")))
}

// WriteEC2DescribeNetworkAcls writes DescribeNetworkAcls response payload.
func WriteEC2DescribeNetworkAcls(w http.ResponseWriter, acls []state.StoredEC2NetworkAcl) {
	if len(acls) == 0 {
		writeEC2(w, "DescribeNetworkAcls", "  <networkAclSet/>\n")
		return
	}
	var b strings.Builder
	b.WriteString("  <networkAclSet>\n")
	for _, acl := range acls {
		b.WriteString("    <item>\n")
		b.WriteString(networkAclFieldsXML(acl, "      "))
		b.WriteString("    </item>\n")
	}
	b.WriteString("  </networkAclSet>\n")
	writeEC2(w, "DescribeNetworkAcls", b.String())
}

// WriteEC2ReplaceNetworkAclAssociation writes ReplaceNetworkAclAssociation response payload.
func WriteEC2ReplaceNetworkAclAssociation(w http.ResponseWriter, associationID string) {
	writeEC2(w, "ReplaceNetworkAclAssociation", fmt.Sprintf("  <newAssociationId>%s</newAssociationId>\n", escapeXML(associationID)))
}

func networkAclFieldsXML(acl state.StoredEC2NetworkAcl, indent string) string {
	var b strings.Builder
	b.WriteString(fmt.Sprintf("%s<networkAclId>%s</networkAclId>\n", indent, escapeXML(acl.NetworkAclID)))
	b.WriteString(fmt.Sprintf("%s<vpcId>%s</vpcId>\n", indent, escapeXML(acl.VPCID)))
	if acl.IsDefault {
		b.WriteString(indent + "<default>true</default>\n")
	} else {
		b.WriteString(indent + "<default>false</default>\n")
	}
	if acl.OwnerID != "" {
		b.WriteString(fmt.Sprintf("%s<ownerId>%s</ownerId>\n", indent, escapeXML(acl.OwnerID)))
	}
	b.WriteString(indent + "<entrySet>\n")
	for _, entry := range acl.Entries {
		b.WriteString(indent + "  <item>\n")
		b.WriteString(fmt.Sprintf("%s    <ruleNumber>%d</ruleNumber>\n", indent, entry.RuleNumber))
		b.WriteString(fmt.Sprintf("%s    <protocol>%s</protocol>\n", indent, escapeXML(entry.Protocol)))
		b.WriteString(fmt.Sprintf("%s    <ruleAction>%s</ruleAction>\n", indent, escapeXML(entry.RuleAction)))
		if entry.Egress {
			b.WriteString(indent + "    <egress>true</egress>\n")
		} else {
			b.WriteString(indent + "    <egress>false</egress>\n")
		}
		if entry.CidrBlock != "" {
			b.WriteString(fmt.Sprintf("%s    <cidrBlock>%s</cidrBlock>\n", indent, escapeXML(entry.CidrBlock)))
		}
		if entry.Ipv6CidrBlock != "" {
			b.WriteString(fmt.Sprintf("%s    <ipv6CidrBlock>%s</ipv6CidrBlock>\n", indent, escapeXML(entry.Ipv6CidrBlock)))
		}
		if entry.Protocol != "-1" || entry.FromPort != 0 || entry.ToPort != 0 {
			if entry.Protocol != "-1" {
				b.WriteString(indent + "    <portRange>\n")
				b.WriteString(fmt.Sprintf("%s      <from>%d</from>\n", indent, entry.FromPort))
				b.WriteString(fmt.Sprintf("%s      <to>%d</to>\n", indent, entry.ToPort))
				b.WriteString(indent + "    </portRange>\n")
			}
		}
		b.WriteString(indent + "  </item>\n")
	}
	b.WriteString(indent + "</entrySet>\n")
	b.WriteString(indent + "<associationSet>\n")
	for _, assoc := range acl.Associations {
		b.WriteString(indent + "  <item>\n")
		b.WriteString(fmt.Sprintf("%s    <networkAclAssociationId>%s</networkAclAssociationId>\n", indent, escapeXML(assoc.AssociationID)))
		b.WriteString(fmt.Sprintf("%s    <networkAclId>%s</networkAclId>\n", indent, escapeXML(assoc.NetworkAclID)))
		b.WriteString(fmt.Sprintf("%s    <subnetId>%s</subnetId>\n", indent, escapeXML(assoc.SubnetID)))
		b.WriteString(indent + "  </item>\n")
	}
	b.WriteString(indent + "</associationSet>\n")
	b.WriteString(tagSetXML(acl.Tags))
	return b.String()
}

// WriteEC2DescribeAvailabilityZones writes DescribeAvailabilityZones (static regional zones).
func WriteEC2DescribeAvailabilityZones(w http.ResponseWriter, region string, zoneNames []string) {
	var b strings.Builder
	b.WriteString("  <availabilityZoneInfo>\n")
	for _, name := range zoneNames {
		b.WriteString("    <item>\n")
		b.WriteString(fmt.Sprintf("      <zoneName>%s</zoneName>\n", escapeXML(name)))
		b.WriteString("      <zoneState>available</zoneState>\n")
		b.WriteString(fmt.Sprintf("      <regionName>%s</regionName>\n", escapeXML(region)))
		b.WriteString("    </item>\n")
	}
	b.WriteString("  </availabilityZoneInfo>\n")
	writeEC2(w, "DescribeAvailabilityZones", b.String())
}

// WriteEC2DescribeInstances writes DescribeInstances (reservationSet). Nil reservations → empty set.
func WriteEC2DescribeInstances(w http.ResponseWriter, reservations []EC2ReservationXML) {
	var b strings.Builder
	b.WriteString("  <reservationSet>\n")
	for _, res := range reservations {
		b.WriteString("    <item>\n")
		b.WriteString(fmt.Sprintf("      <reservationId>%s</reservationId>\n", escapeXML(res.ReservationID)))
		b.WriteString("      <instancesSet>\n")
		for _, inst := range res.Instances {
			b.WriteString(instanceItemXML(inst))
		}
		b.WriteString("      </instancesSet>\n")
		b.WriteString("    </item>\n")
	}
	b.WriteString("  </reservationSet>\n")
	writeEC2(w, "DescribeInstances", b.String())
}

// WriteEC2RunInstances writes RunInstances (metadata instances, no boot).
func WriteEC2RunInstances(w http.ResponseWriter, ownerID, reservationID string, instances []EC2InstanceXML) {
	var b strings.Builder
	b.WriteString("  <groupSet/>\n")
	b.WriteString("  <instancesSet>\n")
	for _, inst := range instances {
		b.WriteString(instanceItemXML(inst))
	}
	b.WriteString("  </instancesSet>\n")
	if ownerID != "" {
		b.WriteString(fmt.Sprintf("  <ownerId>%s</ownerId>\n", escapeXML(ownerID)))
	}
	if reservationID != "" {
		b.WriteString(fmt.Sprintf("  <reservationId>%s</reservationId>\n", escapeXML(reservationID)))
	}
	writeEC2(w, "RunInstances", b.String())
}

// EC2InstanceStateChangeXML is a TerminateInstances state change item.
type EC2InstanceStateChangeXML struct {
	InstanceID    string
	PreviousState string
	CurrentState  string
}

// WriteEC2TerminateInstances writes TerminateInstances.
func WriteEC2TerminateInstances(w http.ResponseWriter, changes []EC2InstanceStateChangeXML) {
	var b strings.Builder
	b.WriteString("  <instancesSet>\n")
	for _, ch := range changes {
		b.WriteString("    <item>\n")
		b.WriteString(fmt.Sprintf("      <instanceId>%s</instanceId>\n", escapeXML(ch.InstanceID)))
		b.WriteString("      <currentState>\n")
		b.WriteString(fmt.Sprintf("        <name>%s</name>\n", escapeXML(ch.CurrentState)))
		b.WriteString("      </currentState>\n")
		b.WriteString("      <previousState>\n")
		b.WriteString(fmt.Sprintf("        <name>%s</name>\n", escapeXML(ch.PreviousState)))
		b.WriteString("      </previousState>\n")
		b.WriteString("    </item>\n")
	}
	b.WriteString("  </instancesSet>\n")
	writeEC2(w, "TerminateInstances", b.String())
}

// EC2ReservationXML is a minimal DescribeInstances reservation block.
type EC2ReservationXML struct {
	ReservationID string
	Instances       []EC2InstanceXML
}

// EC2InstanceXML is a minimal DescribeInstances instance block (expanded).
type EC2InstanceXML struct {
	InstanceID       string
	InstanceType     string
	ImageID          string
	StateName        string
	AvailabilityZone string
	PrivateIPAddress string
	PublicIPAddress  string
	SubnetID         string
	VPCID            string
	Tags             map[string]string
}

// EC2VolumeAttachmentXML is a DescribeVolumes attachment block.
type EC2VolumeAttachmentXML struct {
	VolumeID   string
	InstanceID string
	Device     string
	State      string
}

// EC2VolumeXML is a minimal EBS volume block.
type EC2VolumeXML struct {
	VolumeID         string
	Size             int
	AvailabilityZone string
	VolumeType       string
	State            string
	SnapshotID       string
	Encrypted        bool
	Attachments      []EC2VolumeAttachmentXML
}

// WriteEC2CreateVolume writes CreateVolume (flat volume fields; not volumeSet/item).
func WriteEC2CreateVolume(w http.ResponseWriter, vol EC2VolumeXML) {
	var b strings.Builder
	b.WriteString(volumeFieldsXML(vol, "  "))
	writeEC2(w, "CreateVolume", b.String())
}

// WriteEC2DescribeVolumes writes DescribeVolumes.
func WriteEC2DescribeVolumes(w http.ResponseWriter, volumes []EC2VolumeXML) {
	var b strings.Builder
	b.WriteString("  <volumeSet>\n")
	for _, vol := range volumes {
		b.WriteString(volumeItemXML(vol, "    "))
	}
	b.WriteString("  </volumeSet>\n")
	writeEC2(w, "DescribeVolumes", b.String())
}

// WriteEC2DeleteVolume writes DeleteVolume (empty result).
func WriteEC2DeleteVolume(w http.ResponseWriter) {
	writeEC2(w, "DeleteVolume", "  <return>true</return>\n")
}

// WriteEC2AttachVolume writes AttachVolume.
func WriteEC2AttachVolume(w http.ResponseWriter, att EC2VolumeAttachmentXML) {
	inner := fmt.Sprintf("  <volumeAttachment>\n%s  </volumeAttachment>\n", volumeAttachmentFieldsXML(att, "    "))
	writeEC2(w, "AttachVolume", inner)
}

// WriteEC2DetachVolume writes DetachVolume.
func WriteEC2DetachVolume(w http.ResponseWriter, att EC2VolumeAttachmentXML) {
	inner := fmt.Sprintf("  <volumeAttachment>\n%s  </volumeAttachment>\n", volumeAttachmentFieldsXML(att, "    "))
	writeEC2(w, "DetachVolume", inner)
}

func volumeAttachmentFieldsXML(att EC2VolumeAttachmentXML, indent string) string {
	var b strings.Builder
	if att.VolumeID != "" {
		b.WriteString(fmt.Sprintf("%s<volumeId>%s</volumeId>\n", indent, escapeXML(att.VolumeID)))
	}
	if att.InstanceID != "" {
		b.WriteString(fmt.Sprintf("%s<instanceId>%s</instanceId>\n", indent, escapeXML(att.InstanceID)))
	}
	if att.Device != "" {
		b.WriteString(fmt.Sprintf("%s<device>%s</device>\n", indent, escapeXML(att.Device)))
	}
	if att.State != "" {
		b.WriteString(fmt.Sprintf("%s<status>%s</status>\n", indent, escapeXML(att.State)))
	}
	return b.String()
}

func volumeFieldsXML(vol EC2VolumeXML, indent string) string {
	fieldIndent := indent + "  "
	var b strings.Builder
	if vol.VolumeID != "" {
		b.WriteString(fmt.Sprintf("%s<volumeId>%s</volumeId>\n", fieldIndent, escapeXML(vol.VolumeID)))
	}
	if vol.Size > 0 {
		b.WriteString(fmt.Sprintf("%s<size>%d</size>\n", fieldIndent, vol.Size))
	}
	if vol.AvailabilityZone != "" {
		b.WriteString(fmt.Sprintf("%s<availabilityZone>%s</availabilityZone>\n", fieldIndent, escapeXML(vol.AvailabilityZone)))
	}
	if vol.VolumeType != "" {
		b.WriteString(fmt.Sprintf("%s<volumeType>%s</volumeType>\n", fieldIndent, escapeXML(vol.VolumeType)))
	}
	if vol.State != "" {
		b.WriteString(fmt.Sprintf("%s<status>%s</status>\n", fieldIndent, escapeXML(vol.State)))
	}
	if vol.SnapshotID != "" {
		b.WriteString(fmt.Sprintf("%s<snapshotId>%s</snapshotId>\n", fieldIndent, escapeXML(vol.SnapshotID)))
	}
	if vol.Encrypted {
		b.WriteString(fmt.Sprintf("%s<encrypted>true</encrypted>\n", fieldIndent))
	}
	if len(vol.Attachments) > 0 {
		b.WriteString(fmt.Sprintf("%s<attachmentSet>\n", fieldIndent))
		for _, att := range vol.Attachments {
			b.WriteString(fmt.Sprintf("%s  <item>\n", fieldIndent))
			if att.VolumeID != "" {
				b.WriteString(fmt.Sprintf("%s    <volumeId>%s</volumeId>\n", fieldIndent, escapeXML(att.VolumeID)))
			}
			if att.InstanceID != "" {
				b.WriteString(fmt.Sprintf("%s    <instanceId>%s</instanceId>\n", fieldIndent, escapeXML(att.InstanceID)))
			}
			if att.Device != "" {
				b.WriteString(fmt.Sprintf("%s    <device>%s</device>\n", fieldIndent, escapeXML(att.Device)))
			}
			if att.State != "" {
				b.WriteString(fmt.Sprintf("%s    <status>%s</status>\n", fieldIndent, escapeXML(att.State)))
			}
			b.WriteString(fmt.Sprintf("%s  </item>\n", fieldIndent))
		}
		b.WriteString(fmt.Sprintf("%s</attachmentSet>\n", fieldIndent))
	}
	return b.String()
}

func volumeItemXML(vol EC2VolumeXML, indent string) string {
	var b strings.Builder
	b.WriteString(indent + "  <item>\n")
	b.WriteString(volumeFieldsXML(vol, indent+"  "))
	b.WriteString(indent + "  </item>\n")
	return b.String()
}

func instanceItemXML(inst EC2InstanceXML) string {
	var b strings.Builder
	b.WriteString("        <item>\n")
	if inst.InstanceID != "" {
		b.WriteString(fmt.Sprintf("          <instanceId>%s</instanceId>\n", escapeXML(inst.InstanceID)))
	}
	if inst.InstanceType != "" {
		b.WriteString(fmt.Sprintf("          <instanceType>%s</instanceType>\n", escapeXML(inst.InstanceType)))
	}
	if inst.ImageID != "" {
		b.WriteString(fmt.Sprintf("          <imageId>%s</imageId>\n", escapeXML(inst.ImageID)))
	}
	if inst.StateName != "" {
		b.WriteString("          <instanceState>\n")
		b.WriteString(fmt.Sprintf("            <name>%s</name>\n", escapeXML(inst.StateName)))
		b.WriteString("          </instanceState>\n")
	}
	if inst.AvailabilityZone != "" {
		b.WriteString("          <placement>\n")
		b.WriteString(fmt.Sprintf("            <availabilityZone>%s</availabilityZone>\n", escapeXML(inst.AvailabilityZone)))
		b.WriteString("          </placement>\n")
	}
	if inst.PrivateIPAddress != "" {
		b.WriteString(fmt.Sprintf("          <privateIpAddress>%s</privateIpAddress>\n", escapeXML(inst.PrivateIPAddress)))
	}
	if inst.PublicIPAddress != "" {
		b.WriteString(fmt.Sprintf("          <ipAddress>%s</ipAddress>\n", escapeXML(inst.PublicIPAddress)))
	}
	if len(inst.Tags) > 0 {
		b.WriteString(tagSetXML(inst.Tags))
	}
	if inst.SubnetID != "" {
		b.WriteString(fmt.Sprintf("          <subnetId>%s</subnetId>\n", escapeXML(inst.SubnetID)))
	}
	if inst.VPCID != "" {
		b.WriteString(fmt.Sprintf("          <vpcId>%s</vpcId>\n", escapeXML(inst.VPCID)))
	}
	b.WriteString("        </item>\n")
	return b.String()
}

// EC2BlockDeviceMappingXML is a minimal block device mapping on DescribeImages.
type EC2BlockDeviceMappingXML struct {
	DeviceName string
	VolumeSize int
}

// EC2ImageXML is a DescribeImages image block.
type EC2ImageXML struct {
	ImageID            string
	Name               string
	Description        string
	State              string
	Architecture       string
	RootDeviceName     string
	VirtualizationType string
	Public             bool
	OwnerID            string
	EnaSupport         bool
	Hypervisor         string
	ImageLocation      string
	RootDeviceType     string
	PlatformDetails    string
	UsageOperation     string
	SriovNetSupport    string
	BlockDeviceMappings []EC2BlockDeviceMappingXML
}

// WriteEC2DescribeImages writes DescribeImages.
func WriteEC2DescribeImages(w http.ResponseWriter, images []EC2ImageXML) {
	var b strings.Builder
	b.WriteString("  <imagesSet>\n")
	for _, img := range images {
		b.WriteString(ec2ImageItemXML(img))
	}
	b.WriteString("  </imagesSet>\n")
	writeEC2(w, "DescribeImages", b.String())
}

func ec2ImageItemXML(img EC2ImageXML) string {
	var b strings.Builder
	b.WriteString("    <item>\n")
	if img.ImageID != "" {
		b.WriteString(fmt.Sprintf("      <imageId>%s</imageId>\n", escapeXML(img.ImageID)))
	}
	if img.Name != "" {
		b.WriteString(fmt.Sprintf("      <name>%s</name>\n", escapeXML(img.Name)))
	}
	if img.Description != "" {
		b.WriteString(fmt.Sprintf("      <description>%s</description>\n", escapeXML(img.Description)))
	}
	if img.State != "" {
		b.WriteString(fmt.Sprintf("      <imageState>%s</imageState>\n", escapeXML(img.State)))
	}
	if img.Architecture != "" {
		b.WriteString(fmt.Sprintf("      <architecture>%s</architecture>\n", escapeXML(img.Architecture)))
	}
	if img.RootDeviceName != "" {
		b.WriteString(fmt.Sprintf("      <rootDeviceName>%s</rootDeviceName>\n", escapeXML(img.RootDeviceName)))
	}
	if img.VirtualizationType != "" {
		b.WriteString(fmt.Sprintf("      <virtualizationType>%s</virtualizationType>\n", escapeXML(img.VirtualizationType)))
	}
	if img.Public {
		b.WriteString("      <isPublic>true</isPublic>\n")
	}
	if img.OwnerID != "" {
		b.WriteString(fmt.Sprintf("      <imageOwnerId>%s</imageOwnerId>\n", escapeXML(img.OwnerID)))
	}
	if img.Hypervisor != "" {
		b.WriteString(fmt.Sprintf("      <hypervisor>%s</hypervisor>\n", escapeXML(img.Hypervisor)))
	}
	if img.ImageLocation != "" {
		b.WriteString(fmt.Sprintf("      <imageLocation>%s</imageLocation>\n", escapeXML(img.ImageLocation)))
	}
	if img.RootDeviceType != "" {
		b.WriteString(fmt.Sprintf("      <rootDeviceType>%s</rootDeviceType>\n", escapeXML(img.RootDeviceType)))
	}
	if img.PlatformDetails != "" {
		b.WriteString(fmt.Sprintf("      <platformDetails>%s</platformDetails>\n", escapeXML(img.PlatformDetails)))
	}
	if img.UsageOperation != "" {
		b.WriteString(fmt.Sprintf("      <usageOperation>%s</usageOperation>\n", escapeXML(img.UsageOperation)))
	}
	if img.SriovNetSupport != "" {
		b.WriteString(fmt.Sprintf("      <sriovNetSupport>%s</sriovNetSupport>\n", escapeXML(img.SriovNetSupport)))
	}
	b.WriteString("    </item>\n")
	return b.String()
}

// EC2KeyPairXML is a DescribeKeyPairs / ImportKeyPair key pair block.
type EC2KeyPairXML struct {
	KeyName        string
	KeyPairID      string
	KeyFingerprint string
}

// WriteEC2ImportKeyPair writes ImportKeyPair.
func WriteEC2ImportKeyPair(w http.ResponseWriter, keyPairID, fingerprint, keyName string) {
	var b strings.Builder
	b.WriteString("  <keyName>")
	b.WriteString(escapeXML(keyName))
	b.WriteString("</keyName>\n")
	b.WriteString(fmt.Sprintf("  <keyFingerprint>%s</keyFingerprint>\n", escapeXML(fingerprint)))
	b.WriteString(fmt.Sprintf("  <keyPairId>%s</keyPairId>\n", escapeXML(keyPairID)))
	writeEC2(w, "ImportKeyPair", b.String())
}

// WriteEC2DescribeKeyPairs writes DescribeKeyPairs.
func WriteEC2DescribeKeyPairs(w http.ResponseWriter, pairs []EC2KeyPairXML) {
	var b strings.Builder
	b.WriteString("  <keySet>\n")
	for _, kp := range pairs {
		b.WriteString("    <item>\n")
		if kp.KeyName != "" {
			b.WriteString(fmt.Sprintf("      <keyName>%s</keyName>\n", escapeXML(kp.KeyName)))
		}
		if kp.KeyFingerprint != "" {
			b.WriteString(fmt.Sprintf("      <keyFingerprint>%s</keyFingerprint>\n", escapeXML(kp.KeyFingerprint)))
		}
		if kp.KeyPairID != "" {
			b.WriteString(fmt.Sprintf("      <keyPairId>%s</keyPairId>\n", escapeXML(kp.KeyPairID)))
		}
		b.WriteString("    </item>\n")
	}
	b.WriteString("  </keySet>\n")
	writeEC2(w, "DescribeKeyPairs", b.String())
}

// WriteEC2CreateLaunchTemplate writes CreateLaunchTemplate.
func WriteEC2CreateLaunchTemplate(w http.ResponseWriter, lt state.StoredEC2LaunchTemplate) {
	inner := fmt.Sprintf(
		"  <launchTemplate>\n"+
			"    <launchTemplateId>%s</launchTemplateId>\n"+
			"    <launchTemplateName>%s</launchTemplateName>\n"+
			"    <createTime>%s</createTime>\n"+
			"    <createdBy>%s</createdBy>\n"+
			"    <defaultVersionNumber>%d</defaultVersionNumber>\n"+
			"    <latestVersionNumber>%d</latestVersionNumber>\n"+
			"  </launchTemplate>\n",
		escapeXML(lt.LaunchTemplateID), escapeXML(lt.LaunchTemplateName), escapeXML(lt.CreatedAt),
		escapeXML(defaultEC2AccountID), lt.DefaultVersion, lt.LatestVersion,
	)
	writeEC2(w, "CreateLaunchTemplate", inner)
}

// WriteEC2DescribeLaunchTemplates writes DescribeLaunchTemplates.
func WriteEC2DescribeLaunchTemplates(w http.ResponseWriter, lts []state.StoredEC2LaunchTemplate) {
	var b strings.Builder
	b.WriteString("  <launchTemplates>\n")
	for _, lt := range lts {
		b.WriteString("    <item>\n")
		b.WriteString(fmt.Sprintf("      <launchTemplateId>%s</launchTemplateId>\n", escapeXML(lt.LaunchTemplateID)))
		b.WriteString(fmt.Sprintf("      <launchTemplateName>%s</launchTemplateName>\n", escapeXML(lt.LaunchTemplateName)))
		b.WriteString(fmt.Sprintf("      <createTime>%s</createTime>\n", escapeXML(lt.CreatedAt)))
		b.WriteString(fmt.Sprintf("      <createdBy>%s</createdBy>\n", escapeXML(defaultEC2AccountID)))
		b.WriteString(fmt.Sprintf("      <defaultVersionNumber>%d</defaultVersionNumber>\n", lt.DefaultVersion))
		b.WriteString(fmt.Sprintf("      <latestVersionNumber>%d</latestVersionNumber>\n", lt.LatestVersion))
		b.WriteString("    </item>\n")
	}
	b.WriteString("  </launchTemplates>\n")
	writeEC2(w, "DescribeLaunchTemplates", b.String())
}

// WriteEC2DeleteLaunchTemplate writes DeleteLaunchTemplate.
func WriteEC2DeleteLaunchTemplate(w http.ResponseWriter) {
	writeEC2(w, "DeleteLaunchTemplate", "")
}

// WriteEC2DeleteKeyPair writes DeleteKeyPair.
func WriteEC2DeleteKeyPair(w http.ResponseWriter, ok bool) {
	inner := "  <return>false</return>\n"
	if ok {
		inner = "  <return>true</return>\n"
	}
	writeEC2(w, "DeleteKeyPair", inner)
}

func writeEC2(w http.ResponseWriter, action, resultXML string) {
	var b strings.Builder
	b.WriteString(`<?xml version="1.0"?>` + "\n")
	b.WriteString(fmt.Sprintf(`<%sResponse xmlns="%s">`+"\n", action, ec2XMLNS))
	b.WriteString(resultXML)
	b.WriteString("  <ResponseMetadata>\n")
	b.WriteString(fmt.Sprintf("    <RequestId>%s</RequestId>\n", newRequestID()))
	b.WriteString("  </ResponseMetadata>\n")
	b.WriteString(fmt.Sprintf("</%sResponse>\n", action))
	w.Header().Set("Content-Type", "text/xml")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(b.String()))
}

func vpcItemXML(vpc state.StoredEC2VPC) string {
	return "      <item>\n" + vpcFieldsXML(vpc, "        ") + "      </item>\n"
}

func vpcFieldsXML(vpc state.StoredEC2VPC, indent string) string {
	var b strings.Builder
	b.WriteString(fmt.Sprintf("%s<vpcId>%s</vpcId>\n", indent, escapeXML(vpc.VPCID)))
	b.WriteString(fmt.Sprintf("%s<cidrBlock>%s</cidrBlock>\n", indent, escapeXML(vpc.CIDRBlock)))
	b.WriteString(fmt.Sprintf("%s<state>%s</state>\n", indent, escapeXML(vpc.State)))
	b.WriteString(fmt.Sprintf("%s<ownerId>%s</ownerId>\n", indent, escapeXML(vpc.OwnerID)))
	b.WriteString(indent + "<instanceTenancy>default</instanceTenancy>\n")
	b.WriteString(indent + "<dhcpOptionsId>dopt-simulith</dhcpOptionsId>\n")
	if vpc.DefaultNetworkAcl != "" {
		b.WriteString(fmt.Sprintf("%s<defaultNetworkAclId>%s</defaultNetworkAclId>\n", indent, escapeXML(vpc.DefaultNetworkAcl)))
	}
	b.WriteString(tagSetXML(vpc.Tags))
	return b.String()
}

func subnetItemXML(subnet state.StoredEC2Subnet) string {
	return "      <item>\n" + subnetFieldsXML(subnet, "        ") + "      </item>\n"
}

func subnetFieldsXML(subnet state.StoredEC2Subnet, indent string) string {
	var b strings.Builder
	b.WriteString(fmt.Sprintf("%s<subnetId>%s</subnetId>\n", indent, escapeXML(subnet.SubnetID)))
	b.WriteString(fmt.Sprintf("%s<vpcId>%s</vpcId>\n", indent, escapeXML(subnet.VPCID)))
	b.WriteString(fmt.Sprintf("%s<cidrBlock>%s</cidrBlock>\n", indent, escapeXML(subnet.CIDRBlock)))
	b.WriteString(fmt.Sprintf("%s<availabilityZone>%s</availabilityZone>\n", indent, escapeXML(subnet.AvailabilityZone)))
	b.WriteString(fmt.Sprintf("%s<availableIpAddressCount>%d</availableIpAddressCount>\n", indent, subnet.AvailableIPAddressCount))
	if subnet.MapPublicIPOnLaunch {
		b.WriteString(indent + "<mapPublicIpOnLaunch>true</mapPublicIpOnLaunch>\n")
	} else {
		b.WriteString(indent + "<mapPublicIpOnLaunch>false</mapPublicIpOnLaunch>\n")
	}
	b.WriteString(fmt.Sprintf("%s<state>%s</state>\n", indent, escapeXML(subnet.State)))
	b.WriteString(tagSetXML(subnet.Tags))
	return b.String()
}

func securityGroupItemXML(sg state.StoredEC2SecurityGroup) string {
	var b strings.Builder
	b.WriteString("      <item>\n")
	b.WriteString(fmt.Sprintf("        <groupId>%s</groupId>\n", escapeXML(sg.GroupID)))
	b.WriteString(fmt.Sprintf("        <groupName>%s</groupName>\n", escapeXML(sg.GroupName)))
	b.WriteString(fmt.Sprintf("        <groupDescription>%s</groupDescription>\n", escapeXML(sg.Description)))
	b.WriteString(fmt.Sprintf("        <vpcId>%s</vpcId>\n", escapeXML(sg.VPCID)))
	b.WriteString("        <ownerId>000000000000</ownerId>\n")
	b.WriteString(ipPermissionsXML(sg.Rules))
	b.WriteString(tagSetXML(sg.Tags))
	b.WriteString("      </item>\n")
	return b.String()
}

func ipPermissionsXML(rules []state.StoredEC2SecurityGroupRule) string {
	var ingress, egress []state.StoredEC2SecurityGroupRule
	for _, rule := range rules {
		if rule.IsEgress {
			egress = append(egress, rule)
		} else {
			ingress = append(ingress, rule)
		}
	}
	var b strings.Builder
	b.WriteString("        <ipPermissions>\n")
	for _, rule := range ingress {
		b.WriteString(ipPermissionItemXML(rule))
	}
	b.WriteString("        </ipPermissions>\n")
	b.WriteString("        <ipPermissionsEgress>\n")
	if len(egress) == 0 {
		b.WriteString("          <item>\n")
		b.WriteString("            <ipProtocol>-1</ipProtocol>\n")
		b.WriteString("            <ipRanges>\n")
		b.WriteString("              <item>\n")
		b.WriteString("                <cidrIp>0.0.0.0/0</cidrIp>\n")
		b.WriteString("              </item>\n")
		b.WriteString("            </ipRanges>\n")
		b.WriteString("          </item>\n")
	} else {
		for _, rule := range egress {
			b.WriteString(ipPermissionItemXML(rule))
		}
	}
	b.WriteString("        </ipPermissionsEgress>\n")
	return b.String()
}

func ipPermissionItemXML(rule state.StoredEC2SecurityGroupRule) string {
	var b strings.Builder
	b.WriteString("          <item>\n")
	b.WriteString(fmt.Sprintf("            <ipProtocol>%s</ipProtocol>\n", escapeXML(rule.IPProtocol)))
	if rule.FromPort >= 0 {
		b.WriteString(fmt.Sprintf("            <fromPort>%d</fromPort>\n", rule.FromPort))
	}
	if rule.ToPort >= 0 {
		b.WriteString(fmt.Sprintf("            <toPort>%d</toPort>\n", rule.ToPort))
	}
	if rule.CIDRIPv4 != "" {
		b.WriteString("            <ipRanges>\n")
		b.WriteString("              <item>\n")
		b.WriteString(fmt.Sprintf("                <cidrIp>%s</cidrIp>\n", escapeXML(rule.CIDRIPv4)))
		if rule.Description != "" {
			b.WriteString(fmt.Sprintf("                <description>%s</description>\n", escapeXML(rule.Description)))
		}
		b.WriteString("              </item>\n")
		b.WriteString("            </ipRanges>\n")
	}
	if rule.SourceGroupID != "" {
		b.WriteString("            <userIdGroupPairs>\n")
		b.WriteString("              <item>\n")
		b.WriteString(fmt.Sprintf("                <groupId>%s</groupId>\n", escapeXML(rule.SourceGroupID)))
		b.WriteString("              </item>\n")
		b.WriteString("            </userIdGroupPairs>\n")
	}
	b.WriteString("          </item>\n")
	return b.String()
}

func igwItemXML(igw state.StoredEC2InternetGateway) string {
	return "      <item>\n" + igwFieldsXML(igw, "        ") + "      </item>\n"
}

func igwFieldsXML(igw state.StoredEC2InternetGateway, indent string) string {
	var b strings.Builder
	b.WriteString(fmt.Sprintf("%s<internetGatewayId>%s</internetGatewayId>\n", indent, escapeXML(igw.IGWID)))
	if igw.VPCID != "" {
		b.WriteString(indent + "<attachmentSet>\n")
		b.WriteString(indent + "  <item>\n")
		b.WriteString(fmt.Sprintf("%s    <vpcId>%s</vpcId>\n", indent, escapeXML(igw.VPCID)))
		b.WriteString(fmt.Sprintf("%s    <state>%s</state>\n", indent, escapeXML(igw.State)))
		b.WriteString(indent + "  </item>\n")
		b.WriteString(indent + "</attachmentSet>\n")
	}
	b.WriteString(tagSetXML(igw.Tags))
	return b.String()
}

func routeTableItemXML(rt state.StoredEC2RouteTable) string {
	return "      <item>\n" + routeTableFieldsXML(rt, "        ") + "      </item>\n"
}

func routeTableFieldsXML(rt state.StoredEC2RouteTable, indent string) string {
	var b strings.Builder
	b.WriteString(fmt.Sprintf("%s<routeTableId>%s</routeTableId>\n", indent, escapeXML(rt.RouteTableID)))
	b.WriteString(fmt.Sprintf("%s<vpcId>%s</vpcId>\n", indent, escapeXML(rt.VPCID)))
	b.WriteString(indent + "<routeSet>\n")
	for _, route := range rt.Routes {
		b.WriteString(indent + "  <item>\n")
		b.WriteString(fmt.Sprintf("%s    <destinationCidrBlock>%s</destinationCidrBlock>\n", indent, escapeXML(route.DestinationCIDR)))
		if route.GatewayID != "" {
			if route.GatewayID == "local" {
				b.WriteString(indent + "    <gatewayId>local</gatewayId>\n")
			} else {
				b.WriteString(fmt.Sprintf("%s    <gatewayId>%s</gatewayId>\n", indent, escapeXML(route.GatewayID)))
			}
		}
		if route.NatGatewayID != "" {
			b.WriteString(fmt.Sprintf("%s    <natGatewayId>%s</natGatewayId>\n", indent, escapeXML(route.NatGatewayID)))
		}
		b.WriteString(fmt.Sprintf("%s    <state>%s</state>\n", indent, escapeXML(route.State)))
		b.WriteString(indent + "  </item>\n")
	}
	b.WriteString(indent + "</routeSet>\n")
	b.WriteString(indent + "<associationSet>\n")
	for _, assoc := range rt.Associations {
		b.WriteString(indent + "  <item>\n")
		b.WriteString(fmt.Sprintf("%s    <routeTableAssociationId>%s</routeTableAssociationId>\n", indent, escapeXML(assoc.AssociationID)))
		b.WriteString(fmt.Sprintf("%s    <routeTableId>%s</routeTableId>\n", indent, escapeXML(assoc.RouteTableID)))
		if assoc.SubnetID != "" {
			b.WriteString(fmt.Sprintf("%s    <subnetId>%s</subnetId>\n", indent, escapeXML(assoc.SubnetID)))
		}
		if assoc.Main {
			b.WriteString(indent + "    <main>true</main>\n")
		} else {
			b.WriteString(indent + "    <main>false</main>\n")
		}
		b.WriteString(indent + "    <associationState>\n")
		b.WriteString(indent + "      <state>associated</state>\n")
		b.WriteString(indent + "    </associationState>\n")
		b.WriteString(indent + "  </item>\n")
	}
	b.WriteString(indent + "</associationSet>\n")
	b.WriteString(tagSetXML(rt.Tags))
	return b.String()
}

func vpcEndpointItemXML(ep state.StoredEC2VpcEndpoint) string {
	return "      <item>\n" + vpcEndpointFieldsXML(ep, "        ") + "      </item>\n"
}

func vpcEndpointFieldsXML(ep state.StoredEC2VpcEndpoint, indent string) string {
	var b strings.Builder
	b.WriteString(fmt.Sprintf("%s<vpcEndpointId>%s</vpcEndpointId>\n", indent, escapeXML(ep.VPCEndpointID)))
	b.WriteString(fmt.Sprintf("%s<vpcId>%s</vpcId>\n", indent, escapeXML(ep.VPCID)))
	b.WriteString(fmt.Sprintf("%s<serviceName>%s</serviceName>\n", indent, escapeXML(ep.ServiceName)))
	b.WriteString(fmt.Sprintf("%s<vpcEndpointType>%s</vpcEndpointType>\n", indent, escapeXML(ep.EndpointType)))
	b.WriteString(fmt.Sprintf("%s<state>%s</state>\n", indent, escapeXML(ep.State)))
	if len(ep.RouteTableIDs) > 0 {
		b.WriteString(indent + "<routeTableIds>\n")
		for _, rt := range ep.RouteTableIDs {
			b.WriteString(fmt.Sprintf("%s  <item>%s</item>\n", indent, escapeXML(rt)))
		}
		b.WriteString(indent + "</routeTableIds>\n")
		b.WriteString(indent + "<routeTableIdSet>\n")
		for _, rt := range ep.RouteTableIDs {
			b.WriteString(fmt.Sprintf("%s  <item>%s</item>\n", indent, escapeXML(rt)))
		}
		b.WriteString(indent + "</routeTableIdSet>\n")
	}
	if len(ep.SubnetIDs) > 0 {
		b.WriteString(indent + "<subnetIdSet>\n")
		for _, id := range ep.SubnetIDs {
			b.WriteString(fmt.Sprintf("%s  <item>%s</item>\n", indent, escapeXML(id)))
		}
		b.WriteString(indent + "</subnetIdSet>\n")
	}
	if len(ep.SecurityGroupIDs) > 0 {
		b.WriteString(indent + "<groupSet>\n")
		for _, id := range ep.SecurityGroupIDs {
			b.WriteString(indent + "  <item>\n")
			b.WriteString(fmt.Sprintf("%s    <groupId>%s</groupId>\n", indent, escapeXML(id)))
			b.WriteString(indent + "  </item>\n")
		}
		b.WriteString(indent + "</groupSet>\n")
	}
	if len(ep.NetworkInterfaceIDs) > 0 {
		b.WriteString(indent + "<networkInterfaceIdSet>\n")
		for _, id := range ep.NetworkInterfaceIDs {
			b.WriteString(fmt.Sprintf("%s  <item>%s</item>\n", indent, escapeXML(id)))
		}
		b.WriteString(indent + "</networkInterfaceIdSet>\n")
	}
	if strings.EqualFold(ep.EndpointType, "Interface") {
		if ep.PrivateDNSEnabled {
			b.WriteString(indent + "<privateDnsEnabled>true</privateDnsEnabled>\n")
		} else {
			b.WriteString(indent + "<privateDnsEnabled>false</privateDnsEnabled>\n")
		}
		entries := interfaceDNSEntries(ep)
		if len(entries) > 0 {
			b.WriteString(indent + "<dnsEntrySet>\n")
			for _, e := range entries {
				b.WriteString(indent + "  <item>\n")
				b.WriteString(fmt.Sprintf("%s    <dnsName>%s</dnsName>\n", indent, escapeXML(e.dnsName)))
				b.WriteString(fmt.Sprintf("%s    <hostedZoneId>%s</hostedZoneId>\n", indent, escapeXML(e.hostedZoneID)))
				b.WriteString(indent + "  </item>\n")
			}
			b.WriteString(indent + "</dnsEntrySet>\n")
		}
	}
	b.WriteString(fmt.Sprintf("%s<ownerId>%s</ownerId>\n", indent, defaultEC2AccountID))
	b.WriteString(fmt.Sprintf("%s<policyDocument>%s</policyDocument>\n", indent, escapeXML(defaultVpcEndpointPolicy)))
	b.WriteString(tagSetXML(ep.Tags))
	return b.String()
}

const defaultEC2AccountID = "000000000000"
const defaultVpcEndpointPolicy = `{"Statement":[{"Action":"*","Effect":"Allow","Principal":"*","Resource":"*"}]}`

const vpceHostedZoneID = "Z1SIMULITHVPCE"
const vpcePrivateDNSZoneID = "Z2SIMULITHPDNS"

type dnsEntry struct {
	dnsName      string
	hostedZoneID string
}

func interfaceDNSEntries(ep state.StoredEC2VpcEndpoint) []dnsEntry {
	region, service := parseAWSServiceName(ep.ServiceName)
	if service == "" {
		service = "service"
	}
	if region == "" {
		region = "us-east-1"
	}
	vpceDNS := fmt.Sprintf("%s.%s.%s.vpce.amazonaws.com", ep.VPCEndpointID, service, region)
	out := []dnsEntry{{dnsName: vpceDNS, hostedZoneID: vpceHostedZoneID}}
	if ep.PrivateDNSEnabled {
		out = append(out, dnsEntry{
			dnsName:      fmt.Sprintf("%s.%s.amazonaws.com", service, region),
			hostedZoneID: vpcePrivateDNSZoneID,
		})
	}
	return out
}

func parseAWSServiceName(name string) (region, service string) {
	parts := strings.Split(strings.TrimSpace(name), ".")
	// com.amazonaws.<region>.<service...>
	if len(parts) >= 4 && parts[0] == "com" && parts[1] == "amazonaws" {
		return parts[2], strings.Join(parts[3:], ".")
	}
	return "", ""
}

func tagSetXML(tags map[string]string) string {
	if len(tags) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("        <tagSet>\n")
	for k, v := range tags {
		b.WriteString("          <item>\n")
		b.WriteString(fmt.Sprintf("            <key>%s</key>\n", escapeXML(k)))
		b.WriteString(fmt.Sprintf("            <value>%s</value>\n", escapeXML(v)))
		b.WriteString("          </item>\n")
	}
	b.WriteString("        </tagSet>\n")
	return b.String()
}
