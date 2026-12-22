package compare

import (
	"encoding/json"
	"sort"
)

// EC2IgnoreKeys are stripped for EC2/VPC parity comparison.
var EC2IgnoreKeys = []string{
	"VpcId",
	"SubnetId",
	"GroupId",
	"OwnerId",
	"DhcpOptionsId",
	"RouteTableId",
	"InternetGatewayId",
	"VpcEndpointId",
	"AssociationId",
	"AllocationId",
	"NetworkAclId",
	"AvailabilityZone",
	"AvailabilityZoneId",
	"AvailableIpAddressCount",
	"Ipv6CidrBlockAssociationSet",
	"CidrBlockAssociationSet",
	"BlockPublicAccessStates",
	"Tags",
	"RequestId",
	"RequesterId",
}

func sortEC2ListArrays(data []byte) ([]byte, error) {
	if len(data) == 0 {
		return data, nil
	}
	var v any
	if err := json.Unmarshal(data, &v); err != nil {
		return nil, err
	}
	sortEC2ListInValue(v)
	out, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	return out, nil
}

func sortEC2ListInValue(v any) {
	m, ok := v.(map[string]any)
	if !ok {
		return
	}
	for _, key := range []string{"Vpcs", "Subnets", "SecurityGroups"} {
		if list, ok := m[key].([]any); ok {
			sort.Slice(list, func(i, j int) bool {
				return ec2SortKey(list[i]) < ec2SortKey(list[j])
			})
			m[key] = list
		}
	}
}

func ec2SortKey(v any) string {
	m, ok := v.(map[string]any)
	if !ok {
		return ""
	}
	for _, k := range []string{"VpcId", "SubnetId", "GroupId", "GroupName", "CidrBlock"} {
		if s, ok := m[k].(string); ok && s != "" {
			return s
		}
	}
	return ""
}

// NormalizeEC2 prepares EC2 SDK JSON for parity comparison.
func NormalizeEC2(data []byte) ([]byte, error) {
	sorted, err := sortEC2ListArrays(data)
	if err != nil {
		return nil, err
	}
	keys := append(append([]string{}, DefaultIgnoreKeys...), EC2IgnoreKeys...)
	stripped, err := StripKeys(sorted, keys...)
	if err != nil {
		return nil, err
	}
	return pruneNulls(stripped)
}

// EqualEC2 compares normalized EC2 JSON blobs.
func EqualEC2(a, b []byte) (bool, string) {
	ok, diff, _ := EqualEC2WithDetail(a, b)
	return ok, diff
}

// EqualEC2WithDetail compares normalized EC2 JSON and returns the first field diff.
func EqualEC2WithDetail(a, b []byte) (bool, string, *FieldDiff) {
	na, err := NormalizeEC2(a)
	if err != nil {
		return false, err.Error(), nil
	}
	nb, err := NormalizeEC2(b)
	if err != nil {
		return false, err.Error(), nil
	}
	return equalNormalized(na, nb)
}
