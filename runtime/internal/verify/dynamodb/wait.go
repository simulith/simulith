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
	awsTableActiveTimeout = 2 * time.Minute
	awsTableDeleteTimeout = 10 * time.Minute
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

func deleteTableSim(parent context.Context, client *dynamodb.Client, table string) error {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(parent), awsTableDeleteTimeout)
	defer cancel()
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

func deleteTableAWS(parent context.Context, client *dynamodb.Client, table string) error {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(parent), awsTableDeleteTimeout)
	defer cancel()
	for {
		_, err := client.DeleteTable(ctx, &dynamodb.DeleteTableInput{TableName: aws.String(table)})
		if err == nil {
			break
		}
		var notFound *types.ResourceNotFoundException
		if errors.As(err, &notFound) {
			return nil
		}
		var inUse *types.ResourceInUseException
		if !errors.As(err, &inUse) {
			return err
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("delete table %q: %w", table, err)
		case <-time.After(3 * time.Second):
		}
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
	return createHashTable(ctx, client, table, hashAttr)
}

func createHashRangeTableAWS(ctx context.Context, client *dynamodb.Client, table, hashAttr, rangeAttr string) error {
	return createHashRangeTable(ctx, client, table, hashAttr, rangeAttr)
}
