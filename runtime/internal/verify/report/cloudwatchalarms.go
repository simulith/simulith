package report

import (
	"time"

	verifycloudwatchalarms "github.com/simulith/simulith/runtime/internal/verify/cloudwatchalarms"
)

// CloudWatchAlarmsMeta carries run metadata when converting a CloudWatch Alarms verify report.
type CloudWatchAlarmsMeta struct {
	Region           string
	SimulithEndpoint string
	SkipAWS          bool
	Timestamp        time.Time
}

// FromCloudWatchAlarms maps an in-memory CloudWatch Alarms verify report to the serializable compatibility report.
func FromCloudWatchAlarms(r *verifycloudwatchalarms.Report, meta CloudWatchAlarmsMeta) *CompatibilityReport {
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
		Service:          "cloudwatch-alarms",
		Mode:             mode,
		Timestamp:        ts,
		Region:           meta.Region,
		SimulithEndpoint: meta.SimulithEndpoint,
		Summary:          BuildSummary(r.Passed, r.Failed, mode),
		Scenarios:        scenarios,
	}
}
