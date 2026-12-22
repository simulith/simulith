package cost

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb/types"
	verifydynamodb "github.com/simulith/simulith/runtime/internal/verify/dynamodb"
)

type scenario struct {
	name string
	run  func(*env) error
}

var allScenarios = []scenario{
	{name: "get-cost-and-usage", run: scenarioGetCostAndUsageShape},
	{name: "api-metering", run: scenarioAPIMetering},
	{name: "inventory-refresh", run: scenarioInventoryRefresh},
}

type env struct {
	ctx      context.Context
	endpoint string
	region   string
	ddb      *dynamodb.Client
}

func scenarioAPIMetering(env *env) error {
	table := fmt.Sprintf("verify-cost-%d", time.Now().UnixNano())
	_, err := env.ddb.CreateTable(env.ctx, &dynamodb.CreateTableInput{
		TableName: aws.String(table),
		AttributeDefinitions: []types.AttributeDefinition{
			{AttributeName: aws.String("pk"), AttributeType: types.ScalarAttributeTypeS},
		},
		KeySchema: []types.KeySchemaElement{
			{AttributeName: aws.String("pk"), KeyType: types.KeyTypeHash},
		},
		BillingMode: types.BillingModePayPerRequest,
	})
	if err != nil {
		return fmt.Errorf("CreateTable: %w", err)
	}
	defer func() {
		_, _ = env.ddb.DeleteTable(env.ctx, &dynamodb.DeleteTableInput{TableName: aws.String(table)})
	}()

	_, err = env.ddb.PutItem(env.ctx, &dynamodb.PutItemInput{
		TableName: aws.String(table),
		Item: map[string]types.AttributeValue{
			"pk": &types.AttributeValueMemberS{Value: "1"},
		},
	})
	if err != nil {
		return fmt.Errorf("PutItem: %w", err)
	}

	day := time.Now().UTC().Format("2006-01-02")
	end := time.Now().UTC().AddDate(0, 0, 1).Format("2006-01-02")
	body, _ := json.Marshal(map[string]any{
		"TimePeriod":  map[string]string{"Start": day, "End": end},
		"Granularity": "DAILY",
		"Metrics":     []string{"UsageQuantity"},
		"GroupBy":     []map[string]string{{"Type": "DIMENSION", "Key": "SERVICE"}},
	})
	resp, err := postGetCostAndUsage(env.ctx, env.endpoint, env.region, body)
	if err != nil {
		return err
	}
	qty, err := parseUsageQuantity(resp)
	if err != nil {
		return err
	}
	if qty < 1 {
		return fmt.Errorf("expected UsageQuantity >= 1 after PutItem, got %v", qty)
	}
	return nil
}

func scenarioGetCostAndUsageShape(env *env) error {
	day := time.Now().UTC().Format("2006-01-01")
	end := time.Now().UTC().AddDate(0, 1, 0).Format("2006-01-01")
	body, _ := json.Marshal(map[string]any{
		"TimePeriod":  map[string]string{"Start": day, "End": end},
		"Granularity": "MONTHLY",
		"Metrics":     []string{"UnblendedCost"},
		"GroupBy":     []map[string]string{{"Type": "DIMENSION", "Key": "SERVICE"}},
	})
	resp, err := postGetCostAndUsage(env.ctx, env.endpoint, env.region, body)
	if err != nil {
		return err
	}
	if !strings.Contains(string(resp), "ResultsByTime") {
		return fmt.Errorf("missing ResultsByTime in response")
	}
	return nil
}

func scenarioInventoryRefresh(env *env) error {
	req, err := http.NewRequestWithContext(env.ctx, http.MethodPost, strings.TrimRight(env.endpoint, "/")+"/_simulith/v1/cost/inventory/refresh", nil)
	if err != nil {
		return err
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("inventory refresh HTTP %d", res.StatusCode)
	}
	return nil
}

func newEnv(ctx context.Context, region, endpoint string) (*env, error) {
	if region == "" {
		region = "us-east-1"
	}
	if endpoint == "" {
		endpoint = "http://127.0.0.1:4566"
	}
	ddb, err := verifydynamodb.NewSimulithClient(ctx, region, endpoint)
	if err != nil {
		return nil, err
	}
	return &env{ctx: ctx, endpoint: endpoint, region: region, ddb: ddb}, nil
}
