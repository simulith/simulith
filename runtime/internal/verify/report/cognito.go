package report

import (
	"time"

	verifycognito "github.com/simulith/simulith/runtime/internal/verify/cognito"
)

// CognitoMeta carries run metadata when converting a Cognito verify report.
type CognitoMeta struct {
	Region           string
	SimulithEndpoint string
	SkipAWS          bool
	Timestamp        time.Time
}

// FromCognito maps an in-memory Cognito verify report to the serializable compatibility report.
func FromCognito(r *verifycognito.Report, meta CognitoMeta) *CompatibilityReport {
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
		Service:          "cognito",
		Mode:             mode,
		Timestamp:        ts,
		Region:           meta.Region,
		SimulithEndpoint: meta.SimulithEndpoint,
		Summary:          BuildSummary(r.Passed, r.Failed, mode),
		Scenarios:        scenarios,
		CleanupFailed:    cleanup,
	}
}
