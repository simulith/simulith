package ec2

import (
	"net/url"
	"strconv"
	"strings"
)

func memberValues(values url.Values, prefix string) []string {
	var out []string
	key := prefix + ".member."
	for i := 1; i < 100; i++ {
		v := strings.TrimSpace(values.Get(key + strconv.Itoa(i)))
		if v == "" {
			break
		}
		out = append(out, v)
	}
	if len(out) == 0 {
		if v := strings.TrimSpace(values.Get(prefix + ".member")); v != "" {
			out = append(out, v)
		}
	}
	if len(out) == 0 {
		for i := 1; i < 100; i++ {
			v := strings.TrimSpace(values.Get(prefix + "." + strconv.Itoa(i)))
			if v == "" {
				break
			}
			out = append(out, v)
		}
	}
	return out
}

func parseFilters(values url.Values) map[string][]string {
	filters := map[string][]string{}
	for _, prefix := range []string{"Filter.", "Filter.member."} {
		for i := 1; i < 100; i++ {
			name := strings.TrimSpace(values.Get(prefix + strconv.Itoa(i) + ".Name"))
			if name == "" {
				break
			}
			filters[name] = indexedFilterValues(values, prefix+strconv.Itoa(i))
		}
		if len(filters) > 0 {
			return filters
		}
	}
	return filters
}

func indexedFilterValues(values url.Values, base string) []string {
	for _, keyPrefix := range []string{
		base + ".Value.",
		base + ".Values.",
		base + ".Value.member.",
		base + ".Values.member.",
	} {
		var vals []string
		for j := 1; j < 100; j++ {
			v := strings.TrimSpace(values.Get(keyPrefix + strconv.Itoa(j)))
			if v == "" {
				break
			}
			vals = append(vals, v)
		}
		if len(vals) > 0 {
			return vals
		}
	}
	return nil
}

func filterIDs(filters map[string][]string, names ...string) []string {
	for _, name := range names {
		if vals, ok := filters[name]; ok && len(vals) > 0 {
			return vals
		}
	}
	return nil
}

func parseTagSpecifications(values url.Values) map[string]map[string]string {
	out := map[string]map[string]string{}
	for i := 1; i < 20; i++ {
		resourceType := strings.TrimSpace(values.Get("TagSpecification." + strconv.Itoa(i) + ".ResourceType"))
		if resourceType == "" {
			break
		}
		tags := map[string]string{}
		for j := 1; j < 50; j++ {
			key := strings.TrimSpace(values.Get("TagSpecification." + strconv.Itoa(i) + ".Tag." + strconv.Itoa(j) + ".Key"))
			if key == "" {
				break
			}
			val := values.Get("TagSpecification." + strconv.Itoa(i) + ".Tag." + strconv.Itoa(j) + ".Value")
			tags[key] = val
		}
		out[strings.ToLower(resourceType)] = tags
	}
	return out
}

func parseCreateTags(values url.Values) (resourceIDs []string, tags map[string]string) {
	resourceIDs = memberValues(values, "ResourceId")
	tags = map[string]string{}
	for i := 1; i < 50; i++ {
		key := strings.TrimSpace(values.Get("Tag." + strconv.Itoa(i) + ".Key"))
		if key == "" {
			break
		}
		tags[key] = values.Get("Tag." + strconv.Itoa(i) + ".Value")
	}
	return resourceIDs, tags
}

func parseIpPermissions(values url.Values, prefix string) []ipPermission {
	var out []ipPermission
	for i := 1; i < 50; i++ {
		base := prefix + "." + strconv.Itoa(i) + "."
		proto := strings.TrimSpace(values.Get(base + "IpProtocol"))
		if proto == "" {
			break
		}
		perm := ipPermission{IPProtocol: proto}
		if fp := strings.TrimSpace(values.Get(base + "FromPort")); fp != "" {
			if n, err := strconv.Atoi(fp); err == nil {
				perm.FromPort = n
			}
		}
		if tp := strings.TrimSpace(values.Get(base + "ToPort")); tp != "" {
			if n, err := strconv.Atoi(tp); err == nil {
				perm.ToPort = n
			}
		}
		for j := 1; j < 20; j++ {
			cidr := strings.TrimSpace(values.Get(base + "IpRanges." + strconv.Itoa(j) + ".CidrIp"))
			if cidr == "" {
				break
			}
			desc := values.Get(base + "IpRanges." + strconv.Itoa(j) + ".Description")
			perm.CIDRs = append(perm.CIDRs, cidrWithDesc{CIDR: cidr, Description: desc})
		}
		for j := 1; j < 20; j++ {
			gid := strings.TrimSpace(values.Get(base + "UserIdGroupPairs." + strconv.Itoa(j) + ".GroupId"))
			if gid == "" {
				break
			}
			perm.SourceGroupIDs = append(perm.SourceGroupIDs, gid)
		}
		out = append(out, perm)
	}
	return out
}

type cidrWithDesc struct {
	CIDR        string
	Description string
}

type ipPermission struct {
	IPProtocol     string
	FromPort       int
	ToPort         int
	CIDRs          []cidrWithDesc
	SourceGroupIDs []string
}

func boolAttr(values url.Values, key string) (bool, bool) {
	v := strings.TrimSpace(values.Get(key))
	if v == "" {
		return false, false
	}
	return strings.EqualFold(v, "true"), true
}
