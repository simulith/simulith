package sns

import (
	"fmt"
	"net/url"
	"strings"
)

func attributeMap(values url.Values) map[string]string {
	out := map[string]string{}
	if values == nil {
		return out
	}
	for _, prefix := range []string{"Attributes.entry.", "Attributes.member."} {
		for i := 1; i <= 20; i++ {
			p := fmt.Sprintf("%s%d.", prefix, i)
			key := firstValue(values, p+"key", p+"Key", p+"Name", p+"name")
			if key == "" {
				continue
			}
			out[key] = firstValue(values, p+"value", p+"Value")
		}
	}
	return out
}

func stringMessageAttributes(values url.Values) map[string]string {
	out := map[string]string{}
	if values == nil {
		return out
	}
	for _, prefix := range []string{"MessageAttributes.entry.", "MessageAttributes.member."} {
		for i := 1; i <= 20; i++ {
			p := fmt.Sprintf("%s%d.", prefix, i)
			name := firstValue(values, p+"Name", p+"name")
			if name == "" {
				continue
			}
			out[name] = firstValue(values, p+"Value.StringValue", p+"Value.stringValue")
		}
	}
	return out
}

func firstValue(values url.Values, keys ...string) string {
	for _, key := range keys {
		if v := strings.TrimSpace(values.Get(key)); v != "" {
			return v
		}
	}
	return ""
}
