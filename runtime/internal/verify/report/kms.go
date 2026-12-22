package report

import (
	"time"

	verifykms "github.com/simulith/simulith/runtime/internal/verify/kms"
)

// KMSMeta carries run metadata when converting a KMS verify report.
type KMSMeta struct {
	Region           string
	SimulithEndpoint string
	SkipAWS          bool
	Timestamp        time.Time
}

// FromKMS maps an in-memory KMS verify report to the serializable compatibility report.
func FromKMS(r *verifykms.Report, meta KMSMeta) *CompatibilityReport {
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
		Service:          "kms",
		Mode:             mode,
		Region:           meta.Region,
		SimulithEndpoint: meta.SimulithEndpoint,
		Summary:          BuildSummary(r.Passed, r.Failed, mode),
		Scenarios:        scenarios,
		CleanupFailed:    append([]string(nil), r.CleanupFailed...),
	}
}
