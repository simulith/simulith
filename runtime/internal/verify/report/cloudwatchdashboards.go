package report

import (
	"time"

	verifycloudwatchdashboards "github.com/simulith/simulith/runtime/internal/verify/cloudwatchdashboards"
)

// CloudWatchDashboardsMeta carries run metadata when converting a dashboards verify report.
type CloudWatchDashboardsMeta struct {
	Region           string
	SimulithEndpoint string
	SkipAWS          bool
	Timestamp        time.Time
}

// FromCloudWatchDashboards maps an in-memory dashboards verify report to the serializable compatibility report.
func FromCloudWatchDashboards(r *verifycloudwatchdashboards.Report, meta CloudWatchDashboardsMeta) *CompatibilityReport {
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
		Service:          "cloudwatch-dashboards",
		Mode:             mode,
		Timestamp:        ts,
		Region:           meta.Region,
		SimulithEndpoint: meta.SimulithEndpoint,
		Summary:          BuildSummary(r.Passed, r.Failed, mode),
		Scenarios:        scenarios,
	}
}
