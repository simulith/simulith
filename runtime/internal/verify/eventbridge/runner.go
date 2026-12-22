package eventbridge

import (
	"context"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	awsevents "github.com/aws/aws-sdk-go-v2/service/eventbridge"
	awslambda "github.com/aws/aws-sdk-go-v2/service/lambda"
	"github.com/simulith/simulith/runtime/internal/verify/compare"
)

const defaultSimulithEndpoint = "http://127.0.0.1:4566"

// Options configures an EventBridge compatibility verify run.
type Options struct {
	Region           string
	SimulithEndpoint string
	SkipAWS          bool
	Filter           string
	SkipAWSCleanup       bool
	DisableStrictCleanup bool
	Output               io.Writer

	NewAWSClient         func(ctx context.Context, region string) (*awsevents.Client, error)
	NewSimulithClient    func(ctx context.Context, region, endpoint string) (*awsevents.Client, error)
	NewSimulithLambdaClient func(ctx context.Context, region, endpoint string) (*awslambda.Client, error)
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

// Run executes EventBridge compatibility scenarios.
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
	simLambda, err := opts.NewSimulithLambdaClient(ctx, opts.Region, opts.SimulithEndpoint)
	if err != nil {
		return nil, err
	}

	runID := time.Now().Unix()
	env := &env{
		ctx:              ctx,
		aws:              awsClient,
		sim:              simClient,
		simLambda:        simLambda,
		skipAWS:          opts.SkipAWS,
		skipAWSCleanup:   opts.SkipAWSCleanup,
		strictCleanup:    !opts.DisableStrictCleanup,
		region:           opts.Region,
		simulithEndpoint: opts.SimulithEndpoint,
		namePrefix:       fmt.Sprintf("simulith-verify-%d", runID),
		output:           opts.Output,
	}

	scenarios := filteredScenarios(opts.Filter)
	report := &Report{Results: make([]ScenarioResult, 0, len(scenarios))}

	fmt.Fprintf(opts.Output, "Running %d EventBridge scenario(s)%s\n\n", len(scenarios), modeLabel(opts.SkipAWS))

	for _, sc := range scenarios {
		res := runScenario(env, sc)
		report.Results = append(report.Results, res)
		if res.Skipped {
			report.Skipped++
			fmt.Fprintf(opts.Output, "SKIP  %s\n", res.Name)
			if res.Error != "" {
				fmt.Fprintf(opts.Output, "  %s\n", res.Error)
			}
		} else if res.Passed {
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
		fmt.Fprintf(opts.Output, "%d AWS EventBridge resource(s) could not be deleted: %s\n",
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
	if o.NewSimulithLambdaClient == nil {
		o.NewSimulithLambdaClient = NewSimulithLambdaClient
	}
	return o
}

func (o Options) newAWSClient(ctx context.Context) (*awsevents.Client, error) {
	if o.SkipAWS {
		return nil, nil
	}
	return o.NewAWSClient(ctx, o.Region)
}

func (o Options) newSimulithClient(ctx context.Context) (*awsevents.Client, error) {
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
	aws            *awsevents.Client
	sim            *awsevents.Client
	simLambda      *awslambda.Client
	skipAWS        bool
	skipAWSCleanup bool
	strictCleanup  bool
	region             string
	simulithEndpoint   string
	namePrefix         string
	output         io.Writer
	awsRules       []string
	cleanupFailed  []string
}

func (env *env) ruleName(suffix string) string {
	return fmt.Sprintf("%s-%s", strings.ReplaceAll(env.namePrefix, ".", "-"), suffix)
}

func (env *env) functionName(suffix string) string {
	return fmt.Sprintf("%s-%s", strings.ReplaceAll(env.namePrefix, ".", "-"), suffix)
}

func (env *env) lambdaARN(name string) string {
	return fmt.Sprintf("arn:aws:lambda:%s:000000000000:function:%s", env.region, name)
}

func (env *env) roleARN() string {
	return "arn:aws:iam::000000000000:role/simulith-verify"
}

func (env *env) registerAWSRule(name string) {
	if env.skipAWS || env.skipAWSCleanup || name == "" {
		return
	}
	for _, existing := range env.awsRules {
		if existing == name {
			return
		}
	}
	env.awsRules = append(env.awsRules, name)
}

func (env *env) untrackAWSRule(name string) {
	out := env.awsRules[:0]
	for _, existing := range env.awsRules {
		if existing != name {
			out = append(out, existing)
		}
	}
	env.awsRules = out
}

func (env *env) cleanupRemainingAWS() {
	if env.skipAWS || env.aws == nil {
		return
	}
	for _, name := range append([]string(nil), env.awsRules...) {
		env.cleanupAWSRule(name)
	}
}

func runScenario(env *env, sc scenario) ScenarioResult {
	res := ScenarioResult{Name: sc.name, SkipAWS: env.skipAWS}
	if err := sc.run(env); err != nil {
		res.Error = err.Error()
		if _, ok := err.(*skipError); ok {
			res.Skipped = true
			return res
		}
		if diffErr, ok := err.(*diffError); ok {
			res.Diff = diffErr.diff
			res.FieldDiff = diffErr.detail
		}
		return res
	}
	res.Passed = true
	return res
}

type skipError struct{ reason string }

func (e *skipError) Error() string { return e.reason }

func newSkipError(reason string) error { return &skipError{reason: reason} }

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

// AllScenarios returns scenario names.
func AllScenarios() []string {
	names := make([]string, len(allScenarios))
	for i, sc := range allScenarios {
		names[i] = sc.name
	}
	return names
}
