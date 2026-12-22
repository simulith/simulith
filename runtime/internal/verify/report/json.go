package report

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

// Marshal encodes a compatibility report as indented JSON.
func Marshal(r *CompatibilityReport) ([]byte, error) {
	if r == nil {
		return nil, fmt.Errorf("nil report")
	}
	out := *r
	out.Provenance = ResolveProvenance(r.Service)
	return json.MarshalIndent(&out, "", "  ")
}

// WriteJSON writes a compatibility report to path, creating parent directories as needed.
func WriteJSON(path string, r *CompatibilityReport) error {
	data, err := Marshal(r)
	if err != nil {
		return fmt.Errorf("marshal report: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("create report directory: %w", err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		return fmt.Errorf("write report: %w", err)
	}
	return nil
}

// ReadJSON loads a compatibility report from path.
func ReadJSON(path string) (*CompatibilityReport, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read report: %w", err)
	}
	var r CompatibilityReport
	if err := json.Unmarshal(data, &r); err != nil {
		return nil, fmt.Errorf("parse report: %w", err)
	}
	return &r, nil
}
