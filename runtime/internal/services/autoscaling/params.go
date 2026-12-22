package autoscaling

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
		for i := 1; i < 100; i++ {
			v := strings.TrimSpace(values.Get(prefix + "." + strconv.Itoa(i)))
			if v == "" {
				break
			}
			out = append(out, v)
		}
	}
	if len(out) == 0 {
		if v := strings.TrimSpace(values.Get(prefix)); v != "" {
			out = append(out, v)
		}
	}
	return out
}

func intParam(values url.Values, key string, def int) int {
	v := strings.TrimSpace(values.Get(key))
	if v == "" {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return def
	}
	return n
}