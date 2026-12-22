package report

import (
	"time"

	verifyrds "github.com/simulith/simulith/runtime/internal/verify/rds"
)

// RDSMeta carries run metadata when converting an RDS verify report.
type RDSMeta struct {
	Region           string
	SimulithEndpoint string
	SkipAWS          bool
	Timestamp        time.Time
}

// FromRDS maps an in-memory RDS verify report to the serializable compatibility report.
func FromRDS(r *verifyrds.Report, meta RDSMeta) *CompatibilityReport {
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
		rec := ScenarioRecord{
			Name:       res.Name,
			Passed:     res.Passed,
			Error:      res.Error,
			Diff:       res.Diff,
			DiffDetail: DiffDetailFromCompare(res.FieldDiff),
		}
		if res.Skipped {
			rec.Passed = false
			if rec.Error == "" {
				rec.Error = "skipped"
			}
		}
		scenarios = append(scenarios, rec)
	}

	cleanup := append([]string(nil), r.CleanupFailed...)

	return &CompatibilityReport{
		Version:          Version,
		Service:          "rds",
		Mode:             mode,
		Timestamp:        ts,
		Region:           meta.Region,
		SimulithEndpoint: meta.SimulithEndpoint,
		Summary:          BuildSummary(r.Passed, r.Failed, mode),
		Scenarios:        scenarios,
		CleanupFailed:    cleanup,
	}
}
