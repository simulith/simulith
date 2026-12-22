package report

import (
	"bytes"
	"fmt"
	"html/template"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const htmlTemplate = `<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="utf-8">
<title>Simulith Compatibility Report — {{.Service}}</title>
<style>
body { font-family: system-ui, sans-serif; margin: 2rem; color: #1a1a1a; }
h1 { font-size: 1.5rem; margin-bottom: 0.25rem; }
.meta { color: #555; margin-bottom: 1.5rem; }
.summary { display: flex; gap: 1.5rem; flex-wrap: wrap; margin-bottom: 1.5rem; }
.card { border: 1px solid #ddd; border-radius: 6px; padding: 1rem 1.25rem; min-width: 8rem; }
.card .label { font-size: 0.75rem; text-transform: uppercase; color: #666; }
.card .value { font-size: 1.5rem; font-weight: 600; }
.pass { color: #0a7a2f; }
.fail { color: #b00020; }
.na { color: #666; }
table { border-collapse: collapse; width: 100%; }
th, td { border: 1px solid #ddd; padding: 0.5rem 0.75rem; text-align: left; vertical-align: top; }
th { background: #f5f5f5; }
.status-pass { color: #0a7a2f; font-weight: 600; }
.status-fail { color: #b00020; font-weight: 600; }
.diff { font-family: ui-monospace, monospace; font-size: 0.85rem; white-space: pre-wrap; background: #f9f9f9; padding: 0.5rem; max-height: 12rem; overflow: auto; }
.diff-table { width: 100%; margin-top: 0.5rem; font-size: 0.85rem; }
.diff-table th { width: 6rem; background: #fafafa; }
.diff-table td { font-family: ui-monospace, monospace; word-break: break-all; }
.warn { background: #fff8e1; border: 1px solid #ffe082; padding: 0.75rem 1rem; border-radius: 4px; margin-bottom: 1rem; }
</style>
</head>
<body>
<h1>Simulith Compatibility Report</h1>
<p class="meta">
  Service: <strong>{{.Service}}</strong> · Mode: <strong>{{.Mode}}</strong> ·
  {{formatTime .Timestamp}} · Region: {{.Region}}
  {{if .SimulithEndpoint}} · Endpoint: {{.SimulithEndpoint}}{{end}}
</p>
<div class="summary">
  <div class="card"><div class="label">Total</div><div class="value">{{.Summary.Total}}</div></div>
  <div class="card"><div class="label">Passed</div><div class="value pass">{{.Summary.Passed}}</div></div>
  <div class="card"><div class="label">Failed</div><div class="value {{if gt .Summary.Failed 0}}fail{{end}}">{{.Summary.Failed}}</div></div>
  <div class="card"><div class="label">Compatibility</div><div class="value {{compatibilityClass .Summary.CompatibilityPercent}}">{{formatPercent .Summary.CompatibilityPercent .Mode}}</div></div>
</div>
{{if .CleanupFailed}}
<div class="warn"><strong>AWS cleanup failed</strong> for: {{join .CleanupFailed ", "}}</div>
{{end}}
<table>
<thead><tr><th>Scenario</th><th>Status</th><th>Details</th></tr></thead>
<tbody>
{{range .Scenarios}}
<tr>
  <td>{{.Name}}</td>
  <td class="{{if .Passed}}status-pass{{else}}status-fail{{end}}">{{if .Passed}}PASS{{else}}FAIL{{end}}</td>
  <td>
    {{if .Error}}<div>{{.Error}}</div>{{end}}
    {{if .DiffDetail}}
    <table class="diff-table">
      <tr><th>Path</th><td>{{.DiffDetail.Path}}</td></tr>
      <tr><th>AWS</th><td>{{truncateDiff .DiffDetail.AWS}}</td></tr>
      <tr><th>Simulith</th><td>{{truncateDiff .DiffDetail.Simulith}}</td></tr>
    </table>
    {{else if .Diff}}<div class="diff">{{truncateDiff .Diff}}</div>{{end}}
  </td>
</tr>
{{end}}
</tbody>
</table>
</body>
</html>
`

type htmlData struct {
	*CompatibilityReport
}

var reportTemplate = template.Must(template.New("report").Funcs(template.FuncMap{
	"formatTime": func(t time.Time) string {
		return t.UTC().Format(time.RFC3339)
	},
	"formatPercent": func(p *float64, mode Mode) string {
		if mode == ModeSmoke || p == nil {
			return "N/A"
		}
		return fmt.Sprintf("%.0f%%", *p)
	},
	"compatibilityClass": func(p *float64) string {
		if p == nil {
			return "na"
		}
		if *p >= 100 {
			return "pass"
		}
		return "fail"
	},
	"join": strings.Join,
	"truncateDiff": func(s string) string {
		if len(s) <= MaxDiffHTMLBytes {
			return s
		}
		return s[:MaxDiffHTMLBytes] + "\n… (truncated)"
	},
}).Parse(htmlTemplate))

// RenderHTML produces a human-readable HTML report from a compatibility report.
func RenderHTML(r *CompatibilityReport) ([]byte, error) {
	var buf bytes.Buffer
	if err := reportTemplate.Execute(&buf, htmlData{CompatibilityReport: r}); err != nil {
		return nil, fmt.Errorf("render html: %w", err)
	}
	return buf.Bytes(), nil
}

// WriteHTML writes an HTML report to path.
func WriteHTML(path string, r *CompatibilityReport) error {
	data, err := RenderHTML(r)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("create report directory: %w", err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		return fmt.Errorf("write html report: %w", err)
	}
	return nil
}

// SummaryLine returns a one-line text summary for stdout.
func SummaryLine(r *CompatibilityReport) string {
	var pct string
	if r.Mode == ModeSmoke || r.Summary.CompatibilityPercent == nil {
		pct = "N/A (smoke mode)"
	} else {
		pct = fmt.Sprintf("%.0f%%", *r.Summary.CompatibilityPercent)
	}
	return fmt.Sprintf("%s %s: %d/%d passed, compatibility %s",
		r.Service, r.Mode, r.Summary.Passed, r.Summary.Total, pct)
}
