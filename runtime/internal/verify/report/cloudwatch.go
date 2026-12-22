package report

import (
	"time"

	verifycloudwatch "github.com/simulith/simulith/runtime/internal/verify/cloudwatch"
)

// CloudWatchMeta carries run metadata when converting a CloudWatch Logs verify report.
type CloudWatchMeta struct {
	Region           string
	SimulithEndpoint string
	SkipAWS          bool
	Timestamp        time.Time
}

// FromCloudWatch maps an in-memory CloudWatch Logs verify report to the serializable compatibility report.
func FromCloudWatch(r *verifycloudwatch.Report, meta CloudWatchMeta) *CompatibilityReport {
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

	cleanup := append([]string(nil), r.CleanupFailed...)

	return &CompatibilityReport{
		Version:          Version,
		Service:          "cloudwatch",
		Mode:             mode,
		Timestamp:        ts,
		Region:           meta.Region,
		SimulithEndpoint: meta.SimulithEndpoint,
		Summary:          BuildSummary(r.Passed, r.Failed, mode),
		Scenarios:        scenarios,
		CleanupFailed:    cleanup,
	}
}
