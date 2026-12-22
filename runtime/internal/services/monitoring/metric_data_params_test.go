package monitoring

import (
	"net/url"
	"testing"
)

func TestParseGetMetricDataInput(t *testing.T) {
	t.Parallel()
	values := url.Values{
		"StartTime": {"1700000000"},
		"EndTime":   {"1700003600"},
		"MetricDataQueries.member.1.Id":                          {"q1"},
		"MetricDataQueries.member.1.MetricStat.Metric.Namespace":   {"AWS/EC2"},
		"MetricDataQueries.member.1.MetricStat.Metric.MetricName": {"CPUUtilization"},
		"MetricDataQueries.member.1.MetricStat.Period":             {"300"},
		"MetricDataQueries.member.1.MetricStat.Stat":               {"Average"},
	}
	startMs, endMs, queries, err := parseGetMetricDataInput(values)
	if err != nil {
		t.Fatalf("parseGetMetricDataInput: %v", err)
	}
	if startMs != 1700000000000 || endMs != 1700003600000 {
		t.Fatalf("unexpected time range: %d %d", startMs, endMs)
	}
	if len(queries) != 1 || queries[0].ID != "q1" || queries[0].Period != 300 {
		t.Fatalf("unexpected queries: %+v", queries)
	}
}
