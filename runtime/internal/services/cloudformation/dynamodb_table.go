package cloudformation

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	ddbsvc "github.com/simulith/simulith/runtime/internal/services/dynamodb"
	"github.com/simulith/simulith/runtime/internal/state"
)

func (e *Engine) createDynamoDBTable(ctx context.Context, logicalID string, props map[string]any) (string, map[string]string, error) {
	if e.DynamoDB == nil {
		return "", nil, fmt.Errorf("dynamodb store not configured")
	}
	tableName := stringProp(props, "TableName")
	if tableName == "" {
		tableName = logicalID
	}
	input, err := cfnPropsToCreateTableInput(props, tableName)
	if err != nil {
		return "", nil, err
	}
	if len(input.KeySchema) == 0 {
		return "", nil, fmt.Errorf("KeySchema is required for AWS::DynamoDB::Table")
	}
	if len(input.AttributeDefinitions) == 0 {
		return "", nil, fmt.Errorf("AttributeDefinitions is required for AWS::DynamoDB::Table")
	}
	if input.BillingMode == "" {
		input.BillingMode = "PAY_PER_REQUEST"
	}
	raw, err := json.Marshal(input)
	if err != nil {
		return "", nil, err
	}
	blob, err := ddbsvc.PrepareTableStorageJSON(raw, e.Region)
	if err != nil {
		return "", nil, err
	}
	if err := e.DynamoDB.PutTable(ctx, tableName, blob); err != nil {
		if errors.Is(err, state.ErrTableExists) {
			arn := dynamoTableARN(e.Region, e.AccountID, tableName)
			return tableName, map[string]string{"Arn": arn, "StreamArn": ""}, nil
		}
		return "", nil, err
	}
	arn := dynamoTableARN(e.Region, e.AccountID, tableName)
	attrs := map[string]string{"Arn": arn}
	if streamArn := tableStreamARNFromBlob(blob); streamArn != "" {
		attrs["StreamArn"] = streamArn
	}
	return tableName, attrs, nil
}

func cfnPropsToCreateTableInput(props map[string]any, tableName string) (ddbsvc.CreateTableInput, error) {
	clone := make(map[string]any, len(props)+1)
	for k, v := range props {
		clone[k] = v
	}
	clone["TableName"] = tableName
	raw, err := json.Marshal(clone)
	if err != nil {
		return ddbsvc.CreateTableInput{}, err
	}
	var input ddbsvc.CreateTableInput
	if err := json.Unmarshal(raw, &input); err != nil {
		return ddbsvc.CreateTableInput{}, fmt.Errorf("invalid DynamoDB table properties: %w", err)
	}
	input.TableName = tableName
	return input, nil
}

func dynamoTableARN(region, accountID, tableName string) string {
	return fmt.Sprintf("arn:aws:dynamodb:%s:%s:table/%s", region, accountID, tableName)
}

func tableStreamARNFromBlob(blob []byte) string {
	var wrapped struct {
		Description struct {
			LatestStreamArn string `json:"LatestStreamArn"`
		} `json:"description"`
	}
	if err := json.Unmarshal(blob, &wrapped); err != nil {
		return ""
	}
	return wrapped.Description.LatestStreamArn
}