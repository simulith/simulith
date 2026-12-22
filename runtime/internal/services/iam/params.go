package iam

import (
	"net/url"
	"strconv"
	"strings"
)

// parseIAMTags reads TagRole Tags from Query parameters (Tags.member.N.Key / Tags.N.Key).
func parseIAMTags(values url.Values) map[string]string {
	tags := map[string]string{}
	for i := 1; i < 50; i++ {
		key := strings.TrimSpace(values.Get("Tags.member." + strconv.Itoa(i) + ".Key"))
		if key == "" {
			key = strings.TrimSpace(values.Get("Tags." + strconv.Itoa(i) + ".Key"))
		}
		if key == "" {
			break
		}
		prefix := "Tags.member." + strconv.Itoa(i)
		if strings.TrimSpace(values.Get(prefix+".Key")) == "" {
			prefix = "Tags." + strconv.Itoa(i)
		}
		tags[key] = values.Get(prefix + ".Value")
	}
	return tags
}

// parseIAMTagKeys reads UntagRole TagKeys from Query parameters.
func parseIAMTagKeys(values url.Values) []string {
	var keys []string
	for i := 1; i < 50; i++ {
		k := strings.TrimSpace(values.Get("TagKeys.member." + strconv.Itoa(i)))
		if k == "" {
			k = strings.TrimSpace(values.Get("TagKeys." + strconv.Itoa(i)))
		}
		if k == "" {
			break
		}
		keys = append(keys, k)
	}
	return keys
}