package ec2

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/simulith/simulith/runtime/internal/protocol/queryresp"
	"github.com/simulith/simulith/runtime/internal/state"
)

func nowISO() string {
	return time.Now().UTC().Format(time.RFC3339)
}

func (h *Handler) createVpc(w http.ResponseWriter, values url.Values) {
	cidr := strings.TrimSpace(values.Get("CidrBlock"))
	if cidr == "" {
		writeEC2Fault(w, "MissingParameter", "CidrBlock is required")
		return
	}
	vpcID, err := newEC2ID("vpc-")
	if err != nil {
		writeEC2Fault(w, "InternalFailure", "failed to generate vpc id")
		return
	}
	rtID, err := newEC2ID("rtb-")
	if err != nil {
		writeEC2Fault(w, "InternalFailure", "failed to generate route table id")
		return
	}
	now := nowISO()
	tags := parseTagSpecifications(values)["vpc"]
	vpc := state.StoredEC2VPC{
		VPCID:              vpcID,
		CIDRBlock:          cidr,
		State:              "available",
		EnableDNSSupport:   true,
		EnableDNSHostnames: false,
		OwnerID:            h.AccountID,
		Tags:               tags,
		CreatedAt:          now,
	}
	mainRT := state.StoredEC2RouteTable{
		RouteTableID: rtID,
		VPCID:        vpcID,
		Main:         true,
		Tags:         map[string]string{},
		CreatedAt:    now,
	}
	if err := h.Store.CreateVPC(context.Background(), vpc, mainRT); err != nil {
		storeFault(w, err)
		return
	}
	created, err := h.Store.GetVPC(context.Background(), vpcID)
	if err != nil {
		storeFault(w, err)
		return
	}
	queryresp.WriteEC2CreateVpc(w, *created)
}

func (h *Handler) deleteVpc(w http.ResponseWriter, values url.Values) {
	vpcID := strings.TrimSpace(values.Get("VpcId"))
	if vpcID == "" {
		writeEC2Fault(w, "MissingParameter", "VpcId is required")
		return
	}
	if err := h.Store.DeleteVPC(context.Background(), vpcID); err != nil {
		storeFault(w, err)
		return
	}
	queryresp.WriteEC2Empty(w, "DeleteVpc")
}

func (h *Handler) describeVpcs(w http.ResponseWriter, values url.Values) {
	filters := parseFilters(values)
	vpcIDs := filterIDs(filters, "vpc-id")
	vpcIDs = append(vpcIDs, memberValues(values, "VpcId")...)
	if len(vpcIDs) == 0 {
		if id := strings.TrimSpace(values.Get("VpcId")); id != "" {
			vpcIDs = append(vpcIDs, id)
		}
	}
	vpcs, err := h.Store.ListVPCs(context.Background(), vpcIDs)
	if err != nil {
		storeFault(w, err)
		return
	}
	queryresp.WriteEC2DescribeVpcs(w, vpcs)
}

func (h *Handler) modifyVpcAttribute(w http.ResponseWriter, values url.Values) {
	vpcID := strings.TrimSpace(values.Get("VpcId"))
	if vpcID == "" {
		writeEC2Fault(w, "MissingParameter", "VpcId is required")
		return
	}
	var enableDNS, enableHostnames *bool
	if v, ok := boolAttr(values, "EnableDnsSupport.Value"); ok {
		enableDNS = &v
	}
	if v, ok := boolAttr(values, "EnableDnsHostnames.Value"); ok {
		enableHostnames = &v
	}
	_, metricsNoop := boolAttr(values, "EnableNetworkAddressUsageMetrics.Value")
	if enableDNS == nil && enableHostnames == nil && !metricsNoop {
		writeEC2Fault(w, "MissingParameter", "attribute value is required")
		return
	}
	if enableDNS != nil || enableHostnames != nil {
		if err := h.Store.UpdateVPCAttributes(context.Background(), vpcID, enableDNS, enableHostnames); err != nil {
			storeFault(w, err)
			return
		}
	}
	queryresp.WriteEC2Empty(w, "ModifyVpcAttribute")
}

func (h *Handler) describeVpcAttribute(w http.ResponseWriter, values url.Values) {
	vpcID := strings.TrimSpace(values.Get("VpcId"))
	attr := strings.TrimSpace(values.Get("Attribute"))
	if vpcID == "" || attr == "" {
		writeEC2Fault(w, "MissingParameter", "VpcId and Attribute are required")
		return
	}
	vpc, err := h.Store.GetVPC(context.Background(), vpcID)
	if err != nil {
		storeFault(w, err)
		return
	}
	var value bool
	switch attr {
	case "enableDnsSupport":
		value = vpc.EnableDNSSupport
	case "enableDnsHostnames":
		value = vpc.EnableDNSHostnames
	case "enableNetworkAddressUsageMetrics":
		// AWS default is false; Terraform AWS provider v5.100+ reads this after CreateVpc.
		value = false
	default:
		writeEC2Fault(w, "InvalidParameterValue", "unsupported attribute")
		return
	}
	queryresp.WriteEC2DescribeVpcAttribute(w, attr, value)
}

func (h *Handler) createSubnet(w http.ResponseWriter, values url.Values) {
	vpcID := strings.TrimSpace(values.Get("VpcId"))
	cidr := strings.TrimSpace(values.Get("CidrBlock"))
	if vpcID == "" || cidr == "" {
		writeEC2Fault(w, "MissingParameter", "VpcId and CidrBlock are required")
		return
	}
	subnetID, err := newEC2ID("subnet-")
	if err != nil {
		writeEC2Fault(w, "InternalFailure", "failed to generate subnet id")
		return
	}
	az := strings.TrimSpace(values.Get("AvailabilityZone"))
	if az == "" {
		az = h.Region + "a"
	}
	mapPublic := false
	if v, ok := boolAttr(values, "MapPublicIpOnLaunch"); ok {
		mapPublic = v
	}
	tags := parseTagSpecifications(values)["subnet"]
	subnet := state.StoredEC2Subnet{
		SubnetID:                subnetID,
		VPCID:                   vpcID,
		CIDRBlock:               cidr,
		AvailabilityZone:        az,
		MapPublicIPOnLaunch:     mapPublic,
		State:                   "available",
		AvailableIPAddressCount: 251,
		Tags:                    tags,
		CreatedAt:               nowISO(),
	}
	if err := h.Store.CreateSubnet(context.Background(), subnet); err != nil {
		storeFault(w, err)
		return
	}
	queryresp.WriteEC2CreateSubnet(w, subnet)
}

func (h *Handler) deleteSubnet(w http.ResponseWriter, values url.Values) {
	subnetID := strings.TrimSpace(values.Get("SubnetId"))
	if subnetID == "" {
		writeEC2Fault(w, "MissingParameter", "SubnetId is required")
		return
	}
	if err := h.Store.DeleteSubnet(context.Background(), subnetID); err != nil {
		storeFault(w, err)
		return
	}
	queryresp.WriteEC2Empty(w, "DeleteSubnet")
}

func (h *Handler) describeSubnets(w http.ResponseWriter, values url.Values) {
	filters := parseFilters(values)
	subnetIDs := filterIDs(filters, "subnet-id")
	vpcIDs := filterIDs(filters, "vpc-id")
	subnetIDs = append(subnetIDs, memberValues(values, "SubnetId")...)
	if len(subnetIDs) == 0 {
		if id := strings.TrimSpace(values.Get("SubnetId")); id != "" {
			subnetIDs = append(subnetIDs, id)
		}
	}
	subnets, err := h.Store.ListSubnets(context.Background(), subnetIDs, vpcIDs)
	if err != nil {
		storeFault(w, err)
		return
	}
	queryresp.WriteEC2DescribeSubnets(w, subnets)
}

func (h *Handler) createSecurityGroup(w http.ResponseWriter, values url.Values) {
	name := strings.TrimSpace(values.Get("GroupName"))
	desc := strings.TrimSpace(values.Get("GroupDescription"))
	if desc == "" {
		desc = strings.TrimSpace(values.Get("Description"))
	}
	if desc == "" {
		desc = "Managed by Terraform"
	}
	vpcID := strings.TrimSpace(values.Get("VpcId"))
	if name == "" || vpcID == "" {
		writeEC2Fault(w, "MissingParameter", "GroupName and VpcId are required")
		return
	}
	groupID, err := newEC2ID("sg-")
	if err != nil {
		writeEC2Fault(w, "InternalFailure", "failed to generate group id")
		return
	}
	tags := parseTagSpecifications(values)["security-group"]
	sg := state.StoredEC2SecurityGroup{
		GroupID:     groupID,
		VPCID:       vpcID,
		GroupName:   name,
		Description: desc,
		Tags:        tags,
		CreatedAt:   nowISO(),
	}
	if err := h.Store.CreateSecurityGroup(context.Background(), sg); err != nil {
		if errors.Is(err, state.ErrEC2InvalidParameter) {
			writeEC2Fault(w, "InvalidGroup.Duplicate", "Security group already exists")
			return
		}
		storeFault(w, err)
		return
	}
	queryresp.WriteEC2CreateSecurityGroup(w, groupID)
}

func (h *Handler) deleteSecurityGroup(w http.ResponseWriter, values url.Values) {
	groupID := strings.TrimSpace(values.Get("GroupId"))
	if groupID == "" {
		writeEC2Fault(w, "MissingParameter", "GroupId is required")
		return
	}
	if err := h.Store.DeleteSecurityGroup(context.Background(), groupID); err != nil {
		storeFault(w, err)
		return
	}
	queryresp.WriteEC2Empty(w, "DeleteSecurityGroup")
}

func (h *Handler) describeSecurityGroups(w http.ResponseWriter, values url.Values) {
	filters := parseFilters(values)
	groupIDs := filterIDs(filters, "group-id")
	vpcIDs := filterIDs(filters, "vpc-id")
	groupNames := filterIDs(filters, "group-name")
	groupIDs = append(groupIDs, memberValues(values, "GroupId")...)
	if len(groupIDs) == 0 {
		if id := strings.TrimSpace(values.Get("GroupId")); id != "" {
			groupIDs = append(groupIDs, id)
		}
	}
	groups, err := h.Store.ListSecurityGroups(context.Background(), groupIDs, vpcIDs, groupNames)
	if err != nil {
		storeFault(w, err)
		return
	}
	queryresp.WriteEC2DescribeSecurityGroups(w, groups)
}

func (h *Handler) authorizeSecurityGroupIngress(w http.ResponseWriter, values url.Values) {
	h.mutateSecurityGroupRules(w, values, false, false, "AuthorizeSecurityGroupIngress")
}

func (h *Handler) revokeSecurityGroupIngress(w http.ResponseWriter, values url.Values) {
	h.mutateSecurityGroupRules(w, values, false, true, "RevokeSecurityGroupIngress")
}

func (h *Handler) authorizeSecurityGroupEgress(w http.ResponseWriter, values url.Values) {
	h.mutateSecurityGroupRules(w, values, true, false, "AuthorizeSecurityGroupEgress")
}

func (h *Handler) revokeSecurityGroupEgress(w http.ResponseWriter, values url.Values) {
	h.mutateSecurityGroupRules(w, values, true, true, "RevokeSecurityGroupEgress")
}

func (h *Handler) mutateSecurityGroupRules(w http.ResponseWriter, values url.Values, egress, revoke bool, action string) {
	groupID := strings.TrimSpace(values.Get("GroupId"))
	if groupID == "" {
		writeEC2Fault(w, "MissingParameter", "GroupId is required")
		return
	}
	perms := parseIpPermissions(values, "IpPermissions")
	if len(perms) == 0 {
		writeEC2Fault(w, "MissingParameter", "IpPermissions is required")
		return
	}
	rules, err := permissionsToRules(groupID, perms, egress)
	if err != nil {
		writeEC2Fault(w, "InvalidParameterValue", err.Error())
		return
	}
	ctx := context.Background()
	if revoke {
		err = h.Store.RemoveSecurityGroupRules(ctx, groupID, rules)
	} else {
		err = h.Store.AddSecurityGroupRules(ctx, groupID, rules)
	}
	if err != nil {
		storeFault(w, err)
		return
	}
	queryresp.WriteEC2Empty(w, action)
}

func permissionsToRules(groupID string, perms []ipPermission, egress bool) ([]state.StoredEC2SecurityGroupRule, error) {
	var rules []state.StoredEC2SecurityGroupRule
	for _, perm := range perms {
		from, to := perm.FromPort, perm.ToPort
		if perm.IPProtocol == "-1" {
			from, to = -1, -1
		}
		for _, cidr := range perm.CIDRs {
			ruleID, err := newRuleID()
			if err != nil {
				return nil, err
			}
			rules = append(rules, state.StoredEC2SecurityGroupRule{
				RuleID:      ruleID,
				GroupID:     groupID,
				IsEgress:    egress,
				IPProtocol:  perm.IPProtocol,
				FromPort:    from,
				ToPort:      to,
				CIDRIPv4:    cidr.CIDR,
				Description: cidr.Description,
			})
		}
		for _, src := range perm.SourceGroupIDs {
			ruleID, err := newRuleID()
			if err != nil {
				return nil, err
			}
			rules = append(rules, state.StoredEC2SecurityGroupRule{
				RuleID:        ruleID,
				GroupID:       groupID,
				IsEgress:      egress,
				IPProtocol:    perm.IPProtocol,
				FromPort:      from,
				ToPort:        to,
				SourceGroupID: src,
			})
		}
		if len(perm.CIDRs) == 0 && len(perm.SourceGroupIDs) == 0 {
			ruleID, err := newRuleID()
			if err != nil {
				return nil, err
			}
			rules = append(rules, state.StoredEC2SecurityGroupRule{
				RuleID:     ruleID,
				GroupID:    groupID,
				IsEgress:   egress,
				IPProtocol: perm.IPProtocol,
				FromPort:   from,
				ToPort:     to,
			})
		}
	}
	return rules, nil
}

func (h *Handler) createInternetGateway(w http.ResponseWriter, values url.Values) {
	igwID, err := newEC2ID("igw-")
	if err != nil {
		writeEC2Fault(w, "InternalFailure", "failed to generate igw id")
		return
	}
	tags := parseTagSpecifications(values)["internet-gateway"]
	igw := state.StoredEC2InternetGateway{
		IGWID:     igwID,
		State:     "available",
		Tags:      tags,
		CreatedAt: nowISO(),
	}
	if err := h.Store.CreateInternetGateway(context.Background(), igw); err != nil {
		storeFault(w, err)
		return
	}
	queryresp.WriteEC2CreateInternetGateway(w, igw)
}

func (h *Handler) deleteInternetGateway(w http.ResponseWriter, values url.Values) {
	igwID := strings.TrimSpace(values.Get("InternetGatewayId"))
	if igwID == "" {
		writeEC2Fault(w, "MissingParameter", "InternetGatewayId is required")
		return
	}
	if err := h.Store.DeleteInternetGateway(context.Background(), igwID); err != nil {
		storeFault(w, err)
		return
	}
	queryresp.WriteEC2Empty(w, "DeleteInternetGateway")
}

func (h *Handler) attachInternetGateway(w http.ResponseWriter, values url.Values) {
	igwID := strings.TrimSpace(values.Get("InternetGatewayId"))
	vpcID := strings.TrimSpace(values.Get("VpcId"))
	if igwID == "" || vpcID == "" {
		writeEC2Fault(w, "MissingParameter", "InternetGatewayId and VpcId are required")
		return
	}
	if err := h.Store.AttachInternetGateway(context.Background(), igwID, vpcID); err != nil {
		storeFault(w, err)
		return
	}
	queryresp.WriteEC2Empty(w, "AttachInternetGateway")
}

func (h *Handler) detachInternetGateway(w http.ResponseWriter, values url.Values) {
	igwID := strings.TrimSpace(values.Get("InternetGatewayId"))
	vpcID := strings.TrimSpace(values.Get("VpcId"))
	if igwID == "" || vpcID == "" {
		writeEC2Fault(w, "MissingParameter", "InternetGatewayId and VpcId are required")
		return
	}
	if err := h.Store.DetachInternetGateway(context.Background(), igwID, vpcID); err != nil {
		storeFault(w, err)
		return
	}
	queryresp.WriteEC2Empty(w, "DetachInternetGateway")
}

func (h *Handler) describeInternetGateways(w http.ResponseWriter, values url.Values) {
	filters := parseFilters(values)
	igwIDs := filterIDs(filters, "internet-gateway-id")
	vpcIDs := filterIDs(filters, "attachment.vpc-id")
	igwIDs = append(igwIDs, memberValues(values, "InternetGatewayId")...)
	if len(igwIDs) == 0 {
		if id := strings.TrimSpace(values.Get("InternetGatewayId")); id != "" {
			igwIDs = append(igwIDs, id)
		}
	}
	igws, err := h.Store.ListInternetGateways(context.Background(), igwIDs, vpcIDs)
	if err != nil {
		storeFault(w, err)
		return
	}
	queryresp.WriteEC2DescribeInternetGateways(w, igws)
}

func (h *Handler) createRouteTable(w http.ResponseWriter, values url.Values) {
	vpcID := strings.TrimSpace(values.Get("VpcId"))
	if vpcID == "" {
		writeEC2Fault(w, "MissingParameter", "VpcId is required")
		return
	}
	rtID, err := newEC2ID("rtb-")
	if err != nil {
		writeEC2Fault(w, "InternalFailure", "failed to generate route table id")
		return
	}
	tags := parseTagSpecifications(values)["route-table"]
	rt := state.StoredEC2RouteTable{
		RouteTableID: rtID,
		VPCID:        vpcID,
		Tags:         tags,
		CreatedAt:    nowISO(),
	}
	if err := h.Store.CreateRouteTable(context.Background(), rt); err != nil {
		storeFault(w, err)
		return
	}
	loaded, err := h.Store.GetRouteTable(context.Background(), rtID)
	if err != nil {
		storeFault(w, err)
		return
	}
	queryresp.WriteEC2CreateRouteTable(w, *loaded)
}

func (h *Handler) deleteRouteTable(w http.ResponseWriter, values url.Values) {
	rtID := strings.TrimSpace(values.Get("RouteTableId"))
	if rtID == "" {
		writeEC2Fault(w, "MissingParameter", "RouteTableId is required")
		return
	}
	if err := h.Store.DeleteRouteTable(context.Background(), rtID); err != nil {
		storeFault(w, err)
		return
	}
	queryresp.WriteEC2Empty(w, "DeleteRouteTable")
}

func (h *Handler) describeRouteTables(w http.ResponseWriter, values url.Values) {
	filters := parseFilters(values)
	rtIDs := memberValues(values, "RouteTableId")
	if extra := filterIDs(filters, "route-table-id"); len(extra) > 0 {
		rtIDs = append(rtIDs, extra...)
	}
	vpcIDs := filterIDs(filters, "vpc-id")
	assoc := filterIDs(filters, "association.main")
	if id := strings.TrimSpace(values.Get("RouteTableId")); id != "" {
		rtIDs = append(rtIDs, id)
	}
	tables, err := h.Store.ListRouteTables(context.Background(), rtIDs, vpcIDs)
	if err != nil {
		storeFault(w, err)
		return
	}
	if len(assoc) > 0 && assoc[0] == "true" {
		var main []state.StoredEC2RouteTable
		for _, rt := range tables {
			if rt.Main {
				main = append(main, rt)
			}
		}
		tables = main
	}
	tables = filterRouteTablesByAssociation(tables, filterIDs(filters, "association.route-table-association-id"), filterIDs(filters, "association.subnet-id"))
	queryresp.WriteEC2DescribeRouteTables(w, tables)
}

func filterRouteTablesByAssociation(tables []state.StoredEC2RouteTable, assocIDs, subnetIDs []string) []state.StoredEC2RouteTable {
	if len(assocIDs) == 0 && len(subnetIDs) == 0 {
		return tables
	}
	wantAssoc := map[string]bool{}
	for _, id := range assocIDs {
		wantAssoc[id] = true
	}
	wantSubnet := map[string]bool{}
	for _, id := range subnetIDs {
		wantSubnet[id] = true
	}
	var out []state.StoredEC2RouteTable
	for _, rt := range tables {
		for _, a := range rt.Associations {
			if len(wantAssoc) > 0 && wantAssoc[a.AssociationID] {
				out = append(out, rt)
				break
			}
			if len(wantSubnet) > 0 && a.SubnetID != "" && wantSubnet[a.SubnetID] {
				out = append(out, rt)
				break
			}
		}
	}
	return out
}

func (h *Handler) createRoute(w http.ResponseWriter, values url.Values) {
	rtID := strings.TrimSpace(values.Get("RouteTableId"))
	dest := strings.TrimSpace(values.Get("DestinationCidrBlock"))
	gatewayID := strings.TrimSpace(values.Get("GatewayId"))
	natGatewayID := strings.TrimSpace(values.Get("NatGatewayId"))
	if rtID == "" || dest == "" {
		writeEC2Fault(w, "MissingParameter", "RouteTableId and DestinationCidrBlock are required")
		return
	}
	if gatewayID == "" && natGatewayID == "" {
		writeEC2Fault(w, "MissingParameter", "GatewayId or NatGatewayId is required")
		return
	}
	if gatewayID != "" && natGatewayID != "" {
		writeEC2Fault(w, "InvalidParameterCombination", "GatewayId and NatGatewayId cannot both be set")
		return
	}
	if natGatewayID != "" {
		if _, err := h.Store.GetNatGateway(context.Background(), natGatewayID); err != nil {
			storeFault(w, err)
			return
		}
	}
	route := state.StoredEC2Route{
		RouteTableID:    rtID,
		DestinationCIDR: dest,
		GatewayID:       gatewayID,
		NatGatewayID:    natGatewayID,
		State:           "active",
	}
	if err := h.Store.PutRoute(context.Background(), route); err != nil {
		storeFault(w, err)
		return
	}
	queryresp.WriteEC2Empty(w, "CreateRoute")
}

func (h *Handler) deleteRoute(w http.ResponseWriter, values url.Values) {
	rtID := strings.TrimSpace(values.Get("RouteTableId"))
	dest := strings.TrimSpace(values.Get("DestinationCidrBlock"))
	if rtID == "" || dest == "" {
		writeEC2Fault(w, "MissingParameter", "RouteTableId and DestinationCidrBlock are required")
		return
	}
	if err := h.Store.DeleteRoute(context.Background(), rtID, dest); err != nil {
		storeFault(w, err)
		return
	}
	queryresp.WriteEC2Empty(w, "DeleteRoute")
}

func (h *Handler) associateRouteTable(w http.ResponseWriter, values url.Values) {
	rtID := strings.TrimSpace(values.Get("RouteTableId"))
	subnetID := strings.TrimSpace(values.Get("SubnetId"))
	if rtID == "" || subnetID == "" {
		writeEC2Fault(w, "MissingParameter", "RouteTableId and SubnetId are required")
		return
	}
	assocID, err := newAssociationID()
	if err != nil {
		writeEC2Fault(w, "InternalFailure", "failed to generate association id")
		return
	}
	assoc := state.StoredEC2RouteTableAssociation{
		AssociationID: assocID,
		RouteTableID:  rtID,
		SubnetID:      subnetID,
	}
	if err := h.Store.AssociateRouteTable(context.Background(), assoc); err != nil {
		storeFault(w, err)
		return
	}
	queryresp.WriteEC2AssociateRouteTable(w, assocID)
}

func (h *Handler) disassociateRouteTable(w http.ResponseWriter, values url.Values) {
	assocID := strings.TrimSpace(values.Get("AssociationId"))
	if assocID == "" {
		writeEC2Fault(w, "MissingParameter", "AssociationId is required")
		return
	}
	if err := h.Store.DisassociateRouteTable(context.Background(), assocID); err != nil {
		storeFault(w, err)
		return
	}
	queryresp.WriteEC2Empty(w, "DisassociateRouteTable")
}

func (h *Handler) createVpcEndpoint(w http.ResponseWriter, values url.Values) {
	vpcID := strings.TrimSpace(values.Get("VpcId"))
	serviceName := strings.TrimSpace(values.Get("ServiceName"))
	if vpcID == "" || serviceName == "" {
		writeEC2Fault(w, "MissingParameter", "VpcId and ServiceName are required")
		return
	}
	epID, err := newEC2ID("vpce-")
	if err != nil {
		writeEC2Fault(w, "InternalFailure", "failed to generate endpoint id")
		return
	}
	epType := strings.TrimSpace(values.Get("VpcEndpointType"))
	if epType == "" {
		epType = "Gateway"
	}
	routeTables := memberValues(values, "RouteTableId")
	tags := parseTagSpecifications(values)["vpc-endpoint"]
	ep := state.StoredEC2VpcEndpoint{
		VPCEndpointID: epID,
		VPCID:         vpcID,
		ServiceName:   serviceName,
		EndpointType:  epType,
		State:         "available",
		RouteTableIDs: routeTables,
		Tags:          tags,
		CreatedAt:     nowISO(),
	}
	if strings.EqualFold(epType, "Interface") {
		subnets := memberValues(values, "SubnetId")
		if len(subnets) == 0 {
			writeEC2Fault(w, "MissingParameter", "SubnetId is required for Interface VPC endpoints")
			return
		}
		for _, subnetID := range subnets {
			if _, err := h.Store.GetSubnet(context.Background(), subnetID); err != nil {
				storeFault(w, err)
				return
			}
		}
		sgs := memberValues(values, "SecurityGroupId")
		for _, sgID := range sgs {
			if _, err := h.Store.GetSecurityGroup(context.Background(), sgID); err != nil {
				storeFault(w, err)
				return
			}
		}
		enis, err := newInterfaceENIs(len(subnets))
		if err != nil {
			writeEC2Fault(w, "InternalFailure", "failed to generate network interface ids")
			return
		}
		privateDNS := true
		if v, ok := boolAttr(values, "PrivateDnsEnabled"); ok {
			privateDNS = v
		}
		ep.SubnetIDs = subnets
		ep.SecurityGroupIDs = sgs
		ep.NetworkInterfaceIDs = enis
		ep.PrivateDNSEnabled = privateDNS
	}
	if err := h.Store.CreateVpcEndpoint(context.Background(), ep); err != nil {
		storeFault(w, err)
		return
	}
	queryresp.WriteEC2CreateVpcEndpoint(w, ep)
}

func newInterfaceENIs(n int) ([]string, error) {
	out := make([]string, 0, n)
	for i := 0; i < n; i++ {
		id, err := newEC2ID("eni-")
		if err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, nil
}

func (h *Handler) deleteVpcEndpoints(w http.ResponseWriter, values url.Values) {
	ids := memberValues(values, "VpcEndpointId")
	if len(ids) == 0 {
		if id := strings.TrimSpace(values.Get("VpcEndpointId")); id != "" {
			ids = []string{id}
		}
	}
	if len(ids) == 0 {
		writeEC2Fault(w, "MissingParameter", "VpcEndpointId is required")
		return
	}
	for _, id := range ids {
		if err := h.Store.DeleteVpcEndpoint(context.Background(), id); err != nil {
			storeFault(w, err)
			return
		}
	}
	queryresp.WriteEC2Empty(w, "DeleteVpcEndpoints")
}

func (h *Handler) describeVpcEndpoints(w http.ResponseWriter, values url.Values) {
	filters := parseFilters(values)
	epIDs := memberValues(values, "VpcEndpointId")
	if extra := filterIDs(filters, "vpc-endpoint-id"); len(extra) > 0 {
		epIDs = append(epIDs, extra...)
	}
	vpcIDs := filterIDs(filters, "vpc-id")
	serviceNames := filterIDs(filters, "service-name")
	endpoints, err := h.Store.ListVpcEndpoints(context.Background(), epIDs, vpcIDs)
	if err != nil {
		storeFault(w, err)
		return
	}
	if len(serviceNames) > 0 {
		endpoints = filterVpcEndpointsByServiceName(endpoints, serviceNames)
	}
	queryresp.WriteEC2DescribeVpcEndpoints(w, endpoints)
}

func filterVpcEndpointsByServiceName(endpoints []state.StoredEC2VpcEndpoint, serviceNames []string) []state.StoredEC2VpcEndpoint {
	if len(serviceNames) == 0 {
		return endpoints
	}
	want := make(map[string]struct{}, len(serviceNames))
	for _, name := range serviceNames {
		want[name] = struct{}{}
	}
	var out []state.StoredEC2VpcEndpoint
	for _, ep := range endpoints {
		if _, ok := want[ep.ServiceName]; ok {
			out = append(out, ep)
		}
	}
	return out
}

func (h *Handler) modifyVpcEndpoint(w http.ResponseWriter, values url.Values) {
	epID := strings.TrimSpace(values.Get("VpcEndpointId"))
	if epID == "" {
		writeEC2Fault(w, "MissingParameter", "VpcEndpointId is required")
		return
	}
	ep, err := h.Store.GetVpcEndpoint(context.Background(), epID)
	if err != nil {
		storeFault(w, err)
		return
	}
	if addRT := memberValues(values, "AddRouteTableId"); len(addRT) > 0 {
		ep.RouteTableIDs = appendUnique(ep.RouteTableIDs, addRT...)
	} else if routeTables := memberValues(values, "RouteTableId"); len(routeTables) > 0 {
		ep.RouteTableIDs = routeTables
	}
	if removeRT := memberValues(values, "RemoveRouteTableId"); len(removeRT) > 0 {
		ep.RouteTableIDs = removeIDs(ep.RouteTableIDs, removeRT)
	}

	addSubnets := memberValues(values, "AddSubnetId")
	removeSubnets := memberValues(values, "RemoveSubnetId")
	if len(addSubnets) > 0 || len(removeSubnets) > 0 {
		ep.SubnetIDs = removeIDs(appendUnique(ep.SubnetIDs, addSubnets...), removeSubnets)
		enis, err := newInterfaceENIs(len(ep.SubnetIDs))
		if err != nil {
			writeEC2Fault(w, "InternalFailure", "failed to generate network interface ids")
			return
		}
		ep.NetworkInterfaceIDs = enis
	}
	if addSG := memberValues(values, "AddSecurityGroupId"); len(addSG) > 0 {
		ep.SecurityGroupIDs = appendUnique(ep.SecurityGroupIDs, addSG...)
	}
	if removeSG := memberValues(values, "RemoveSecurityGroupId"); len(removeSG) > 0 {
		ep.SecurityGroupIDs = removeIDs(ep.SecurityGroupIDs, removeSG)
	}
	if v, ok := boolAttr(values, "PrivateDnsEnabled"); ok {
		ep.PrivateDNSEnabled = v
	}

	if err := h.Store.UpdateVpcEndpoint(context.Background(), *ep); err != nil {
		storeFault(w, err)
		return
	}
	queryresp.WriteEC2ModifyVpcEndpoint(w, *ep)
}

func appendUnique(existing []string, add ...string) []string {
	seen := map[string]struct{}{}
	out := make([]string, 0, len(existing)+len(add))
	for _, id := range existing {
		if id == "" {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	for _, id := range add {
		if id == "" {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	return out
}

func removeIDs(existing, remove []string) []string {
	drop := map[string]struct{}{}
	for _, id := range remove {
		drop[id] = struct{}{}
	}
	out := make([]string, 0, len(existing))
	for _, id := range existing {
		if _, ok := drop[id]; ok {
			continue
		}
		out = append(out, id)
	}
	return out
}

func (h *Handler) createTags(w http.ResponseWriter, values url.Values) {
	resourceIDs, tags := parseCreateTags(values)
	if len(resourceIDs) == 0 || len(tags) == 0 {
		writeEC2Fault(w, "MissingParameter", "ResourceId and Tag are required")
		return
	}
	ctx := context.Background()
	for _, id := range resourceIDs {
		if err := h.Store.PutResourceTags(ctx, id, tags); err != nil {
			storeFault(w, err)
			return
		}
	}
	queryresp.WriteEC2Empty(w, "CreateTags")
}

func (h *Handler) describeTags(w http.ResponseWriter, values url.Values) {
	filters := parseFilters(values)
	resourceIDs := filterIDs(filters, "resource-id")
	tagMap, err := h.Store.ListResourceTags(context.Background(), resourceIDs)
	if err != nil {
		storeFault(w, err)
		return
	}
	queryresp.WriteEC2DescribeTags(w, tagMap)
}

func (h *Handler) describeNetworkInterfaces(w http.ResponseWriter, values url.Values) {
	ctx := context.Background()
	endpoints, err := h.Store.ListVpcEndpoints(ctx, nil, nil)
	if err != nil {
		storeFault(w, err)
		return
	}
	wantIDs := memberValues(values, "NetworkInterfaceId")
	filters := parseFilters(values)
	if extra := filterIDs(filters, "network-interface-id"); len(extra) > 0 {
		wantIDs = append(wantIDs, extra...)
	}
	wantGroups := filterIDs(filters, "group-id")
	wantVpcs := filterIDs(filters, "vpc-id")
	wantSubnets := filterIDs(filters, "subnet-id")

	var items []queryresp.EC2NetworkInterface
	for _, ep := range endpoints {
		if !strings.EqualFold(ep.EndpointType, "Interface") {
			continue
		}
		for i, eniID := range ep.NetworkInterfaceIDs {
			subnetID := ""
			if i < len(ep.SubnetIDs) {
				subnetID = ep.SubnetIDs[i]
			} else if len(ep.SubnetIDs) > 0 {
				subnetID = ep.SubnetIDs[0]
			}
			privateIP := "10.0.0.10"
			if subnetID != "" {
				if subnet, err := h.Store.GetSubnet(ctx, subnetID); err == nil {
					privateIP = stubIPv4(subnet.CIDRBlock, i)
				}
			}
			ni := queryresp.EC2NetworkInterface{
				ID:          eniID,
				SubnetID:    subnetID,
				VPCID:       ep.VPCID,
				PrivateIP:   privateIP,
				Description: "VPC Endpoint Interface " + ep.VPCEndpointID,
				GroupIDs:    ep.SecurityGroupIDs,
			}
			if len(wantIDs) > 0 && !containsID(wantIDs, ni.ID) {
				continue
			}
			if len(wantVpcs) > 0 && !containsID(wantVpcs, ni.VPCID) {
				continue
			}
			if len(wantSubnets) > 0 && !containsID(wantSubnets, ni.SubnetID) {
				continue
			}
			if len(wantGroups) > 0 && !intersectsIDs(wantGroups, ni.GroupIDs) {
				continue
			}
			items = append(items, ni)
		}
	}
	nats, err := h.Store.ListNatGateways(ctx, nil, nil, nil)
	if err != nil {
		storeFault(w, err)
		return
	}
	for _, nat := range nats {
		if nat.NetworkInterfaceID == "" {
			continue
		}
		ni := queryresp.EC2NetworkInterface{
			ID:            nat.NetworkInterfaceID,
			SubnetID:      nat.SubnetID,
			VPCID:         nat.VPCID,
			PrivateIP:     nat.PrivateIP,
			Description:   "Interface for NAT Gateway " + nat.NatGatewayID,
			InterfaceType: "nat_gateway",
		}
		if len(wantIDs) > 0 && !containsID(wantIDs, ni.ID) {
			continue
		}
		if len(wantVpcs) > 0 && !containsID(wantVpcs, ni.VPCID) {
			continue
		}
		if len(wantSubnets) > 0 && !containsID(wantSubnets, ni.SubnetID) {
			continue
		}
		if len(wantGroups) > 0 {
			continue
		}
		items = append(items, ni)
	}
	queryresp.WriteEC2DescribeNetworkInterfaces(w, items)
}

func (h *Handler) describePrefixLists(w http.ResponseWriter, _ url.Values) {
	queryresp.WriteEC2DescribePrefixLists(w)
}

func (h *Handler) allocateAddress(w http.ResponseWriter, values url.Values) {
	domain := strings.TrimSpace(values.Get("Domain"))
	if domain == "" {
		domain = "vpc"
	}
	if !strings.EqualFold(domain, "vpc") {
		writeEC2Fault(w, "InvalidParameterValue", "Domain must be vpc")
		return
	}
	allocID, err := newEC2ID("eipalloc-")
	if err != nil {
		writeEC2Fault(w, "InternalFailure", "failed to generate allocation id")
		return
	}
	existing, err := h.Store.ListAddresses(context.Background(), nil, nil)
	if err != nil {
		storeFault(w, err)
		return
	}
	octet := (len(existing) % 254) + 1
	addr := state.StoredEC2Address{
		AllocationID: allocID,
		PublicIP:     fmt.Sprintf("192.0.2.%d", octet),
		Domain:       "vpc",
		Tags:         parseTagSpecifications(values)["elastic-ip"],
		CreatedAt:    nowISO(),
	}
	if err := h.Store.CreateAddress(context.Background(), addr); err != nil {
		storeFault(w, err)
		return
	}
	queryresp.WriteEC2AllocateAddress(w, addr)
}

func (h *Handler) describeAddresses(w http.ResponseWriter, values url.Values) {
	filters := parseFilters(values)
	allocIDs := memberValues(values, "AllocationId")
	if extra := filterIDs(filters, "allocation-id"); len(extra) > 0 {
		allocIDs = append(allocIDs, extra...)
	}
	if id := strings.TrimSpace(values.Get("AllocationId")); id != "" {
		allocIDs = append(allocIDs, id)
	}
	publicIPs := memberValues(values, "PublicIp")
	if extra := filterIDs(filters, "public-ip"); len(extra) > 0 {
		publicIPs = append(publicIPs, extra...)
	}
	if ip := strings.TrimSpace(values.Get("PublicIp")); ip != "" {
		publicIPs = append(publicIPs, ip)
	}
	addrs, err := h.Store.ListAddresses(context.Background(), allocIDs, publicIPs)
	if err != nil {
		storeFault(w, err)
		return
	}
	if domains := filterIDs(filters, "domain"); len(domains) > 0 {
		var filtered []state.StoredEC2Address
		for _, addr := range addrs {
			if containsID(domains, addr.Domain) {
				filtered = append(filtered, addr)
			}
		}
		addrs = filtered
	}
	queryresp.WriteEC2DescribeAddresses(w, addrs)
}

func (h *Handler) releaseAddress(w http.ResponseWriter, values url.Values) {
	allocID := strings.TrimSpace(values.Get("AllocationId"))
	if allocID == "" {
		writeEC2Fault(w, "MissingParameter", "AllocationId is required")
		return
	}
	if err := h.Store.DeleteAddress(context.Background(), allocID); err != nil {
		storeFault(w, err)
		return
	}
	queryresp.WriteEC2Empty(w, "ReleaseAddress")
}

func (h *Handler) disassociateAddress(w http.ResponseWriter, values url.Values) {
	assocID := strings.TrimSpace(values.Get("AssociationId"))
	publicIP := strings.TrimSpace(values.Get("PublicIp"))
	if assocID == "" && publicIP == "" {
		writeEC2Fault(w, "MissingParameter", "AssociationId or PublicIp is required")
		return
	}
	addrs, err := h.Store.ListAddresses(context.Background(), nil, nil)
	if err != nil {
		storeFault(w, err)
		return
	}
	for _, addr := range addrs {
		if assocID != "" && addr.AssociationID != assocID {
			continue
		}
		if publicIP != "" && addr.PublicIP != publicIP {
			continue
		}
		addr.AssociationID = ""
		addr.NetworkInterfaceID = ""
		addr.PrivateIP = ""
		addr.NatGatewayID = ""
		if err := h.Store.UpdateAddress(context.Background(), addr); err != nil {
			storeFault(w, err)
			return
		}
		queryresp.WriteEC2Empty(w, "DisassociateAddress")
		return
	}
	// Idempotent: DeleteNatGateway already clears the EIP association; Terraform destroy still calls this.
	queryresp.WriteEC2Empty(w, "DisassociateAddress")
}

func (h *Handler) createNatGateway(w http.ResponseWriter, values url.Values) {
	subnetID := strings.TrimSpace(values.Get("SubnetId"))
	allocID := strings.TrimSpace(values.Get("AllocationId"))
	if subnetID == "" || allocID == "" {
		writeEC2Fault(w, "MissingParameter", "SubnetId and AllocationId are required")
		return
	}
	subnet, err := h.Store.GetSubnet(context.Background(), subnetID)
	if err != nil {
		storeFault(w, err)
		return
	}
	addr, err := h.Store.GetAddress(context.Background(), allocID)
	if err != nil {
		storeFault(w, err)
		return
	}
	natID, err := newEC2ID("nat-")
	if err != nil {
		writeEC2Fault(w, "InternalFailure", "failed to generate nat gateway id")
		return
	}
	eniID, err := newEC2ID("eni-")
	if err != nil {
		writeEC2Fault(w, "InternalFailure", "failed to generate network interface id")
		return
	}
	conn := strings.TrimSpace(values.Get("ConnectivityType"))
	if conn == "" {
		conn = "public"
	}
	nat := state.StoredEC2NatGateway{
		NatGatewayID:       natID,
		SubnetID:           subnetID,
		VPCID:              subnet.VPCID,
		State:              "available",
		AllocationID:       allocID,
		NetworkInterfaceID: eniID,
		PrivateIP:          stubIPv4(subnet.CIDRBlock, 0),
		PublicIP:           addr.PublicIP,
		ConnectivityType:   conn,
		Tags:               parseTagSpecifications(values)["natgateway"],
		CreatedAt:          nowISO(),
	}
	if err := h.Store.CreateNatGateway(context.Background(), nat); err != nil {
		storeFault(w, err)
		return
	}
	queryresp.WriteEC2CreateNatGateway(w, nat)
}

func (h *Handler) describeNatGateways(w http.ResponseWriter, values url.Values) {
	filters := parseFilters(values)
	natIDs := memberValues(values, "NatGatewayId")
	if extra := filterIDs(filters, "nat-gateway-id"); len(extra) > 0 {
		natIDs = append(natIDs, extra...)
	}
	if id := strings.TrimSpace(values.Get("NatGatewayId")); id != "" {
		natIDs = append(natIDs, id)
	}
	vpcIDs := filterIDs(filters, "vpc-id")
	subnetIDs := filterIDs(filters, "subnet-id")
	nats, err := h.Store.ListNatGateways(context.Background(), natIDs, vpcIDs, subnetIDs)
	if err != nil {
		storeFault(w, err)
		return
	}
	if states := filterIDs(filters, "state"); len(states) > 0 {
		var filtered []state.StoredEC2NatGateway
		for _, nat := range nats {
			if containsID(states, nat.State) {
				filtered = append(filtered, nat)
			}
		}
		nats = filtered
	}
	queryresp.WriteEC2DescribeNatGateways(w, nats)
}

func (h *Handler) deleteNatGateway(w http.ResponseWriter, values url.Values) {
	natID := strings.TrimSpace(values.Get("NatGatewayId"))
	if natID == "" {
		writeEC2Fault(w, "MissingParameter", "NatGatewayId is required")
		return
	}
	if err := h.Store.DeleteNatGateway(context.Background(), natID); err != nil {
		storeFault(w, err)
		return
	}
	queryresp.WriteEC2Empty(w, "DeleteNatGateway")
}

func (h *Handler) describeAddressesAttribute(w http.ResponseWriter, _ url.Values) {
	queryresp.WriteEC2DescribeAddressesAttribute(w)
}

func (h *Handler) createNetworkAcl(w http.ResponseWriter, values url.Values) {
	vpcID := strings.TrimSpace(values.Get("VpcId"))
	if vpcID == "" {
		writeEC2Fault(w, "MissingParameter", "VpcId is required")
		return
	}
	aclID, err := newEC2ID("acl-")
	if err != nil {
		writeEC2Fault(w, "InternalFailure", "failed to generate network acl id")
		return
	}
	acl := state.StoredEC2NetworkAcl{
		NetworkAclID: aclID,
		VPCID:        vpcID,
		IsDefault:    false,
		OwnerID:      h.AccountID,
		Tags:         parseTagSpecifications(values)["network-acl"],
		CreatedAt:    nowISO(),
	}
	if err := h.Store.CreateNetworkAcl(context.Background(), acl); err != nil {
		storeFault(w, err)
		return
	}
	created, err := h.Store.GetNetworkAcl(context.Background(), aclID)
	if err != nil {
		storeFault(w, err)
		return
	}
	queryresp.WriteEC2CreateNetworkAcl(w, *created)
}

func (h *Handler) describeNetworkAcls(w http.ResponseWriter, values url.Values) {
	filters := parseFilters(values)
	aclIDs := memberValues(values, "NetworkAclId")
	aclIDs = append(aclIDs, filterIDs(filters, "network-acl-id")...)
	if id := strings.TrimSpace(values.Get("NetworkAclId")); id != "" {
		aclIDs = append(aclIDs, id)
	}
	vpcIDs := filterIDs(filters, "vpc-id")
	acls, err := h.Store.ListNetworkAcls(context.Background(), aclIDs, vpcIDs)
	if err != nil {
		storeFault(w, err)
		return
	}
	if vals := filterIDs(filters, "default"); len(vals) > 0 {
		wantDefault := strings.EqualFold(vals[0], "true")
		var filtered []state.StoredEC2NetworkAcl
		for _, acl := range acls {
			if acl.IsDefault == wantDefault {
				filtered = append(filtered, acl)
			}
		}
		acls = filtered
	}
	acls = filterNetworkAclsByAssociation(acls, filterIDs(filters, "association.network-acl-association-id"), filterIDs(filters, "association.subnet-id"))
	queryresp.WriteEC2DescribeNetworkAcls(w, acls)
}

func filterNetworkAclsByAssociation(acls []state.StoredEC2NetworkAcl, assocIDs, subnetIDs []string) []state.StoredEC2NetworkAcl {
	if len(assocIDs) == 0 && len(subnetIDs) == 0 {
		return acls
	}
	wantAssoc := map[string]bool{}
	for _, id := range assocIDs {
		wantAssoc[id] = true
	}
	wantSubnet := map[string]bool{}
	for _, id := range subnetIDs {
		wantSubnet[id] = true
	}
	var out []state.StoredEC2NetworkAcl
	for _, acl := range acls {
		for _, a := range acl.Associations {
			if len(wantAssoc) > 0 && wantAssoc[a.AssociationID] {
				out = append(out, acl)
				break
			}
			if len(wantSubnet) > 0 && a.SubnetID != "" && wantSubnet[a.SubnetID] {
				out = append(out, acl)
				break
			}
		}
	}
	return out
}

func (h *Handler) deleteNetworkAcl(w http.ResponseWriter, values url.Values) {
	aclID := strings.TrimSpace(values.Get("NetworkAclId"))
	if aclID == "" {
		writeEC2Fault(w, "MissingParameter", "NetworkAclId is required")
		return
	}
	if err := h.Store.DeleteNetworkAcl(context.Background(), aclID); err != nil {
		storeFault(w, err)
		return
	}
	queryresp.WriteEC2Empty(w, "DeleteNetworkAcl")
}

func (h *Handler) createNetworkAclEntry(w http.ResponseWriter, values url.Values) {
	entry, ok := parseNetworkAclEntry(values)
	if !ok {
		writeEC2Fault(w, "MissingParameter", "NetworkAclId, RuleNumber, Protocol, and RuleAction are required")
		return
	}
	if err := h.Store.PutNetworkAclEntry(context.Background(), entry); err != nil {
		storeFault(w, err)
		return
	}
	queryresp.WriteEC2Empty(w, "CreateNetworkAclEntry")
}

func (h *Handler) replaceNetworkAclEntry(w http.ResponseWriter, values url.Values) {
	entry, ok := parseNetworkAclEntry(values)
	if !ok {
		writeEC2Fault(w, "MissingParameter", "NetworkAclId, RuleNumber, Protocol, and RuleAction are required")
		return
	}
	if err := h.Store.PutNetworkAclEntry(context.Background(), entry); err != nil {
		storeFault(w, err)
		return
	}
	queryresp.WriteEC2Empty(w, "ReplaceNetworkAclEntry")
}

func (h *Handler) deleteNetworkAclEntry(w http.ResponseWriter, values url.Values) {
	aclID := strings.TrimSpace(values.Get("NetworkAclId"))
	ruleStr := strings.TrimSpace(values.Get("RuleNumber"))
	if aclID == "" || ruleStr == "" {
		writeEC2Fault(w, "MissingParameter", "NetworkAclId and RuleNumber are required")
		return
	}
	ruleNumber, err := strconv.Atoi(ruleStr)
	if err != nil {
		writeEC2Fault(w, "InvalidParameterValue", "RuleNumber must be an integer")
		return
	}
	egress, _ := boolAttr(values, "Egress")
	if err := h.Store.DeleteNetworkAclEntry(context.Background(), aclID, ruleNumber, egress); err != nil {
		storeFault(w, err)
		return
	}
	queryresp.WriteEC2Empty(w, "DeleteNetworkAclEntry")
}

func (h *Handler) replaceNetworkAclAssociation(w http.ResponseWriter, values url.Values) {
	assocID := strings.TrimSpace(values.Get("AssociationId"))
	aclID := strings.TrimSpace(values.Get("NetworkAclId"))
	if assocID == "" || aclID == "" {
		writeEC2Fault(w, "MissingParameter", "AssociationId and NetworkAclId are required")
		return
	}
	newID, err := h.Store.ReplaceNetworkAclAssociation(context.Background(), assocID, aclID)
	if err != nil {
		storeFault(w, err)
		return
	}
	queryresp.WriteEC2ReplaceNetworkAclAssociation(w, newID)
}

func parseNetworkAclEntry(values url.Values) (state.StoredEC2NetworkAclEntry, bool) {
	aclID := strings.TrimSpace(values.Get("NetworkAclId"))
	ruleStr := strings.TrimSpace(values.Get("RuleNumber"))
	protocol := strings.TrimSpace(values.Get("Protocol"))
	action := strings.ToLower(strings.TrimSpace(values.Get("RuleAction")))
	if aclID == "" || ruleStr == "" || protocol == "" || action == "" {
		return state.StoredEC2NetworkAclEntry{}, false
	}
	ruleNumber, err := strconv.Atoi(ruleStr)
	if err != nil {
		return state.StoredEC2NetworkAclEntry{}, false
	}
	egress, _ := boolAttr(values, "Egress")
	fromPort, _ := strconv.Atoi(strings.TrimSpace(values.Get("PortRange.From")))
	toPort, _ := strconv.Atoi(strings.TrimSpace(values.Get("PortRange.To")))
	return state.StoredEC2NetworkAclEntry{
		NetworkAclID:  aclID,
		RuleNumber:    ruleNumber,
		Protocol:      protocol,
		RuleAction:    action,
		Egress:        egress,
		CidrBlock:     strings.TrimSpace(values.Get("CidrBlock")),
		Ipv6CidrBlock: strings.TrimSpace(values.Get("Ipv6CidrBlock")),
		FromPort:      fromPort,
		ToPort:        toPort,
	}, true
}

func stubIPv4(cidr string, offset int) string {
	host, _, ok := strings.Cut(cidr, "/")
	if !ok {
		host = cidr
	}
	parts := strings.Split(host, ".")
	if len(parts) != 4 {
		return "10.0.0.10"
	}
	n := 10 + offset
	if n > 254 {
		n = 254
	}
	return strings.Join(parts[:3], ".") + "." + strconv.Itoa(n)
}

func containsID(ids []string, want string) bool {
	for _, id := range ids {
		if id == want {
			return true
		}
	}
	return false
}

func intersectsIDs(want, have []string) bool {
	for _, id := range want {
		if containsID(have, id) {
			return true
		}
	}
	return false
}
