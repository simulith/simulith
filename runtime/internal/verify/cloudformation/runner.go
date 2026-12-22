package cloudformation

import (
	"context"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	awscfn "github.com/aws/aws-sdk-go-v2/service/cloudformation"
	"github.com/simulith/simulith/runtime/internal/verify/compare"
)

const defaultSimulithEndpoint = "http://127.0.0.1:4566"

// Options configures a CloudFormation compatibility verify run.
type Options struct {
	Region           string
	SimulithEndpoint string
	SkipAWS          bool
	Filter           string
	Output           io.Writer

	NewAWSClient      func(ctx context.Context, region string) (*awscfn.Client, error)
	NewSimulithClient func(ctx context.Context, region, endpoint string) (*awscfn.Client, error)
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

// HasFailures returns true when scenarios failed or AWS cleanup did not complete.
func (r *Report) HasFailures() bool {
	return r.FailedAny() || len(r.CleanupFailed) > 0
}

// Run executes CloudFormation compatibility scenarios.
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
		ctx:        ctx,
		aws:        awsClient,
		sim:        simClient,
		skipAWS:    opts.SkipAWS,
		namePrefix: fmt.Sprintf("simulith-verify-cfn-%d", runID),
		output:     opts.Output,
	}

	scenarios := filteredScenarios(opts.Filter)
	report := &Report{Results: make([]ScenarioResult, 0, len(scenarios))}

	fmt.Fprintf(opts.Output, "Running %d CloudFormation scenario(s)%s\n\n", len(scenarios), modeLabel(opts.SkipAWS))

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

	env.finalizeAWSCleanup(report)
	fmt.Fprintf(opts.Output, "\n%d passed, %d failed\n", report.Passed, report.Failed)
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

func (o Options) newAWSClient(ctx context.Context) (*awscfn.Client, error) {
	if o.SkipAWS {
		return nil, nil
	}
	return o.NewAWSClient(ctx, o.Region)
}

func (o Options) newSimulithClient(ctx context.Context) (*awscfn.Client, error) {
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
	ctx        context.Context
	aws        *awscfn.Client
	sim        *awscfn.Client
	skipAWS    bool
	namePrefix string
	output     io.Writer
	awsStacks  []string
}

func (env *env) stackName(suffix string) string {
	return fmt.Sprintf("%s-%s", env.namePrefix, suffix)
}

func (env *env) resourceName(suffix string) string {
	return fmt.Sprintf("%s-%s", env.namePrefix, suffix)
}

func (env *env) sleep() {
	select {
	case <-env.ctx.Done():
	case <-time.After(100 * time.Millisecond):
	}
}

func (env *env) registerAWSStack(name string) {
	env.awsStacks = append(env.awsStacks, name)
}

func (env *env) unregisterAWSStack(name string) {
	for i, n := range env.awsStacks {
		if n == name {
			env.awsStacks = append(env.awsStacks[:i], env.awsStacks[i+1:]...)
			return
		}
	}
}

func (env *env) cleanupAWSStack(name string) {
	if env.skipAWS || env.aws == nil {
		return
	}
	if _, err := env.aws.DeleteStack(env.ctx, &awscfn.DeleteStackInput{StackName: &name}); err == nil {
		env.unregisterAWSStack(name)
	}
}

func (env *env) finalizeAWSCleanup(report *Report) {
	if env.skipAWS || env.aws == nil {
		return
	}
	for _, name := range append([]string(nil), env.awsStacks...) {
		if _, err := env.aws.DeleteStack(env.ctx, &awscfn.DeleteStackInput{StackName: &name}); err != nil {
			report.CleanupFailed = append(report.CleanupFailed, name)
			fmt.Fprintf(env.output, "WARN  cleanup failed for stack %s: %v\n", name, err)
			continue
		}
		env.unregisterAWSStack(name)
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

// AllScenarios returns scenario names.
func AllScenarios() []string {
	names := make([]string, len(allScenarios))
	for i, sc := range allScenarios {
		names[i] = sc.name
	}
	return names
}
