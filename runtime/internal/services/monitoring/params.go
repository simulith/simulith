package monitoring

import (
	"encoding/json"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/simulith/simulith/runtime/internal/state"
)

func parseMetricData(values url.Values) ([]state.StoredCloudWatchMetricDatapoint, error) {
	namespace := strings.TrimSpace(values.Get("Namespace"))
	if namespace == "" {
		return nil, errValidation("Namespace is required")
	}
	now := time.Now().UTC().UnixMilli()
	var out []state.StoredCloudWatchMetricDatapoint
	for i := 1; i <= 1000; i++ {
		base := "MetricData.member." + strconv.Itoa(i)
		name := strings.TrimSpace(values.Get(base + ".MetricName"))
		if name == "" {
			break
		}
		dims, err := parseDimensions(values, base+".Dimensions")
		if err != nil {
			return nil, err
		}
		dimJSON, err := state.CanonicalDimensionsJSON(dims)
		if err != nil {
			return nil, err
		}
		valStr := strings.TrimSpace(values.Get(base + ".Value"))
		if valStr == "" {
			return nil, errValidation("MetricData member Value is required")
		}
		val, err := strconv.ParseFloat(valStr, 64)
		if err != nil {
			return nil, errValidation("invalid metric Value")
		}
		ts := now
		if raw := strings.TrimSpace(values.Get(base + ".Timestamp")); raw != "" {
			if parsed, err := strconv.ParseInt(raw, 10, 64); err == nil {
				ts = parsed
			}
		}
		unit := strings.TrimSpace(values.Get(base + ".Unit"))
		if unit == "" {
			unit = "None"
		}
		out = append(out, state.StoredCloudWatchMetricDatapoint{
			Namespace:      namespace,
			MetricName:     name,
			DimensionsJSON: dimJSON,
			TimestampMs:    ts,
			Value:          val,
			Unit:           unit,
		})
	}
	if len(out) == 0 {
		return nil, errValidation("MetricData must not be empty")
	}
	return out, nil
}

func parseDimensions(values url.Values, prefix string) ([]state.StoredCloudWatchMetricDimension, error) {
	var out []state.StoredCloudWatchMetricDimension
	for i := 1; i <= 100; i++ {
		base := prefix + ".member." + strconv.Itoa(i)
		name := strings.TrimSpace(values.Get(base + ".Name"))
		if name == "" {
			break
		}
		value := strings.TrimSpace(values.Get(base + ".Value"))
		out = append(out, state.StoredCloudWatchMetricDimension{Name: name, Value: value})
	}
	return out, nil
}

func parseListMetricsFilters(values url.Values) (namespace, metricName string, dimensions []state.StoredCloudWatchMetricDimension, err error) {
	namespace = strings.TrimSpace(values.Get("Namespace"))
	metricName = strings.TrimSpace(values.Get("MetricName"))
	dimensions, err = parseDimensions(values, "Dimensions")
	return namespace, metricName, dimensions, err
}

func parseGetMetricStatisticsInput(values url.Values) (namespace, metricName, dimensionsJSON string, startMs, endMs int64, periodSec int, statistics []string, err error) {
	namespace = strings.TrimSpace(values.Get("Namespace"))
	metricName = strings.TrimSpace(values.Get("MetricName"))
	if namespace == "" || metricName == "" {
		return "", "", "", 0, 0, 0, nil, errValidation("Namespace and MetricName are required")
	}
	dims, err := parseDimensions(values, "Dimensions")
	if err != nil {
		return "", "", "", 0, 0, 0, nil, err
	}
	dimensionsJSON, err = state.CanonicalDimensionsJSON(dims)
	if err != nil {
		return "", "", "", 0, 0, 0, nil, err
	}
	startMs, err = parseQueryTime(values.Get("StartTime"))
	if err != nil {
		return "", "", "", 0, 0, 0, nil, err
	}
	endMs, err = parseQueryTime(values.Get("EndTime"))
	if err != nil {
		return "", "", "", 0, 0, 0, nil, err
	}
	if raw := strings.TrimSpace(values.Get("Period")); raw != "" {
		periodSec, err = strconv.Atoi(raw)
		if err != nil || periodSec <= 0 {
			return "", "", "", 0, 0, 0, nil, errValidation("Period must be a positive integer")
		}
	} else {
		periodSec = 60
	}
	statistics = memberValues(values, "Statistics")
	return namespace, metricName, dimensionsJSON, startMs, endMs, periodSec, statistics, nil
}

func parseQueryTime(raw string) (int64, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return 0, nil
	}
	if n, err := strconv.ParseInt(raw, 10, 64); err == nil {
		if n < 1_000_000_000_000 {
			return n * 1000, nil
		}
		return n, nil
	}
	t, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		return 0, errValidation("invalid time value")
	}
	return t.UTC().UnixMilli(), nil
}

func memberValues(values url.Values, prefix string) []string {
	var out []string
	for i := 1; i <= 20; i++ {
		v := strings.TrimSpace(values.Get(prefix + ".member." + strconv.Itoa(i)))
		if v == "" {
			break
		}
		out = append(out, v)
	}
	return out
}

func dimensionsFromJSON(raw string) []state.StoredCloudWatchMetricDimension {
	type dim struct {
		Name  string `json:"Name"`
		Value string `json:"Value"`
	}
	var parsed []dim
	if err := json.Unmarshal([]byte(raw), &parsed); err != nil {
		return nil
	}
	out := make([]state.StoredCloudWatchMetricDimension, 0, len(parsed))
	for _, d := range parsed {
		out = append(out, state.StoredCloudWatchMetricDimension{Name: d.Name, Value: d.Value})
	}
	return out
}

type validationError struct{ msg string }

func (e *validationError) Error() string { return e.msg }

func errValidation(msg string) error { return &validationError{msg: msg} }
