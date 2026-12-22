package lambda

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os/exec"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	awslambda "github.com/aws/aws-sdk-go-v2/service/lambda"
	"github.com/aws/aws-sdk-go-v2/service/lambda/types"
	"github.com/aws/aws-sdk-go-v2/service/sqs"
	sqstypes "github.com/aws/aws-sdk-go-v2/service/sqs/types"
	"github.com/simulith/simulith/runtime/internal/verify/compare"
)

const (
	verifyRuntime        = "nodejs20.x"
	verifyHandler        = "index.handler"
	verifyFunctionTimeout = int32(30) // generous for CI cold-start under parallel go test ./...
	verifyInvokeAttempts  = 3
)

type scenario struct {
	name string
	run  func(*env) error
}

var allScenarios = []scenario{
	{name: "function-crud-lifecycle", run: scenarioFunctionCRUDLifecycle},
	{name: "invoke-sync-payload", run: scenarioInvokeSyncPayload},
	{name: "invoke-async-event", run: scenarioInvokeAsyncEvent},
	{name: "function-url-invoke", run: scenarioFunctionURLInvoke},
	{name: "layer-invoke", run: scenarioLayerInvoke},
	{name: "update-function-code", run: scenarioUpdateFunctionCode},
	{name: "esm-sqs-lifecycle", run: scenarioESMSQSLifecycle},
	{name: "list-functions-after-create", run: scenarioListFunctionsAfterCreate},
	{name: "get-function-code-location", run: scenarioGetFunctionCodeLocation},
	{name: "update-config-layer-catalog", run: scenarioUpdateConfigLayerCatalog},
}

func nodeAvailable() bool {
	_, err := exec.LookPath("node")
	return err == nil
}

// runtimeNodeAvailable checks whether the Simulith runtime host can run Node.js handlers.
// Verify may run on a different machine/container than the runtime (e.g. Docker CI).
func runtimeNodeAvailable(env *env) bool {
	if env.simulithEndpoint == "" {
		return nodeAvailable()
	}
	req, err := http.NewRequestWithContext(env.ctx, http.MethodGet, env.simulithEndpoint+"/health", nil)
	if err != nil {
		return nodeAvailable()
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nodeAvailable()
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nodeAvailable()
	}
	var health struct {
		LambdaInvoke map[string]bool `json:"lambdaInvoke"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&health); err != nil {
		return nodeAvailable()
	}
	if health.LambdaInvoke == nil {
		return nodeAvailable()
	}
	if available, ok := health.LambdaInvoke["node"]; ok {
		return available
	}
	return nodeAvailable()
}

// ── function CRUD ─────────────────────────────────────────────────────────────

func scenarioFunctionCRUDLifecycle(env *env) error {
	name := env.functionName("crud")
	zip, err := makeNodeZip(`exports.handler = async () => ({ ok: true });`)
	if err != nil {
		return err
	}
	defer env.cleanupAWSFunction(name)

	if err := createFunctionBoth(env, name, zip); err != nil {
		return err
	}

	simGet, err := env.sim.GetFunction(env.ctx, &awslambda.GetFunctionInput{FunctionName: aws.String(name)})
	if err != nil {
		return fmt.Errorf("simulith get function: %w", err)
	}
	if aws.ToString(simGet.Configuration.FunctionName) != name {
		return fmt.Errorf("simulith: function name mismatch")
	}

	simList, err := env.sim.ListFunctions(env.ctx, &awslambda.ListFunctionsInput{})
	if err != nil {
		return fmt.Errorf("simulith list functions: %w", err)
	}
	if !functionInList(simList.Functions, name) {
		return fmt.Errorf("simulith: function %q not in ListFunctions", name)
	}

	if env.skipAWS {
		return deleteFunctionBoth(env, name)
	}

	awsGet, err := env.aws.GetFunction(env.ctx, &awslambda.GetFunctionInput{FunctionName: aws.String(name)})
	if err != nil {
		return fmt.Errorf("aws get function: %w", err)
	}
	if err := compareGetFunction(awsGet, simGet); err != nil {
		return err
	}

	return deleteFunctionBoth(env, name)
}

// ── invoke ────────────────────────────────────────────────────────────────────

func scenarioInvokeSyncPayload(env *env) error {
	if !runtimeNodeAvailable(env) {
		return newSkipError("node runtime not available on Simulith host PATH")
	}

	name := env.functionName("invoke")
	js := `exports.handler = async (event) => ({ echoed: event });`
	zip, err := makeNodeZip(js)
	if err != nil {
		return err
	}
	defer env.cleanupAWSFunction(name)

	if err := createFunctionBoth(env, name, zip); err != nil {
		return err
	}

	payload := []byte(`{"verify":"invoke-sync"}`)
	simOut, err := invokeSimulithWithRetry(env, name, payload)
	if err != nil {
		return err
	}

	if env.skipAWS {
		return deleteFunctionBoth(env, name)
	}

	awsOut, err := env.aws.Invoke(env.ctx, &awslambda.InvokeInput{
		FunctionName: aws.String(name),
		Payload:      payload,
	})
	if err != nil {
		return fmt.Errorf("aws invoke: %w", err)
	}
	if err := compareInvokeOutputs(awsOut, simOut); err != nil {
		return err
	}

	return deleteFunctionBoth(env, name)
}

// ── async invoke ────────────────────────────────────────────────────────────────

func scenarioInvokeAsyncEvent(env *env) error {
	if !runtimeNodeAvailable(env) {
		return newSkipError("node runtime not available on Simulith host PATH")
	}

	name := env.functionName("async")
	zip, err := makeNodeZip(`exports.handler = async () => ({ async: true });`)
	if err != nil {
		return err
	}
	defer env.cleanupAWSFunction(name)

	if err := createFunctionBoth(env, name, zip); err != nil {
		return err
	}

	out, err := env.sim.Invoke(env.ctx, &awslambda.InvokeInput{
		FunctionName:   aws.String(name),
		Payload:        []byte(`{"verify":"async"}`),
		InvocationType: types.InvocationTypeEvent,
	})
	if err != nil {
		return fmt.Errorf("simulith async invoke: %w", err)
	}
	if out.StatusCode != 202 {
		return fmt.Errorf("simulith: status %d, want 202", out.StatusCode)
	}
	if aws.ToString(out.FunctionError) != "" {
		return fmt.Errorf("simulith async invoke returned function error: %s", aws.ToString(out.FunctionError))
	}

	return deleteFunctionBoth(env, name)
}

// ── function URL ────────────────────────────────────────────────────────────────

func scenarioFunctionURLInvoke(env *env) error {
	if !runtimeNodeAvailable(env) {
		return newSkipError("node runtime not available on Simulith host PATH")
	}

	name := env.functionName("furl")
	zip, err := makeNodeZip(`exports.handler = async (event) => ({ url: true, event });`)
	if err != nil {
		return err
	}
	defer env.cleanupAWSFunction(name)

	if err := createFunctionBoth(env, name, zip); err != nil {
		return err
	}

	cfg, err := env.sim.CreateFunctionUrlConfig(env.ctx, &awslambda.CreateFunctionUrlConfigInput{
		FunctionName: aws.String(name),
		AuthType:     types.FunctionUrlAuthTypeNone,
	})
	if err != nil {
		return fmt.Errorf("simulith create function url: %w", err)
	}
	furl := aws.ToString(cfg.FunctionUrl)
	if furl == "" {
		return fmt.Errorf("simulith: empty FunctionUrl")
	}

	req, err := http.NewRequestWithContext(env.ctx, http.MethodPost, furl, strings.NewReader(`{"via":"url"}`))
	if err != nil {
		return fmt.Errorf("build function url request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return fmt.Errorf("function url invoke: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("function url status %d, want 200", resp.StatusCode)
	}

	return deleteFunctionBoth(env, name)
}

// ── config + layer catalog ──────────────────────────────────────────────────────

func scenarioUpdateConfigLayerCatalog(env *env) error {
	fnName := env.functionName("cfg-layer")
	layerName := env.functionName("cfg-layer-dep")
	defer env.cleanupAWSFunction(fnName)

	fnZip, err := makeNodeZip(`exports.handler = async () => ({});`)
	if err != nil {
		return err
	}
	if err := createFunctionBoth(env, fnName, fnZip); err != nil {
		return err
	}

	layerZip, err := makeNodeLayerZip(
		"nodejs/node_modules/simulith-verify-lib/index.js",
		`module.exports = { ok: true };`,
	)
	if err != nil {
		return err
	}

	if err := exerciseUpdateConfigLayerCatalog(env.ctx, env.sim, fnName, layerName, layerZip); err != nil {
		return fmt.Errorf("simulith: %w", err)
	}
	if env.skipAWS {
		return deleteFunctionBoth(env, fnName)
	}
	if err := exerciseUpdateConfigLayerCatalog(env.ctx, env.aws, fnName, layerName, layerZip); err != nil {
		return fmt.Errorf("aws: %w", err)
	}
	return deleteFunctionBoth(env, fnName)
}

func exerciseUpdateConfigLayerCatalog(ctx context.Context, client *awslambda.Client, fnName, layerName string, layerZip []byte) error {
	if _, err := client.UpdateFunctionConfiguration(ctx, &awslambda.UpdateFunctionConfigurationInput{
		FunctionName: aws.String(fnName),
		Description:  aws.String("verify config layer catalog"),
		Timeout:      aws.Int32(15),
		Environment: &types.Environment{
			Variables: map[string]string{"VERIFY": "531"},
		},
	}); err != nil {
		return fmt.Errorf("update function configuration: %w", err)
	}
	gotFn, err := client.GetFunction(ctx, &awslambda.GetFunctionInput{FunctionName: aws.String(fnName)})
	if err != nil {
		return fmt.Errorf("get function after config update: %w", err)
	}
	cfg := gotFn.Configuration
	if aws.ToString(cfg.Description) != "verify config layer catalog" {
		return fmt.Errorf("description=%q", aws.ToString(cfg.Description))
	}
	if aws.ToInt32(cfg.Timeout) != 15 {
		return fmt.Errorf("timeout=%d", aws.ToInt32(cfg.Timeout))
	}
	if cfg.Environment == nil || cfg.Environment.Variables["VERIFY"] != "531" {
		return fmt.Errorf("environment=%v", cfg.Environment)
	}

	published, err := client.PublishLayerVersion(ctx, &awslambda.PublishLayerVersionInput{
		LayerName:          aws.String(layerName),
		Content:            &types.LayerVersionContentInput{ZipFile: layerZip},
		CompatibleRuntimes: []types.Runtime{types.RuntimeNodejs20x},
	})
	if err != nil {
		return fmt.Errorf("publish layer version: %w", err)
	}
	layerArn := aws.ToString(published.LayerArn)
	version := published.Version
	if layerArn == "" || version == 0 {
		return fmt.Errorf("empty layer publish result")
	}

	layers, err := client.ListLayers(ctx, &awslambda.ListLayersInput{})
	if err != nil {
		return fmt.Errorf("list layers: %w", err)
	}
	if !layerNameInList(layers.Layers, layerName) {
		return fmt.Errorf("layer %q not in ListLayers (%d entries)", layerName, len(layers.Layers))
	}

	versions, err := client.ListLayerVersions(ctx, &awslambda.ListLayerVersionsInput{
		LayerName: aws.String(layerName),
	})
	if err != nil {
		return fmt.Errorf("list layer versions: %w", err)
	}
	if len(versions.LayerVersions) == 0 {
		return fmt.Errorf("no layer versions for %q", layerName)
	}

	layerVersion, err := client.GetLayerVersion(ctx, &awslambda.GetLayerVersionInput{
		LayerName:     aws.String(layerName),
		VersionNumber: aws.Int64(version),
	})
	if err != nil {
		return fmt.Errorf("get layer version: %w", err)
	}
	if aws.ToString(layerVersion.LayerArn) != layerArn {
		return fmt.Errorf("get layer arn=%q want %q", aws.ToString(layerVersion.LayerArn), layerArn)
	}

	if _, err := client.UpdateFunctionConfiguration(ctx, &awslambda.UpdateFunctionConfigurationInput{
		FunctionName: aws.String(fnName),
		Layers:       []string{layerArn},
	}); err != nil {
		return fmt.Errorf("update function layers: %w", err)
	}
	withLayer, err := client.GetFunction(ctx, &awslambda.GetFunctionInput{FunctionName: aws.String(fnName)})
	if err != nil {
		return fmt.Errorf("get function after layer attach: %w", err)
	}
	if len(withLayer.Configuration.Layers) == 0 {
		return fmt.Errorf("expected function layers after attach")
	}

	if _, err := client.DeleteLayerVersion(ctx, &awslambda.DeleteLayerVersionInput{
		LayerName:     aws.String(layerName),
		VersionNumber: aws.Int64(version),
	}); err != nil {
		return fmt.Errorf("delete layer version: %w", err)
	}
	if _, err := client.GetLayerVersion(ctx, &awslambda.GetLayerVersionInput{
		LayerName:     aws.String(layerName),
		VersionNumber: aws.Int64(version),
	}); err == nil {
		return fmt.Errorf("layer version should be gone after delete")
	}
	return nil
}

func layerNameInList(layers []types.LayersListItem, name string) bool {
	for _, l := range layers {
		if aws.ToString(l.LayerName) == name {
			return true
		}
	}
	return false
}

// ── layer invoke ────────────────────────────────────────────────────────────────

func scenarioLayerInvoke(env *env) error {
	if !runtimeNodeAvailable(env) {
		return newSkipError("node runtime not available on Simulith host PATH")
	}

	layerName := env.functionName("layer")
	fnName := env.functionName("layer-fn")

	layerZip, err := makeNodeLayerZip(
		"nodejs/node_modules/simulith-verify-lib/index.js",
		`module.exports = { tag: "from-layer" };`,
	)
	if err != nil {
		return err
	}
	defer env.cleanupAWSFunction(fnName)

	layerOut, err := env.sim.PublishLayerVersion(env.ctx, &awslambda.PublishLayerVersionInput{
		LayerName:          aws.String(layerName),
		Content:            &types.LayerVersionContentInput{ZipFile: layerZip},
		CompatibleRuntimes: []types.Runtime{types.RuntimeNodejs20x},
	})
	if err != nil {
		return fmt.Errorf("simulith publish layer: %w", err)
	}
	layerArn := aws.ToString(layerOut.LayerArn)
	if layerArn == "" {
		return fmt.Errorf("simulith: empty layer ARN")
	}

	fnZip, err := makeNodeZip(`const lib = require('simulith-verify-lib');
exports.handler = async () => ({ tag: lib.tag });`)
	if err != nil {
		return err
	}
	if _, err := env.sim.CreateFunction(env.ctx, &awslambda.CreateFunctionInput{
		FunctionName: aws.String(fnName),
		Runtime:      types.RuntimeNodejs20x,
		Handler:      aws.String(verifyHandler),
		Role:         aws.String(env.roleARN()),
		Code:         &types.FunctionCode{ZipFile: fnZip},
		Layers:       []string{layerArn},
		Timeout:      aws.Int32(verifyFunctionTimeout),
		MemorySize:   aws.Int32(128),
	}); err != nil {
		return fmt.Errorf("simulith create function with layer: %w", err)
	}

	out, err := invokeSimulithWithRetry(env, fnName, []byte(`{}`))
	if err != nil {
		return err
	}
	var payload map[string]any
	if err := json.Unmarshal(out.Payload, &payload); err != nil {
		return fmt.Errorf("decode invoke payload: %w", err)
	}
	if payload["tag"] != "from-layer" {
		return fmt.Errorf("simulith: unexpected payload %v", payload)
	}

	// Function exists only on Simulith (layer published there); dual-client AWS target has no copy.
	if _, err := env.sim.DeleteFunction(env.ctx, &awslambda.DeleteFunctionInput{FunctionName: aws.String(fnName)}); err != nil {
		return fmt.Errorf("simulith delete function: %w", err)
	}
	return nil
}

// ── update code ─────────────────────────────────────────────────────────────────

func scenarioUpdateFunctionCode(env *env) error {
	name := env.functionName("update-code")
	zipV1, err := makeNodeZip(`exports.handler = async () => ({ version: 1 });`)
	if err != nil {
		return err
	}
	defer env.cleanupAWSFunction(name)

	if err := createFunctionBoth(env, name, zipV1); err != nil {
		return err
	}

	simBefore, err := env.sim.GetFunction(env.ctx, &awslambda.GetFunctionInput{FunctionName: aws.String(name)})
	if err != nil {
		return fmt.Errorf("simulith get function before update: %w", err)
	}
	shaBefore := aws.ToString(simBefore.Configuration.CodeSha256)

	zipV2, err := makeNodeZip(`exports.handler = async () => ({ version: 2 });`)
	if err != nil {
		return err
	}
	if err := updateFunctionCodeBoth(env, name, zipV2); err != nil {
		return err
	}

	simAfter, err := env.sim.GetFunction(env.ctx, &awslambda.GetFunctionInput{FunctionName: aws.String(name)})
	if err != nil {
		return fmt.Errorf("simulith get function after update: %w", err)
	}
	shaAfter := aws.ToString(simAfter.Configuration.CodeSha256)
	if shaAfter == "" || shaAfter == shaBefore {
		return fmt.Errorf("simulith: CodeSha256 did not change after update")
	}

	if env.skipAWS {
		return deleteFunctionBoth(env, name)
	}

	awsAfter, err := env.aws.GetFunction(env.ctx, &awslambda.GetFunctionInput{FunctionName: aws.String(name)})
	if err != nil {
		return fmt.Errorf("aws get function after update: %w", err)
	}
	if aws.ToString(awsAfter.Configuration.CodeSha256) == shaBefore {
		return fmt.Errorf("aws: CodeSha256 did not change after update")
	}

	return deleteFunctionBoth(env, name)
}

// ── ESM + SQS ───────────────────────────────────────────────────────────────────

func scenarioESMSQSLifecycle(env *env) error {
	fnName := env.functionName("esm")
	queueName := env.queueName("esm")

	zip, err := makeNodeZip(`exports.handler = async () => ({ esm: true });`)
	if err != nil {
		return err
	}
	defer env.cleanupAWSFunction(fnName)
	defer env.cleanupAWSQueue(queueName)

	if err := createFunctionBoth(env, fnName, zip); err != nil {
		return err
	}

	simQueueURL, err := createQueueSim(env, queueName)
	if err != nil {
		return err
	}
	defer deleteQueueSim(env, simQueueURL)

	simQueueARN, err := queueARN(env.simSQS, env.ctx, simQueueURL)
	if err != nil {
		return fmt.Errorf("simulith queue arn: %w", err)
	}

	simESM, err := env.sim.CreateEventSourceMapping(env.ctx, &awslambda.CreateEventSourceMappingInput{
		FunctionName:   aws.String(fnName),
		EventSourceArn: aws.String(simQueueARN),
		BatchSize:      aws.Int32(10),
	})
	if err != nil {
		return fmt.Errorf("simulith create esm: %w", err)
	}
	uuid := aws.ToString(simESM.UUID)
	if uuid == "" {
		return fmt.Errorf("simulith: empty ESM UUID")
	}

	simList, err := env.sim.ListEventSourceMappings(env.ctx, &awslambda.ListEventSourceMappingsInput{
		FunctionName: aws.String(fnName),
	})
	if err != nil {
		return fmt.Errorf("simulith list esm: %w", err)
	}
	if !esmInList(simList.EventSourceMappings, uuid) {
		return fmt.Errorf("simulith: ESM %q not in list", uuid)
	}

	simGet, err := env.sim.GetEventSourceMapping(env.ctx, &awslambda.GetEventSourceMappingInput{UUID: aws.String(uuid)})
	if err != nil {
		return fmt.Errorf("simulith get esm: %w", err)
	}
	if aws.ToString(simGet.EventSourceArn) != simQueueARN {
		return fmt.Errorf("simulith: ESM EventSourceArn mismatch")
	}

	if _, err := env.sim.DeleteEventSourceMapping(env.ctx, &awslambda.DeleteEventSourceMappingInput{UUID: aws.String(uuid)}); err != nil {
		return fmt.Errorf("simulith delete esm: %w", err)
	}

	if env.skipAWS {
		return deleteFunctionBoth(env, fnName)
	}

	awsQueueURL, err := createQueueAWS(env, queueName)
	if err != nil {
		return err
	}
	defer deleteQueueAWS(env, awsQueueURL)

	awsQueueARN, err := queueARN(env.awsSQS, env.ctx, awsQueueURL)
	if err != nil {
		return fmt.Errorf("aws queue arn: %w", err)
	}

	awsESM, err := env.aws.CreateEventSourceMapping(env.ctx, &awslambda.CreateEventSourceMappingInput{
		FunctionName:   aws.String(fnName),
		EventSourceArn: aws.String(awsQueueARN),
		BatchSize:      aws.Int32(10),
	})
	if err != nil {
		return fmt.Errorf("aws create esm: %w", err)
	}
	awsUUID := aws.ToString(awsESM.UUID)

	awsList, err := env.aws.ListEventSourceMappings(env.ctx, &awslambda.ListEventSourceMappingsInput{
		FunctionName: aws.String(fnName),
	})
	if err != nil {
		return fmt.Errorf("aws list esm: %w", err)
	}
	if !esmInList(awsList.EventSourceMappings, awsUUID) {
		return fmt.Errorf("aws: ESM %q not in list", awsUUID)
	}

	awsGet, err := env.aws.GetEventSourceMapping(env.ctx, &awslambda.GetEventSourceMappingInput{UUID: aws.String(awsUUID)})
	if err != nil {
		return fmt.Errorf("aws get esm: %w", err)
	}
	if err := compareESMOutputs(awsGet, simGet); err != nil {
		return err
	}

	if _, err := env.aws.DeleteEventSourceMapping(env.ctx, &awslambda.DeleteEventSourceMappingInput{UUID: aws.String(awsUUID)}); err != nil {
		return fmt.Errorf("aws delete esm: %w", err)
	}

	return deleteFunctionBoth(env, fnName)
}

// ── list after create ───────────────────────────────────────────────────────────

func scenarioListFunctionsAfterCreate(env *env) error {
	name := env.functionName("list")
	zip, err := makeNodeZip(`exports.handler = async () => ({});`)
	if err != nil {
		return err
	}
	defer env.cleanupAWSFunction(name)

	if err := createFunctionBoth(env, name, zip); err != nil {
		return err
	}

	simList, err := env.sim.ListFunctions(env.ctx, &awslambda.ListFunctionsInput{})
	if err != nil {
		return fmt.Errorf("simulith list functions: %w", err)
	}
	if !functionInList(simList.Functions, name) {
		return fmt.Errorf("simulith: function %q not found after create", name)
	}

	if env.skipAWS {
		return deleteFunctionBoth(env, name)
	}

	awsList, err := env.aws.ListFunctions(env.ctx, &awslambda.ListFunctionsInput{})
	if err != nil {
		return fmt.Errorf("aws list functions: %w", err)
	}
	if !functionInList(awsList.Functions, name) {
		return fmt.Errorf("aws: function %q not found after create", name)
	}

	return deleteFunctionBoth(env, name)
}

// ── get code location ───────────────────────────────────────────────────────────

func scenarioGetFunctionCodeLocation(env *env) error {
	name := env.functionName("code-loc")
	zip, err := makeNodeZip(`exports.handler = async () => ({});`)
	if err != nil {
		return err
	}
	defer env.cleanupAWSFunction(name)

	if err := createFunctionBoth(env, name, zip); err != nil {
		return err
	}

	simOut, err := env.sim.GetFunction(env.ctx, &awslambda.GetFunctionInput{FunctionName: aws.String(name)})
	if err != nil {
		return fmt.Errorf("simulith get function: %w", err)
	}
	if simOut.Code == nil || aws.ToString(simOut.Code.Location) == "" {
		return fmt.Errorf("simulith: missing Code.Location")
	}
	if simOut.Configuration == nil || aws.ToString(simOut.Configuration.FunctionName) != name {
		return fmt.Errorf("simulith: missing or wrong Configuration")
	}

	if env.skipAWS {
		return deleteFunctionBoth(env, name)
	}

	awsOut, err := env.aws.GetFunction(env.ctx, &awslambda.GetFunctionInput{FunctionName: aws.String(name)})
	if err != nil {
		return fmt.Errorf("aws get function: %w", err)
	}
	if awsOut.Code == nil || aws.ToString(awsOut.Code.Location) == "" {
		return fmt.Errorf("aws: missing Code.Location")
	}

	return deleteFunctionBoth(env, name)
}

// ── helpers ─────────────────────────────────────────────────────────────────────

func invokeSimulithWithRetry(env *env, name string, payload []byte) (*awslambda.InvokeOutput, error) {
	var last *awslambda.InvokeOutput
	var lastErr error
	for attempt := 1; attempt <= verifyInvokeAttempts; attempt++ {
		out, err := env.sim.Invoke(env.ctx, &awslambda.InvokeInput{
			FunctionName: aws.String(name),
			Payload:      payload,
		})
		if err != nil {
			lastErr = err
			if attempt < verifyInvokeAttempts {
				time.Sleep(500 * time.Millisecond)
			}
			continue
		}
		if out.StatusCode != 200 {
			return nil, fmt.Errorf("simulith: status %d, want 200", out.StatusCode)
		}
		if aws.ToString(out.FunctionError) == "" {
			return out, nil
		}
		last = out
		if attempt < verifyInvokeAttempts {
			time.Sleep(500 * time.Millisecond)
		}
	}
	if lastErr != nil {
		return nil, fmt.Errorf("simulith invoke: %w", lastErr)
	}
	if last != nil {
		return nil, fmt.Errorf("simulith function error: %s (payload: %s)",
			aws.ToString(last.FunctionError), string(last.Payload))
	}
	return nil, fmt.Errorf("simulith invoke: no attempts completed")
}

func createFunctionBoth(env *env, name string, zip []byte) error {
	in := &awslambda.CreateFunctionInput{
		FunctionName: aws.String(name),
		Runtime:      types.RuntimeNodejs20x,
		Handler:      aws.String(verifyHandler),
		Role:         aws.String(env.roleARN()),
		Code:         &types.FunctionCode{ZipFile: zip},
		Timeout:      aws.Int32(verifyFunctionTimeout),
		MemorySize:   aws.Int32(128),
	}
	var lastErr error
	for attempt := 1; attempt <= 3; attempt++ {
		if _, err := env.sim.CreateFunction(env.ctx, in); err != nil {
			lastErr = err
			if attempt < 3 && isRetryableSQLiteVerifyErr(err) {
				time.Sleep(50 * time.Millisecond)
				continue
			}
			return fmt.Errorf("simulith create function: %w", err)
		}
		lastErr = nil
		break
	}
	if lastErr != nil {
		return fmt.Errorf("simulith create function: %w", lastErr)
	}
	if env.skipAWS {
		return nil
	}
	if _, err := env.aws.CreateFunction(env.ctx, in); err != nil {
		return fmt.Errorf("aws create function: %w", err)
	}
	env.registerAWSFunction(name)
	return nil
}

func updateFunctionCodeBoth(env *env, name string, zip []byte) error {
	in := &awslambda.UpdateFunctionCodeInput{
		FunctionName: aws.String(name),
		ZipFile:      zip,
	}
	if _, err := env.sim.UpdateFunctionCode(env.ctx, in); err != nil {
		return fmt.Errorf("simulith update function code: %w", err)
	}
	if env.skipAWS {
		return nil
	}
	if _, err := env.aws.UpdateFunctionCode(env.ctx, in); err != nil {
		return fmt.Errorf("aws update function code: %w", err)
	}
	return nil
}

func deleteFunctionBoth(env *env, name string) error {
	if _, err := env.sim.DeleteFunction(env.ctx, &awslambda.DeleteFunctionInput{FunctionName: aws.String(name)}); err != nil {
		return fmt.Errorf("simulith delete function: %w", err)
	}
	if env.skipAWS {
		return nil
	}
	if _, err := env.aws.DeleteFunction(env.ctx, &awslambda.DeleteFunctionInput{FunctionName: aws.String(name)}); err != nil {
		return fmt.Errorf("aws delete function: %w", err)
	}
	env.untrackAWSFunction(name)
	return nil
}

func (env *env) cleanupAWSFunction(name string) {
	if env.skipAWS || env.skipAWSCleanup || env.aws == nil {
		return
	}
	if _, err := env.aws.DeleteFunction(env.ctx, &awslambda.DeleteFunctionInput{FunctionName: aws.String(name)}); err != nil {
		fmt.Fprintf(env.output, "  warn: could not delete AWS function %q: %v\n", name, err)
		if env.strictCleanup {
			env.cleanupFailed = append(env.cleanupFailed, "function:"+name)
		}
		return
	}
	env.untrackAWSFunction(name)
}

func createQueueSim(env *env, name string) (string, error) {
	var lastErr error
	for attempt := 1; attempt <= 3; attempt++ {
		out, err := env.simSQS.CreateQueue(env.ctx, &sqs.CreateQueueInput{QueueName: aws.String(name)})
		if err != nil {
			lastErr = err
			if attempt < 3 && isRetryableSQLiteVerifyErr(err) {
				time.Sleep(50 * time.Millisecond)
				continue
			}
			return "", fmt.Errorf("simulith create queue: %w", err)
		}
		return aws.ToString(out.QueueUrl), nil
	}
	return "", fmt.Errorf("simulith create queue: %w", lastErr)
}

func createQueueAWS(env *env, name string) (string, error) {
	out, err := env.awsSQS.CreateQueue(env.ctx, &sqs.CreateQueueInput{QueueName: aws.String(name)})
	if err != nil {
		return "", fmt.Errorf("aws create queue: %w", err)
	}
	env.registerAWSQueue(name)
	return aws.ToString(out.QueueUrl), nil
}

func deleteQueueSim(env *env, url string) {
	if url == "" {
		return
	}
	_, _ = env.simSQS.DeleteQueue(env.ctx, &sqs.DeleteQueueInput{QueueUrl: aws.String(url)})
}

func deleteQueueAWS(env *env, url string) {
	if env.skipAWS || url == "" {
		return
	}
	if _, err := env.awsSQS.DeleteQueue(env.ctx, &sqs.DeleteQueueInput{QueueUrl: aws.String(url)}); err != nil {
		fmt.Fprintf(env.output, "  warn: could not delete AWS queue %q: %v\n", url, err)
	}
}

func (env *env) cleanupAWSQueue(name string) {
	if env.skipAWS || env.skipAWSCleanup || env.awsSQS == nil {
		return
	}
	out, err := env.awsSQS.GetQueueUrl(env.ctx, &sqs.GetQueueUrlInput{QueueName: aws.String(name)})
	if err != nil {
		fmt.Fprintf(env.output, "  warn: could not resolve AWS queue %q: %v\n", name, err)
		if env.strictCleanup {
			env.cleanupFailed = append(env.cleanupFailed, "queue:"+name)
		}
		return
	}
	if _, err := env.awsSQS.DeleteQueue(env.ctx, &sqs.DeleteQueueInput{QueueUrl: out.QueueUrl}); err != nil {
		fmt.Fprintf(env.output, "  warn: could not delete AWS queue %q: %v\n", name, err)
		if env.strictCleanup {
			env.cleanupFailed = append(env.cleanupFailed, "queue:"+name)
		}
		return
	}
	env.untrackAWSQueue(name)
}

func queueARN(client *sqs.Client, ctx context.Context, queueURL string) (string, error) {
	out, err := client.GetQueueAttributes(ctx, &sqs.GetQueueAttributesInput{
		QueueUrl:       aws.String(queueURL),
		AttributeNames: []sqstypes.QueueAttributeName{sqstypes.QueueAttributeNameQueueArn},
	})
	if err != nil {
		return "", err
	}
	arn := out.Attributes[string(sqstypes.QueueAttributeNameQueueArn)]
	if arn == "" {
		return "", fmt.Errorf("empty QueueArn attribute")
	}
	return arn, nil
}

func functionInList(fns []types.FunctionConfiguration, name string) bool {
	for _, fn := range fns {
		if aws.ToString(fn.FunctionName) == name {
			return true
		}
	}
	return false
}

func esmInList(mappings []types.EventSourceMappingConfiguration, uuid string) bool {
	for _, m := range mappings {
		if aws.ToString(m.UUID) == uuid {
			return true
		}
	}
	return false
}

func compareGetFunction(awsOut, simOut *awslambda.GetFunctionOutput) error {
	awsJSON, err := compare.MarshalOutput(awsOut.Configuration)
	if err != nil {
		return fmt.Errorf("marshal aws configuration: %w", err)
	}
	simJSON, err := compare.MarshalOutput(simOut.Configuration)
	if err != nil {
		return fmt.Errorf("marshal simulith configuration: %w", err)
	}
	na, err := compare.NormalizeLambda(awsJSON)
	if err != nil {
		return fmt.Errorf("normalize aws: %w", err)
	}
	nb, err := compare.NormalizeLambda(simJSON)
	if err != nil {
		return fmt.Errorf("normalize simulith: %w", err)
	}
	ok, diff, detail := compare.EqualLambdaWithDetail(na, nb)
	if !ok {
		return newDiffError(diff, detail)
	}
	return nil
}

func compareInvokeOutputs(awsOut, simOut *awslambda.InvokeOutput) error {
	if awsOut.StatusCode != simOut.StatusCode {
		return fmt.Errorf("status code mismatch: aws=%d simulith=%d", awsOut.StatusCode, simOut.StatusCode)
	}
	awsPayload := awsOut.Payload
	simPayload := simOut.Payload

	na, err := compare.NormalizeLambdaInvokePayload(awsPayload)
	if err != nil {
		return fmt.Errorf("normalize aws payload: %w", err)
	}
	nb, err := compare.NormalizeLambdaInvokePayload(simPayload)
	if err != nil {
		return fmt.Errorf("normalize simulith payload: %w", err)
	}
	ok, diff, detail := compare.EqualLambdaWithDetail(na, nb)
	if !ok {
		return newDiffError(diff, detail)
	}
	return nil
}

func compareESMOutputs(awsOut, simOut *awslambda.GetEventSourceMappingOutput) error {
	awsJSON, err := compare.MarshalOutput(esmCompareShape(awsOut))
	if err != nil {
		return fmt.Errorf("marshal aws esm: %w", err)
	}
	simJSON, err := compare.MarshalOutput(esmCompareShape(simOut))
	if err != nil {
		return fmt.Errorf("marshal simulith esm: %w", err)
	}
	na, err := compare.NormalizeLambdaESM(awsJSON)
	if err != nil {
		return fmt.Errorf("normalize aws esm: %w", err)
	}
	nb, err := compare.NormalizeLambdaESM(simJSON)
	if err != nil {
		return fmt.Errorf("normalize simulith esm: %w", err)
	}
	ok, diff, detail := compare.EqualLambdaWithDetail(na, nb)
	if !ok {
		return newDiffError(diff, detail)
	}
	return nil
}

func esmCompareShape(out *awslambda.GetEventSourceMappingOutput) map[string]any {
	if out == nil {
		return nil
	}
	return map[string]any{
		"State":     aws.ToString(out.State),
		"BatchSize": aws.ToInt32(out.BatchSize),
	}
}

func isRetryableSQLiteVerifyErr(err error) bool {
	if err == nil {
		return false
	}
	msg := err.Error()
	return strings.Contains(msg, "database is locked") ||
		strings.Contains(msg, "SQLITE_BUSY") ||
		strings.Contains(msg, "failed to load queue metadata") ||
		strings.Contains(msg, "failed to check function existence")
}

// AllScenarios returns scenario names (used in tests to validate counts).
func AllScenarios() []string {
	names := make([]string, len(allScenarios))
	for i, sc := range allScenarios {
		names[i] = sc.name
	}
	return names
}
