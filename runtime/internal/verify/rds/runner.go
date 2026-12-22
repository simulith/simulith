package rds

import (
	"context"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	awsrds "github.com/aws/aws-sdk-go-v2/service/rds"
	"github.com/simulith/simulith/runtime/internal/verify/compare"
)

const defaultSimulithEndpoint = "http://127.0.0.1:4566"

// Options configures an RDS compatibility verify run.
type Options struct {
	Region           string
	SimulithEndpoint string
	SkipAWS          bool
	Filter           string
	SkipAWSCleanup       bool
	DisableStrictCleanup bool
	Output               io.Writer

	NewAWSClient      func(ctx context.Context, region string) (*awsrds.Client, error)
	NewSimulithClient func(ctx context.Context, region, endpoint string) (*simulithClient, error)
}

// ScenarioResult is the outcome of one compatibility scenario.
type ScenarioResult struct {
	Name      string
	Passed    bool
	Skipped   bool
	SkipAWS   bool
	Error     string
	Diff      string
	FieldDiff *compare.FieldDiff
}

// Report aggregates scenario results.
type Report struct {
	Results       []ScenarioResult
	Passed        int
	Failed        int
	Skipped       int
	CleanupFailed []string
}

// FailedAny returns true when any scenario did not pass.
func (r *Report) FailedAny() bool {
	return r.Failed > 0
}

// HasFailures returns true when scenarios failed or AWS cleanup did not complete.
func (r *Report) HasFailures() bool {
	return r.FailedAny() || len(r.CleanupFailed) > 0
}

// Run executes RDS compatibility scenarios.
func Run(ctx context.Context, opts Options) (*Report, error) {
	opts = opts.withDefaults()

	awsClient, err := opts.newAWSClient(ctx)
	if err != nil {
		return nil, err
	}
	simClient, err := opts.newSimulithClient(ctx)
	if err != nil {
		return nil, err
	}

	runID := time.Now().Unix()
	env := &env{
		ctx:            ctx,
		aws:            awsClient,
		sim:            simClient,
		skipAWS:        opts.SkipAWS,
		skipAWSCleanup: opts.SkipAWSCleanup,
		strictCleanup:  !opts.DisableStrictCleanup,
		namePrefix:     fmt.Sprintf("simulith-verify-%d", runID),
		output:         opts.Output,
	}

	scenarios := filteredScenarios(opts.Filter)
	report := &Report{Results: make([]ScenarioResult, 0, len(scenarios))}

	fmt.Fprintf(opts.Output, "Running %d RDS scenario(s)%s\n\n", len(scenarios), modeLabel(opts.SkipAWS))

	for _, sc := range scenarios {
		res := runScenario(env, sc)
		report.Results = append(report.Results, res)
		if res.Skipped {
			report.Skipped++
			fmt.Fprintf(opts.Output, "SKIP  %s\n", res.Name)
			if res.Error != "" {
				fmt.Fprintf(opts.Output, "  %s\n", res.Error)
			}
			continue
		}
		if res.Passed {
			report.Passed++
			fmt.Fprintf(opts.Output, "PASS  %s\n", res.Name)
		} else {
			report.Failed++
			fmt.Fprintf(opts.Output, "FAIL  %s\n", res.Name)
			if res.Error != "" {
				fmt.Fprintf(opts.Output, "  %s\n", res.Error)
			}
			if res.Diff != "" {
				fmt.Fprintf(opts.Output, "  diff:\n    %s\n", strings.ReplaceAll(res.Diff, "\n", "\n    "))
			}
		}
	}

	fmt.Fprintf(opts.Output, "\n%d passed, %d failed", report.Passed, report.Failed)
	if report.Skipped > 0 {
		fmt.Fprintf(opts.Output, ", %d skipped", report.Skipped)
	}
	fmt.Fprintln(opts.Output)

	env.cleanupRemainingAWS()
	report.CleanupFailed = append(report.CleanupFailed, env.cleanupFailed...)
	if len(report.CleanupFailed) > 0 {
		fmt.Fprintf(opts.Output, "%d AWS parameter group(s) could not be deleted: %s\n",
			len(report.CleanupFailed), strings.Join(report.CleanupFailed, ", "))
	}
	return report, nil
}

func (o Options) withDefaults() Options {
	if o.Region == "" {
		o.Region = "us-east-1"
	}
	if o.SimulithEndpoint == "" {
		o.SimulithEndpoint = defaultSimulithEndpoint
	}
	if o.Output == nil {
		o.Output = os.Stdout
	}
	if o.NewAWSClient == nil {
		o.NewAWSClient = NewAWSClient
	}
	if o.NewSimulithClient == nil {
		o.NewSimulithClient = NewSimulithClient
	}
	return o
}

func (o Options) newAWSClient(ctx context.Context) (*awsrds.Client, error) {
	if o.SkipAWS {
		return nil, nil
	}
	return o.NewAWSClient(ctx, o.Region)
}

func (o Options) newSimulithClient(ctx context.Context) (*simulithClient, error) {
	return o.NewSimulithClient(ctx, o.Region, o.SimulithEndpoint)
}

func modeLabel(skipAWS bool) string {
	if skipAWS {
		return " (simulith-only)"
	}
	return ""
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

type env struct {
	ctx            context.Context
	aws            *awsrds.Client
	sim            *simulithClient
	skipAWS        bool
	skipAWSCleanup bool
	strictCleanup  bool
	namePrefix     string
	output         io.Writer
	awsParamGroups []string
	cleanupFailed  []string
}

func (env *env) resourceName(suffix string) string {
	return normalizeResourceName(fmt.Sprintf("%s-%s", env.namePrefix, suffix))
}

func (env *env) registerAWSParameterGroup(name string) {
	if env.skipAWS || env.skipAWSCleanup || name == "" {
		return
	}
	for _, existing := range env.awsParamGroups {
		if existing == name {
			return
		}
	}
	env.awsParamGroups = append(env.awsParamGroups, name)
}

func (env *env) untrackAWSParameterGroup(name string) {
	out := env.awsParamGroups[:0]
	for _, existing := range env.awsParamGroups {
		if existing != name {
			out = append(out, existing)
		}
	}
	env.awsParamGroups = out
}

func (env *env) cleanupRemainingAWS() {
	if env.skipAWS || env.aws == nil || len(env.awsParamGroups) == 0 {
		return
	}
	fmt.Fprintf(env.output, "\nCleaning up %d remaining AWS parameter group(s)...\n", len(env.awsParamGroups))
	for _, name := range append([]string(nil), env.awsParamGroups...) {
		env.cleanupAWSParameterGroup(name)
	}
}

func runScenario(env *env, sc scenario) ScenarioResult {
	res := ScenarioResult{Name: sc.name, SkipAWS: env.skipAWS}
	if err := sc.run(env); err != nil {
		if _, ok := err.(*skipError); ok {
			res.Skipped = true
			res.Error = err.Error()
			return res
		}
		res.Error = err.Error()
		if diffErr, ok := err.(*diffError); ok {
			res.Diff = diffErr.diff
			res.FieldDiff = diffErr.detail
		}
		return res
	}
	res.Passed = true
	return res
}

type diffError struct {
	diff   string
	detail *compare.FieldDiff
}

func (e *diffError) Error() string {
	return "response mismatch between AWS and Simulith"
}

func newDiffError(diff string, detail *compare.FieldDiff) error {
	return &diffError{diff: diff, detail: detail}
}

type skipError struct{ reason string }

func (e *skipError) Error() string { return e.reason }

func newSkipError(reason string) error { return &skipError{reason: reason} }

// AllScenarios returns scenario names (used in tests to validate counts).
func AllScenarios() []string {
	names := make([]string, len(allScenarios))
	for i, sc := range allScenarios {
		names[i] = sc.name
	}
	return names
}
