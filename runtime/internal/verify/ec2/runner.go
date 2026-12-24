package ec2

import (
	"context"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	awsec2 "github.com/aws/aws-sdk-go-v2/service/ec2"
	awsssm "github.com/aws/aws-sdk-go-v2/service/ssm"
	"github.com/simulith/simulith/runtime/internal/verify/compare"
)

const defaultSimulithEndpoint = "http://127.0.0.1:4566"

// Options configures an EC2 compute compatibility verify run.
type Options struct {
	Region               string
	SimulithEndpoint     string
	SkipAWS              bool
	Filter               string
	SkipAWSCleanup       bool
	DisableStrictCleanup bool
	Output               io.Writer

	NewAWSClient         func(ctx context.Context, region string) (*awsec2.Client, error)
	NewSimulithClient    func(ctx context.Context, region, endpoint string) (*awsec2.Client, error)
	NewAWSSSMClient      func(ctx context.Context, region string) (*awsssm.Client, error)
	NewSimulithSSMClient func(ctx context.Context, region, endpoint string) (*awsssm.Client, error)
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

// Run executes EC2 compute compatibility scenarios.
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
	awsSSM, err := opts.newAWSSSM(ctx)
	if err != nil {
		return nil, err
	}
	simSSM, err := opts.newSimulithSSM(ctx)
	if err != nil {
		return nil, err
	}

	runID := time.Now().Unix()
	env := &env{
		ctx:            ctx,
		cleanupCtx:     context.WithoutCancel(ctx),
		aws:            awsClient,
		awsSSM:         awsSSM,
		simSSM:         simSSM,
		sim:            simClient,
		skipAWS:        opts.SkipAWS,
		skipAWSCleanup: opts.SkipAWSCleanup,
		strictCleanup:  !opts.DisableStrictCleanup,
		namePrefix:     fmt.Sprintf("simulith-verify-%d", runID),
		output:         opts.Output,
		region:         opts.Region,
		simEndpoint:    opts.SimulithEndpoint,
	}

	scenarios := filteredScenarios(opts.Filter)
	report := &Report{Results: make([]ScenarioResult, 0, len(scenarios))}

	fmt.Fprintf(opts.Output, "Running %d EC2 compute scenario(s)%s\n\n", len(scenarios), modeLabel(opts.SkipAWS))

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
		for _, v := range env.simVolumes {
			env.appendCleanupFailed("simulith:volume:" + v.volumeID)
		}
		for _, name := range env.simASGs {
			env.appendCleanupFailed("simulith:asg:" + name)
		}
		for _, id := range env.simInstances {
			env.appendCleanupFailed("simulith:instance:" + id)
		}
		for _, lt := range env.simLaunchTemplates {
			env.appendCleanupFailed("simulith:launch-template:" + lt)
		}
		for _, kp := range env.simKeyPairs {
			env.appendCleanupFailed("simulith:key-pair:" + kp)
		}
		for _, vpcID := range env.simVPCs {
			env.appendCleanupFailed("simulith:vpc:" + vpcID)
		}
		for _, v := range env.awsVolumes {
			env.appendCleanupFailed("aws:volume:" + v.volumeID)
		}
		for _, id := range env.awsInstances {
			env.appendCleanupFailed("aws:instance:" + id)
		}
		for _, vpcID := range env.awsVPCs {
			env.appendCleanupFailed("aws:vpc:" + vpcID)
		}
	}
	report.CleanupFailed = append(report.CleanupFailed, env.cleanupFailed...)
	if len(report.CleanupFailed) > 0 {
		fmt.Fprintf(opts.Output, "%d resource(s) could not be cleaned up: %s\n",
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
	if o.NewAWSSSMClient == nil {
		o.NewAWSSSMClient = NewAWSSSMClient
	}
	if o.NewSimulithSSMClient == nil {
		o.NewSimulithSSMClient = NewSimulithSSMClient
	}
	return o
}

func (o Options) newAWSClient(ctx context.Context) (*awsec2.Client, error) {
	if o.SkipAWS {
		return nil, nil
	}
	return o.NewAWSClient(ctx, o.Region)
}

func (o Options) newSimulithClient(ctx context.Context) (*awsec2.Client, error) {
	return o.NewSimulithClient(ctx, o.Region, o.SimulithEndpoint)
}

func (o Options) newAWSSSM(ctx context.Context) (*awsssm.Client, error) {
	if o.SkipAWS {
		return nil, nil
	}
	return o.NewAWSSSMClient(ctx, o.Region)
}

func (o Options) newSimulithSSM(ctx context.Context) (*awsssm.Client, error) {
	return o.NewSimulithSSMClient(ctx, o.Region, o.SimulithEndpoint)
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
	ctx                context.Context
	aws                *awsec2.Client
	awsSSM             *awsssm.Client
	simSSM             *awsssm.Client
	sim                *awsec2.Client
	skipAWS            bool
	skipAWSCleanup     bool
	strictCleanup      bool
	namePrefix         string
	region             string
	simEndpoint        string
	output             io.Writer
	awsInstances       []string
	awsVPCs            []string
	awsVolumes         []awsVolumeTrack
	simInstances       []string
	simVPCs            []string
	simVolumes         []awsVolumeTrack
	simLaunchTemplates []string
	simASGs            []string
	simKeyPairs        []string
	cleanupCtx         context.Context
	cleanupFailed      []string
}

func (env *env) resourceName(suffix string) string {
	return strings.ReplaceAll(fmt.Sprintf("%s-%s", env.namePrefix, suffix), "_", "-")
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

// AllScenarios returns scenario names (used in tests).
func AllScenarios() []string {
	names := make([]string, len(allScenarios))
	for i, sc := range allScenarios {
		names[i] = sc.name
	}
	return names
}
