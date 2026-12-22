package seed

import (
	"context"
	"fmt"
	"time"

	"github.com/simulith/simulith/runtime/internal/state"
)

const (
	seedProxyResourceID = "resproxy01"
	seedDeploymentID    = "depdemo001"
)

func apigatewayLambdaIntegrationURI(region, accountID, functionName string) string {
	fnArn := lambdaFunctionArn(region, accountID, functionName)
	return fmt.Sprintf(
		"arn:aws:apigateway:%s:lambda:path/2015-03-31/functions/%s/invocations",
		region, fnArn,
	)
}

func applyAPIGateway(ctx context.Context, store *state.SQLiteStore, fixture APIGatewayFixture, opts ApplyOptions) error {
	if len(fixture.RestAPIs) == 0 {
		return nil
	}

	region := opts.Region
	if region == "" {
		region = "us-east-1"
	}
	accountID := opts.AccountID
	if accountID == "" {
		accountID = defaultAccountID
	}

	for i, api := range fixture.RestAPIs {
		if api.ID == "" {
			return fmt.Errorf("apigateway.restApis[%d].id is required", i)
		}
		if api.Name == "" {
			return fmt.Errorf("apigateway.restApis[%d].name is required", i)
		}
		fnName := api.ProxyFunction
		if fnName == "" {
			fnName = "demo-fn"
		}
		if _, err := store.GetFunction(ctx, fnName); err != nil {
			return fmt.Errorf("apigateway.restApis[%d] proxyFunction %q: %w", i, fnName, err)
		}

		stageName := api.StageName
		if stageName == "" {
			stageName = "dev"
		}

		now := time.Now().UTC()
		if err := store.CreateRestAPI(ctx, state.RestAPI{
			ID:          api.ID,
			Name:        api.Name,
			Description: api.Description,
			CreatedAt:   now,
		}); err != nil {
			return fmt.Errorf("apigateway.restApis[%d] %q: %w", i, api.ID, err)
		}

		created, err := store.GetRestAPI(ctx, api.ID)
		if err != nil {
			return fmt.Errorf("apigateway.restApis[%d] get: %w", i, err)
		}

		if err := store.CreateResource(ctx, state.APIGatewayResource{
			ID:        seedProxyResourceID,
			RestAPIID: api.ID,
			ParentID:  created.RootResourceID,
			PathPart:  "{proxy+}",
			Path:      "/{proxy+}",
		}); err != nil {
			return fmt.Errorf("apigateway.restApis[%d] proxy resource: %w", i, err)
		}

		if err := store.PutMethod(ctx, state.APIGatewayMethod{
			RestAPIID:         api.ID,
			ResourceID:        seedProxyResourceID,
			HTTPMethod:        "ANY",
			AuthorizationType: "NONE",
		}); err != nil {
			return fmt.Errorf("apigateway.restApis[%d] method: %w", i, err)
		}

		if err := store.PutIntegration(ctx, state.APIGatewayIntegration{
			RestAPIID:             api.ID,
			ResourceID:            seedProxyResourceID,
			HTTPMethod:            "ANY",
			Type:                  "AWS_PROXY",
			IntegrationHTTPMethod: "POST",
			URI:                   apigatewayLambdaIntegrationURI(region, accountID, fnName),
		}); err != nil {
			return fmt.Errorf("apigateway.restApis[%d] integration: %w", i, err)
		}

		if err := store.CreateDeployment(ctx, state.APIGatewayDeployment{
			ID:          seedDeploymentID,
			RestAPIID:   api.ID,
			Description: "seed deployment",
			CreatedAt:   now,
		}); err != nil {
			return fmt.Errorf("apigateway.restApis[%d] deployment: %w", i, err)
		}

		if err := store.CreateStage(ctx, state.APIGatewayStage{
			RestAPIID:    api.ID,
			StageName:    stageName,
			DeploymentID: seedDeploymentID,
			CreatedAt:    now,
		}); err != nil {
			return fmt.Errorf("apigateway.restApis[%d] stage: %w", i, err)
		}
	}

	return nil
}
