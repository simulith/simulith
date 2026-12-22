import {
  DynamoDBClient,
  GetItemCommand,
  PutItemCommand,
} from '@aws-sdk/client-dynamodb';
import { marshall, unmarshall } from '@aws-sdk/util-dynamodb';
import { awsCredentials, awsRegion, runtimeEndpoint } from '../config';
import type { TableKeys } from './dynamodb';

const client = new DynamoDBClient({
  region: awsRegion,
  endpoint: runtimeEndpoint(),
  credentials: awsCredentials,
});

function buildStringKey(
  key: Record<string, string>,
  keys: TableKeys,
): Record<string, string> {
  const out: Record<string, string> = {
    [keys.hashKey]: key[keys.hashKey],
  };
  if (keys.rangeKey) {
    out[keys.rangeKey] = key[keys.rangeKey];
  }
  return out;
}

export async function getItemDocument(
  tableName: string,
  key: Record<string, string>,
  keys: TableKeys,
): Promise<Record<string, unknown>> {
  const out = await client.send(
    new GetItemCommand({
      TableName: tableName,
      Key: marshall(buildStringKey(key, keys)),
    }),
  );
  if (!out.Item) {
    throw new Error('Item not found');
  }
  return unmarshall(out.Item) as Record<string, unknown>;
}

export async function putItemDocument(
  tableName: string,
  doc: Record<string, unknown>,
): Promise<void> {
  await client.send(
    new PutItemCommand({
      TableName: tableName,
      Item: marshall(doc, { removeUndefinedValues: true }),
    }),
  );
}

export function parseJsonDocument(text: string): Record<string, unknown> {
  let parsed: unknown;
  try {
    parsed = JSON.parse(text);
  } catch {
    throw new Error('Invalid JSON');
  }
  if (typeof parsed !== 'object' || parsed === null || Array.isArray(parsed)) {
    throw new Error('JSON document must be a single object');
  }
  return parsed as Record<string, unknown>;
}
