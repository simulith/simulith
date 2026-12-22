package report

import (
	"time"

	verifyvpc "github.com/simulith/simulith/runtime/internal/verify/vpc"
)

// VPCMeta carries run metadata when converting a VPC verify report.
type VPCMeta struct {
	Region           string
	SimulithEndpoint string
	SkipAWS          bool
	Timestamp        time.Time
}

// FromVPC maps an in-memory VPC verify report to the serializable compatibility report.
func FromVPC(r *verifyvpc.Report, meta VPCMeta) *CompatibilityReport {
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
		Service:          "vpc",
		Mode:             mode,
		Timestamp:        ts,
		Region:           meta.Region,
		SimulithEndpoint: meta.SimulithEndpoint,
		Summary:          BuildSummary(r.Passed, r.Failed, mode),
		Scenarios:        scenarios,
		CleanupFailed:    cleanup,
	}
}
