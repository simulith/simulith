package lambda

import (
	"context"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	awslambda "github.com/aws/aws-sdk-go-v2/service/lambda"
	"github.com/aws/aws-sdk-go-v2/service/sqs"
	verifysqs "github.com/simulith/simulith/runtime/internal/verify/sqs"
	"github.com/simulith/simulith/runtime/internal/verify/compare"
)

const (
	defaultSimulithEndpoint = "http://127.0.0.1:4566"
	awsRoleEnv              = "SIMULITH_VERIFY_LAMBDA_ROLE_ARN"
)

// Options configures a Lambda compatibility verify run.
type Options struct {
	Region           string
	SimulithEndpoint string
	SkipAWS          bool
	Filter           string
	SkipAWSCleanup       bool
	DisableStrictCleanup bool
	Output               io.Writer

	NewAWSClient      func(ctx context.Context, region string) (*awslambda.Client, error)
	NewSimulithClient func(ctx context.Context, region, endpoint string) (*awslambda.Client, error)
	NewAWSSQSClient   func(ctx context.Context, region string) (*sqs.Client, error)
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

// Run executes Lambda compatibility scenarios.
func Run(ctx context.Context, opts Options) (*Report, error) {
	opts = opts.withDefaults()

	if !opts.SkipAWS && os.Getenv(awsRoleEnv) == "" {
		return nil, fmt.Errorf("AWS parity requires %s (Lambda execution role ARN with basic invoke permissions)", awsRoleEnv)
	}

	awsClient, err := opts.newAWSClient(ctx)
	if err != nil {
		return nil, err
	}
	simClient, err := opts.newSimulithClient(ctx)
	if err != nil {
		return nil, err
	}

	var awsSQS, simSQS *sqs.Client
	if !opts.SkipAWS {
		awsSQS, err = opts.newAWSSQSClient(ctx)
		if err != nil {
			return nil, err
		}
	}
	simSQS, err = verifysqs.NewSimulithClient(ctx, opts.Region, opts.SimulithEndpoint)
	if err != nil {
		return nil, err
	}

	runID := time.Now().Unix()
	env := &env{
		ctx:              ctx,
		region:           opts.Region,
		simulithEndpoint: strings.TrimRight(opts.SimulithEndpoint, "/"),
		aws:              awsClient,
		sim:            simClient,
		awsSQS:         awsSQS,
		simSQS:         simSQS,
		skipAWS:        opts.SkipAWS,
		skipAWSCleanup: opts.SkipAWSCleanup,
		strictCleanup:  !opts.DisableStrictCleanup,
		namePrefix:     fmt.Sprintf("simulith-verify-%d", runID),
		awsRole:        os.Getenv(awsRoleEnv),
		output:         opts.Output,
	}

	scenarios := filteredScenarios(opts.Filter)
	report := &Report{Results: make([]ScenarioResult, 0, len(scenarios))}

	fmt.Fprintf(opts.Output, "Running %d Lambda scenario(s)%s\n\n", len(scenarios), modeLabel(opts.SkipAWS))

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
		fmt.Fprintf(opts.Output, "%d AWS resource(s) could not be deleted: %s\n",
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
	if o.NewAWSSQSClient == nil {
		o.NewAWSSQSClient = verifysqs.NewAWSClient
	}
	return o
}

func (o Options) newAWSClient(ctx context.Context) (*awslambda.Client, error) {
	if o.SkipAWS {
		return nil, nil
	}
	return o.NewAWSClient(ctx, o.Region)
}

func (o Options) newSimulithClient(ctx context.Context) (*awslambda.Client, error) {
	return o.NewSimulithClient(ctx, o.Region, o.SimulithEndpoint)
}

func (o Options) newAWSSQSClient(ctx context.Context) (*sqs.Client, error) {
	return o.NewAWSSQSClient(ctx, o.Region)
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
	ctx              context.Context
	region           string
	simulithEndpoint string
	aws              *awslambda.Client
	sim            *awslambda.Client
	awsSQS         *sqs.Client
	simSQS         *sqs.Client
	skipAWS        bool
	skipAWSCleanup bool
	strictCleanup  bool
	namePrefix     string
	awsRole        string
	output         io.Writer
	awsFunctions   []string
	awsQueues      []string
	cleanupFailed  []string
}

func (env *env) functionName(suffix string) string {
	return fmt.Sprintf("%s-%s", env.namePrefix, suffix)
}

func (env *env) queueName(suffix string) string {
	return fmt.Sprintf("%s-%s", env.namePrefix, suffix)
}

func (env *env) roleARN() string {
	if env.awsRole != "" {
		return env.awsRole
	}
	return "arn:aws:iam::000000000000:role/simulith-verify"
}

func (env *env) registerAWSFunction(name string) {
	if env.skipAWS || env.skipAWSCleanup {
		return
	}
	for _, f := range env.awsFunctions {
		if f == name {
			return
		}
	}
	env.awsFunctions = append(env.awsFunctions, name)
}

func (env *env) untrackAWSFunction(name string) {
	out := env.awsFunctions[:0]
	for _, f := range env.awsFunctions {
		if f != name {
			out = append(out, f)
		}
	}
	env.awsFunctions = out
}

func (env *env) registerAWSQueue(name string) {
	if env.skipAWS || env.skipAWSCleanup {
		return
	}
	for _, q := range env.awsQueues {
		if q == name {
			return
		}
	}
	env.awsQueues = append(env.awsQueues, name)
}

func (env *env) untrackAWSQueue(name string) {
	out := env.awsQueues[:0]
	for _, q := range env.awsQueues {
		if q != name {
			out = append(out, q)
		}
	}
	env.awsQueues = out
}

func (env *env) cleanupRemainingAWS() {
	if env.skipAWS || env.aws == nil {
		return
	}
	if len(env.awsFunctions) > 0 {
		fmt.Fprintf(env.output, "\nCleaning up %d remaining AWS function(s)...\n", len(env.awsFunctions))
		for _, name := range append([]string(nil), env.awsFunctions...) {
			env.cleanupAWSFunction(name)
		}
	}
	if len(env.awsQueues) > 0 {
		fmt.Fprintf(env.output, "Cleaning up %d remaining AWS queue(s)...\n", len(env.awsQueues))
		for _, name := range append([]string(nil), env.awsQueues...) {
			env.cleanupAWSQueue(name)
		}
	}
}

func runScenario(env *env, sc scenario) ScenarioResult {
	res := ScenarioResult{Name: sc.name, SkipAWS: env.skipAWS}
	if err := sc.run(env); err != nil {
		if skipErr, ok := err.(*skipError); ok {
			res.Skipped = true
			res.Error = skipErr.reason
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

type skipError struct {
	reason string
}

func (e *skipError) Error() string {
	return e.reason
}

func newSkipError(reason string) error {
	return &skipError{reason: reason}
}
