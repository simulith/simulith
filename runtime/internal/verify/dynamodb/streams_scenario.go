package dynamodb

import (
	"context"
	"fmt"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	ddbtypes "github.com/aws/aws-sdk-go-v2/service/dynamodb/types"
	"github.com/aws/aws-sdk-go-v2/service/dynamodbstreams"
	streamtypes "github.com/aws/aws-sdk-go-v2/service/dynamodbstreams/types"
)

func scenarioStreams(env *env) error {
	table := env.tableName("streams")
	defer env.cleanupSim(table)
	defer env.cleanupAWS(table)

	if err := runSimWithRetry("create table", func() error {
		return env.createTableCall(env.sim, table, func(ctx context.Context) error {
			return createHashTableWithStream(ctx, env.sim, table, "Id")
		})
	}); err != nil {
		return err
	}
	if err := waitTableReady(env.ctx, env.sim, table); err != nil {
		return err
	}
	if !env.skipAWS {
		if err := env.createTableCall(env.aws, table, func(ctx context.Context) error {
			return createHashTableWithStream(ctx, env.aws, table, "Id")
		}); err != nil {
			return fmt.Errorf("aws create table: %w", err)
		}
		if err := waitTableActive(env.ctx, env.aws, table); err != nil {
			return fmt.Errorf("aws wait table: %w", err)
		}
		awsStreams, err := NewAWSStreamsClient(env.ctx, env.region)
		if err != nil {
			return err
		}
		env.awsStreams = awsStreams
	}

	item := map[string]ddbtypes.AttributeValue{
		"Id":   &ddbtypes.AttributeValueMemberS{Value: "1"},
		"Name": &ddbtypes.AttributeValueMemberS{Value: "alpha"},
	}
	if err := putItemBoth(env, table, item); err != nil {
		return err
	}
	update := &dynamodb.UpdateItemInput{
		TableName:                aws.String(table),
		Key:                      map[string]ddbtypes.AttributeValue{"Id": &ddbtypes.AttributeValueMemberS{Value: "1"}},
		UpdateExpression:         aws.String("SET #n = :name"),
		ExpressionAttributeNames: map[string]string{"#n": "Name"},
		ExpressionAttributeValues: map[string]ddbtypes.AttributeValue{
			":name": &ddbtypes.AttributeValueMemberS{Value: "beta"},
		},
	}
	if _, err := env.sim.UpdateItem(env.ctx, update); err != nil {
		return fmt.Errorf("simulith update item: %w", err)
	}
	if !env.skipAWS {
		if _, err := env.aws.UpdateItem(env.ctx, update); err != nil {
			return fmt.Errorf("aws update item: %w", err)
		}
	}
	del := &dynamodb.DeleteItemInput{
		TableName: aws.String(table),
		Key:       map[string]ddbtypes.AttributeValue{"Id": &ddbtypes.AttributeValueMemberS{Value: "1"}},
	}
	if _, err := env.sim.DeleteItem(env.ctx, del); err != nil {
		return fmt.Errorf("simulith delete item: %w", err)
	}
	if !env.skipAWS {
		if _, err := env.aws.DeleteItem(env.ctx, del); err != nil {
			return fmt.Errorf("aws delete item: %w", err)
		}
	}

	simRead, err := collectStreamEvents(env.ctx, env.simStreams, table)
	if err != nil {
		return fmt.Errorf("simulith streams: %w", err)
	}
	if simRead.shards != 1 {
		return fmt.Errorf("simulith streams: expected 1 shard, got %d", simRead.shards)
	}
	if err := expectStreamEvents(simRead.events); err != nil {
		return fmt.Errorf("simulith streams: %w", err)
	}
	if env.skipAWS {
		return nil
	}
	awsRead, err := collectStreamEvents(env.ctx, env.awsStreams, table)
	if err != nil {
		return fmt.Errorf("aws streams: %w", err)
	}
	if awsRead.shards < 1 {
		return fmt.Errorf("aws streams: expected at least 1 shard")
	}
	if err := expectStreamEvents(awsRead.events); err != nil {
		return fmt.Errorf("aws streams: %w", err)
	}
	return compareOutputs(awsRead.events, simRead.events)
}

func createHashTableWithStream(ctx context.Context, client *dynamodb.Client, table, hashAttr string) error {
	_, err := client.CreateTable(ctx, &dynamodb.CreateTableInput{
		TableName: aws.String(table),
		KeySchema: []ddbtypes.KeySchemaElement{
			{AttributeName: aws.String(hashAttr), KeyType: ddbtypes.KeyTypeHash},
		},
		AttributeDefinitions: []ddbtypes.AttributeDefinition{
			{AttributeName: aws.String(hashAttr), AttributeType: ddbtypes.ScalarAttributeTypeS},
		},
		BillingMode: ddbtypes.BillingModePayPerRequest,
		StreamSpecification: &ddbtypes.StreamSpecification{
			StreamEnabled:  aws.Bool(true),
			StreamViewType: ddbtypes.StreamViewTypeNewAndOldImages,
		},
	})
	return err
}

type streamEventSnap struct {
	EventName      string `json:"eventName"`
	EventSource    string `json:"eventSource"`
	Keys           any    `json:"keys"`
	NewImage       any    `json:"newImage,omitempty"`
	OldImage       any    `json:"oldImage,omitempty"`
	StreamViewType string `json:"streamViewType"`
}

type streamRead struct {
	events []streamEventSnap
	shards int
}

func collectStreamEvents(ctx context.Context, client *dynamodbstreams.Client, table string) (streamRead, error) {
	if client == nil {
		return streamRead{}, fmt.Errorf("streams client is not configured")
	}
	deadline := time.Now().Add(90 * time.Second)
	var lastCount int
	for {
		arn, shardIDs, err := enabledStream(ctx, client, table)
		if err != nil && time.Now().After(deadline) {
			return streamRead{}, err
		}
		if arn != "" && len(shardIDs) > 0 {
			events, err := readTrimHorizon(ctx, client, arn, shardIDs)
			if err != nil {
				return streamRead{}, err
			}
			lastCount = len(events)
			if len(events) >= 3 {
				return streamRead{events: events[:3], shards: len(shardIDs)}, nil
			}
		}
		if time.Now().After(deadline) {
			return streamRead{}, fmt.Errorf("timed out waiting for 3 stream records, got %d", lastCount)
		}
		select {
		case <-ctx.Done():
			return streamRead{}, ctx.Err()
		case <-time.After(time.Second):
		}
	}
}

func enabledStream(ctx context.Context, client *dynamodbstreams.Client, table string) (string, []string, error) {
	out, err := client.ListStreams(ctx, &dynamodbstreams.ListStreamsInput{
		TableName: aws.String(table),
	})
	if err != nil {
		return "", nil, err
	}
	if len(out.Streams) != 1 || out.Streams[0].StreamArn == nil {
		return "", nil, fmt.Errorf("expected 1 stream for %s, got %d", table, len(out.Streams))
	}
	arn := aws.ToString(out.Streams[0].StreamArn)
	desc, err := client.DescribeStream(ctx, &dynamodbstreams.DescribeStreamInput{
		StreamArn: aws.String(arn),
	})
	if err != nil {
		return "", nil, err
	}
	if desc.StreamDescription == nil {
		return "", nil, fmt.Errorf("missing stream description")
	}
	if desc.StreamDescription.StreamStatus != streamtypes.StreamStatusEnabled {
		return "", nil, nil
	}
	if desc.StreamDescription.StreamViewType != streamtypes.StreamViewTypeNewAndOldImages {
		return "", nil, fmt.Errorf("stream view type %s", desc.StreamDescription.StreamViewType)
	}
	if aws.ToString(desc.StreamDescription.TableName) != table {
		return "", nil, fmt.Errorf("stream table %s", aws.ToString(desc.StreamDescription.TableName))
	}
	if len(desc.StreamDescription.Shards) == 0 {
		return "", nil, fmt.Errorf("stream has no shards")
	}
	ids := make([]string, 0, len(desc.StreamDescription.Shards))
	for _, shard := range desc.StreamDescription.Shards {
		if id := aws.ToString(shard.ShardId); id != "" {
			ids = append(ids, id)
		}
	}
	return arn, ids, nil
}

func readTrimHorizon(ctx context.Context, client *dynamodbstreams.Client, arn string, shardIDs []string) ([]streamEventSnap, error) {
	snaps := make([]streamEventSnap, 0, 3)
	for _, shardID := range shardIDs {
		iter, err := client.GetShardIterator(ctx, &dynamodbstreams.GetShardIteratorInput{
			StreamArn:         aws.String(arn),
			ShardId:           aws.String(shardID),
			ShardIteratorType: streamtypes.ShardIteratorTypeTrimHorizon,
		})
		if err != nil {
			return nil, err
		}
		out, err := client.GetRecords(ctx, &dynamodbstreams.GetRecordsInput{
			ShardIterator: iter.ShardIterator,
			Limit:         aws.Int32(100),
		})
		if err != nil {
			return nil, err
		}
		for _, rec := range out.Records {
			if rec.Dynamodb == nil {
				return nil, fmt.Errorf("record missing dynamodb payload")
			}
			snaps = append(snaps, streamEventSnap{
				EventName:      string(rec.EventName),
				EventSource:    aws.ToString(rec.EventSource),
				Keys:           imageOrNil(rec.Dynamodb.Keys),
				NewImage:       imageOrNil(rec.Dynamodb.NewImage),
				OldImage:       imageOrNil(rec.Dynamodb.OldImage),
				StreamViewType: string(rec.Dynamodb.StreamViewType),
			})
		}
	}
	return snaps, nil
}

func imageOrNil(m map[string]streamtypes.AttributeValue) any {
	if len(m) == 0 {
		return nil
	}
	return m
}

func expectStreamEvents(events []streamEventSnap) error {
	want := []string{"INSERT", "MODIFY", "REMOVE"}
	if len(events) != len(want) {
		return fmt.Errorf("expected %d records, got %d", len(want), len(events))
	}
	for i, name := range want {
		if events[i].EventName != name {
			return fmt.Errorf("record %d event %s, want %s", i, events[i].EventName, name)
		}
		if events[i].EventSource != "aws:dynamodb" {
			return fmt.Errorf("record %d event source %s", i, events[i].EventSource)
		}
		if events[i].StreamViewType != string(streamtypes.StreamViewTypeNewAndOldImages) {
			return fmt.Errorf("record %d view type %s", i, events[i].StreamViewType)
		}
	}
	if events[0].NewImage == nil || events[0].OldImage != nil {
		return fmt.Errorf("INSERT images mismatch")
	}
	if events[1].NewImage == nil || events[1].OldImage == nil {
		return fmt.Errorf("MODIFY images mismatch")
	}
	if events[2].NewImage != nil || events[2].OldImage == nil {
		return fmt.Errorf("REMOVE images mismatch")
	}
	return nil
}
