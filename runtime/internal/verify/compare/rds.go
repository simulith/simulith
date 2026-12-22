package compare

import (
	"encoding/json"
	"sort"
)

// RDSIgnoreKeys are stripped for RDS parity comparison.
var RDSIgnoreKeys = []string{
	"DBInstanceArn",
	"DbiResourceId",
	"DBSubnetGroupArn",
	"DBSubnetGroupDescription",
	"DBParameterGroupArn",
	"DBParameterGroupFamily",
	"DBProxyArn",
	"DBProxyTargetGroupArn",
	"Endpoint",
	"HostedZoneId",
	"InstanceCreateTime",
	"LatestRestorableTime",
	"PendingModifiedValues",
	"Status",
	"DBInstanceStatus",
	"AvailabilityZone",
	"KmsKeyId",
	"VpcId",
	"SubnetGroupStatus",
	"SubnetAvailabilityZone",
	"SubnetIdentifier",
	"SubnetStatus",
	"Subnets",
	"VpcSecurityGroupIds",
	"VpcSecurityGroups",
	"DBSecurityGroups",
	"OptionGroupMemberships",
	"ReadReplicaDBInstanceIdentifiers",
	"ReadReplicaDBClusterIdentifiers",
	"DBClusterIdentifier",
	"PromotionTier",
	"TargetHealth",
	"Port",
	"RdsResourceId",
	"Type",
	"TargetGroupName",
	"CreatedDate",
	"UpdatedDate",
}

func sortRDSListArrays(data []byte) ([]byte, error) {
	if len(data) == 0 {
		return data, nil
	}
	var v any
	if err := json.Unmarshal(data, &v); err != nil {
		return nil, err
	}
	sortRDSListInValue(v)
	out, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	return out, nil
}

func sortRDSListInValue(v any) {
	m, ok := v.(map[string]any)
	if !ok {
		return
	}
	for _, key := range []string{"DBInstances", "DBSubnetGroups", "DBParameterGroups", "DBProxies"} {
		if list, ok := m[key].([]any); ok {
			sort.Slice(list, func(i, j int) bool {
				ni := rdsSortKey(list[i])
				nj := rdsSortKey(list[j])
				return ni < nj
			})
			m[key] = list
		}
	}
}

func rdsSortKey(v any) string {
	m, ok := v.(map[string]any)
	if !ok {
		return ""
	}
	for _, k := range []string{"DBInstanceIdentifier", "DBSubnetGroupName", "DBParameterGroupName", "DBProxyName"} {
		if s, ok := m[k].(string); ok && s != "" {
			return s
		}
	}
	return ""
}

// NormalizeRDS prepares RDS SDK JSON for parity comparison.
func NormalizeRDS(data []byte) ([]byte, error) {
	sorted, err := sortRDSListArrays(data)
	if err != nil {
		return nil, err
	}
	keys := append(append([]string{}, DefaultIgnoreKeys...), RDSIgnoreKeys...)
	stripped, err := StripKeys(sorted, keys...)
	if err != nil {
		return nil, err
	}
	return pruneNulls(stripped)
}

// EqualRDS compares normalized RDS JSON blobs.
func EqualRDS(a, b []byte) (bool, string) {
	ok, diff, _ := EqualRDSWithDetail(a, b)
	return ok, diff
}

// EqualRDSWithDetail compares normalized RDS JSON and returns the first field diff.
func EqualRDSWithDetail(a, b []byte) (bool, string, *FieldDiff) {
	na, err := NormalizeRDS(a)
	if err != nil {
		return false, err.Error(), nil
	}
	nb, err := NormalizeRDS(b)
	if err != nil {
		return false, err.Error(), nil
	}
	return equalNormalized(na, nb)
}
