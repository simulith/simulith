package report

import "time"

const (
	// Version is the compatibility report JSON schema version.
	Version = 1

	// DefaultLastReportPath is the default path for --save-last and simulith report.
	DefaultLastReportPath = ".simulith/verify-last.json"

	// MaxDiffHTMLBytes limits diff text embedded in HTML reports.
	MaxDiffHTMLBytes = 2048
)

// Mode describes how verify was run.
type Mode string

const (
	ModeParity Mode = "parity"
	ModeSmoke  Mode = "smoke"
	// ModeReplay compares Simulith to recorded AWS fixtures (no live AWS calls).
	ModeReplay Mode = "replay"
)

// Summary holds aggregate pass/fail metrics for a verify run.
type Summary struct {
	Total                int      `json:"total"`
	Passed               int      `json:"passed"`
	Failed               int      `json:"failed"`
	CompatibilityPercent *float64 `json:"compatibilityPercent,omitempty"`
}

// ScenarioRecord is one scenario outcome in a compatibility report.
type ScenarioRecord struct {
	Name       string      `json:"name"`
	Passed     bool        `json:"passed"`
	Error      string      `json:"error,omitempty"`
	Diff       string      `json:"diff,omitempty"`
	DiffDetail *DiffDetail `json:"diffDetail,omitempty"`
}

// DiffDetail is the first JSON path where AWS and Simulith responses diverged.
type DiffDetail struct {
	Path     string `json:"path"`
	AWS      string `json:"aws"`
	Simulith string `json:"simulith"`
}

// Provenance records where a verify report came from. Fields are filled at
// marshal time from the build and the vendored SDK/models. No account id and
// no network call.
type Provenance struct {
	SimulithVersion string `json:"simulithVersion"`
	SimulithCommit  string `json:"simulithCommit"`
	AWSSDK          string `json:"awsSDK"`
	AWSServiceSDK   string `json:"awsServiceSDK,omitempty"`
	API             string `json:"api"`
	Models          string `json:"models,omitempty"`
	ModelsCommit    string `json:"modelsCommit,omitempty"`
}

// CompatibilityReport is the stable JSON schema for verify results.
type CompatibilityReport struct {
	Version          int              `json:"version"`
	Service          string           `json:"service"`
	Mode             Mode             `json:"mode"`
	Timestamp        time.Time        `json:"timestamp"`
	Region           string           `json:"region,omitempty"`
	SimulithEndpoint string           `json:"simulithEndpoint,omitempty"`
	Provenance       Provenance       `json:"provenance"`
	Summary          Summary          `json:"summary"`
	Scenarios        []ScenarioRecord `json:"scenarios"`
	CleanupFailed    []string         `json:"cleanupFailed,omitempty"`
}
