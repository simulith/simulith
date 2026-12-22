package sqs

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/service/sqs"
	"github.com/aws/smithy-go"
	"github.com/simulith/simulith/runtime/internal/verify/compare"
	"github.com/simulith/simulith/runtime/internal/verify/fixtures"
)

const defaultSimulithEndpoint = "http://127.0.0.1:4566"

// Options configures an SQS compatibility verify run.
type Options struct {
	Region               string
	SimulithEndpoint     string
	SkipAWS              bool
	Filter               string
	SkipAWSCleanup       bool
	DisableStrictCleanup bool
	SkipSimulithCleanup  bool
	Output               io.Writer

	NewAWSClient      func(ctx context.Context, region string) (*sqs.Client, error)
	NewSimulithClient func(ctx context.Context, region, endpoint string) (*sqs.Client, error)
	// AWSParityUsesRealAWS is false in dual-Simulith tests (fake AWS client). When false, DLQ redrive
	// skips ListMessageMoveTasks polling (real AWS only).
	AWSParityUsesRealAWS bool

	// RecordFixtures writes one JSON file per scenario that compares an AWS response.
	// Requires a live AWS (or stand-in) client; mutually exclusive with ReplayFixtures.
	RecordFixtures string
	// ReplayFixtures compares Simulith to previously recorded AWS bodies and does not call AWS.
	ReplayFixtures string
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

// HasFailures returns true when scenarios failed or queue cleanup did not complete.
func (r *Report) HasFailures() bool {
	return r.FailedAny() || len(r.CleanupFailed) > 0
}

// Run executes SQS compatibility scenarios.
func Run(ctx context.Context, opts Options) (*Report, error) {
	opts = opts.withDefaults()

	fix, err := openFixtures(opts)
	if err != nil {
		return nil, err
	}
	if opts.ReplayFixtures != "" {
		opts.SkipAWS = true
	}

	awsClient, err := opts.newAWSClient(ctx)
	if err != nil {
		return nil, err
	}
	simClient, err := opts.newSimulithClient(ctx)
	if err != nil {
		return nil, err
	}

	// Nanoseconds, not whole seconds. CI runs skip-aws and replay as separate
	// processes in the same second. DeleteQueue leaves a 60s tombstone;
	// CreateQueue of that name returns the dead queue URL, and SendMessage
	// then returns NonExistentQueue. One numeric token so fixture stabilization
	// still strips the prefix.
	runID := time.Now().UnixNano()
	env := &env{
		ctx:            ctx,
		aws:            awsClient,
		sim:            simClient,
		skipAWS:        opts.SkipAWS,
		awsRealParity:  !opts.SkipAWS && opts.AWSParityUsesRealAWS,
		skipAWSCleanup: opts.SkipAWSCleanup,
		skipSimCleanup: opts.SkipSimulithCleanup,
		strictCleanup:  !opts.DisableStrictCleanup,
		queueBase:      fmt.Sprintf("simulith-verify-%d", runID),
		output:         opts.Output,
		fix:            fix,
	}

	scenarios := filteredScenarios(opts.Filter)
	report := &Report{Results: make([]ScenarioResult, 0, len(scenarios))}

	fmt.Fprintf(opts.Output, "Running %d SQS scenario(s)%s\n\n", len(scenarios), modeLabel(opts))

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
	report.CleanupFailed = append(report.CleanupFailed, env.cleanupFailed...)
	if len(report.CleanupFailed) > 0 {
		fmt.Fprintf(opts.Output, "%d queue(s) could not be deleted: %s\n",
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
	customAWSClient := o.NewAWSClient != nil
	if o.NewAWSClient == nil {
		o.NewAWSClient = NewAWSClient
	}
	if o.NewSimulithClient == nil {
		o.NewSimulithClient = NewSimulithClient
	}
	if !o.SkipAWS && !customAWSClient {
		o.AWSParityUsesRealAWS = true
	}
	return o
}

func (o Options) newAWSClient(ctx context.Context) (*sqs.Client, error) {
	if o.SkipAWS {
		return nil, nil
	}
	return o.NewAWSClient(ctx, o.Region)
}

func (o Options) newSimulithClient(ctx context.Context) (*sqs.Client, error) {
	return o.NewSimulithClient(ctx, o.Region, o.SimulithEndpoint)
}

func modeLabel(opts Options) string {
	switch {
	case opts.ReplayFixtures != "":
		return " (replay fixtures)"
	case opts.RecordFixtures != "":
		return " (recording fixtures)"
	case opts.SkipAWS:
		return " (simulith-only)"
	default:
		return ""
	}
}

func openFixtures(opts Options) (*fixtures.Session, error) {
	if opts.RecordFixtures != "" && opts.ReplayFixtures != "" {
		return nil, fmt.Errorf("record and replay fixtures are mutually exclusive")
	}
	if opts.RecordFixtures != "" && opts.SkipAWS {
		return nil, fmt.Errorf("record fixtures requires AWS (omit --skip-aws)")
	}
	if opts.RecordFixtures != "" {
		source := "aws"
		if !opts.AWSParityUsesRealAWS {
			source = "stand-in"
		}
		return fixtures.OpenRecord(opts.RecordFixtures, "sqs", source)
	}
	if opts.ReplayFixtures != "" {
		return fixtures.OpenReplay(opts.ReplayFixtures, "sqs")
	}
	return nil, nil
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
	aws            *sqs.Client
	sim            *sqs.Client
	skipAWS        bool
	awsRealParity  bool
	skipAWSCleanup bool
	skipSimCleanup bool
	strictCleanup  bool
	queueBase      string
	output         io.Writer
	simQueues      []queueRef
	awsQueues      []queueRef
	cleanupFailed  []string
	fix            *fixtures.Session
}

type queueRef struct {
	name string
	url  string
}

func (env *env) registerSimQueue(name, url string) {
	if env.skipSimCleanup || url == "" {
		return
	}
	for _, q := range env.simQueues {
		if q.url == url {
			return
		}
	}
	env.simQueues = append(env.simQueues, queueRef{name: name, url: url})
}

func (env *env) registerAWSQueue(name, url string) {
	if env.skipAWS || env.skipAWSCleanup || url == "" {
		return
	}
	for _, q := range env.awsQueues {
		if q.url == url {
			return
		}
	}
	env.awsQueues = append(env.awsQueues, queueRef{name: name, url: url})
}

func (env *env) untrackSimQueue(url string) {
	out := env.simQueues[:0]
	for _, q := range env.simQueues {
		if q.url != url {
			out = append(out, q)
		}
	}
	env.simQueues = out
}

func (env *env) untrackAWSQueue(url string) {
	out := env.awsQueues[:0]
	for _, q := range env.awsQueues {
		if q.url != url {
			out = append(out, q)
		}
	}
	env.awsQueues = out
}

func (env *env) cleanupSim(url string) {
	if env.skipSimCleanup || env.sim == nil || url == "" {
		return
	}
	if _, err := env.sim.DeleteQueue(env.ctx, &sqs.DeleteQueueInput{QueueUrl: &url}); err != nil {
		if queueAlreadyGone(err) {
			env.untrackSimQueue(url)
			return
		}
		fmt.Fprintf(env.output, "  warn: could not delete Simulith queue %q: %v\n", url, err)
		if env.strictCleanup {
			env.cleanupFailed = append(env.cleanupFailed, url)
		}
		return
	}
	env.untrackSimQueue(url)
}

func queueAlreadyGone(err error) bool {
	var apiErr smithy.APIError
	if err == nil || !errors.As(err, &apiErr) {
		return false
	}
	switch apiErr.ErrorCode() {
	case "AWS.SimpleQueueService.NonExistentQueue", "QueueDoesNotExist":
		return true
	default:
		return false
	}
}

func (env *env) cleanupAWS(url string) {
	if env.skipAWS || env.skipAWSCleanup || env.aws == nil || url == "" {
		return
	}
	if _, err := env.aws.DeleteQueue(env.ctx, &sqs.DeleteQueueInput{QueueUrl: &url}); err != nil {
		if queueAlreadyGone(err) {
			env.untrackAWSQueue(url)
			return
		}
		fmt.Fprintf(env.output, "  warn: could not delete AWS queue %q: %v\n", url, err)
		if env.strictCleanup {
			env.cleanupFailed = append(env.cleanupFailed, url)
		}
		return
	}
	env.untrackAWSQueue(url)
}

func (env *env) cleanupRemainingSim() {
	if env.skipSimCleanup || env.sim == nil || len(env.simQueues) == 0 {
		return
	}
	fmt.Fprintf(env.output, "\nCleaning up %d remaining Simulith queue(s)...\n", len(env.simQueues))
	for _, q := range append([]queueRef(nil), env.simQueues...) {
		env.cleanupSim(q.url)
	}
}

func (env *env) cleanupRemainingAWS() {
	if env.skipAWS || env.aws == nil || len(env.awsQueues) == 0 {
		return
	}
	fmt.Fprintf(env.output, "\nCleaning up %d remaining AWS queue(s)...\n", len(env.awsQueues))
	for _, q := range append([]queueRef(nil), env.awsQueues...) {
		env.cleanupAWS(q.url)
	}
}

func (env *env) replaying() bool {
	return env.fix != nil && !env.fix.Recording()
}

func runScenario(env *env, sc scenario) ScenarioResult {
	res := ScenarioResult{Name: sc.name, SkipAWS: env.skipAWS}
	if env.fix != nil {
		env.fix.Begin(sc.name)
	}
	if err := sc.run(env); err != nil {
		res.Error = err.Error()
		if diffErr, ok := err.(*diffError); ok {
			res.Diff = diffErr.diff
			res.FieldDiff = diffErr.detail
		}
		if env.fix != nil {
			_ = env.fix.Finish(false)
		}
		return res
	}
	if env.fix != nil {
		if err := env.fix.Finish(true); err != nil {
			res.Error = err.Error()
			return res
		}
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
