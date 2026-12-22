package report

import (
	"time"

	verifyiam "github.com/simulith/simulith/runtime/internal/verify/iam"
)

// IAMMeta carries run metadata when converting an IAM verify report.
type IAMMeta struct {
	Region           string
	SimulithEndpoint string
	SkipAWS          bool
	Timestamp        time.Time
}

// FromIAM maps an in-memory IAM verify report to the serializable compatibility report.
func FromIAM(r *verifyiam.Report, meta IAMMeta) *CompatibilityReport {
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
		Service:          "iam",
		Mode:             mode,
		Timestamp:        ts,
		Region:           meta.Region,
		SimulithEndpoint: meta.SimulithEndpoint,
		Summary:          BuildSummary(r.Passed, r.Failed, mode),
		Scenarios:        scenarios,
		CleanupFailed:    append([]string(nil), r.CleanupFailed...),
	}
}
