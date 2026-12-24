package dynamodb

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb/types"
	"github.com/aws/smithy-go"
	"github.com/simulith/simulith/runtime/internal/verify/compare"
)

type scenario struct {
	name string
	run  func(*env) error
}

const (
	gsiIndexName = "GsiPk-index"
	gsiHashAttr  = "GsiPk"
)

var defaultScenarios = []scenario{
	{name: "create-describe-table", run: scenarioCreateDescribeTable},
	{name: "put-get-item", run: scenarioPutGetItem},
	{name: "query", run: scenarioQuery},
	{name: "scan", run: scenarioScan},
	{name: "update-item", run: scenarioUpdateItem},
	{name: "delete-item", run: scenarioDeleteItem},
	{name: "missing-table", run: scenarioMissingTable},
}

var extendedScenarios = []scenario{
	{name: "list-tables", run: scenarioListTables},
	{name: "delete-table", run: scenarioDeleteTable},
	{name: "query-gsi", run: scenarioQueryGSI},
	{name: "conditional-put", run: scenarioConditionalPut},
	{name: "update-table", run: scenarioUpdateTable},
	{name: "table-tags", run: scenarioTableTags},
	{name: "batch-write-item", run: scenarioBatchWriteItem},
	{name: "batch-get-item", run: scenarioBatchGetItem},
	{name: "transact-write-get-items", run: scenarioTransactWriteGetItems},
	{name: "projection-expression", run: scenarioProjectionExpression},
	{name: "update-expression-add-delete", run: scenarioUpdateExpressionAddDelete},
	{name: "update-expression-if-not-exists", run: scenarioUpdateExpressionIfNotExists},
	{name: "update-expression-if-not-exists-invalid", run: scenarioUpdateExpressionIfNotExistsInvalid},
	{name: "query-scan-1mb-pagination", run: scenarioQueryScan1MBPagination},
	{name: "parallel-scan", run: scenarioParallelScan},
	{name: "streams", run: scenarioStreams},
}

func scenarioCreateDescribeTable(env *env) error {
	table := env.tableName("create-describe")
	defer env.cleanupSim(table)
	defer env.cleanupAWS(table)

	if err := runSimWithRetry("create table", func() error {
		return env.createTableCall(env.sim, table, func(ctx context.Context) error {
			return createHashTable(ctx, env.sim, table, "Artist")
		})
	}); err != nil {
		return err
	}
	if err := waitTableReady(env.ctx, env.sim, table); err != nil {
		return err
	}
	if !env.skipAWS {
		if err := env.createTableCall(env.aws, table, func(ctx context.Context) error {
			return createHashTable(ctx, env.aws, table, "Artist")
		}); err != nil {
			return fmt.Errorf("aws create table: %w", err)
		}
		if err := waitTableActive(env.ctx, env.aws, table); err != nil {
			return fmt.Errorf("aws wait table: %w", err)
		}
	}

	simOut, err := env.sim.DescribeTable(env.ctx, &dynamodb.DescribeTableInput{TableName: aws.String(table)})
	if err != nil {
		return fmt.Errorf("simulith describe table: %w", err)
	}
	if env.skipAWS {
		return nil
	}

	awsOut, err := env.aws.DescribeTable(env.ctx, &dynamodb.DescribeTableInput{TableName: aws.String(table)})
	if err != nil {
		return fmt.Errorf("aws describe table: %w", err)
	}
	return compareOutputs(awsOut, simOut)
}

func scenarioPutGetItem(env *env) error {
	table := env.tableName("put-get")
	defer env.cleanupSim(table)
	defer env.cleanupAWS(table)

	if err := setupHashTable(env, table, "Id"); err != nil {
		return err
	}

	item := map[string]types.AttributeValue{
		"Id":   &types.AttributeValueMemberS{Value: "1"},
		"Name": &types.AttributeValueMemberS{Value: "alpha"},
	}
	if err := putItemBoth(env, table, item); err != nil {
		return err
	}

	simOut, err := env.sim.GetItem(env.ctx, &dynamodb.GetItemInput{
		TableName: aws.String(table),
		Key:       map[string]types.AttributeValue{"Id": &types.AttributeValueMemberS{Value: "1"}},
	})
	if err != nil {
		return fmt.Errorf("simulith get item: %w", err)
	}
	if env.skipAWS {
		if simOut.Item == nil {
			return fmt.Errorf("simulith get item: missing item")
		}
		return nil
	}

	awsOut, err := env.aws.GetItem(env.ctx, &dynamodb.GetItemInput{
		TableName: aws.String(table),
		Key:       map[string]types.AttributeValue{"Id": &types.AttributeValueMemberS{Value: "1"}},
	})
	if err != nil {
		return fmt.Errorf("aws get item: %w", err)
	}
	return compareOutputs(awsOut, simOut)
}

func scenarioQuery(env *env) error {
	table := env.tableName("query")
	defer env.cleanupSim(table)
	defer env.cleanupAWS(table)

	if err := createCompositeTable(env, table, "Pk", "Sk"); err != nil {
		return err
	}

	for _, sk := range []string{"1", "2"} {
		item := map[string]types.AttributeValue{
			"Pk":  &types.AttributeValueMemberS{Value: "p1"},
			"Sk":  &types.AttributeValueMemberN{Value: sk},
			"Val": &types.AttributeValueMemberS{Value: "v" + sk},
		}
		if err := putItemBoth(env, table, item); err != nil {
			return err
		}
	}

	input := &dynamodb.QueryInput{
		TableName:              aws.String(table),
		KeyConditionExpression: aws.String("Pk = :p"),
		ExpressionAttributeValues: map[string]types.AttributeValue{
			":p": &types.AttributeValueMemberS{Value: "p1"},
		},
	}
	return runAndCompare(env, input, queryBoth)
}

func scenarioScan(env *env) error {
	table := env.tableName("scan")
	defer env.cleanupSim(table)
	defer env.cleanupAWS(table)

	if err := setupHashTable(env, table, "Id"); err != nil {
		return err
	}
	if err := putItemBoth(env, table, map[string]types.AttributeValue{
		"Id":  &types.AttributeValueMemberS{Value: "1"},
		"Val": &types.AttributeValueMemberS{Value: "a"},
	}); err != nil {
		return err
	}

	input := &dynamodb.ScanInput{
		TableName: aws.String(table),
		Limit:     aws.Int32(10),
	}
	return runAndCompare(env, input, scanBoth)
}

func scenarioUpdateItem(env *env) error {
	table := env.tableName("update")
	defer env.cleanupSim(table)
	defer env.cleanupAWS(table)

	if err := setupHashTable(env, table, "Id"); err != nil {
		return err
	}
	if err := putItemBoth(env, table, map[string]types.AttributeValue{
		"Id":  &types.AttributeValueMemberS{Value: "1"},
		"Val": &types.AttributeValueMemberS{Value: "old"},
	}); err != nil {
		return err
	}

	input := &dynamodb.UpdateItemInput{
		TableName: aws.String(table),
		Key: map[string]types.AttributeValue{
			"Id": &types.AttributeValueMemberS{Value: "1"},
		},
		UpdateExpression: aws.String("SET Val = :v"),
		ExpressionAttributeValues: map[string]types.AttributeValue{
			":v": &types.AttributeValueMemberS{Value: "new"},
		},
		ReturnValues: types.ReturnValueAllNew,
	}
	return runAndCompare(env, input, updateBoth)
}

func scenarioDeleteItem(env *env) error {
	table := env.tableName("delete")
	defer env.cleanupSim(table)
	defer env.cleanupAWS(table)

	if err := setupHashTable(env, table, "Id"); err != nil {
		return err
	}
	if err := putItemBoth(env, table, map[string]types.AttributeValue{
		"Id":  &types.AttributeValueMemberS{Value: "1"},
		"Val": &types.AttributeValueMemberS{Value: "gone"},
	}); err != nil {
		return err
	}

	input := &dynamodb.DeleteItemInput{
		TableName: aws.String(table),
		Key: map[string]types.AttributeValue{
			"Id": &types.AttributeValueMemberS{Value: "1"},
		},
	}
	return runAndCompare(env, input, deleteBoth)
}

func scenarioMissingTable(env *env) error {
	table := env.tableName("missing")
	input := &dynamodb.DescribeTableInput{TableName: aws.String(table)}
	_, simErr := env.sim.DescribeTable(env.ctx, input)
	if err := requireAPICode(simErr, "ResourceNotFoundException"); err != nil {
		return fmt.Errorf("simulith: %w", err)
	}
	if env.skipAWS {
		return nil
	}
	_, awsErr := env.aws.DescribeTable(env.ctx, input)
	if err := requireAPICode(awsErr, "ResourceNotFoundException"); err != nil {
		return fmt.Errorf("aws: %w", err)
	}
	return nil
}

func requireAPICode(err error, code string) error {
	var apiErr smithy.APIError
	if err == nil || !errors.As(err, &apiErr) || apiErr.ErrorCode() != code {
		return fmt.Errorf("expected %s, got %v", code, err)
	}
	return nil
}

func (env *env) tableName(suffix string) string {
	return fmt.Sprintf("%s-%s", env.tableBase, suffix)
}

func (env *env) cleanupAWS(table string) {
	if env.skipAWS || env.skipAWSCleanup || env.aws == nil {
		return
	}
	if err := deleteTableAWS(env.cleanupParentCtx(), env.aws, table); err != nil {
		fmt.Fprintf(env.output, "  warn: could not delete AWS table %q: %v\n", table, err)
		env.appendCleanupFailed("aws:table:" + table)
		return
	}
	env.untrackAWSTable(table)
}

func setupHashTable(env *env, table, hash string) error {
	if err := runSimWithRetry("create table", func() error {
		return env.createTableCall(env.sim, table, func(ctx context.Context) error {
			return createHashTable(ctx, env.sim, table, hash)
		})
	}); err != nil {
		return err
	}
	if err := waitTableReady(env.ctx, env.sim, table); err != nil {
		return err
	}
	if env.skipAWS {
		return nil
	}
	if err := env.createTableCall(env.aws, table, func(ctx context.Context) error {
		return createHashTable(ctx, env.aws, table, hash)
	}); err != nil {
		return fmt.Errorf("aws create table: %w", err)
	}
	if err := waitTableActive(env.ctx, env.aws, table); err != nil {
		return fmt.Errorf("aws wait table: %w", err)
	}
	return nil
}

func waitTableReady(ctx context.Context, client *dynamodb.Client, table string) error {
	var lastErr error
	for attempt := 1; attempt <= 5; attempt++ {
		_, err := client.DescribeTable(ctx, &dynamodb.DescribeTableInput{TableName: aws.String(table)})
		if err == nil {
			return nil
		}
		lastErr = err
		if attempt < 5 {
			time.Sleep(50 * time.Millisecond)
		}
	}
	return fmt.Errorf("simulith table %q not ready: %w", table, lastErr)
}

func createCompositeTable(env *env, table, hash, rangeKey string) error {
	if err := runSimWithRetry("create table", func() error {
		return env.createTableCall(env.sim, table, func(ctx context.Context) error {
			return createHashRangeTable(ctx, env.sim, table, hash, rangeKey)
		})
	}); err != nil {
		return err
	}
	if err := waitTableReady(env.ctx, env.sim, table); err != nil {
		return err
	}
	if env.skipAWS {
		return nil
	}
	if err := env.createTableCall(env.aws, table, func(ctx context.Context) error {
		return createHashRangeTable(ctx, env.aws, table, hash, rangeKey)
	}); err != nil {
		return fmt.Errorf("aws create table: %w", err)
	}
	if err := waitTableActive(env.ctx, env.aws, table); err != nil {
		return fmt.Errorf("aws wait table: %w", err)
	}
	return nil
}

func putItemBoth(env *env, table string, item map[string]types.AttributeValue) error {
	for attempt := 1; attempt <= 3; attempt++ {
		if _, err := env.sim.PutItem(env.ctx, &dynamodb.PutItemInput{TableName: aws.String(table), Item: item}); err != nil {
			if attempt < 3 && isRetryableDDBVerifyErr(err) {
				time.Sleep(50 * time.Millisecond)
				continue
			}
			return fmt.Errorf("simulith put item: %w", err)
		}
		break
	}
	if env.skipAWS {
		return nil
	}
	if _, err := env.aws.PutItem(env.ctx, &dynamodb.PutItemInput{TableName: aws.String(table), Item: item}); err != nil {
		return fmt.Errorf("aws put item: %w", err)
	}
	return nil
}

func isRetryableDDBVerifyErr(err error) bool {
	if err == nil {
		return false
	}
	msg := err.Error()
	return strings.Contains(msg, "failed to load table metadata") ||
		strings.Contains(msg, "failed to store table metadata") ||
		strings.Contains(msg, "failed to store item") ||
		strings.Contains(msg, "failed to delete table") ||
		strings.Contains(msg, "database is locked") ||
		strings.Contains(msg, "SQLITE_BUSY")
}

func runSimWithRetry(op string, fn func() error) error {
	var lastErr error
	for attempt := 1; attempt <= 5; attempt++ {
		if err := fn(); err != nil {
			lastErr = err
			if attempt < 5 && isRetryableDDBVerifyErr(err) {
				time.Sleep(100 * time.Millisecond)
				continue
			}
			return fmt.Errorf("simulith %s: %w", op, err)
		}
		return nil
	}
	return fmt.Errorf("simulith %s: %w", op, lastErr)
}

func createHashTable(ctx context.Context, client *dynamodb.Client, table, hashAttr string) error {
	_, err := client.CreateTable(ctx, &dynamodb.CreateTableInput{
		TableName: aws.String(table),
		KeySchema: []types.KeySchemaElement{
			{AttributeName: aws.String(hashAttr), KeyType: types.KeyTypeHash},
		},
		AttributeDefinitions: []types.AttributeDefinition{
			{AttributeName: aws.String(hashAttr), AttributeType: types.ScalarAttributeTypeS},
		},
		BillingMode: types.BillingModePayPerRequest,
	})
	return err
}

func createHashRangeTable(ctx context.Context, client *dynamodb.Client, table, hashAttr, rangeAttr string) error {
	_, err := client.CreateTable(ctx, &dynamodb.CreateTableInput{
		TableName: aws.String(table),
		KeySchema: []types.KeySchemaElement{
			{AttributeName: aws.String(hashAttr), KeyType: types.KeyTypeHash},
			{AttributeName: aws.String(rangeAttr), KeyType: types.KeyTypeRange},
		},
		AttributeDefinitions: []types.AttributeDefinition{
			{AttributeName: aws.String(hashAttr), AttributeType: types.ScalarAttributeTypeS},
			{AttributeName: aws.String(rangeAttr), AttributeType: types.ScalarAttributeTypeN},
		},
		BillingMode: types.BillingModePayPerRequest,
	})
	return err
}

type queryInput = *dynamodb.QueryInput
type scanInput = *dynamodb.ScanInput
type updateInput = *dynamodb.UpdateItemInput
type deleteInput = *dynamodb.DeleteItemInput

func queryBoth(ctx context.Context, client *dynamodb.Client, input queryInput) (any, error) {
	return client.Query(ctx, input)
}

func scanBoth(ctx context.Context, client *dynamodb.Client, input scanInput) (any, error) {
	return client.Scan(ctx, input)
}

func updateBoth(ctx context.Context, client *dynamodb.Client, input updateInput) (any, error) {
	return client.UpdateItem(ctx, input)
}

func deleteBoth(ctx context.Context, client *dynamodb.Client, input deleteInput) (any, error) {
	return client.DeleteItem(ctx, input)
}

func runAndCompare[T any](env *env, input T, fn func(context.Context, *dynamodb.Client, T) (any, error)) error {
	simOut, err := fn(env.ctx, env.sim, input)
	if err != nil {
		return fmt.Errorf("simulith: %w", err)
	}
	if env.skipAWS {
		return nil
	}
	awsOut, err := fn(env.ctx, env.aws, input)
	if err != nil {
		return fmt.Errorf("aws: %w", err)
	}
	return compareOutputs(awsOut, simOut)
}

func scenarioListTables(env *env) error {
	table := env.tableName("list-tables")
	defer env.cleanupSim(table)
	defer env.cleanupAWS(table)

	if err := setupHashTable(env, table, "Id"); err != nil {
		return err
	}

	found, err := listTablesContains(env.ctx, env.sim, table)
	if err != nil {
		return fmt.Errorf("simulith list tables: %w", err)
	}
	if !found {
		return fmt.Errorf("simulith list tables: %q not found", table)
	}
	if env.skipAWS {
		return nil
	}

	found, err = listTablesContains(env.ctx, env.aws, table)
	if err != nil {
		return fmt.Errorf("aws list tables: %w", err)
	}
	if !found {
		return fmt.Errorf("aws list tables: %q not found", table)
	}
	return nil
}

func scenarioDeleteTable(env *env) error {
	table := env.tableName("delete-table")

	if err := setupHashTable(env, table, "Id"); err != nil {
		return err
	}

	if err := deleteTableSim(env.ctx, env.sim, table); err != nil {
		return fmt.Errorf("simulith delete table: %w", err)
	}
	env.untrackSimTable(table)

	found, err := listTablesContains(env.ctx, env.sim, table)
	if err != nil {
		return fmt.Errorf("simulith list tables after delete: %w", err)
	}
	if found {
		return fmt.Errorf("simulith list tables: %q still present after delete", table)
	}

	if env.skipAWS {
		return nil
	}

	if err := deleteTableAWS(env.cleanupParentCtx(), env.aws, table); err != nil {
		return fmt.Errorf("aws delete table: %w", err)
	}
	env.untrackAWSTable(table)

	found, err = listTablesContains(env.ctx, env.aws, table)
	if err != nil {
		return fmt.Errorf("aws list tables after delete: %w", err)
	}
	if found {
		return fmt.Errorf("aws list tables: %q still present after delete", table)
	}
	return nil
}

func scenarioQueryGSI(env *env) error {
	table := env.tableName("query-gsi")
	defer env.cleanupSim(table)
	defer env.cleanupAWS(table)

	if err := setupGSITable(env, table, "Id"); err != nil {
		return err
	}

	item := map[string]types.AttributeValue{
		"Id":        &types.AttributeValueMemberS{Value: "1"},
		gsiHashAttr: &types.AttributeValueMemberS{Value: "gsi-1"},
		"Val":       &types.AttributeValueMemberS{Value: "alpha"},
	}
	if err := putItemBoth(env, table, item); err != nil {
		return err
	}

	input := &dynamodb.QueryInput{
		TableName:              aws.String(table),
		IndexName:              aws.String(gsiIndexName),
		KeyConditionExpression: aws.String(gsiHashAttr + " = :g"),
		ExpressionAttributeValues: map[string]types.AttributeValue{
			":g": &types.AttributeValueMemberS{Value: "gsi-1"},
		},
	}
	return runAndCompare(env, input, queryBoth)
}

func scenarioConditionalPut(env *env) error {
	table := env.tableName("conditional-put")
	defer env.cleanupSim(table)
	defer env.cleanupAWS(table)

	if err := setupHashTable(env, table, "Id"); err != nil {
		return err
	}

	item := map[string]types.AttributeValue{
		"Id":  &types.AttributeValueMemberS{Value: "1"},
		"Val": &types.AttributeValueMemberS{Value: "first"},
	}
	if err := putItemBoth(env, table, item); err != nil {
		return err
	}

	cond := aws.String("attribute_not_exists(Id)")
	dup := map[string]types.AttributeValue{
		"Id":  &types.AttributeValueMemberS{Value: "1"},
		"Val": &types.AttributeValueMemberS{Value: "duplicate"},
	}
	if err := putItemConditional(env.ctx, env.sim, table, dup, cond); err != nil {
		if !isConditionalCheckFailed(err) {
			return fmt.Errorf("simulith conditional put: expected ConditionalCheckFailedException, got %w", err)
		}
	} else {
		return fmt.Errorf("simulith conditional put: expected failure")
	}

	if env.skipAWS {
		return nil
	}

	if err := putItemConditional(env.ctx, env.aws, table, dup, cond); err != nil {
		if !isConditionalCheckFailed(err) {
			return fmt.Errorf("aws conditional put: expected ConditionalCheckFailedException, got %w", err)
		}
		return nil
	}
	return fmt.Errorf("aws conditional put: expected failure")
}

func listTablesContains(ctx context.Context, client *dynamodb.Client, name string) (bool, error) {
	var start *string
	for {
		out, err := client.ListTables(ctx, &dynamodb.ListTablesInput{ExclusiveStartTableName: start})
		if err != nil {
			return false, err
		}
		for _, n := range out.TableNames {
			if n == name {
				return true, nil
			}
		}
		if out.LastEvaluatedTableName == nil || *out.LastEvaluatedTableName == "" {
			return false, nil
		}
		start = out.LastEvaluatedTableName
	}
}

func putItemConditional(ctx context.Context, client *dynamodb.Client, table string, item map[string]types.AttributeValue, cond *string) error {
	_, err := client.PutItem(ctx, &dynamodb.PutItemInput{
		TableName:           aws.String(table),
		Item:                item,
		ConditionExpression: cond,
	})
	return err
}

func isConditionalCheckFailed(err error) bool {
	var ccf *types.ConditionalCheckFailedException
	return errors.As(err, &ccf)
}

func setupGSITable(env *env, table, pkAttr string) error {
	if err := runSimWithRetry("create gsi table", func() error {
		return env.createTableCall(env.sim, table, func(ctx context.Context) error {
			return createGSITable(ctx, env.sim, table, pkAttr)
		})
	}); err != nil {
		return err
	}
	if err := waitTableReady(env.ctx, env.sim, table); err != nil {
		return err
	}
	if env.skipAWS {
		return nil
	}
	if err := env.createTableCall(env.aws, table, func(ctx context.Context) error {
		return createGSITable(ctx, env.aws, table, pkAttr)
	}); err != nil {
		return fmt.Errorf("aws create gsi table: %w", err)
	}
	if err := waitTableActive(env.ctx, env.aws, table); err != nil {
		return fmt.Errorf("aws wait gsi table: %w", err)
	}
	return nil
}

func createGSITable(ctx context.Context, client *dynamodb.Client, table, pkAttr string) error {
	_, err := client.CreateTable(ctx, &dynamodb.CreateTableInput{
		TableName: aws.String(table),
		KeySchema: []types.KeySchemaElement{
			{AttributeName: aws.String(pkAttr), KeyType: types.KeyTypeHash},
		},
		AttributeDefinitions: []types.AttributeDefinition{
			{AttributeName: aws.String(pkAttr), AttributeType: types.ScalarAttributeTypeS},
			{AttributeName: aws.String(gsiHashAttr), AttributeType: types.ScalarAttributeTypeS},
		},
		GlobalSecondaryIndexes: []types.GlobalSecondaryIndex{
			{
				IndexName: aws.String(gsiIndexName),
				KeySchema: []types.KeySchemaElement{
					{AttributeName: aws.String(gsiHashAttr), KeyType: types.KeyTypeHash},
				},
				Projection: &types.Projection{ProjectionType: types.ProjectionTypeAll},
			},
		},
		BillingMode: types.BillingModePayPerRequest,
	})
	return err
}

func createGSITableAWS(ctx context.Context, client *dynamodb.Client, table, pkAttr string) error {
	if err := createGSITable(ctx, client, table, pkAttr); err != nil {
		return err
	}
	return waitTableActive(ctx, client, table)
}

func scenarioUpdateTable(env *env) error {
	table := env.tableName("update-table")
	defer env.cleanupSim(table)
	defer env.cleanupAWS(table)

	if err := setupHashTable(env, table, "Id"); err != nil {
		return err
	}

	input := &dynamodb.UpdateTableInput{
		TableName: aws.String(table),
		StreamSpecification: &types.StreamSpecification{
			StreamEnabled:  aws.Bool(true),
			StreamViewType: types.StreamViewTypeNewAndOldImages,
		},
	}
	simOut, err := env.sim.UpdateTable(env.ctx, input)
	if err != nil {
		return fmt.Errorf("simulith update table: %w", err)
	}
	if env.skipAWS {
		if simOut.TableDescription == nil || simOut.TableDescription.StreamSpecification == nil {
			return fmt.Errorf("simulith update table: missing stream specification")
		}
		return nil
	}

	if _, err := env.aws.UpdateTable(env.ctx, input); err != nil {
		return fmt.Errorf("aws update table: %w", err)
	}

	descInput := &dynamodb.DescribeTableInput{TableName: aws.String(table)}
	simDesc, err := env.sim.DescribeTable(env.ctx, descInput)
	if err != nil {
		return fmt.Errorf("simulith describe table: %w", err)
	}
	awsDesc, err := env.aws.DescribeTable(env.ctx, descInput)
	if err != nil {
		return fmt.Errorf("aws describe table: %w", err)
	}
	return compareOutputs(awsDesc, simDesc)
}

func scenarioTableTags(env *env) error {
	table := env.tableName("table-tags")
	defer env.cleanupSim(table)
	defer env.cleanupAWS(table)

	if err := setupHashTable(env, table, "Id"); err != nil {
		return err
	}

	descInput := &dynamodb.DescribeTableInput{TableName: aws.String(table)}
	simDesc, err := env.sim.DescribeTable(env.ctx, descInput)
	if err != nil {
		return fmt.Errorf("simulith describe table: %w", err)
	}
	simARN := aws.ToString(simDesc.Table.TableArn)
	if simARN == "" {
		return fmt.Errorf("simulith describe table: missing TableArn")
	}
	simTagInput := &dynamodb.TagResourceInput{
		ResourceArn: aws.String(simARN),
		Tags:        []types.Tag{{Key: aws.String("Environment"), Value: aws.String("verify")}},
	}
	if _, err := env.sim.TagResource(env.ctx, simTagInput); err != nil {
		return fmt.Errorf("simulith tag resource: %w", err)
	}
	simListInput := &dynamodb.ListTagsOfResourceInput{ResourceArn: aws.String(simARN)}
	simTags, err := env.sim.ListTagsOfResource(env.ctx, simListInput)
	if err != nil {
		return fmt.Errorf("simulith list tags: %w", err)
	}
	if !tagsContain(simTags.Tags, "Environment", "verify") {
		return fmt.Errorf("simulith list tags: expected Environment=verify")
	}

	var awsARN string
	if !env.skipAWS {
		awsDesc, err := env.aws.DescribeTable(env.ctx, descInput)
		if err != nil {
			return fmt.Errorf("aws describe table: %w", err)
		}
		awsARN = aws.ToString(awsDesc.Table.TableArn)
		if awsARN == "" {
			return fmt.Errorf("aws describe table: missing TableArn")
		}
		awsTagInput := &dynamodb.TagResourceInput{
			ResourceArn: aws.String(awsARN),
			Tags:        []types.Tag{{Key: aws.String("Environment"), Value: aws.String("verify")}},
		}
		if _, err := env.aws.TagResource(env.ctx, awsTagInput); err != nil {
			return fmt.Errorf("aws tag resource: %w", err)
		}
		awsListInput := &dynamodb.ListTagsOfResourceInput{ResourceArn: aws.String(awsARN)}
		if err := pollListTags(env.ctx, env.aws, awsListInput, "Environment", "verify"); err != nil {
			return fmt.Errorf("aws list tags: %w", err)
		}
		simTags, err = env.sim.ListTagsOfResource(env.ctx, simListInput)
		if err != nil {
			return fmt.Errorf("simulith list tags before compare: %w", err)
		}
		awsTags, err := env.aws.ListTagsOfResource(env.ctx, awsListInput)
		if err != nil {
			return fmt.Errorf("aws list tags: %w", err)
		}
		if err := compareTagLists(awsTags.Tags, simTags.Tags); err != nil {
			return err
		}
	}

	simUntag := &dynamodb.UntagResourceInput{
		ResourceArn: aws.String(simARN),
		TagKeys:     []string{"Environment"},
	}
	if _, err := env.sim.UntagResource(env.ctx, simUntag); err != nil {
		return fmt.Errorf("simulith untag resource: %w", err)
	}
	if env.skipAWS {
		return nil
	}
	awsUntag := &dynamodb.UntagResourceInput{
		ResourceArn: aws.String(awsARN),
		TagKeys:     []string{"Environment"},
	}
	if _, err := env.aws.UntagResource(env.ctx, awsUntag); err != nil {
		return fmt.Errorf("aws untag resource: %w", err)
	}

	simAfter, err := env.sim.ListTagsOfResource(env.ctx, simListInput)
	if err != nil {
		return fmt.Errorf("simulith list tags after untag: %w", err)
	}
	if len(simAfter.Tags) != 0 {
		return fmt.Errorf("simulith list tags after untag: expected empty")
	}
	awsListAfter := &dynamodb.ListTagsOfResourceInput{ResourceArn: aws.String(awsARN)}
	if err := pollListTagsEmpty(env.ctx, env.aws, awsListAfter); err != nil {
		return fmt.Errorf("aws list tags after untag: %w", err)
	}
	awsAfter, err := env.aws.ListTagsOfResource(env.ctx, awsListAfter)
	if err != nil {
		return fmt.Errorf("aws list tags after untag: %w", err)
	}
	return compareTagLists(awsAfter.Tags, simAfter.Tags)
}

func scenarioBatchWriteItem(env *env) error {
	table := env.tableName("batch-write")
	defer env.cleanupSim(table)
	defer env.cleanupAWS(table)

	if err := setupHashTable(env, table, "Id"); err != nil {
		return err
	}

	writeInput := &dynamodb.BatchWriteItemInput{
		RequestItems: map[string][]types.WriteRequest{
			table: {
				{PutRequest: &types.PutRequest{Item: map[string]types.AttributeValue{
					"Id":   &types.AttributeValueMemberS{Value: "1"},
					"Name": &types.AttributeValueMemberS{Value: "one"},
				}}},
				{PutRequest: &types.PutRequest{Item: map[string]types.AttributeValue{
					"Id":   &types.AttributeValueMemberS{Value: "2"},
					"Name": &types.AttributeValueMemberS{Value: "two"},
				}}},
			},
		},
	}
	if _, err := env.sim.BatchWriteItem(env.ctx, writeInput); err != nil {
		return fmt.Errorf("simulith batch write put: %w", err)
	}
	if !env.skipAWS {
		awsWrite := &dynamodb.BatchWriteItemInput{
			RequestItems: map[string][]types.WriteRequest{
				table: {
					{PutRequest: &types.PutRequest{Item: map[string]types.AttributeValue{
						"Id":   &types.AttributeValueMemberS{Value: "1"},
						"Name": &types.AttributeValueMemberS{Value: "one"},
					}}},
					{PutRequest: &types.PutRequest{Item: map[string]types.AttributeValue{
						"Id":   &types.AttributeValueMemberS{Value: "2"},
						"Name": &types.AttributeValueMemberS{Value: "two"},
					}}},
				},
			},
		}
		if _, err := env.aws.BatchWriteItem(env.ctx, awsWrite); err != nil {
			return fmt.Errorf("aws batch write put: %w", err)
		}
	}

	delInput := &dynamodb.BatchWriteItemInput{
		RequestItems: map[string][]types.WriteRequest{
			table: {
				{DeleteRequest: &types.DeleteRequest{Key: map[string]types.AttributeValue{
					"Id": &types.AttributeValueMemberS{Value: "1"},
				}}},
			},
		},
	}
	simDel, err := env.sim.BatchWriteItem(env.ctx, delInput)
	if err != nil {
		return fmt.Errorf("simulith batch write delete: %w", err)
	}
	if !env.skipAWS {
		awsDel, err := env.aws.BatchWriteItem(env.ctx, delInput)
		if err != nil {
			return fmt.Errorf("aws batch write delete: %w", err)
		}
		if err := compareOutputs(awsDel, simDel); err != nil {
			return err
		}
	}

	simGet, err := env.sim.GetItem(env.ctx, &dynamodb.GetItemInput{
		TableName: aws.String(table),
		Key:       map[string]types.AttributeValue{"Id": &types.AttributeValueMemberS{Value: "2"}},
	})
	if err != nil {
		return fmt.Errorf("simulith get after batch: %w", err)
	}
	if simGet.Item == nil {
		return fmt.Errorf("simulith: expected item 2 after batch delete")
	}

	simMissing, err := env.sim.GetItem(env.ctx, &dynamodb.GetItemInput{
		TableName: aws.String(table),
		Key:       map[string]types.AttributeValue{"Id": &types.AttributeValueMemberS{Value: "1"}},
	})
	if err != nil {
		return fmt.Errorf("simulith get deleted item: %w", err)
	}
	if simMissing.Item != nil {
		return fmt.Errorf("simulith: expected item 1 deleted")
	}
	return nil
}

func scenarioBatchGetItem(env *env) error {
	table := env.tableName("batch-get")
	defer env.cleanupSim(table)
	defer env.cleanupAWS(table)

	if err := setupHashTable(env, table, "Id"); err != nil {
		return err
	}

	items := []map[string]types.AttributeValue{
		{"Id": &types.AttributeValueMemberS{Value: "1"}, "Name": &types.AttributeValueMemberS{Value: "one"}},
		{"Id": &types.AttributeValueMemberS{Value: "2"}, "Name": &types.AttributeValueMemberS{Value: "two"}},
	}
	for _, item := range items {
		if err := putItemBoth(env, table, item); err != nil {
			return err
		}
	}

	getInput := &dynamodb.BatchGetItemInput{
		RequestItems: map[string]types.KeysAndAttributes{
			table: {
				Keys: []map[string]types.AttributeValue{
					{"Id": &types.AttributeValueMemberS{Value: "1"}},
					{"Id": &types.AttributeValueMemberS{Value: "missing"}},
					{"Id": &types.AttributeValueMemberS{Value: "2"}},
				},
			},
		},
	}
	simOut, err := env.sim.BatchGetItem(env.ctx, getInput)
	if err != nil {
		return fmt.Errorf("simulith batch get item: %w", err)
	}
	got := simOut.Responses[table]
	if len(got) != 2 {
		return fmt.Errorf("simulith batch get: expected 2 items, got %d", len(got))
	}

	if env.skipAWS {
		return nil
	}

	awsOut, err := env.aws.BatchGetItem(env.ctx, getInput)
	if err != nil {
		return fmt.Errorf("aws batch get item: %w", err)
	}
	sortBatchGetItems(simOut, table)
	sortBatchGetItems(awsOut, table)
	return compareOutputs(awsOut, simOut)
}

func scenarioTransactWriteGetItems(env *env) error {
	table := env.tableName("transact")
	defer env.cleanupSim(table)
	defer env.cleanupAWS(table)

	if err := setupHashTable(env, table, "Id"); err != nil {
		return err
	}

	writeInput := &dynamodb.TransactWriteItemsInput{
		TransactItems: []types.TransactWriteItem{
			{Put: &types.Put{
				TableName: aws.String(table),
				Item: map[string]types.AttributeValue{
					"Id":   &types.AttributeValueMemberS{Value: "1"},
					"Name": &types.AttributeValueMemberS{Value: "one"},
				},
			}},
			{Put: &types.Put{
				TableName: aws.String(table),
				Item: map[string]types.AttributeValue{
					"Id":   &types.AttributeValueMemberS{Value: "2"},
					"Name": &types.AttributeValueMemberS{Value: "two"},
				},
			}},
		},
	}
	if _, err := env.sim.TransactWriteItems(env.ctx, writeInput); err != nil {
		return fmt.Errorf("simulith transact write: %w", err)
	}
	if !env.skipAWS {
		if _, err := env.aws.TransactWriteItems(env.ctx, writeInput); err != nil {
			return fmt.Errorf("aws transact write: %w", err)
		}
	}

	getInput := &dynamodb.TransactGetItemsInput{
		TransactItems: []types.TransactGetItem{
			{Get: &types.Get{
				TableName: aws.String(table),
				Key:       map[string]types.AttributeValue{"Id": &types.AttributeValueMemberS{Value: "1"}},
			}},
			{Get: &types.Get{
				TableName: aws.String(table),
				Key:       map[string]types.AttributeValue{"Id": &types.AttributeValueMemberS{Value: "missing"}},
			}},
			{Get: &types.Get{
				TableName: aws.String(table),
				Key:       map[string]types.AttributeValue{"Id": &types.AttributeValueMemberS{Value: "2"}},
			}},
		},
	}
	simGet, err := env.sim.TransactGetItems(env.ctx, getInput)
	if err != nil {
		return fmt.Errorf("simulith transact get: %w", err)
	}
	if len(simGet.Responses) != 3 {
		return fmt.Errorf("simulith transact get: expected 3 responses, got %d", len(simGet.Responses))
	}
	if simGet.Responses[0].Item == nil || simGet.Responses[1].Item != nil || simGet.Responses[2].Item == nil {
		return fmt.Errorf("simulith transact get: unexpected found/missing pattern")
	}

	if env.skipAWS {
		return nil
	}

	awsGet, err := env.aws.TransactGetItems(env.ctx, getInput)
	if err != nil {
		return fmt.Errorf("aws transact get: %w", err)
	}
	return compareOutputs(awsGet, simGet)
}

func scenarioProjectionExpression(env *env) error {
	table := env.tableName("projection")
	defer env.cleanupSim(table)
	defer env.cleanupAWS(table)

	if err := setupHashTable(env, table, "Id"); err != nil {
		return err
	}

	item := map[string]types.AttributeValue{
		"Id":    &types.AttributeValueMemberS{Value: "1"},
		"Name":  &types.AttributeValueMemberS{Value: "alpha"},
		"Extra": &types.AttributeValueMemberS{Value: "drop-me"},
	}
	if err := putItemBoth(env, table, item); err != nil {
		return err
	}

	getInput := &dynamodb.GetItemInput{
		TableName:            aws.String(table),
		Key:                  map[string]types.AttributeValue{"Id": &types.AttributeValueMemberS{Value: "1"}},
		ProjectionExpression: aws.String("#N"),
		ExpressionAttributeNames: map[string]string{
			"#N": "Name",
		},
	}
	simGet, err := env.sim.GetItem(env.ctx, getInput)
	if err != nil {
		return fmt.Errorf("simulith get item projection: %w", err)
	}
	if simGet.Item == nil || len(simGet.Item) != 1 {
		return fmt.Errorf("simulith get item projection: expected 1 attribute, got %d", len(simGet.Item))
	}
	if _, ok := simGet.Item["Name"]; !ok {
		return fmt.Errorf("simulith get item projection: missing Name")
	}

	queryInput := &dynamodb.QueryInput{
		TableName:              aws.String(table),
		KeyConditionExpression: aws.String("Id = :id"),
		ProjectionExpression:   aws.String("#n"),
		ExpressionAttributeNames: map[string]string{
			"#n": "Name",
		},
		ExpressionAttributeValues: map[string]types.AttributeValue{
			":id": &types.AttributeValueMemberS{Value: "1"},
		},
	}
	simQuery, err := env.sim.Query(env.ctx, queryInput)
	if err != nil {
		return fmt.Errorf("simulith query projection: %w", err)
	}
	if len(simQuery.Items) != 1 || len(simQuery.Items[0]) != 1 {
		return fmt.Errorf("simulith query projection: unexpected item shape")
	}

	if env.skipAWS {
		return nil
	}

	awsGet, err := env.aws.GetItem(env.ctx, getInput)
	if err != nil {
		return fmt.Errorf("aws get item projection: %w", err)
	}
	if err := compareOutputs(awsGet, simGet); err != nil {
		return err
	}

	awsQuery, err := env.aws.Query(env.ctx, queryInput)
	if err != nil {
		return fmt.Errorf("aws query projection: %w", err)
	}
	return compareOutputs(awsQuery, simQuery)
}

func scenarioUpdateExpressionIfNotExists(env *env) error {
	table := env.tableName("update-if-not-exists")
	defer env.cleanupSim(table)
	defer env.cleanupAWS(table)

	if err := setupHashTable(env, table, "Id"); err != nil {
		return err
	}
	if err := putItemBoth(env, table, map[string]types.AttributeValue{
		"Id":     &types.AttributeValueMemberS{Value: "1"},
		"SrcNum": &types.AttributeValueMemberN{Value: "5"},
		"Sum":    &types.AttributeValueMemberN{Value: "10"},
		"DecVal": &types.AttributeValueMemberN{Value: "8"},
		"Tmp":    &types.AttributeValueMemberS{Value: "drop"},
		"Gone":   &types.AttributeValueMemberS{Value: "still"},
	}); err != nil {
		return err
	}

	input := &dynamodb.UpdateItemInput{
		TableName: aws.String(table),
		Key: map[string]types.AttributeValue{
			"Id": &types.AttributeValueMemberS{Value: "1"},
		},
		UpdateExpression: aws.String("REMOVE #tmp SET #n = if_not_exists(#n, :def), #copy = #src, #sum = #sum + :inc, #dec = #dec - :one, #prev = if_not_exists(#gone, :z)"),
		ExpressionAttributeNames: map[string]string{
			"#n":    "Name",
			"#src":  "SrcNum",
			"#copy": "CopyNum",
			"#sum":  "Sum",
			"#dec":  "DecVal",
			"#tmp":  "Tmp",
			"#gone": "Gone",
			"#prev": "PrevVal",
		},
		ExpressionAttributeValues: map[string]types.AttributeValue{
			":def": &types.AttributeValueMemberS{Value: "unnamed"},
			":inc": &types.AttributeValueMemberN{Value: "3"},
			":one": &types.AttributeValueMemberN{Value: "1"},
			":z":   &types.AttributeValueMemberS{Value: "missing"},
		},
		ReturnValues: types.ReturnValueAllNew,
	}
	return runAndCompare(env, input, updateBoth)
}

func scenarioUpdateExpressionIfNotExistsInvalid(env *env) error {
	table := env.tableName("update-ifne-invalid")
	defer env.cleanupSim(table)
	defer env.cleanupAWS(table)

	if err := setupHashTable(env, table, "Id"); err != nil {
		return err
	}
	if err := putItemBoth(env, table, map[string]types.AttributeValue{
		"Id": &types.AttributeValueMemberS{Value: "1"},
		"a":  &types.AttributeValueMemberS{Value: "x"},
	}); err != nil {
		return err
	}

	input := &dynamodb.UpdateItemInput{
		TableName: aws.String(table),
		Key: map[string]types.AttributeValue{
			"Id": &types.AttributeValueMemberS{Value: "1"},
		},
		UpdateExpression: aws.String("SET x = :a + :b + :c"),
		ExpressionAttributeValues: map[string]types.AttributeValue{
			":a": &types.AttributeValueMemberN{Value: "1"},
			":b": &types.AttributeValueMemberN{Value: "2"},
			":c": &types.AttributeValueMemberN{Value: "3"},
		},
	}
	_, simErr := env.sim.UpdateItem(env.ctx, input)
	if err := requireAPICode(simErr, "ValidationException"); err != nil {
		return fmt.Errorf("simulith: %w", err)
	}
	if env.skipAWS {
		return nil
	}
	_, awsErr := env.aws.UpdateItem(env.ctx, input)
	if err := requireAPICode(awsErr, "ValidationException"); err != nil {
		return fmt.Errorf("aws: %w", err)
	}
	return nil
}

func scenarioUpdateExpressionAddDelete(env *env) error {
	table := env.tableName("update-add-delete")
	defer env.cleanupSim(table)
	defer env.cleanupAWS(table)

	if err := setupHashTable(env, table, "Id"); err != nil {
		return err
	}
	if err := putItemBoth(env, table, map[string]types.AttributeValue{
		"Id":    &types.AttributeValueMemberS{Value: "1"},
		"Score": &types.AttributeValueMemberN{Value: "10"},
		"Tags":  &types.AttributeValueMemberSS{Value: []string{"alpha", "beta"}},
	}); err != nil {
		return err
	}

	input := &dynamodb.UpdateItemInput{
		TableName: aws.String(table),
		Key: map[string]types.AttributeValue{
			"Id": &types.AttributeValueMemberS{Value: "1"},
		},
		UpdateExpression: aws.String("ADD Score :n DELETE Tags :drop"),
		ExpressionAttributeValues: map[string]types.AttributeValue{
			":n":    &types.AttributeValueMemberN{Value: "5"},
			":drop": &types.AttributeValueMemberSS{Value: []string{"alpha"}},
		},
		ReturnValues: types.ReturnValueAllNew,
	}
	return runAndCompare(env, input, updateBoth)
}

func scenarioQueryScan1MBPagination(env *env) error {
	table := env.tableName("page-1mb")
	defer env.cleanupSim(table)
	defer env.cleanupAWS(table)

	if err := setupHashTable(env, table, "Id"); err != nil {
		return err
	}

	blob := strings.Repeat("x", 380<<10)
	for _, id := range []string{"1", "2", "3"} {
		item := map[string]types.AttributeValue{
			"Id":   &types.AttributeValueMemberS{Value: id},
			"Data": &types.AttributeValueMemberS{Value: blob},
		}
		if err := putItemBoth(env, table, item); err != nil {
			return err
		}
	}

	collectScanPages := func(client *dynamodb.Client, label string) ([]map[string]types.AttributeValue, error) {
		page1, err := client.Scan(env.ctx, &dynamodb.ScanInput{
			TableName: aws.String(table),
			Limit:     aws.Int32(100),
		})
		if err != nil {
			return nil, fmt.Errorf("%s scan page 1: %w", label, err)
		}
		if page1.LastEvaluatedKey == nil {
			return nil, fmt.Errorf("%s scan page 1: expected LastEvaluatedKey (pagination)", label)
		}
		var all []map[string]types.AttributeValue
		all = append(all, page1.Items...)
		var lek map[string]types.AttributeValue = page1.LastEvaluatedKey
		for page := 2; ; page++ {
			out, err := client.Scan(env.ctx, &dynamodb.ScanInput{
				TableName:         aws.String(table),
				Limit:             aws.Int32(100),
				ExclusiveStartKey: lek,
			})
			if err != nil {
				return nil, fmt.Errorf("%s scan page %d: %w", label, page, err)
			}
			all = append(all, out.Items...)
			if out.LastEvaluatedKey == nil {
				break
			}
			lek = out.LastEvaluatedKey
		}
		if len(all) != 3 {
			return nil, fmt.Errorf("%s scan: expected 3 items across pages, got %d", label, len(all))
		}
		return all, nil
	}

	simItems, err := collectScanPages(env.sim, "simulith")
	if err != nil {
		return err
	}

	if env.skipAWS {
		return nil
	}

	awsItems, err := collectScanPages(env.aws, "aws")
	if err != nil {
		return err
	}
	sortScanItems(simItems)
	sortScanItems(awsItems)
	return compareOutputs(awsItems, simItems)
}

func scenarioParallelScan(env *env) error {
	table := env.tableName("parallel-scan")
	defer env.cleanupSim(table)
	defer env.cleanupAWS(table)

	if err := setupHashTable(env, table, "Id"); err != nil {
		return err
	}
	for _, id := range []string{"1", "2", "3", "4"} {
		if err := putItemBoth(env, table, map[string]types.AttributeValue{
			"Id": &types.AttributeValueMemberS{Value: id},
		}); err != nil {
			return err
		}
	}

	mergeParallelScan := func(client *dynamodb.Client) (int, error) {
		seen := map[string]struct{}{}
		for seg := int32(0); seg < 2; seg++ {
			out, err := client.Scan(env.ctx, &dynamodb.ScanInput{
				TableName:     aws.String(table),
				Segment:       aws.Int32(seg),
				TotalSegments: aws.Int32(2),
			})
			if err != nil {
				return 0, err
			}
			for _, item := range out.Items {
				id := item["Id"].(*types.AttributeValueMemberS).Value
				seen[id] = struct{}{}
			}
		}
		return len(seen), nil
	}

	simCount, err := mergeParallelScan(env.sim)
	if err != nil {
		return fmt.Errorf("simulith parallel scan: %w", err)
	}
	if simCount != 4 {
		return fmt.Errorf("simulith parallel scan: expected 4 items, got %d", simCount)
	}

	if env.skipAWS {
		return nil
	}

	awsCount, err := mergeParallelScan(env.aws)
	if err != nil {
		return fmt.Errorf("aws parallel scan: %w", err)
	}
	if awsCount != 4 {
		return fmt.Errorf("aws parallel scan: expected 4 items, got %d", awsCount)
	}

	simFull, err := env.sim.Scan(env.ctx, &dynamodb.ScanInput{TableName: aws.String(table)})
	if err != nil {
		return fmt.Errorf("simulith full scan: %w", err)
	}
	awsFull, err := env.aws.Scan(env.ctx, &dynamodb.ScanInput{TableName: aws.String(table)})
	if err != nil {
		return fmt.Errorf("aws full scan: %w", err)
	}
	return compareOutputs(awsFull, simFull)
}

func pollListTags(ctx context.Context, client *dynamodb.Client, input *dynamodb.ListTagsOfResourceInput, key, value string) error {
	const maxAttempts = 30
	for attempt := 1; attempt <= maxAttempts; attempt++ {
		out, err := client.ListTagsOfResource(ctx, input)
		if err != nil {
			return err
		}
		if tagsContain(out.Tags, key, value) {
			return nil
		}
		if attempt < maxAttempts {
			time.Sleep(2 * time.Second)
		}
	}
	return fmt.Errorf("tag %s=%s not visible after %d attempts", key, value, maxAttempts)
}

func pollListTagsEmpty(ctx context.Context, client *dynamodb.Client, input *dynamodb.ListTagsOfResourceInput) error {
	const maxAttempts = 30
	for attempt := 1; attempt <= maxAttempts; attempt++ {
		out, err := client.ListTagsOfResource(ctx, input)
		if err != nil {
			return err
		}
		if len(out.Tags) == 0 {
			return nil
		}
		if attempt < maxAttempts {
			time.Sleep(2 * time.Second)
		}
	}
	return fmt.Errorf("tags still present after %d attempts", maxAttempts)
}

func sortBatchGetItems(out *dynamodb.BatchGetItemOutput, table string) {
	items := out.Responses[table]
	sort.Slice(items, func(i, j int) bool {
		return itemSortKey(items[i]) < itemSortKey(items[j])
	})
	out.Responses[table] = items
}

func sortScanItems(items []map[string]types.AttributeValue) {
	sort.Slice(items, func(i, j int) bool {
		return itemSortKey(items[i]) < itemSortKey(items[j])
	})
}

func itemSortKey(item map[string]types.AttributeValue) string {
	if item == nil {
		return ""
	}
	if v, ok := item["Id"].(*types.AttributeValueMemberS); ok {
		return v.Value
	}
	return ""
}

func tagsContain(tags []types.Tag, key, value string) bool {
	for _, t := range tags {
		if aws.ToString(t.Key) == key && aws.ToString(t.Value) == value {
			return true
		}
	}
	return false
}

func compareTagLists(awsTags, simTags []types.Tag) error {
	sortTags := func(tags []types.Tag) []types.Tag {
		out := append([]types.Tag(nil), tags...)
		sort.Slice(out, func(i, j int) bool {
			return aws.ToString(out[i].Key) < aws.ToString(out[j].Key)
		})
		return out
	}
	a := sortTags(awsTags)
	s := sortTags(simTags)
	if len(a) != len(s) {
		return fmt.Errorf("tag count mismatch aws=%d sim=%d", len(a), len(s))
	}
	for i := range a {
		if aws.ToString(a[i].Key) != aws.ToString(s[i].Key) ||
			aws.ToString(a[i].Value) != aws.ToString(s[i].Value) {
			return fmt.Errorf("tag mismatch at %d", i)
		}
	}
	return nil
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
	ok, diff, detail := compare.EqualWithDetail(awsJSON, simJSON)
	if !ok {
		return newDiffError(diff, detail)
	}
	return nil
}
