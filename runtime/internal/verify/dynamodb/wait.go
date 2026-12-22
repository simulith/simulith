package dynamodb

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb/types"
)

const (
	awsTableActiveTimeout  = 2 * time.Minute
	awsTableDeleteTimeout  = 2 * time.Minute
)

func waitTableActive(ctx context.Context, client *dynamodb.Client, table string) error {
	waiter := dynamodb.NewTableExistsWaiter(client)
	if err := waiter.Wait(ctx, &dynamodb.DescribeTableInput{
		TableName: aws.String(table),
	}, awsTableActiveTimeout); err != nil {
		return fmt.Errorf("wait for table %q active: %w", table, err)
	}
	return nil
}

func deleteTableSim(ctx context.Context, client *dynamodb.Client, table string) error {
	_, err := client.DeleteTable(ctx, &dynamodb.DeleteTableInput{TableName: aws.String(table)})
	if err != nil {
		var notFound *types.ResourceNotFoundException
		if errors.As(err, &notFound) {
			return nil
		}
		return err
	}
	return nil
}

func deleteTableAWS(ctx context.Context, client *dynamodb.Client, table string) error {
	_, err := client.DeleteTable(ctx, &dynamodb.DeleteTableInput{TableName: aws.String(table)})
	if err != nil {
		var notFound *types.ResourceNotFoundException
		if errors.As(err, &notFound) {
			return nil
		}
		return err
	}
	waiter := dynamodb.NewTableNotExistsWaiter(client)
	if err := waiter.Wait(ctx, &dynamodb.DescribeTableInput{
		TableName: aws.String(table),
	}, awsTableDeleteTimeout); err != nil {
		return fmt.Errorf("wait for table %q deleted: %w", table, err)
	}
	return nil
}

func createHashTableAWS(ctx context.Context, client *dynamodb.Client, table, hashAttr string) error {
	if err := createHashTable(ctx, client, table, hashAttr); err != nil {
		return err
	}
	return waitTableActive(ctx, client, table)
}

func createHashRangeTableAWS(ctx context.Context, client *dynamodb.Client, table, hashAttr, rangeAttr string) error {
	if err := createHashRangeTable(ctx, client, table, hashAttr, rangeAttr); err != nil {
		return err
	}
	return waitTableActive(ctx, client, table)
}
