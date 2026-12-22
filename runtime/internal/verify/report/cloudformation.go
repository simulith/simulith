package report

import (
	"time"

	verifycloudformation "github.com/simulith/simulith/runtime/internal/verify/cloudformation"
)

// CloudFormationMeta carries run metadata when converting a CloudFormation verify report.
type CloudFormationMeta struct {
	Region           string
	SimulithEndpoint string
	SkipAWS          bool
	Timestamp        time.Time
}

// FromCloudFormation maps an in-memory CloudFormation verify report to the serializable compatibility report.
func FromCloudFormation(r *verifycloudformation.Report, meta CloudFormationMeta) *CompatibilityReport {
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
		Service:          "cloudformation",
		Mode:             mode,
		Timestamp:        ts,
		Region:           meta.Region,
		SimulithEndpoint: meta.SimulithEndpoint,
		Summary:          BuildSummary(r.Passed, r.Failed, mode),
		Scenarios:        scenarios,
	}
}
