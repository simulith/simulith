package report

import (
	"time"

	verifycloudfront "github.com/simulith/simulith/runtime/internal/verify/cloudfront"
)

// CloudFrontMeta carries run metadata when converting a CloudFront verify report.
type CloudFrontMeta struct {
	Region           string
	SimulithEndpoint string
	SkipAWS          bool
	Timestamp        time.Time
}

// FromCloudFront maps an in-memory CloudFront verify report to the serializable compatibility report.
func FromCloudFront(r *verifycloudfront.Report, meta CloudFrontMeta) *CompatibilityReport {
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
		Service:          "cloudfront",
		Mode:             mode,
		Region:           meta.Region,
		SimulithEndpoint: meta.SimulithEndpoint,
		Summary:          BuildSummary(r.Passed, r.Failed, mode),
		Scenarios:        scenarios,
		CleanupFailed:    append([]string(nil), r.CleanupFailed...),
	}
}
