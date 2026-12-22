package dynamodb

import "encoding/json"

const maxQueryScanPageBytes = 1 << 20 // 1 MiB — AWS Query/Scan response size limit

func itemResponseByteSize(attrs map[string]json.RawMessage) int {
	if len(attrs) == 0 {
		return 0
	}
	raw, err := json.Marshal(attrs)
	if err != nil {
		n := 0
		for name, val := range attrs {
			n += len(name) + len(val) + 8
		}
		return n
	}
	return len(raw)
}
