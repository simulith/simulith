package report

import (
	"time"

	verifycloudwatchmetrics "github.com/simulith/simulith/runtime/internal/verify/cloudwatchmetrics"
)

// CloudWatchMetricsMeta carries run metadata when converting a CloudWatch Metrics verify report.
type CloudWatchMetricsMeta struct {
	Region           string
	SimulithEndpoint string
	SkipAWS          bool
	Timestamp        time.Time
}

// FromCloudWatchMetrics maps an in-memory CloudWatch Metrics verify report to the serializable compatibility report.
func FromCloudWatchMetrics(r *verifycloudwatchmetrics.Report, meta CloudWatchMetricsMeta) *CompatibilityReport {
	mode := ModeParity
	if meta.SkipAWS {
		mode = ModeSmoke
	}
	ts := meta.Timestamp
	if ts.IsZero() {
		ts = time.Now().UTC()
	}

	scenarios := make([]ScenarioRecord, 0, len(r.Results))
	for _, res := range r.Results {
		scenarios = append(scenarios, ScenarioRecord{
			Name:       res.Name,
			Passed:     res.Passed,
			Error:      res.Error,
			Diff:       res.Diff,
			DiffDetail: DiffDetailFromCompare(res.FieldDiff),
		})
	}

	return &CompatibilityReport{
		Version:          Version,
		Service:          "cloudwatch-metrics",
		Mode:             mode,
		Timestamp:        ts,
		Region:           meta.Region,
		SimulithEndpoint: meta.SimulithEndpoint,
		Summary:          BuildSummary(r.Passed, r.Failed, mode),
		Scenarios:        scenarios,
	}
}
