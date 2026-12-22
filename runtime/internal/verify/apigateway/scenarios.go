package apigateway

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os/exec"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	awsapigateway "github.com/aws/aws-sdk-go-v2/service/apigateway"
	apigatewaytypes "github.com/aws/aws-sdk-go-v2/service/apigateway/types"
	awslambda "github.com/aws/aws-sdk-go-v2/service/lambda"
	lambdatypes "github.com/aws/aws-sdk-go-v2/service/lambda/types"
	"github.com/simulith/simulith/runtime/internal/verify/compare"
)

type scenario struct {
	name string
	run  func(*env) error
}

var allScenarios = []scenario{
	{name: "rest-api-crud-lifecycle", run: scenarioRestAPICRUDLifecycle},
	{name: "proxy-integration-lifecycle", run: scenarioProxyIntegrationLifecycle},
	{name: "deployment-stage-lifecycle", run: scenarioDeploymentStageLifecycle},
	{name: "stage-http-invoke", run: scenarioStageHTTPInvoke},
	{name: "terraform-refresh-destroy", run: scenarioTerraformRefreshDestroy},
}

const verifyHandler = "index.handler"

func nodeAvailable() bool {
	_, err := exec.LookPath("node")
	return err == nil
}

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

func scenarioRestAPICRUDLifecycle(env *env) error {
	name := env.apiName("crud")
	defer env.cleanupAWSRestAPIByName(name)

	simOut, err := env.sim.CreateRestApi(env.ctx, &awsapigateway.CreateRestApiInput{
		Name:        aws.String(name),
		Description: aws.String("simulith verify"),
	})
	if err != nil {
		return fmt.Errorf("simulith create rest api: %w", err)
	}
	simID := aws.ToString(simOut.Id)
	if simID == "" {
		return fmt.Errorf("simulith: empty rest api id")
	}

	simGet, err := env.sim.GetRestApi(env.ctx, &awsapigateway.GetRestApiInput{RestApiId: aws.String(simID)})
	if err != nil {
		return fmt.Errorf("simulith get rest api: %w", err)
	}
	if aws.ToString(simGet.Name) != name {
		return fmt.Errorf("simulith: name mismatch")
	}

	simList, err := env.sim.GetRestApis(env.ctx, &awsapigateway.GetRestApisInput{})
	if err != nil {
		return fmt.Errorf("simulith list rest apis: %w", err)
	}
	if !restAPIInList(simList.Items, simID) {
		return fmt.Errorf("simulith: rest api %q not in list", simID)
	}

	if env.skipAWS {
		if _, err := env.sim.DeleteRestApi(env.ctx, &awsapigateway.DeleteRestApiInput{RestApiId: aws.String(simID)}); err != nil {
			return fmt.Errorf("simulith delete rest api: %w", err)
		}
		return nil
	}

	awsOut, err := env.aws.CreateRestApi(env.ctx, &awsapigateway.CreateRestApiInput{
		Name:        aws.String(name),
		Description: aws.String("simulith verify"),
	})
	if err != nil {
		return fmt.Errorf("aws create rest api: %w", err)
	}
	awsID := aws.ToString(awsOut.Id)
	env.registerAWSRestAPI(awsID)

	awsGet, err := env.aws.GetRestApi(env.ctx, &awsapigateway.GetRestApiInput{RestApiId: aws.String(awsID)})
	if err != nil {
		return fmt.Errorf("aws get rest api: %w", err)
	}
	if err := compareRestAPI(awsGet, simGet); err != nil {
		return err
	}

	return deleteRestAPIBoth(env, simID, awsID)
}

func scenarioProxyIntegrationLifecycle(env *env) error {
	name := env.apiName("proxy")
	defer env.cleanupAWSRestAPIByName(name)

	simAPI, err := createRestAPISim(env, name)
	if err != nil {
		return err
	}
	simInt, err := setupProxyIntegrationSim(env, simAPI, "echo-fn")
	if err != nil {
		return err
	}

	if env.skipAWS {
		return deleteRestAPISim(env, simAPI.id)
	}

	awsAPI, err := createRestAPIAWS(env, name)
	if err != nil {
		return err
	}
	awsInt, err := setupProxyIntegrationAWS(env, awsAPI, "echo-fn")
	if err != nil {
		return err
	}
	if err := compareIntegrationOutput(awsInt, simInt); err != nil {
		return err
	}

	return deleteRestAPIBoth(env, simAPI.id, awsAPI.id)
}

func scenarioDeploymentStageLifecycle(env *env) error {
	name := env.apiName("stage")
	defer env.cleanupAWSRestAPIByName(name)

	simAPI, err := createRestAPISim(env, name)
	if err != nil {
		return err
	}
	if _, err := setupProxyIntegrationSim(env, simAPI, "noop-fn"); err != nil {
		return err
	}

	simDep, err := env.sim.CreateDeployment(env.ctx, &awsapigateway.CreateDeploymentInput{
		RestApiId: aws.String(simAPI.id),
	})
	if err != nil {
		return fmt.Errorf("simulith create deployment: %w", err)
	}
	depID := aws.ToString(simDep.Id)
	if depID == "" {
		return fmt.Errorf("simulith: empty deployment id")
	}

	simStage, err := env.sim.CreateStage(env.ctx, &awsapigateway.CreateStageInput{
		RestApiId:    aws.String(simAPI.id),
		StageName:    aws.String("dev"),
		DeploymentId: aws.String(depID),
	})
	if err != nil {
		return fmt.Errorf("simulith create stage: %w", err)
	}
	if aws.ToString(simStage.StageName) != "dev" {
		return fmt.Errorf("simulith: stage name mismatch")
	}

	if env.skipAWS {
		return deleteRestAPISim(env, simAPI.id)
	}

	awsAPI, err := createRestAPIAWS(env, name)
	if err != nil {
		return err
	}
	if _, err := setupProxyIntegrationAWS(env, awsAPI, "noop-fn"); err != nil {
		return err
	}

	awsDep, err := env.aws.CreateDeployment(env.ctx, &awsapigateway.CreateDeploymentInput{
		RestApiId: aws.String(awsAPI.id),
	})
	if err != nil {
		return fmt.Errorf("aws create deployment: %w", err)
	}

	awsStage, err := env.aws.CreateStage(env.ctx, &awsapigateway.CreateStageInput{
		RestApiId:    aws.String(awsAPI.id),
		StageName:    aws.String("dev"),
		DeploymentId: aws.String(aws.ToString(awsDep.Id)),
	})
	if err != nil {
		return fmt.Errorf("aws create stage: %w", err)
	}
	if err := compareStage(awsStage, simStage); err != nil {
		return err
	}

	return deleteRestAPIBoth(env, simAPI.id, awsAPI.id)
}

func scenarioStageHTTPInvoke(env *env) error {
	if !runtimeNodeAvailable(env) {
		return newSkipError("node runtime not available on Simulith host PATH")
	}

	fnName := env.apiName("fn")
	apiName := env.apiName("invoke")
	defer env.cleanupAWSFunction(fnName)
	defer env.cleanupAWSRestAPIByName(apiName)

	js := `exports.handler = async (event) => ({
  statusCode: 200,
  headers: { "Content-Type": "application/json" },
  body: JSON.stringify({ via: "apigw-verify", path: event.path || event.rawPath || "" })
});`
	zip, err := makeNodeZip(js)
	if err != nil {
		return err
	}

	if err := createLambdaSim(env, fnName, zip); err != nil {
		return err
	}
	defer deleteLambdaSim(env, fnName)

	simAPI, err := createRestAPISim(env, apiName)
	if err != nil {
		return err
	}
	if _, err := setupProxyIntegrationSim(env, simAPI, fnName); err != nil {
		return err
	}
	simDep, err := env.sim.CreateDeployment(env.ctx, &awsapigateway.CreateDeploymentInput{
		RestApiId: aws.String(simAPI.id),
	})
	if err != nil {
		return fmt.Errorf("simulith create deployment: %w", err)
	}
	if _, err := env.sim.CreateStage(env.ctx, &awsapigateway.CreateStageInput{
		RestApiId:    aws.String(simAPI.id),
		StageName:    aws.String("dev"),
		DeploymentId: aws.String(aws.ToString(simDep.Id)),
	}); err != nil {
		return fmt.Errorf("simulith create stage: %w", err)
	}

	simBody, err := invokeSimulithStage(env, simAPI.id, "dev", "hello")
	if err != nil {
		return err
	}

	if env.skipAWS {
		return deleteRestAPISim(env, simAPI.id)
	}

	if err := createLambdaAWS(env, fnName, zip); err != nil {
		return err
	}

	awsAPI, err := createRestAPIAWS(env, apiName)
	if err != nil {
		return err
	}
	if _, err := setupProxyIntegrationAWS(env, awsAPI, fnName); err != nil {
		return err
	}

	account := accountFromRoleARN(env.roleARN())
	sourceARN := fmt.Sprintf("arn:aws:execute-api:%s:%s:%s/*/*", env.region, account, awsAPI.id)
	if _, err := env.awsLambda.AddPermission(env.ctx, &awslambda.AddPermissionInput{
		FunctionName: aws.String(fnName),
		StatementId:  aws.String("apigw-verify"),
		Action:       aws.String("lambda:InvokeFunction"),
		Principal:    aws.String("apigateway.amazonaws.com"),
		SourceArn:    aws.String(sourceARN),
	}); err != nil {
		return fmt.Errorf("aws add lambda permission: %w", err)
	}

	awsDep, err := env.aws.CreateDeployment(env.ctx, &awsapigateway.CreateDeploymentInput{
		RestApiId: aws.String(awsAPI.id),
	})
	if err != nil {
		return fmt.Errorf("aws create deployment: %w", err)
	}
	if _, err := env.aws.CreateStage(env.ctx, &awsapigateway.CreateStageInput{
		RestApiId:    aws.String(awsAPI.id),
		StageName:    aws.String("dev"),
		DeploymentId: aws.String(aws.ToString(awsDep.Id)),
	}); err != nil {
		return fmt.Errorf("aws create stage: %w", err)
	}

	time.Sleep(2 * time.Second)

	awsBody, err := invokeAWSStage(env, awsAPI.id, "dev", "hello")
	if err != nil {
		return err
	}

	if err := compareInvokeBodies(awsBody, simBody); err != nil {
		return err
	}

	return deleteRestAPIBoth(env, simAPI.id, awsAPI.id)
}

func scenarioTerraformRefreshDestroy(env *env) error {
	apiName := env.apiName("refresh")
	fnName := env.apiName("refresh-fn")
	stageName := "dev"
	statementID := "apigw-refresh-verify"
	defer env.cleanupAWSFunction(fnName)
	defer env.cleanupAWSRestAPIByName(apiName)

	zip, err := makeNodeZip(`exports.handler = async () => ({ statusCode: 200, body: "ok" });`)
	if err != nil {
		return err
	}
	if err := createLambdaSim(env, fnName, zip); err != nil {
		return err
	}
	defer deleteLambdaSim(env, fnName)

	simAPI, err := createRestAPISim(env, apiName)
	if err != nil {
		return err
	}
	if _, err := setupProxyIntegrationSim(env, simAPI, fnName); err != nil {
		return err
	}
	simDep, err := env.sim.CreateDeployment(env.ctx, &awsapigateway.CreateDeploymentInput{
		RestApiId: aws.String(simAPI.id),
	})
	if err != nil {
		return fmt.Errorf("simulith create deployment: %w", err)
	}
	depID := aws.ToString(simDep.Id)
	if _, err := env.sim.CreateStage(env.ctx, &awsapigateway.CreateStageInput{
		RestApiId:    aws.String(simAPI.id),
		StageName:    aws.String(stageName),
		DeploymentId: aws.String(depID),
	}); err != nil {
		return fmt.Errorf("simulith create stage: %w", err)
	}

	if err := exerciseTerraformRefreshDestroy(env, env.sim, env.simLambda, simAPI, fnName, depID, stageName, statementID); err != nil {
		return fmt.Errorf("simulith: %w", err)
	}
	if env.skipAWS {
		return nil
	}

	if err := createLambdaAWS(env, fnName, zip); err != nil {
		return err
	}
	awsAPI, err := createRestAPIAWS(env, apiName)
	if err != nil {
		return err
	}
	if _, err := setupProxyIntegrationAWS(env, awsAPI, fnName); err != nil {
		return err
	}
	awsDep, err := env.aws.CreateDeployment(env.ctx, &awsapigateway.CreateDeploymentInput{
		RestApiId: aws.String(awsAPI.id),
	})
	if err != nil {
		return fmt.Errorf("aws create deployment: %w", err)
	}
	if _, err := env.aws.CreateStage(env.ctx, &awsapigateway.CreateStageInput{
		RestApiId:    aws.String(awsAPI.id),
		StageName:    aws.String(stageName),
		DeploymentId: aws.String(aws.ToString(awsDep.Id)),
	}); err != nil {
		return fmt.Errorf("aws create stage: %w", err)
	}
	if err := exerciseTerraformRefreshDestroy(env, env.aws, env.awsLambda, awsAPI, fnName, aws.ToString(awsDep.Id), stageName, statementID); err != nil {
		return fmt.Errorf("aws: %w", err)
	}
	env.untrackAWSRestAPI(awsAPI.id)
	return nil
}

func exerciseTerraformRefreshDestroy(
	env *env,
	agw *awsapigateway.Client,
	lambdaClient *awslambda.Client,
	api *restAPISetup,
	fnName, depID, stageName, statementID string,
) error {
	if lambdaClient == nil {
		return fmt.Errorf("lambda client required")
	}
	resources, err := agw.GetResources(env.ctx, &awsapigateway.GetResourcesInput{
		RestApiId: aws.String(api.id),
	})
	if err != nil {
		return fmt.Errorf("get resources: %w", err)
	}
	if !resourceListed(resources.Items, api.proxyResourceID) {
		return fmt.Errorf("proxy resource %q not listed", api.proxyResourceID)
	}
	if _, err := agw.GetResource(env.ctx, &awsapigateway.GetResourceInput{
		RestApiId:  aws.String(api.id),
		ResourceId: aws.String(api.proxyResourceID),
	}); err != nil {
		return fmt.Errorf("get resource: %w", err)
	}
	if _, err := agw.GetMethod(env.ctx, &awsapigateway.GetMethodInput{
		RestApiId:  aws.String(api.id),
		ResourceId: aws.String(api.proxyResourceID),
		HttpMethod: aws.String("ANY"),
	}); err != nil {
		return fmt.Errorf("get method: %w", err)
	}
	if _, err := agw.GetIntegration(env.ctx, &awsapigateway.GetIntegrationInput{
		RestApiId:  aws.String(api.id),
		ResourceId: aws.String(api.proxyResourceID),
		HttpMethod: aws.String("ANY"),
	}); err != nil {
		return fmt.Errorf("get integration: %w", err)
	}
	if _, err := agw.GetDeployment(env.ctx, &awsapigateway.GetDeploymentInput{
		RestApiId:    aws.String(api.id),
		DeploymentId: aws.String(depID),
	}); err != nil {
		return fmt.Errorf("get deployment: %w", err)
	}
	if _, err := agw.GetStage(env.ctx, &awsapigateway.GetStageInput{
		RestApiId: aws.String(api.id),
		StageName: aws.String(stageName),
	}); err != nil {
		return fmt.Errorf("get stage: %w", err)
	}

	account := accountFromRoleARN(env.roleARN())
	sourceARN := fmt.Sprintf("arn:aws:execute-api:%s:%s:%s/*/*", env.region, account, api.id)
	if _, err := lambdaClient.AddPermission(env.ctx, &awslambda.AddPermissionInput{
		FunctionName: aws.String(fnName),
		StatementId:  aws.String(statementID),
		Action:       aws.String("lambda:InvokeFunction"),
		Principal:    aws.String("apigateway.amazonaws.com"),
		SourceArn:    aws.String(sourceARN),
	}); err != nil {
		return fmt.Errorf("add permission: %w", err)
	}
	policy, err := lambdaClient.GetPolicy(env.ctx, &awslambda.GetPolicyInput{
		FunctionName: aws.String(fnName),
	})
	if err != nil {
		return fmt.Errorf("get policy: %w", err)
	}
	if policy.Policy == nil || !strings.Contains(aws.ToString(policy.Policy), statementID) {
		return fmt.Errorf("policy missing statement %q", statementID)
	}

	if _, err := agw.DeleteStage(env.ctx, &awsapigateway.DeleteStageInput{
		RestApiId: aws.String(api.id),
		StageName: aws.String(stageName),
	}); err != nil {
		return fmt.Errorf("delete stage: %w", err)
	}
	if _, err := agw.DeleteDeployment(env.ctx, &awsapigateway.DeleteDeploymentInput{
		RestApiId:    aws.String(api.id),
		DeploymentId: aws.String(depID),
	}); err != nil {
		return fmt.Errorf("delete deployment: %w", err)
	}
	if _, err := agw.DeleteIntegration(env.ctx, &awsapigateway.DeleteIntegrationInput{
		RestApiId:  aws.String(api.id),
		ResourceId: aws.String(api.proxyResourceID),
		HttpMethod: aws.String("ANY"),
	}); err != nil {
		return fmt.Errorf("delete integration: %w", err)
	}
	if _, err := agw.DeleteMethod(env.ctx, &awsapigateway.DeleteMethodInput{
		RestApiId:  aws.String(api.id),
		ResourceId: aws.String(api.proxyResourceID),
		HttpMethod: aws.String("ANY"),
	}); err != nil {
		return fmt.Errorf("delete method: %w", err)
	}
	if _, err := agw.DeleteResource(env.ctx, &awsapigateway.DeleteResourceInput{
		RestApiId:  aws.String(api.id),
		ResourceId: aws.String(api.proxyResourceID),
	}); err != nil {
		return fmt.Errorf("delete resource: %w", err)
	}
	if _, err := lambdaClient.RemovePermission(env.ctx, &awslambda.RemovePermissionInput{
		FunctionName: aws.String(fnName),
		StatementId:  aws.String(statementID),
	}); err != nil {
		return fmt.Errorf("remove permission: %w", err)
	}
	if _, err := agw.DeleteRestApi(env.ctx, &awsapigateway.DeleteRestApiInput{
		RestApiId: aws.String(api.id),
	}); err != nil {
		return fmt.Errorf("delete rest api: %w", err)
	}
	return nil
}

func resourceListed(items []apigatewaytypes.Resource, id string) bool {
	for _, item := range items {
		if aws.ToString(item.Id) == id {
			return true
		}
	}
	return false
}

type restAPISetup struct {
	id              string
	rootResourceID  string
	proxyResourceID string
}

func createRestAPISim(env *env, name string) (*restAPISetup, error) {
	out, err := env.sim.CreateRestApi(env.ctx, &awsapigateway.CreateRestApiInput{
		Name:        aws.String(name),
		Description: aws.String("simulith verify"),
	})
	if err != nil {
		return nil, fmt.Errorf("simulith create rest api: %w", err)
	}
	setup := &restAPISetup{
		id:             aws.ToString(out.Id),
		rootResourceID: aws.ToString(out.RootResourceId),
	}
	if setup.id == "" || setup.rootResourceID == "" {
		return nil, fmt.Errorf("simulith: missing rest api or root resource id")
	}
	return setup, nil
}

func createRestAPIAWS(env *env, name string) (*restAPISetup, error) {
	out, err := env.aws.CreateRestApi(env.ctx, &awsapigateway.CreateRestApiInput{
		Name:        aws.String(name),
		Description: aws.String("simulith verify"),
	})
	if err != nil {
		return nil, fmt.Errorf("aws create rest api: %w", err)
	}
	setup := &restAPISetup{
		id:             aws.ToString(out.Id),
		rootResourceID: aws.ToString(out.RootResourceId),
	}
	env.registerAWSRestAPI(setup.id)
	if setup.id == "" || setup.rootResourceID == "" {
		return nil, fmt.Errorf("aws: missing rest api or root resource id")
	}
	return setup, nil
}

func setupProxyIntegrationSim(env *env, api *restAPISetup, fnName string) (*awsapigateway.PutIntegrationOutput, error) {
	return setupProxyIntegration(env.sim, env, api, fnName, "simulith")
}

func setupProxyIntegrationAWS(env *env, api *restAPISetup, fnName string) (*awsapigateway.PutIntegrationOutput, error) {
	return setupProxyIntegration(env.aws, env, api, fnName, "aws")
}

func setupProxyIntegration(client *awsapigateway.Client, env *env, api *restAPISetup, fnName, label string) (*awsapigateway.PutIntegrationOutput, error) {
	resOut, err := client.CreateResource(env.ctx, &awsapigateway.CreateResourceInput{
		RestApiId: aws.String(api.id),
		ParentId:  aws.String(api.rootResourceID),
		PathPart:  aws.String("{proxy+}"),
	})
	if err != nil {
		return nil, fmt.Errorf("%s create resource: %w", label, err)
	}
	api.proxyResourceID = aws.ToString(resOut.Id)
	if api.proxyResourceID == "" {
		return nil, fmt.Errorf("%s: empty resource id", label)
	}

	if _, err := client.PutMethod(env.ctx, &awsapigateway.PutMethodInput{
		RestApiId:         aws.String(api.id),
		ResourceId:        aws.String(api.proxyResourceID),
		HttpMethod:        aws.String("ANY"),
		AuthorizationType: aws.String("NONE"),
		ApiKeyRequired:    false,
	}); err != nil {
		return nil, fmt.Errorf("%s put method: %w", label, err)
	}

	uri := lambdaIntegrationURI(env.region, fnName)
	out, err := client.PutIntegration(env.ctx, &awsapigateway.PutIntegrationInput{
		RestApiId:             aws.String(api.id),
		ResourceId:            aws.String(api.proxyResourceID),
		HttpMethod:            aws.String("ANY"),
		Type:                  apigatewaytypes.IntegrationTypeAwsProxy,
		IntegrationHttpMethod: aws.String("POST"),
		Uri:                   aws.String(uri),
	})
	if err != nil {
		return nil, fmt.Errorf("%s put integration: %w", label, err)
	}
	if out.Type != apigatewaytypes.IntegrationTypeAwsProxy {
		return nil, fmt.Errorf("%s: integration type %q, want AWS_PROXY", label, out.Type)
	}
	return out, nil
}

func lambdaIntegrationURI(region, fnName string) string {
	fnARN := fmt.Sprintf("arn:aws:lambda:%s:123456789012:function:%s", region, fnName)
	return fmt.Sprintf("arn:aws:apigateway:%s:lambda:path/2015-03-31/functions/%s/invocations", region, fnARN)
}

func createLambdaSim(env *env, name string, zip []byte) error {
	_, err := env.simLambda.CreateFunction(env.ctx, &awslambda.CreateFunctionInput{
		FunctionName: aws.String(name),
		Runtime:      lambdatypes.RuntimeNodejs20x,
		Handler:      aws.String(verifyHandler),
		Role:         aws.String(env.roleARN()),
		Code:         &lambdatypes.FunctionCode{ZipFile: zip},
		Timeout:      aws.Int32(30),
		MemorySize:   aws.Int32(128),
	})
	if err != nil {
		return fmt.Errorf("simulith create function: %w", err)
	}
	return nil
}

func createLambdaAWS(env *env, name string, zip []byte) error {
	_, err := env.awsLambda.CreateFunction(env.ctx, &awslambda.CreateFunctionInput{
		FunctionName: aws.String(name),
		Runtime:      lambdatypes.RuntimeNodejs20x,
		Handler:      aws.String(verifyHandler),
		Role:         aws.String(env.roleARN()),
		Code:         &lambdatypes.FunctionCode{ZipFile: zip},
		Timeout:      aws.Int32(30),
		MemorySize:   aws.Int32(128),
	})
	if err != nil {
		return fmt.Errorf("aws create function: %w", err)
	}
	env.registerAWSFunction(name)
	return nil
}

func deleteLambdaSim(env *env, name string) {
	if env.simLambda == nil || name == "" {
		return
	}
	_, _ = env.simLambda.DeleteFunction(env.ctx, &awslambda.DeleteFunctionInput{FunctionName: aws.String(name)})
}

func deleteRestAPISim(env *env, id string) error {
	if _, err := env.sim.DeleteRestApi(env.ctx, &awsapigateway.DeleteRestApiInput{RestApiId: aws.String(id)}); err != nil {
		return fmt.Errorf("simulith delete rest api: %w", err)
	}
	return nil
}

func deleteRestAPIBoth(env *env, simID, awsID string) error {
	if err := deleteRestAPISim(env, simID); err != nil {
		return err
	}
	if env.skipAWS {
		return nil
	}
	if _, err := env.aws.DeleteRestApi(env.ctx, &awsapigateway.DeleteRestApiInput{RestApiId: aws.String(awsID)}); err != nil {
		return fmt.Errorf("aws delete rest api: %w", err)
	}
	env.untrackAWSRestAPI(awsID)
	return nil
}

func invokeSimulithStage(env *env, apiID, stage, path string) ([]byte, error) {
	url := fmt.Sprintf("%s/restapis/%s/%s/_user_request_/%s", env.simulithEndpoint, apiID, stage, path)
	req, err := http.NewRequestWithContext(env.ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("simulith stage invoke: %w", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("simulith stage invoke status %d: %s", resp.StatusCode, string(body))
	}
	return body, nil
}

func invokeAWSStage(env *env, apiID, stage, path string) ([]byte, error) {
	url := fmt.Sprintf("https://%s.execute-api.%s.amazonaws.com/%s/%s", apiID, env.region, stage, path)
	req, err := http.NewRequestWithContext(env.ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("aws stage invoke: %w", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("aws stage invoke status %d: %s", resp.StatusCode, string(body))
	}
	return body, nil
}

func compareInvokeBodies(awsBody, simBody []byte) error {
	var awsJSON, simJSON map[string]any
	if err := json.Unmarshal(awsBody, &awsJSON); err != nil {
		return fmt.Errorf("decode aws invoke body: %w", err)
	}
	if err := json.Unmarshal(simBody, &simJSON); err != nil {
		return fmt.Errorf("decode simulith invoke body: %w", err)
	}
	delete(awsJSON, "path")
	delete(simJSON, "path")
	awsNorm, _ := json.Marshal(awsJSON)
	simNorm, _ := json.Marshal(simJSON)
	ok, diff, detail := compare.EqualAPIGatewayWithDetail(awsNorm, simNorm)
	if !ok {
		return newDiffError(diff, detail)
	}
	return nil
}

func compareRestAPI(awsOut, simOut *awsapigateway.GetRestApiOutput) error {
	awsJSON, err := compare.MarshalOutput(awsOut)
	if err != nil {
		return fmt.Errorf("marshal aws rest api: %w", err)
	}
	simJSON, err := compare.MarshalOutput(simOut)
	if err != nil {
		return fmt.Errorf("marshal simulith rest api: %w", err)
	}
	na, err := compare.NormalizeAPIGateway(awsJSON)
	if err != nil {
		return fmt.Errorf("normalize aws: %w", err)
	}
	nb, err := compare.NormalizeAPIGateway(simJSON)
	if err != nil {
		return fmt.Errorf("normalize simulith: %w", err)
	}
	ok, diff, detail := compare.EqualAPIGatewayWithDetail(na, nb)
	if !ok {
		return newDiffError(diff, detail)
	}
	return nil
}

func compareIntegrationOutput(awsOut, simOut *awsapigateway.PutIntegrationOutput) error {
	awsJSON, err := compare.MarshalOutput(map[string]any{
		"type":       awsOut.Type,
		"httpMethod": awsOut.HttpMethod,
	})
	if err != nil {
		return fmt.Errorf("marshal aws integration: %w", err)
	}
	simJSON, err := compare.MarshalOutput(map[string]any{
		"type":       simOut.Type,
		"httpMethod": simOut.HttpMethod,
	})
	if err != nil {
		return fmt.Errorf("marshal simulith integration: %w", err)
	}
	na, err := compare.NormalizeAPIGateway(awsJSON)
	if err != nil {
		return fmt.Errorf("normalize aws: %w", err)
	}
	nb, err := compare.NormalizeAPIGateway(simJSON)
	if err != nil {
		return fmt.Errorf("normalize simulith: %w", err)
	}
	ok, diff, detail := compare.EqualAPIGatewayWithDetail(na, nb)
	if !ok {
		return newDiffError(diff, detail)
	}
	return nil
}

func compareStage(awsOut, simOut *awsapigateway.CreateStageOutput) error {
	awsJSON, err := compare.MarshalOutput(map[string]any{
		"stageName": awsOut.StageName,
	})
	if err != nil {
		return fmt.Errorf("marshal aws stage: %w", err)
	}
	simJSON, err := compare.MarshalOutput(map[string]any{
		"stageName": simOut.StageName,
	})
	if err != nil {
		return fmt.Errorf("marshal simulith stage: %w", err)
	}
	na, err := compare.NormalizeAPIGateway(awsJSON)
	if err != nil {
		return fmt.Errorf("normalize aws: %w", err)
	}
	nb, err := compare.NormalizeAPIGateway(simJSON)
	if err != nil {
		return fmt.Errorf("normalize simulith: %w", err)
	}
	ok, diff, detail := compare.EqualAPIGatewayWithDetail(na, nb)
	if !ok {
		return newDiffError(diff, detail)
	}
	return nil
}

func restAPIInList(items []apigatewaytypes.RestApi, id string) bool {
	for _, item := range items {
		if aws.ToString(item.Id) == id {
			return true
		}
	}
	return false
}

func accountFromRoleARN(role string) string {
	parts := strings.Split(role, ":")
	if len(parts) >= 5 && parts[4] != "" {
		return parts[4]
	}
	return "123456789012"
}

func (env *env) cleanupAWSRestAPI(id string) {
	if env.skipAWS || env.skipAWSCleanup || env.aws == nil || id == "" {
		return
	}
	if _, err := env.aws.DeleteRestApi(env.ctx, &awsapigateway.DeleteRestApiInput{RestApiId: aws.String(id)}); err != nil {
		fmt.Fprintf(env.output, "  warn: could not delete AWS rest api %q: %v\n", id, err)
		if env.strictCleanup {
			env.cleanupFailed = append(env.cleanupFailed, "restapi:"+id)
		}
		return
	}
	env.untrackAWSRestAPI(id)
}

func (env *env) cleanupAWSRestAPIByName(name string) {
	if env.skipAWS || env.aws == nil {
		return
	}
	out, err := env.aws.GetRestApis(env.ctx, &awsapigateway.GetRestApisInput{})
	if err != nil {
		return
	}
	for _, item := range out.Items {
		if aws.ToString(item.Name) == name {
			env.cleanupAWSRestAPI(aws.ToString(item.Id))
		}
	}
}

func (env *env) cleanupAWSFunction(name string) {
	if env.skipAWS || env.skipAWSCleanup || env.awsLambda == nil || name == "" {
		return
	}
	if _, err := env.awsLambda.DeleteFunction(env.ctx, &awslambda.DeleteFunctionInput{FunctionName: aws.String(name)}); err != nil {
		fmt.Fprintf(env.output, "  warn: could not delete AWS function %q: %v\n", name, err)
		if env.strictCleanup {
			env.cleanupFailed = append(env.cleanupFailed, "function:"+name)
		}
		return
	}
	env.untrackAWSFunction(name)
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
