package ssm

import (
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/simulith/simulith/runtime/internal/state"
)

const (
	defaultAccountID = "000000000000"
	serviceNS        = "com.amazonaws.ssm"
	paramTierStandard = "Standard"

	paramTypeString       = "String"
	paramTypeStringList  = "StringList"
	paramTypeSecureString = "SecureString"
)

var parameterNamePattern = regexp.MustCompile(`^/[a-zA-Z0-9_.\-/]+$`)

// ValidateParameterName checks SSM parameter naming rules (MVP subset).
func ValidateParameterName(name string) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return fmt.Errorf("Name is required")
	}
	if !strings.HasPrefix(name, "/") {
		return fmt.Errorf("Parameter name must begin with a forward slash")
	}
	if strings.Contains(name, " ") {
		return fmt.Errorf("Parameter name must not contain spaces")
	}
	if !parameterNamePattern.MatchString(name) {
		return fmt.Errorf("Parameter name contains invalid characters")
	}
	trimmed := strings.TrimPrefix(name, "/")
	first := trimmed
	if i := strings.Index(trimmed, "/"); i >= 0 {
		first = trimmed[:i]
	}
	if strings.EqualFold(first, "aws") || strings.EqualFold(first, "ssm") {
		return fmt.Errorf("Parameter name must not use reserved prefix aws or ssm")
	}
	return nil
}

// ValidateParameterType checks supported parameter types for MVP.
func ValidateParameterType(typ string) error {
	typ = strings.TrimSpace(typ)
	switch typ {
	case paramTypeString, paramTypeStringList, paramTypeSecureString:
		return nil
	default:
		return fmt.Errorf("Type must be String, StringList, or SecureString")
	}
}

// BuildParameterARN returns the standard SSM parameter ARN.
func BuildParameterARN(region, accountID, name string) string {
	if accountID == "" {
		accountID = defaultAccountID
	}
	if region == "" {
		region = "us-east-1"
	}
	path := strings.TrimPrefix(name, "/")
	return fmt.Sprintf("arn:aws:ssm:%s:%s:parameter/%s", region, accountID, path)
}

// APITag is a key/value tag in JSON responses.
type APITag struct {
	Key   string `json:"Key"`
	Value string `json:"Value"`
}

// APIParameter is the Parameter object in GetParameter responses.
type APIParameter struct {
	Name             string  `json:"Name"`
	Type             string  `json:"Type"`
	Value            string  `json:"Value"`
	Version          int64   `json:"Version"`
	LastModifiedDate float64 `json:"LastModifiedDate"`
	ARN              string  `json:"ARN"`
	Tier             string  `json:"Tier"`
	DataType         string  `json:"DataType,omitempty"`
}

// ParameterTier returns the AWS tier label for Terraform/provider refresh.
func ParameterTier(p *state.StoredParameter) string {
	if p == nil || p.Tier == "" {
		return paramTierStandard
	}
	return NormalizeParameterTier(p.Tier)
}

// ParameterDataType returns the AWS data type label (default text for String/StringList).
func ParameterDataType(p *state.StoredParameter) string {
	if p.DataType != "" {
		return p.DataType
	}
	switch p.Type {
	case paramTypeString, paramTypeStringList:
		return "text"
	default:
		return ""
	}
}

// StoredParameterToAPI maps a store row to an API Parameter object.
func StoredParameterToAPI(p *state.StoredParameter, region, accountID string, withDecryption bool) APIParameter {
	out := APIParameter{
		Name:             p.Name,
		Type:             p.Type,
		Value:            ParameterAPIValue(p, withDecryption),
		Version:          int64(p.Version),
		LastModifiedDate: lastModifiedToEpoch(p.LastModified),
		ARN:              BuildParameterARN(region, accountID, p.Name),
		Tier:             ParameterTier(p),
	}
	if dt := ParameterDataType(p); dt != "" {
		out.DataType = dt
	}
	return out
}

func lastModifiedToEpoch(lastMod string) float64 {
	if lastMod == "" {
		return 0
	}
	layouts := []string{
		time.RFC3339,
		"2006-01-02 15:04:05",
		"2006-01-02T15:04:05Z",
	}
	for _, layout := range layouts {
		if t, err := time.Parse(layout, lastMod); err == nil {
			return float64(t.Unix())
		}
	}
	return 0
}

// TagsJSONFromAPI converts PutParameter tags to stored JSON.
func TagsJSONFromAPI(tags []APITag) ([]byte, error) {
	if len(tags) == 0 {
		return nil, nil
	}
	m := make(map[string]string, len(tags))
	for _, t := range tags {
		if t.Key == "" {
			continue
		}
		m[t.Key] = t.Value
	}
	if len(m) == 0 {
		return nil, nil
	}
	return json.Marshal(m)
}

func tagMapFromJSON(raw []byte) map[string]string {
	if len(raw) == 0 {
		return map[string]string{}
	}
	var m map[string]string
	if err := json.Unmarshal(raw, &m); err != nil || m == nil {
		return map[string]string{}
	}
	return m
}

func mergeTagsIntoJSON(existing []byte, tags []APITag) ([]byte, error) {
	m := tagMapFromJSON(existing)
	for _, t := range tags {
		if strings.TrimSpace(t.Key) == "" {
			continue
		}
		m[t.Key] = t.Value
	}
	if len(m) == 0 {
		return nil, nil
	}
	return json.Marshal(m)
}

func removeTagKeysFromJSON(existing []byte, keys []string) ([]byte, error) {
	m := tagMapFromJSON(existing)
	for _, k := range keys {
		k = strings.TrimSpace(k)
		if k == "" {
			continue
		}
		delete(m, k)
	}
	if len(m) == 0 {
		return nil, nil
	}
	return json.Marshal(m)
}

func apiTagsFromJSON(raw []byte) []APITag {
	m := tagMapFromJSON(raw)
	if len(m) == 0 {
		return []APITag{}
	}
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := make([]APITag, 0, len(keys))
	for _, k := range keys {
		out = append(out, APITag{Key: k, Value: m[k]})
	}
	return out
}
