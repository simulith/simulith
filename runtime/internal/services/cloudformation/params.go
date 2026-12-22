package cloudformation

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
	return out
}

func parseParameters(values url.Values) []parameterPair {
	var out []parameterPair
	for i := 1; i < 100; i++ {
		base := "Parameters.member." + strconv.Itoa(i)
		key := strings.TrimSpace(values.Get(base + ".ParameterKey"))
		if key == "" {
			break
		}
		out = append(out, parameterPair{
			Key:   key,
			Value: values.Get(base + ".ParameterValue"),
		})
	}
	return out
}

type parameterPair struct {
	Key   string
	Value string
}
