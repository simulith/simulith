package ec2

import (
	"errors"
	"net/http"
	"net/url"

	"github.com/simulith/simulith/runtime/internal/contracts"
	"github.com/simulith/simulith/runtime/internal/protocol/queryresp"
	"github.com/simulith/simulith/runtime/internal/state"
)

const defaultAccountID = "000000000000"

// Handler serves EC2 Query operations for VPC networking.
type Handler struct {
	Store     state.EC2Store
	Region    string
	AccountID string
	Sidecar   Sidecar
}

// NewHandler builds an EC2 handler. Sidecar defaults to DockerSidecar when nil.
func NewHandler(store state.EC2Store, region, accountID string, sidecar Sidecar) *Handler {
	if accountID == "" {
		accountID = defaultAccountID
	}
	if region == "" {
		region = "us-east-1"
	}
	if sidecar == nil {
		sidecar = DockerSidecar{}
	}
	return &Handler{Store: store, Region: region, AccountID: accountID, Sidecar: sidecar}
}

// ServeOperation handles a supported EC2 Query operation.
func (h *Handler) ServeOperation(w http.ResponseWriter, r *http.Request, op contracts.QueryOperation, values url.Values) bool {
	switch op.Name {
	case "CreateVpc":
		h.createVpc(w, values)
	case "DeleteVpc":
		h.deleteVpc(w, values)
	case "DescribeVpcs":
		h.describeVpcs(w, values)
	case "ModifyVpcAttribute":
		h.modifyVpcAttribute(w, values)
	case "DescribeVpcAttribute":
		h.describeVpcAttribute(w, values)
	case "CreateSubnet":
		h.createSubnet(w, values)
	case "DeleteSubnet":
		h.deleteSubnet(w, values)
	case "DescribeSubnets":
		h.describeSubnets(w, values)
	case "CreateSecurityGroup":
		h.createSecurityGroup(w, values)
	case "DeleteSecurityGroup":
		h.deleteSecurityGroup(w, values)
	case "DescribeSecurityGroups":
		h.describeSecurityGroups(w, values)
	case "AuthorizeSecurityGroupIngress":
		h.authorizeSecurityGroupIngress(w, values)
	case "RevokeSecurityGroupIngress":
		h.revokeSecurityGroupIngress(w, values)
	case "AuthorizeSecurityGroupEgress":
		h.authorizeSecurityGroupEgress(w, values)
	case "RevokeSecurityGroupEgress":
		h.revokeSecurityGroupEgress(w, values)
	case "CreateInternetGateway":
		h.createInternetGateway(w, values)
	case "DeleteInternetGateway":
		h.deleteInternetGateway(w, values)
	case "AttachInternetGateway":
		h.attachInternetGateway(w, values)
	case "DetachInternetGateway":
		h.detachInternetGateway(w, values)
	case "DescribeInternetGateways":
		h.describeInternetGateways(w, values)
	case "CreateRouteTable":
		h.createRouteTable(w, values)
	case "DeleteRouteTable":
		h.deleteRouteTable(w, values)
	case "DescribeRouteTables":
		h.describeRouteTables(w, values)
	case "CreateRoute":
		h.createRoute(w, values)
	case "DeleteRoute":
		h.deleteRoute(w, values)
	case "AssociateRouteTable":
		h.associateRouteTable(w, values)
	case "DisassociateRouteTable":
		h.disassociateRouteTable(w, values)
	case "CreateVpcEndpoint":
		h.createVpcEndpoint(w, values)
	case "DeleteVpcEndpoints":
		h.deleteVpcEndpoints(w, values)
	case "DescribeVpcEndpoints":
		h.describeVpcEndpoints(w, values)
	case "ModifyVpcEndpoint":
		h.modifyVpcEndpoint(w, values)
	case "CreateTags":
		h.createTags(w, values)
	case "DescribeTags":
		h.describeTags(w, values)
	case "DescribeNetworkInterfaces":
		h.describeNetworkInterfaces(w, values)
	case "DescribePrefixLists":
		h.describePrefixLists(w, values)
	case "AllocateAddress":
		h.allocateAddress(w, values)
	case "DescribeAddresses":
		h.describeAddresses(w, values)
	case "ReleaseAddress":
		h.releaseAddress(w, values)
	case "DisassociateAddress":
		h.disassociateAddress(w, values)
	case "CreateNatGateway":
		h.createNatGateway(w, values)
	case "DescribeNatGateways":
		h.describeNatGateways(w, values)
	case "DeleteNatGateway":
		h.deleteNatGateway(w, values)
	case "DescribeAddressesAttribute":
		h.describeAddressesAttribute(w, values)
	case "CreateNetworkAcl":
		h.createNetworkAcl(w, values)
	case "DescribeNetworkAcls":
		h.describeNetworkAcls(w, values)
	case "DeleteNetworkAcl":
		h.deleteNetworkAcl(w, values)
	case "CreateNetworkAclEntry":
		h.createNetworkAclEntry(w, values)
	case "DeleteNetworkAclEntry":
		h.deleteNetworkAclEntry(w, values)
	case "ReplaceNetworkAclAssociation":
		h.replaceNetworkAclAssociation(w, values)
	case "ReplaceNetworkAclEntry":
		h.replaceNetworkAclEntry(w, values)
	case "DescribeAvailabilityZones":
		h.describeAvailabilityZones(w, values)
	case "DescribeImages":
		h.describeImages(w, values)
	case "DescribeInstances":
		h.describeInstances(w, values)
	case "RunInstances":
		h.runInstances(w, values)
	case "TerminateInstances":
		h.terminateInstances(w, values)
	case "CreateVolume":
		h.createVolume(w, values)
	case "DescribeVolumes":
		h.describeVolumes(w, values)
	case "DeleteVolume":
		h.deleteVolume(w, values)
	case "AttachVolume":
		h.attachVolume(w, values)
	case "DetachVolume":
		h.detachVolume(w, values)
	case "ImportKeyPair":
		h.importKeyPair(w, values)
	case "DescribeKeyPairs":
		h.describeKeyPairs(w, values)
	case "DeleteKeyPair":
		h.deleteKeyPair(w, values)
	case "CreateLaunchTemplate":
		h.createLaunchTemplate(w, values)
	case "DescribeLaunchTemplates":
		h.describeLaunchTemplates(w, values)
	case "DeleteLaunchTemplate":
		h.deleteLaunchTemplate(w, values)
	default:
		return false
	}
	return true
}

func writeEC2Fault(w http.ResponseWriter, code, message string) {
	queryresp.WriteEC2Error(w, queryresp.SenderFault(code, message))
}

func storeFault(w http.ResponseWriter, err error) {
	switch {
	case err == nil:
		return
	case isNotFound(err):
		writeEC2Fault(w, "InvalidVpcID.NotFound", err.Error())
	case isDependency(err):
		writeEC2Fault(w, "DependencyViolation", err.Error())
	case isInvalid(err):
		writeEC2Fault(w, "InvalidParameterValue", err.Error())
	default:
		writeEC2Fault(w, "InternalFailure", "internal error")
	}
}

func isNotFound(err error) bool {
	return errors.Is(err, state.ErrEC2VPCNotFound) ||
		errors.Is(err, state.ErrEC2SubnetNotFound) ||
		errors.Is(err, state.ErrEC2SecurityGroupNotFound) ||
		errors.Is(err, state.ErrEC2InternetGatewayNotFound) ||
		errors.Is(err, state.ErrEC2RouteTableNotFound) ||
		errors.Is(err, state.ErrEC2VpcEndpointNotFound) ||
		errors.Is(err, state.ErrEC2AddressNotFound) ||
		errors.Is(err, state.ErrEC2NatGatewayNotFound) ||
		errors.Is(err, state.ErrEC2NetworkAclNotFound) ||
		errors.Is(err, state.ErrEC2InstanceNotFound)
}

func isDependency(err error) bool {
	return errors.Is(err, state.ErrEC2DependencyViolation)
}

func isInvalid(err error) bool {
	return errors.Is(err, state.ErrEC2InvalidParameter)
}
