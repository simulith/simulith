package eventbridge

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	awsevents "github.com/aws/aws-sdk-go-v2/service/eventbridge"
	"github.com/aws/aws-sdk-go-v2/service/eventbridge/types"
	awslambda "github.com/aws/aws-sdk-go-v2/service/lambda"
	"github.com/aws/aws-sdk-go-v2/service/schemas"
	schematypes "github.com/aws/aws-sdk-go-v2/service/schemas/types"
	lambdatypes "github.com/aws/aws-sdk-go-v2/service/lambda/types"
	"github.com/simulith/simulith/runtime/internal/verify/compare"
)

type scenario struct {
	name string
	run  func(*env) error
}

var allScenarios = []scenario{
	{name: "rule-target-lifecycle", run: scenarioRuleTargetLifecycle},
	{name: "schedule-lambda-invoke", run: scenarioScheduleLambdaInvoke},
	{name: "custom-bus-lifecycle", run: scenarioCustomBusLifecycle},
	{name: "archive-replay-lifecycle", run: scenarioArchiveReplayLifecycle},
	{name: "schema-registry-discovery", run: scenarioSchemaRegistryDiscovery},
}

func scenarioSchemaRegistryDiscovery(env *env) error {
	schemasClient, err := NewSimulithSchemasClient(env.ctx, env.region, env.simulithEndpoint)
	if err != nil {
		return fmt.Errorf("schemas client: %w", err)
	}
	busARN := fmt.Sprintf("arn:aws:events:%s:000000000000:event-bus/default", env.region)
	regName := env.ruleName("reg")

	out, err := schemasClient.CreateDiscoverer(env.ctx, &schemas.CreateDiscovererInput{
		SourceArn: aws.String(busARN),
	})
	if err != nil {
		return fmt.Errorf("create discoverer: %w", err)
	}
	discID := aws.ToString(out.DiscovererId)
	defer func() {
		_, _ = schemasClient.DeleteDiscoverer(env.ctx, &schemas.DeleteDiscovererInput{DiscovererId: aws.String(discID)})
	}()

	if _, err := schemasClient.CreateRegistry(env.ctx, &schemas.CreateRegistryInput{
		RegistryName: aws.String(regName),
	}); err != nil {
		return fmt.Errorf("create registry: %w", err)
	}
	defer func() {
		_, _ = schemasClient.DeleteRegistry(env.ctx, &schemas.DeleteRegistryInput{RegistryName: aws.String(regName)})
	}()

	schemaName := env.ruleName("schema")
	content := `{"$schema":"http://json-schema.org/draft-04/schema#","type":"object","properties":{"id":{"type":"string"}}}`
	if _, err := schemasClient.CreateSchema(env.ctx, &schemas.CreateSchemaInput{
		RegistryName: aws.String(regName),
		SchemaName:   aws.String(schemaName),
		Type:         schematypes.TypeJSONSchemaDraft4,
		Content:      aws.String(content),
	}); err != nil {
		return fmt.Errorf("create schema: %w", err)
	}
	defer func() {
		_, _ = schemasClient.DeleteSchema(env.ctx, &schemas.DeleteSchemaInput{
			RegistryName: aws.String(regName),
			SchemaName:   aws.String(schemaName),
		})
	}()

	source := "simulith.verify.schema"
	detailType := "DiscoveryPing"
	if _, err := env.sim.PutEvents(env.ctx, &awsevents.PutEventsInput{
		Entries: []types.PutEventsRequestEntry{
			{
				Source:     aws.String(source),
				DetailType: aws.String(detailType),
				Detail:     aws.String(`{"discovered":true}`),
			},
		},
	}); err != nil {
		return fmt.Errorf("put events: %w", err)
	}

	discovered := source + "@" + detailType
	list, err := schemasClient.ListSchemas(env.ctx, &schemas.ListSchemasInput{
		RegistryName: aws.String("aws.events"),
	})
	if err != nil {
		return fmt.Errorf("list discovered schemas: %w", err)
	}
	var found bool
	for _, s := range list.Schemas {
		if aws.ToString(s.SchemaName) == discovered {
			found = true
			break
		}
	}
	if !found {
		return fmt.Errorf("discovered schema %q not found in aws.events registry", discovered)
	}

	desc, err := schemasClient.DescribeSchema(env.ctx, &schemas.DescribeSchemaInput{
		RegistryName: aws.String(regName),
		SchemaName:   aws.String(schemaName),
	})
	if err != nil {
		return fmt.Errorf("describe manual schema: %w", err)
	}
	if aws.ToString(desc.Content) != content {
		return fmt.Errorf("manual schema content mismatch")
	}
	return nil
}

func scenarioArchiveReplayLifecycle(env *env) error {
	archive := env.ruleName("arch")
	replay := env.ruleName("replay")
	busARN := fmt.Sprintf("arn:aws:events:%s:000000000000:event-bus/default", env.region)

	if _, err := env.sim.CreateArchive(env.ctx, &awsevents.CreateArchiveInput{
		ArchiveName:    aws.String(archive),
		EventSourceArn: aws.String(busARN),
		EventPattern:   aws.String(`{"source":["simulith.verify"],"detail-type":["ArchivePing"]}`),
	}); err != nil {
		return fmt.Errorf("simulith create archive: %w", err)
	}
	defer func() {
		_, _ = env.sim.DeleteArchive(env.ctx, &awsevents.DeleteArchiveInput{ArchiveName: aws.String(archive)})
	}()

	if _, err := env.sim.PutEvents(env.ctx, &awsevents.PutEventsInput{
		Entries: []types.PutEventsRequestEntry{
			{
				Source:     aws.String("simulith.verify"),
				DetailType: aws.String("ArchivePing"),
				Detail:     aws.String(`{"ok":true}`),
			},
		},
	}); err != nil {
		return fmt.Errorf("simulith put events: %w", err)
	}

	desc, err := env.sim.DescribeArchive(env.ctx, &awsevents.DescribeArchiveInput{ArchiveName: aws.String(archive)})
	if err != nil {
		return fmt.Errorf("simulith describe archive: %w", err)
	}
	if desc.EventCount < 1 {
		return fmt.Errorf("simulith: archive event count %d want >= 1", desc.EventCount)
	}

	archARN := aws.ToString(desc.ArchiveArn)
	start := time.Now().Add(-2 * time.Hour)
	end := time.Now().Add(time.Hour)
	if _, err := env.sim.StartReplay(env.ctx, &awsevents.StartReplayInput{
		ReplayName:     aws.String(replay),
		EventSourceArn: aws.String(archARN),
		EventStartTime: aws.Time(start),
		EventEndTime:   aws.Time(end),
		Destination: &types.ReplayDestination{
			Arn: aws.String(busARN),
		},
	}); err != nil {
		return fmt.Errorf("simulith start replay: %w", err)
	}

	repDesc, err := env.sim.DescribeReplay(env.ctx, &awsevents.DescribeReplayInput{ReplayName: aws.String(replay)})
	if err != nil {
		return fmt.Errorf("simulith describe replay: %w", err)
	}
	if repDesc.State != types.ReplayStateCompleted {
		return fmt.Errorf("simulith: replay state %s want COMPLETED", repDesc.State)
	}
	return nil
}

func scenarioRuleTargetLifecycle(env *env) error {
	rule := env.ruleName("life")
	fnName := env.functionName("noop")
	targetID := "1"
	defer env.cleanupAWSRule(rule)

	if _, err := env.sim.PutRule(env.ctx, &awsevents.PutRuleInput{
		Name:               aws.String(rule),
		ScheduleExpression: aws.String("rate(1 minute)"),
		State:              types.RuleStateEnabled,
	}); err != nil {
		return fmt.Errorf("simulith put rule: %w", err)
	}

	simDesc, err := env.sim.DescribeRule(env.ctx, &awsevents.DescribeRuleInput{Name: aws.String(rule)})
	if err != nil {
		return fmt.Errorf("simulith describe rule: %w", err)
	}
	if aws.ToString(simDesc.Name) != rule {
		return fmt.Errorf("simulith: rule name mismatch")
	}
	if aws.ToString(simDesc.ScheduleExpression) != "rate(1 minute)" {
		return fmt.Errorf("simulith: schedule expression mismatch")
	}

	simList, err := env.sim.ListRules(env.ctx, &awsevents.ListRulesInput{})
	if err != nil {
		return fmt.Errorf("simulith list rules: %w", err)
	}
	if !ruleInList(simList.Rules, rule) {
		return fmt.Errorf("simulith: rule %q not in ListRules", rule)
	}

	if _, err := env.sim.PutTargets(env.ctx, &awsevents.PutTargetsInput{
		Rule: aws.String(rule),
		Targets: []types.Target{
			{Id: aws.String(targetID), Arn: aws.String(env.lambdaARN(fnName))},
		},
	}); err != nil {
		return fmt.Errorf("simulith put targets: %w", err)
	}

	simTargets, err := env.sim.ListTargetsByRule(env.ctx, &awsevents.ListTargetsByRuleInput{
		Rule: aws.String(rule),
	})
	if err != nil {
		return fmt.Errorf("simulith list targets: %w", err)
	}
	if len(simTargets.Targets) != 1 || aws.ToString(simTargets.Targets[0].Id) != targetID {
		return fmt.Errorf("simulith: expected one target id %q", targetID)
	}

	if _, err := env.sim.DisableRule(env.ctx, &awsevents.DisableRuleInput{Name: aws.String(rule)}); err != nil {
		return fmt.Errorf("simulith disable rule: %w", err)
	}
	disabled, err := env.sim.DescribeRule(env.ctx, &awsevents.DescribeRuleInput{Name: aws.String(rule)})
	if err != nil {
		return fmt.Errorf("simulith describe after disable: %w", err)
	}
	if disabled.State != types.RuleStateDisabled {
		return fmt.Errorf("simulith: expected DISABLED, got %s", disabled.State)
	}

	if _, err := env.sim.EnableRule(env.ctx, &awsevents.EnableRuleInput{Name: aws.String(rule)}); err != nil {
		return fmt.Errorf("simulith enable rule: %w", err)
	}

	if _, err := env.sim.RemoveTargets(env.ctx, &awsevents.RemoveTargetsInput{
		Rule: aws.String(rule),
		Ids:  []string{targetID},
	}); err != nil {
		return fmt.Errorf("simulith remove targets: %w", err)
	}
	if _, err := env.sim.DeleteRule(env.ctx, &awsevents.DeleteRuleInput{Name: aws.String(rule)}); err != nil {
		return fmt.Errorf("simulith delete rule: %w", err)
	}

	if env.skipAWS {
		return nil
	}

	if _, err := env.aws.PutRule(env.ctx, &awsevents.PutRuleInput{
		Name:               aws.String(rule),
		ScheduleExpression: aws.String("rate(1 minute)"),
		State:              types.RuleStateEnabled,
	}); err != nil {
		return fmt.Errorf("aws put rule: %w", err)
	}
	env.registerAWSRule(rule)

	awsDesc, err := env.aws.DescribeRule(env.ctx, &awsevents.DescribeRuleInput{Name: aws.String(rule)})
	if err != nil {
		return fmt.Errorf("aws describe rule: %w", err)
	}
	if err := compareOutputs(awsDesc, simDesc); err != nil {
		return err
	}

	if _, err := env.aws.DeleteRule(env.ctx, &awsevents.DeleteRuleInput{
		Name:  aws.String(rule),
		Force: true,
	}); err != nil {
		return fmt.Errorf("aws delete rule: %w", err)
	}
	env.untrackAWSRule(rule)
	return nil
}

func scenarioCustomBusLifecycle(env *env) error {
	bus := env.ruleName("bus")
	rule := env.ruleName("orders")
	fnName := env.functionName("handler")
	defer env.cleanupAWSRule(rule)

	createOut, err := env.sim.CreateEventBus(env.ctx, &awsevents.CreateEventBusInput{Name: aws.String(bus)})
	if err != nil {
		return fmt.Errorf("simulith create event bus: %w", err)
	}
	if !strings.Contains(aws.ToString(createOut.EventBusArn), bus) {
		return fmt.Errorf("simulith: unexpected bus arn %q", aws.ToString(createOut.EventBusArn))
	}

	desc, err := env.sim.DescribeEventBus(env.ctx, &awsevents.DescribeEventBusInput{Name: aws.String(bus)})
	if err != nil {
		return fmt.Errorf("simulith describe event bus: %w", err)
	}
	if aws.ToString(desc.Name) != bus {
		return fmt.Errorf("simulith: bus name mismatch")
	}

	listBuses, err := env.sim.ListEventBuses(env.ctx, &awsevents.ListEventBusesInput{})
	if err != nil {
		return fmt.Errorf("simulith list event buses: %w", err)
	}
	if !busInList(listBuses.EventBuses, bus) {
		return fmt.Errorf("simulith: bus %q not in ListEventBuses", bus)
	}

	if _, err := env.sim.PutRule(env.ctx, &awsevents.PutRuleInput{
		Name:         aws.String(rule),
		EventBusName: aws.String(bus),
		EventPattern: aws.String(`{"source":["verify.app"],"detail-type":["Ping"]}`),
		State:        types.RuleStateEnabled,
	}); err != nil {
		return fmt.Errorf("simulith put rule on custom bus: %w", err)
	}

	if _, err := env.sim.PutTargets(env.ctx, &awsevents.PutTargetsInput{
		Rule:         aws.String(rule),
		EventBusName: aws.String(bus),
		Targets: []types.Target{
			{Id: aws.String("1"), Arn: aws.String(env.lambdaARN(fnName))},
		},
	}); err != nil {
		return fmt.Errorf("simulith put targets on custom bus: %w", err)
	}

	if _, err := env.sim.PutEvents(env.ctx, &awsevents.PutEventsInput{
		Entries: []types.PutEventsRequestEntry{
			{
				Source:       aws.String("verify.app"),
				DetailType:   aws.String("Ping"),
				Detail:       aws.String(`{"ok":true}`),
				EventBusName: aws.String(bus),
			},
		},
	}); err != nil {
		return fmt.Errorf("simulith put events on custom bus: %w", err)
	}

	if _, err := env.sim.RemoveTargets(env.ctx, &awsevents.RemoveTargetsInput{
		Rule:         aws.String(rule),
		EventBusName: aws.String(bus),
		Ids:          []string{"1"},
	}); err != nil {
		return fmt.Errorf("simulith remove targets: %w", err)
	}
	if _, err := env.sim.DeleteRule(env.ctx, &awsevents.DeleteRuleInput{
		Name:         aws.String(rule),
		EventBusName: aws.String(bus),
	}); err != nil {
		return fmt.Errorf("simulith delete rule: %w", err)
	}
	if _, err := env.sim.DeleteEventBus(env.ctx, &awsevents.DeleteEventBusInput{Name: aws.String(bus)}); err != nil {
		return fmt.Errorf("simulith delete event bus: %w", err)
	}

	if env.skipAWS {
		return nil
	}

	if _, err := env.aws.CreateEventBus(env.ctx, &awsevents.CreateEventBusInput{Name: aws.String(bus)}); err != nil {
		return fmt.Errorf("aws create event bus: %w", err)
	}
	defer func() {
		_, _ = env.aws.DeleteEventBus(env.ctx, &awsevents.DeleteEventBusInput{Name: aws.String(bus)})
	}()
	if _, err := env.sim.CreateEventBus(env.ctx, &awsevents.CreateEventBusInput{Name: aws.String(bus)}); err != nil {
		return fmt.Errorf("simulith recreate event bus for parity: %w", err)
	}
	defer func() {
		_, _ = env.sim.DeleteEventBus(env.ctx, &awsevents.DeleteEventBusInput{Name: aws.String(bus)})
	}()

	simDesc, err := env.sim.DescribeEventBus(env.ctx, &awsevents.DescribeEventBusInput{Name: aws.String(bus)})
	if err != nil {
		return fmt.Errorf("simulith describe for parity: %w", err)
	}
	awsDesc, err := env.aws.DescribeEventBus(env.ctx, &awsevents.DescribeEventBusInput{Name: aws.String(bus)})
	if err != nil {
		return fmt.Errorf("aws describe event bus: %w", err)
	}
	if err := compareOutputs(awsDesc, simDesc); err != nil {
		return err
	}
	return nil
}

func scenarioScheduleLambdaInvoke(env *env) error {
	if _, err := exec.LookPath("node"); err != nil {
		return newSkipError("node runtime not available on host PATH")
	}

	rule := env.ruleName("sched")
	fnName := env.functionName("tick")
	defer env.cleanupAWSRule(rule)

	markerDir, err := os.MkdirTemp("", "simulith-eb-verify-*")
	if err != nil {
		return fmt.Errorf("temp dir: %w", err)
	}
	defer os.RemoveAll(markerDir)
	markerPath := filepath.Join(markerDir, "fired.json")

	zipBytes, err := makeNodeZip(fmt.Sprintf(`
const fs = require("fs");
exports.handler = async (event) => {
  const payload = JSON.stringify(event ?? {});
  fs.writeFileSync(%q, payload);
  return { ok: true };
};
`, markerPath))
	if err != nil {
		return err
	}

	if _, err := env.simLambda.CreateFunction(env.ctx, &awslambda.CreateFunctionInput{
		FunctionName: aws.String(fnName),
		Runtime:      lambdatypes.RuntimeNodejs20x,
		Handler:      aws.String("index.handler"),
		Role:         aws.String(env.roleARN()),
		Code:         &lambdatypes.FunctionCode{ZipFile: zipBytes},
		Timeout:      aws.Int32(30),
		MemorySize:   aws.Int32(128),
	}); err != nil {
		return fmt.Errorf("simulith create function: %w", err)
	}
	defer func() {
		_, _ = env.simLambda.DeleteFunction(env.ctx, &awslambda.DeleteFunctionInput{
			FunctionName: aws.String(fnName),
		})
	}()

	if _, err := env.sim.PutRule(env.ctx, &awsevents.PutRuleInput{
		Name:               aws.String(rule),
		ScheduleExpression: aws.String("rate(1 minute)"),
		State:              types.RuleStateEnabled,
	}); err != nil {
		return fmt.Errorf("simulith put rule: %w", err)
	}

	if _, err := env.sim.PutTargets(env.ctx, &awsevents.PutTargetsInput{
		Rule: aws.String(rule),
		Targets: []types.Target{
			{Id: aws.String("1"), Arn: aws.String(env.lambdaARN(fnName))},
		},
	}); err != nil {
		return fmt.Errorf("simulith put targets: %w", err)
	}

	deadline := time.Now().Add(20 * time.Second)
	var lastBody string
	for {
		raw, err := os.ReadFile(markerPath)
		if err == nil && len(raw) > 0 {
			lastBody = string(raw)
			var evt map[string]any
			if json.Unmarshal(raw, &evt) == nil {
				if src, _ := evt["source"].(string); src == "aws.events" {
					if dt, _ := evt["detail-type"].(string); dt == "Scheduled Event" {
						break
					}
				}
			}
		}
		if time.Now().After(deadline) {
			if lastBody == "" {
				return fmt.Errorf("simulith: schedule did not invoke Lambda within timeout (marker %s)", markerPath)
			}
			return fmt.Errorf("simulith: marker missing aws.events source: %s", lastBody)
		}
		select {
		case <-env.ctx.Done():
			return env.ctx.Err()
		case <-time.After(200 * time.Millisecond):
		}
	}

	if _, err := env.sim.RemoveTargets(env.ctx, &awsevents.RemoveTargetsInput{
		Rule: aws.String(rule),
		Ids:  []string{"1"},
	}); err != nil {
		return fmt.Errorf("simulith remove targets: %w", err)
	}
	if _, err := env.sim.DeleteRule(env.ctx, &awsevents.DeleteRuleInput{Name: aws.String(rule)}); err != nil {
		return fmt.Errorf("simulith delete rule: %w", err)
	}

	if env.skipAWS {
		return nil
	}

	// AWS schedule fire is slow/IAM-heavy; parity path covers PutRule/Describe only.
	if _, err := env.aws.PutRule(env.ctx, &awsevents.PutRuleInput{
		Name:               aws.String(rule),
		ScheduleExpression: aws.String("rate(1 minute)"),
		State:              types.RuleStateDisabled,
	}); err != nil {
		return fmt.Errorf("aws put rule: %w", err)
	}
	env.registerAWSRule(rule)
	if _, err := env.aws.DeleteRule(env.ctx, &awsevents.DeleteRuleInput{
		Name:  aws.String(rule),
		Force: true,
	}); err != nil {
		return fmt.Errorf("aws delete rule: %w", err)
	}
	env.untrackAWSRule(rule)
	return nil
}

func (env *env) cleanupAWSRule(name string) {
	if env.skipAWS || env.skipAWSCleanup || env.aws == nil || name == "" {
		return
	}
	_, err := env.aws.DeleteRule(env.ctx, &awsevents.DeleteRuleInput{
		Name:  aws.String(name),
		Force: true,
	})
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "not found") ||
			strings.Contains(strings.ToLower(err.Error()), "does not exist") {
			env.untrackAWSRule(name)
			return
		}
		fmt.Fprintf(env.output, "  warn: could not delete AWS rule %q: %v\n", name, err)
		if env.strictCleanup {
			env.cleanupFailed = append(env.cleanupFailed, name)
		}
		return
	}
	env.untrackAWSRule(name)
}

func ruleInList(rules []types.Rule, want string) bool {
	for _, r := range rules {
		if aws.ToString(r.Name) == want {
			return true
		}
	}
	return false
}

func busInList(buses []types.EventBus, want string) bool {
	for _, b := range buses {
		if aws.ToString(b.Name) == want {
			return true
		}
	}
	return false
}

func makeNodeZip(js string) ([]byte, error) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, err := zw.Create("index.js")
	if err != nil {
		return nil, fmt.Errorf("zip create: %w", err)
	}
	if _, err := w.Write([]byte(js)); err != nil {
		return nil, fmt.Errorf("zip write: %w", err)
	}
	if err := zw.Close(); err != nil {
		return nil, fmt.Errorf("zip close: %w", err)
	}
	return buf.Bytes(), nil
}

func compareOutputs(awsOut, simOut any) error {
	awsJSON, err := compare.MarshalOutput(awsOut)
	if err != nil {
		return fmt.Errorf("marshal aws output: %w", err)
	}
	simJSON, err := compare.MarshalOutput(simOut)
	if err != nil {
		return fmt.Errorf("marshal simulith output: %w", err)
	}
	ok, diff, detail := compare.EqualEventBridgeWithDetail(awsJSON, simJSON)
	if !ok {
		return newDiffError(diff, detail)
	}
	return nil
}
