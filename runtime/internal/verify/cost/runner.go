package cost

import (
	"context"
	"fmt"
	"strings"
	"time"
)

// Options configures a Simulith-only cost verify run.
type Options struct {
	Region           string
	SimulithEndpoint string
	Filter           string
}

// ScenarioResult is the outcome of one scenario.
type ScenarioResult struct {
	Name   string
	Passed bool
	Error  string
}

// Report aggregates scenario results.
type Report struct {
	Results []ScenarioResult
	Passed  int
	Failed  int
}

// FailedAny returns true when any scenario did not pass.
func (r *Report) FailedAny() bool {
	return r.Failed > 0
}

// Run executes cost estimate scenarios (Simulith-only).
func Run(ctx context.Context, opts Options) (*Report, error) {
	env, err := newEnv(ctx, opts.Region, opts.SimulithEndpoint)
	if err != nil {
		return nil, err
	}
	filter := strings.TrimSpace(opts.Filter)
	var report Report
	for _, sc := range filteredScenarios(filter) {
		if filter != "" && !strings.HasPrefix(sc.name, filter) {
			continue
		}
		res := ScenarioResult{Name: sc.name}
		if err := sc.run(env); err != nil {
			res.Error = err.Error()
			report.Failed++
		} else {
			res.Passed = true
			report.Passed++
		}
		report.Results = append(report.Results, res)
	}
	if len(report.Results) == 0 {
		return nil, fmt.Errorf("no scenarios matched filter %q", filter)
	}
	return &report, nil
}

func filteredScenarios(prefix string) []scenario {
	if prefix == "" {
		return allScenarios
	}
	out := make([]scenario, 0)
	for _, sc := range allScenarios {
		if strings.HasPrefix(sc.name, prefix) {
			out = append(out, sc)
		}
	}
	return out
}

// DefaultSimulithEndpoint is the local runtime URL.
const DefaultSimulithEndpoint = "http://127.0.0.1:4566"

// DefaultTimeout for verify cost.
const DefaultTimeout = 5 * time.Minute
