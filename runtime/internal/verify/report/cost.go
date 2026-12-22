package report

import (
	"time"

	verifycost "github.com/simulith/simulith/runtime/internal/verify/cost"
)

// CostMeta carries run metadata when converting a cost verify report.
type CostMeta struct {
	Region           string
	SimulithEndpoint string
	Timestamp        time.Time
}

// FromCost maps an in-memory cost verify report to the serializable compatibility report.
func FromCost(r *verifycost.Report, meta CostMeta) *CompatibilityReport {
	ts := meta.Timestamp
	if ts.IsZero() {
		ts = time.Now().UTC()
	}

	scenarios := make([]ScenarioRecord, 0, len(r.Results))
	for _, res := range r.Results {
		scenarios = append(scenarios, ScenarioRecord{
			Name:   res.Name,
			Passed: res.Passed,
			Error:  res.Error,
		})
	}

	return &CompatibilityReport{
		Version:          Version,
		Service:          "cost",
		Mode:             ModeSmoke,
		Timestamp:        ts,
		Region:           meta.Region,
		SimulithEndpoint: meta.SimulithEndpoint,
		Summary:          BuildSummary(r.Passed, r.Failed, ModeSmoke),
		Scenarios:        scenarios,
	}
}
