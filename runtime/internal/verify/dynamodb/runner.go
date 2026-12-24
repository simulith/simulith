package dynamodb

import (
	"context"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/aws/aws-sdk-go-v2/service/dynamodbstreams"
	"github.com/simulith/simulith/runtime/internal/verify/compare"
)

const defaultSimulithEndpoint = "http://127.0.0.1:4566"

// Options configures a DynamoDB compatibility verify run.
type Options struct {
	Region               string
	SimulithEndpoint     string
	SkipAWS              bool
	Filter               string
	DisableStrictCleanup bool
	SkipAWSCleanup       bool
	SkipSimulithCleanup  bool
	Output               io.Writer

	NewAWSClient      func(ctx context.Context, region string) (*dynamodb.Client, error)
	NewSimulithClient func(ctx context.Context, region, endpoint string) (*dynamodb.Client, error)
}

// ScenarioResult is the outcome of one compatibility scenario.
type ScenarioResult struct {
	Name      string
	Passed    bool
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
	CleanupFailed []string
}

// FailedAny returns true when any scenario did not pass.
func (r *Report) FailedAny() bool {
	return r.Failed > 0
}

// HasFailures returns true when scenarios failed or table cleanup did not complete.
func (r *Report) HasFailures() bool {
	return r.FailedAny() || len(r.CleanupFailed) > 0
}

// Run executes DynamoDB compatibility scenarios.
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
	simStreams, err := NewSimulithStreamsClient(ctx, opts.Region, opts.SimulithEndpoint)
	if err != nil {
		return nil, err
	}

	runID := time.Now().UnixNano()
	env := &env{
		ctx:            ctx,
		cleanupCtx:     context.WithoutCancel(ctx),
		aws:            awsClient,
		sim:            simClient,
		simStreams:     simStreams,
		region:         opts.Region,
		skipAWS:        opts.SkipAWS,
		skipAWSCleanup: opts.SkipAWSCleanup,
		skipSimCleanup: opts.SkipSimulithCleanup,
		strictCleanup:  !opts.DisableStrictCleanup,
		tableBase:      fmt.Sprintf("simulith-verify-%d", runID),
		output:         opts.Output,
	}

	scenarios := filteredScenarios(opts.Filter)
	report := &Report{Results: make([]ScenarioResult, 0, len(scenarios))}

	fmt.Fprintf(opts.Output, "Running %d DynamoDB scenario(s)%s\n\n", len(scenarios), modeLabel(opts.SkipAWS))

	for _, sc := range scenarios {
		res := runScenario(env, sc)
		report.Results = append(report.Results, res)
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

	fmt.Fprintf(opts.Output, "\n%d passed, %d failed\n", report.Passed, report.Failed)
	env.cleanupRemainingSim()
	env.cleanupRemainingAWS()
	if env.strictCleanup {
		for _, t := range env.simTables {
			env.cleanupFailed = append(env.cleanupFailed, "simulith:table:"+t)
		}
		if !env.skipAWS {
			for _, t := range env.awsTables {
				env.cleanupFailed = append(env.cleanupFailed, "aws:table:"+t)
			}
		}
	}
	report.CleanupFailed = append(report.CleanupFailed, env.cleanupFailed...)
	if len(report.CleanupFailed) > 0 {
		fmt.Fprintf(opts.Output, "%d table(s) could not be deleted: %s\n",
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

func (o Options) newAWSClient(ctx context.Context) (*dynamodb.Client, error) {
	if o.SkipAWS {
		return nil, nil
	}
	return o.NewAWSClient(ctx, o.Region)
}

func (o Options) newSimulithClient(ctx context.Context) (*dynamodb.Client, error) {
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
		return append([]scenario(nil), defaultScenarios...)
	}
	if prefix == "extended" {
		return append([]scenario(nil), extendedScenarios...)
	}
	pool := append(append([]scenario(nil), defaultScenarios...), extendedScenarios...)
	out := make([]scenario, 0)
	for _, sc := range pool {
		if strings.HasPrefix(sc.name, prefix) {
			out = append(out, sc)
		}
	}
	return out
}

type env struct {
	ctx            context.Context
	aws            *dynamodb.Client
	sim            *dynamodb.Client
	awsStreams     *dynamodbstreams.Client
	simStreams     *dynamodbstreams.Client
	region         string
	skipAWS        bool
	skipAWSCleanup bool
	skipSimCleanup bool
	strictCleanup  bool
	tableBase      string
	output         io.Writer
	awsTables      []string
	simTables      []string
	cleanupCtx     context.Context
	cleanupFailed  []string
}

func (env *env) cleanupParentCtx() context.Context {
	if env.cleanupCtx != nil {
		return env.cleanupCtx
	}
	return context.WithoutCancel(env.ctx)
}

func (env *env) registerSimTable(name string) {
	if env.skipSimCleanup {
		return
	}
	for _, t := range env.simTables {
		if t == name {
			return
		}
	}
	env.simTables = append(env.simTables, name)
}

func (env *env) untrackSimTable(name string) {
	for i, t := range env.simTables {
		if t == name {
			env.simTables = append(env.simTables[:i], env.simTables[i+1:]...)
			return
		}
	}
}

func (env *env) cleanupSim(table string) {
	if env.skipSimCleanup || env.sim == nil {
		return
	}
	if err := deleteTableSim(env.cleanupParentCtx(), env.sim, table); err != nil {
		fmt.Fprintf(env.output, "  warn: could not delete Simulith table %q: %v\n", table, err)
		env.appendCleanupFailed("simulith:table:" + table)
		return
	}
	env.untrackSimTable(table)
}

func (env *env) cleanupRemainingSim() {
	if env.skipSimCleanup || env.sim == nil || len(env.simTables) == 0 {
		return
	}
	fmt.Fprintf(env.output, "\nCleaning up %d remaining Simulith table(s)...\n", len(env.simTables))
	for _, table := range append([]string(nil), env.simTables...) {
		env.cleanupSim(table)
	}
}

func (env *env) registerAWSTable(name string) {
	if env.skipAWS || env.skipAWSCleanup {
		return
	}
	env.awsTables = append(env.awsTables, name)
}

func (env *env) untrackAWSTable(name string) {
	for i, t := range env.awsTables {
		if t == name {
			env.awsTables = append(env.awsTables[:i], env.awsTables[i+1:]...)
			return
		}
	}
}

func (env *env) cleanupRemainingAWS() {
	if env.skipAWS || env.aws == nil || len(env.awsTables) == 0 {
		return
	}
	fmt.Fprintf(env.output, "\nCleaning up %d remaining AWS table(s)...\n", len(env.awsTables))
	for _, table := range append([]string(nil), env.awsTables...) {
		env.cleanupAWS(table)
	}
}

func runScenario(env *env, sc scenario) ScenarioResult {
	res := ScenarioResult{Name: sc.name, SkipAWS: env.skipAWS}
	if err := sc.run(env); err != nil {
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
