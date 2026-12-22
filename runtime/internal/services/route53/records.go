package route53

import (
	"encoding/json"

	"github.com/simulith/simulith/runtime/internal/state"
)

func encodeRecordData(values []string, alias *state.Route53AliasTarget) (string, error) {
	if alias != nil {
		b, err := json.Marshal(state.Route53RecordData{Alias: alias})
		return string(b), err
	}
	b, err := json.Marshal(state.Route53RecordData{Values: values})
	return string(b), err
}

func decodeRecordData(raw string) (values []string, alias *state.Route53AliasTarget, err error) {
	if raw == "" {
		return nil, nil, nil
	}
	var data state.Route53RecordData
	if err := json.Unmarshal([]byte(raw), &data); err == nil && (data.Alias != nil || len(data.Values) > 0) {
		return data.Values, data.Alias, nil
	}
	var legacy []string
	if err := json.Unmarshal([]byte(raw), &legacy); err != nil {
		return nil, nil, err
	}
	return legacy, nil, nil
}
