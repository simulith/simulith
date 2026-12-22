package protocol

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/simulith/simulith/runtime/internal/contracts"
	"github.com/simulith/simulith/runtime/internal/protocol/queryresp"
)

var rdsQuerySkipKeys = map[string]struct{}{
	"Action":           {},
	"Version":          {},
	"Timestamp":        {},
	"Signature":        {},
	"SignatureMethod":  {},
	"SignatureVersion": {},
	"AWSAccessKeyId":   {},
	"SecurityToken":    {},
	"ContentType":      {},
}

var rdsIntKeys = map[string]struct{}{
	"AllocatedStorage":          {},
	"MaxAllocatedStorage":       {},
	"Port":                      {},
	"MaxRecords":                {},
	"BackupRetentionPeriod":     {},
	"MonitoringInterval":        {},
	"IdleClientTimeout":         {},
	"MaxConnectionsPercent":     {},
	"MaxIdleConnectionsPercent": {},
	"ConnectionBorrowTimeout":   {},
}

var rdsBoolKeys = map[string]struct{}{
	"StorageEncrypted":           {},
	"PubliclyAccessible":         {},
	"SkipFinalSnapshot":          {},
	"RequireTLS":                 {},
	"DebugLogging":               {},
	"CopyTagsToSnapshot":         {},
	"AutoMinorVersionUpgrade":    {},
	"AllowMajorVersionUpgrade":   {},
	"DeletionProtection":         {},
	"PerformanceInsightsEnabled": {},
	"ApplyImmediately":           {},
}

type bufferResponse struct {
	code   int
	header http.Header
	body   bytes.Buffer
}

func (b *bufferResponse) Header() http.Header {
	if b.header == nil {
		b.header = make(http.Header)
	}
	return b.header
}

func (b *bufferResponse) Write(p []byte) (int, error) {
	if b.code == 0 {
		b.code = http.StatusOK
	}
	return b.body.Write(p)
}

func (b *bufferResponse) WriteHeader(status int) {
	b.code = status
}

func (h *AWSQueryHandler) serveRDSQuery(w http.ResponseWriter, op contracts.QueryOperation, values url.Values) {
	body, err := rdsQueryValuesToJSON(values)
	if err != nil {
		queryresp.WriteRDSError(w, http.StatusBadRequest, "InvalidParameterValue", "Malformed request body")
		return
	}
	rec := &bufferResponse{header: make(http.Header)}
	jsonOp := contracts.Operation{
		Name:           op.Name,
		EndpointPrefix: "rds",
		Protocol:       contracts.JSONProtocol11,
	}
	h.RDS.ServeOperation(rec, jsonOp, body)
	code := rec.code
	if code == 0 {
		code = http.StatusOK
	}
	if code >= 400 {
		shape, message := parseRDSJSONError(rec.body.Bytes())
		queryresp.WriteRDSError(w, code, shape, message)
		return
	}
	var payload map[string]any
	raw := bytes.TrimSpace(rec.body.Bytes())
	if len(raw) > 0 && raw[0] == '{' {
		if err := json.Unmarshal(raw, &payload); err != nil {
			queryresp.WriteRDSError(w, http.StatusInternalServerError, "InternalFailure", "failed to encode RDS result")
			return
		}
	}
	queryresp.WriteRDSResult(w, op.Name, payload)
}

func parseRDSJSONError(body []byte) (code, message string) {
	var parsed struct {
		Type    string `json:"__type"`
		Message string `json:"message"`
	}
	_ = json.Unmarshal(body, &parsed)
	code = parsed.Type
	if i := strings.LastIndex(code, "#"); i >= 0 {
		code = code[i+1:]
	}
	code = strings.TrimSuffix(code, "Fault")
	code = strings.TrimSuffix(code, "Exception")
	if code == "" {
		code = "InvalidParameterValue"
	}
	message = parsed.Message
	if message == "" {
		message = string(bytes.TrimSpace(body))
	}
	return code, message
}

func rdsQueryValuesToJSON(values url.Values) ([]byte, error) {
	root := map[string]any{}
	for key, vals := range values {
		if _, skip := rdsQuerySkipKeys[key]; skip {
			continue
		}
		if len(vals) == 0 {
			continue
		}
		putQueryPath(root, strings.Split(key, "."), vals[0])
	}
	for k, child := range root {
		root[k] = unwrapRDSQueryLists(child)
	}
	return json.Marshal(root)
}

var rdsKeepWrapperKeys = map[string]struct{}{
	"EnableLogTypes":  {},
	"DisableLogTypes": {},
}

// unwrapRDSQueryLists flattens AWS Query list wrappers (Array("ItemName"))
// such as SubnetIds.SubnetIdentifier.N and Parameters.Parameter.N into JSON arrays.
func unwrapRDSQueryLists(v any) any {
	switch t := v.(type) {
	case map[string]any:
		if len(t) == 1 {
			var onlyKey string
			var onlyChild any
			for k, child := range t {
				onlyKey = k
				onlyChild = child
			}
			if _, keep := rdsKeepWrapperKeys[onlyKey]; !keep {
				if arr, ok := onlyChild.([]any); ok {
					for i, el := range arr {
						arr[i] = unwrapRDSQueryLists(el)
					}
					return arr
				}
			}
		}
		for k, child := range t {
			t[k] = unwrapRDSQueryLists(child)
		}
		return t
	case []any:
		for i, el := range t {
			t[i] = unwrapRDSQueryLists(el)
		}
		return t
	default:
		return v
	}
}

func putQueryPath(m map[string]any, parts []string, value string) {
	if len(parts) == 0 {
		return
	}
	if parts[0] == "member" {
		putQueryPath(m, parts[1:], value)
		return
	}
	key := parts[0]
	rest := parts[1:]
	if len(rest) == 0 {
		m[key] = coerceRDSQueryValue(key, value)
		return
	}
	if rest[0] == "member" {
		rest = rest[1:]
	}
	if len(rest) == 0 {
		m[key] = coerceRDSQueryValue(key, value)
		return
	}
	if idx, ok := queryIndex(rest[0]); ok {
		arr, _ := m[key].([]any)
		for len(arr) < idx+1 {
			arr = append(arr, nil)
		}
		if len(rest) == 1 {
			arr[idx] = coerceRDSQueryValue(key, value)
			m[key] = arr
			return
		}
		child, _ := arr[idx].(map[string]any)
		if child == nil {
			child = map[string]any{}
			arr[idx] = child
		}
		m[key] = arr
		putQueryPath(child, rest[1:], value)
		return
	}
	child, _ := m[key].(map[string]any)
	if child == nil {
		child = map[string]any{}
		m[key] = child
	}
	putQueryPath(child, rest, value)
}

func queryIndex(part string) (int, bool) {
	if part == "" {
		return 0, false
	}
	n, err := strconv.Atoi(part)
	if err != nil || n < 1 {
		return 0, false
	}
	return n - 1, true
}

func coerceRDSQueryValue(key, value string) any {
	if _, ok := rdsBoolKeys[key]; ok {
		switch strings.ToLower(strings.TrimSpace(value)) {
		case "true", "1":
			return true
		case "false", "0", "":
			return false
		}
	}
	if _, ok := rdsIntKeys[key]; ok {
		if n, err := strconv.Atoi(strings.TrimSpace(value)); err == nil {
			return n
		}
	}
	return value
}
