package report

import (
	"time"

	verifydynamodb "github.com/simulith/simulith/runtime/internal/verify/dynamodb"
)

// DynamoDBMeta carries run metadata when converting a verify report.
type DynamoDBMeta struct {
	Region           string
	SimulithEndpoint string
	SkipAWS          bool
	Timestamp        time.Time
}

// FromDynamoDB maps an in-memory verify report to the serializable compatibility report.
func FromDynamoDB(r *verifydynamodb.Report, meta DynamoDBMeta) *CompatibilityReport {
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
		Service:          "dynamodb",
		Mode:             mode,
		Timestamp:        ts,
		Region:           meta.Region,
		SimulithEndpoint: meta.SimulithEndpoint,
		Summary:          BuildSummary(r.Passed, r.Failed, mode),
		Scenarios:        scenarios,
		CleanupFailed:    cleanup,
	}
}
