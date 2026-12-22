import {
  DescribeStreamCommand,
  DynamoDBStreamsClient,
  GetRecordsCommand,
  GetShardIteratorCommand,
  ListStreamsCommand,
} from '@aws-sdk/client-dynamodb-streams';
import { awsCredentials, awsRegion, runtimeEndpoint } from '../config';

const client = new DynamoDBStreamsClient({
  region: awsRegion,
  endpoint: runtimeEndpoint(),
  credentials: awsCredentials,
});

export type TableStreamSummary = {
  streamArn: string;
  streamLabel: string;
  streamStatus: string;
  streamViewType: string;
  shardId: string;
  tableName: string;
};

export type StreamRecordRow = {
  eventName: string;
  sequenceNumber: string;
  keysPreview: string;
};

export async function describeTableStream(tableName: string): Promise<TableStreamSummary | null> {
  const listed = await client.send(
    new ListStreamsCommand({ TableName: tableName, Limit: 1 }),
  );
  const first = listed.Streams?.[0];
  if (!first?.StreamArn) return null;

  const described = await client.send(
    new DescribeStreamCommand({ StreamArn: first.StreamArn }),
  );
  const desc = described.StreamDescription;
  const shard = desc?.Shards?.[0];
  const shardId = shard && 'ShardId' in shard ? String(shard.ShardId ?? '') : '';
  if (!desc?.StreamArn || !shardId) {
    throw new Error('Stream metadata is incomplete');
  }

  return {
    streamArn: desc.StreamArn,
    streamLabel: desc.StreamLabel ?? '',
    streamStatus: desc.StreamStatus ?? 'UNKNOWN',
    streamViewType: desc.StreamViewType ?? 'UNKNOWN',
    shardId,
    tableName: desc.TableName ?? tableName,
  };
}

export async function loadRecentStreamRecords(
  summary: TableStreamSummary,
  limit = 25,
): Promise<StreamRecordRow[]> {
  const iterOut = await client.send(
    new GetShardIteratorCommand({
      StreamArn: summary.streamArn,
      ShardId: summary.shardId,
      ShardIteratorType: 'TRIM_HORIZON',
    }),
  );
  const iterator = iterOut.ShardIterator;
  if (!iterator) return [];

  const recordsOut = await client.send(
    new GetRecordsCommand({ ShardIterator: iterator, Limit: limit }),
  );
  const rows: StreamRecordRow[] = [];
  for (const rec of recordsOut.Records ?? []) {
    const keys = rec.dynamodb?.Keys;
    let keysPreview = '—';
    if (keys && Object.keys(keys).length > 0) {
      keysPreview = JSON.stringify(keys);
    }
    rows.push({
      eventName: rec.eventName ?? 'UNKNOWN',
      sequenceNumber: rec.dynamodb?.SequenceNumber ?? '—',
      keysPreview,
    });
  }
  return rows;
}
