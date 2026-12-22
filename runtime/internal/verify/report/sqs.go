package report

import (
	"time"

	verifysqs "github.com/simulith/simulith/runtime/internal/verify/sqs"
)

// SQSMeta carries run metadata when converting an SQS verify report.
type SQSMeta struct {
	Region           string
	SimulithEndpoint string
	SkipAWS          bool
	Replay           bool
	Timestamp        time.Time
}

// FromSQS maps an in-memory SQS verify report to the serializable compatibility report.
func FromSQS(r *verifysqs.Report, meta SQSMeta) *CompatibilityReport {
	mode := ModeParity
	switch {
	case meta.Replay:
		mode = ModeReplay
	case meta.SkipAWS:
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
		Service:          "sqs",
		Mode:             mode,
		Timestamp:        ts,
		Region:           meta.Region,
		SimulithEndpoint: meta.SimulithEndpoint,
		Summary:          BuildSummary(r.Passed, r.Failed, mode),
		Scenarios:        scenarios,
		CleanupFailed:    cleanup,
	}
}
