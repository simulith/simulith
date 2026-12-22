package monitoring

import (
	"net/url"
	"strconv"
	"strings"

	"github.com/simulith/simulith/runtime/internal/state"
)

type metricDataQuery struct {
	ID             string
	Namespace      string
	MetricName     string
	DimensionsJSON string
	Period         int
	Stat           string
}

func parseGetMetricDataInput(values url.Values) (startMs, endMs int64, queries []metricDataQuery, err error) {
	startMs, err = parseQueryTime(values.Get("StartTime"))
	if err != nil {
		return 0, 0, nil, err
	}
	endMs, err = parseQueryTime(values.Get("EndTime"))
	if err != nil {
		return 0, 0, nil, err
	}
	if startMs <= 0 || endMs <= 0 || endMs <= startMs {
		return 0, 0, nil, errValidation("StartTime and EndTime are required")
	}

	for i := 1; i <= 100; i++ {
		base := "MetricDataQueries.member." + strconv.Itoa(i)
		id := strings.TrimSpace(values.Get(base + ".Id"))
		if id == "" {
			break
		}
		metricBase := base + ".MetricStat.Metric"
		namespace := strings.TrimSpace(values.Get(metricBase + ".Namespace"))
		metricName := strings.TrimSpace(values.Get(metricBase + ".MetricName"))
		if namespace == "" || metricName == "" {
			return 0, 0, nil, errValidation("MetricStat.Metric Namespace and MetricName are required")
		}
		dims, err := parseDimensions(values, metricBase+".Dimensions")
		if err != nil {
			return 0, 0, nil, err
		}
		dimJSON, err := state.CanonicalDimensionsJSON(dims)
		if err != nil {
			return 0, 0, nil, err
		}
		stat := strings.TrimSpace(values.Get(base + ".MetricStat.Stat"))
		if stat == "" {
			return 0, 0, nil, errValidation("MetricStat.Stat is required")
		}
		period := 60
		if raw := strings.TrimSpace(values.Get(base + ".MetricStat.Period")); raw != "" {
			period, err = strconv.Atoi(raw)
			if err != nil || period <= 0 {
				return 0, 0, nil, errValidation("MetricStat.Period must be a positive integer")
			}
		}
		queries = append(queries, metricDataQuery{
			ID:             id,
			Namespace:      namespace,
			MetricName:     metricName,
			DimensionsJSON: dimJSON,
			Period:         period,
			Stat:           stat,
		})
	}
	if len(queries) == 0 {
		return 0, 0, nil, errValidation("MetricDataQueries must not be empty")
	}
	return startMs, endMs, queries, nil
}

func metricStatValue(dp map[string]any, stat string) (float64, bool) {
	key := strings.TrimSpace(stat)
	if key == "" {
		key = "Average"
	}
	v, ok := dp[key].(float64)
	return v, ok
}
