package report

// CompatibilityPercent returns passed/total×100 for parity runs, or nil for smoke or empty totals.
func CompatibilityPercent(passed, total int, mode Mode) *float64 {
	if mode == ModeSmoke || total == 0 {
		return nil
	}
	pct := float64(passed) / float64(total) * 100
	return &pct
}

// BuildSummary constructs summary metrics from pass/fail counts and run mode.
func BuildSummary(passed, failed int, mode Mode) Summary {
	total := passed + failed
	return Summary{
		Total:                total,
		Passed:               passed,
		Failed:               failed,
		CompatibilityPercent: CompatibilityPercent(passed, total, mode),
	}
}
