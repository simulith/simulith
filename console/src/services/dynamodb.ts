import {
  CreateTableCommand,
  DeleteItemCommand,
  DeleteTableCommand,
  DescribeTableCommand,
  DynamoDBClient,
  ListTablesCommand,
  PutItemCommand,
  QueryCommand,
  ScanCommand,
  UpdateItemCommand,
  UpdateTableCommand,
  type AttributeValue,
  type KeyType,
  type ScalarAttributeType,
} from '@aws-sdk/client-dynamodb';
import { awsCredentials, awsRegion, runtimeEndpoint } from '../config';

const client = new DynamoDBClient({
  region: awsRegion,
  endpoint: runtimeEndpoint(),
  credentials: awsCredentials,
});

export async function listTables(): Promise<string[]> {
  const names: string[] = [];
  let exclusiveStart: string | undefined;
  do {
    const out = await client.send(
      new ListTablesCommand({ ExclusiveStartTableName: exclusiveStart }),
    );
    if (out.TableNames) {
      names.push(...out.TableNames);
    }
    exclusiveStart = out.LastEvaluatedTableName;
  } while (exclusiveStart);
  return names.sort();
}

export type TableKeys = {
  hashKey: string;
  rangeKey?: string;
};

export async function describeTableKeys(tableName: string): Promise<TableKeys> {
  const out = await client.send(new DescribeTableCommand({ TableName: tableName }));
  const schema = out.Table?.KeySchema ?? [];
  const hashKey = schema.find((k) => k.KeyType === 'HASH')?.AttributeName;
  const rangeKey = schema.find((k) => k.KeyType === 'RANGE')?.AttributeName;
  if (!hashKey) {
    throw new Error(`Table ${tableName} has no hash key`);
  }
  return { hashKey, rangeKey };
}

export type TableSummary = {
  tableArn: string;
  tableStatus: string;
  itemCount?: number;
  creationDate?: Date;
  billingMode?: string;
  gsiCount: number;
  readCapacity?: number;
  writeCapacity?: number;
  tableClass?: string;
};

export type GsiSummary = {
  name: string;
  status: string;
  hashKey: string;
  hashKeyType: string;
  rangeKey?: string;
  rangeKeyType?: string;
  projection: string;
  readCapacity?: number;
  writeCapacity?: number;
};

export async function describeTableSummary(tableName: string): Promise<TableSummary> {
  const out = await client.send(new DescribeTableCommand({ TableName: tableName }));
  const table = out.Table;
  if (!table) {
    throw new Error(`Table ${tableName} not found`);
  }
  const throughput = table.ProvisionedThroughput;
  return {
    tableArn: table.TableArn ?? '',
    tableStatus: table.TableStatus ?? 'UNKNOWN',
    itemCount: table.ItemCount,
    creationDate: table.CreationDateTime,
    billingMode: table.BillingModeSummary?.BillingMode,
    gsiCount: table.GlobalSecondaryIndexes?.length ?? 0,
    readCapacity: throughput?.ReadCapacityUnits,
    writeCapacity: throughput?.WriteCapacityUnits,
    tableClass: table.TableClassSummary?.TableClass,
  };
}

export async function describeTableGsis(tableName: string): Promise<GsiSummary[]> {
  const out = await client.send(new DescribeTableCommand({ TableName: tableName }));
  const defs = out.Table?.AttributeDefinitions ?? [];
  const typeOf = (name: string) => defs.find((d) => d.AttributeName === name)?.AttributeType ?? 'S';
  return (out.Table?.GlobalSecondaryIndexes ?? []).map((gsi) => {
    const schema = gsi.KeySchema ?? [];
    const hashKey = schema.find((k) => k.KeyType === 'HASH')?.AttributeName ?? '';
    const rangeKey = schema.find((k) => k.KeyType === 'RANGE')?.AttributeName;
    const proj = gsi.Projection?.ProjectionType ?? 'ALL';
    return {
      name: gsi.IndexName ?? '',
      status: gsi.IndexStatus ?? 'ACTIVE',
      hashKey,
      hashKeyType: typeOf(hashKey),
      rangeKey,
      rangeKeyType: rangeKey ? typeOf(rangeKey) : undefined,
      projection: proj === 'KEYS_ONLY' ? 'Keys only' : proj === 'INCLUDE' ? 'Include' : 'All',
      readCapacity: gsi.ProvisionedThroughput?.ReadCapacityUnits,
      writeCapacity: gsi.ProvisionedThroughput?.WriteCapacityUnits,
    };
  });
}

export async function updateGlobalSecondaryIndexThroughput(
  tableName: string,
  indexName: string,
  readCapacityUnits: number,
  writeCapacityUnits: number,
): Promise<void> {
  const name = indexName.trim();
  if (!name) throw new Error('Index name is required');
  if (!Number.isFinite(readCapacityUnits) || readCapacityUnits < 1) {
    throw new Error('Read capacity units must be at least 1');
  }
  if (!Number.isFinite(writeCapacityUnits) || writeCapacityUnits < 1) {
    throw new Error('Write capacity units must be at least 1');
  }
  await client.send(
    new UpdateTableCommand({
      TableName: tableName,
      GlobalSecondaryIndexUpdates: [
        {
          Update: {
            IndexName: name,
            ProvisionedThroughput: {
              ReadCapacityUnits: Math.floor(readCapacityUnits),
              WriteCapacityUnits: Math.floor(writeCapacityUnits),
            },
          },
        },
      ],
    }),
  );
}

export async function createTable(tableName: string, hashKeyName: string): Promise<void> {
  await client.send(
    new CreateTableCommand({
      TableName: tableName,
      KeySchema: [{ AttributeName: hashKeyName, KeyType: 'HASH' }],
      AttributeDefinitions: [{ AttributeName: hashKeyName, AttributeType: 'S' }],
      BillingMode: 'PAY_PER_REQUEST',
    }),
  );
}

export async function deleteTable(tableName: string): Promise<void> {
  await client.send(new DeleteTableCommand({ TableName: tableName }));
}

export type ItemRow = Record<string, string>;

export type ScanPage = {
  items: ItemRow[];
  lastKey?: Record<string, AttributeValue>;
};

function flattenAttribute(value: AttributeValue | undefined): string {
  if (!value) return '';
  if (value.S !== undefined) return value.S;
  if (value.N !== undefined) return value.N;
  if (value.B !== undefined) return '[binary]';
  if (value.BOOL !== undefined) return String(value.BOOL);
  if (value.NULL) return 'null';
  if (value.SS) return value.SS.join(', ');
  if (value.NS) return value.NS.join(', ');
  if (value.M) {
    return JSON.stringify(
      Object.fromEntries(
        Object.entries(value.M).map(([k, v]) => [k, flattenAttribute(v)]),
      ),
    );
  }
  if (value.L) {
    return value.L.map((v) => flattenAttribute(v)).join(', ');
  }
  return JSON.stringify(value);
}

function flattenItem(item: Record<string, AttributeValue>): ItemRow {
  const row: ItemRow = {};
  for (const [key, value] of Object.entries(item)) {
    row[key] = flattenAttribute(value);
  }
  return row;
}

function stringAttr(value: string): AttributeValue {
  return { S: value };
}

export const SERVER_FILTER_OPS = [
  '=',
  '<>',
  '<',
  '<=',
  '>',
  '>=',
  'contains',
  'begins_with',
  'exists',
  'not_exists',
] as const;

export type ServerFilter = {
  attr: string;
  op: string;
  value: string;
};

export function isServerFilterOp(op: string): boolean {
  return (SERVER_FILTER_OPS as readonly string[]).includes(op);
}

export function isUnaryFilterOp(op: string): boolean {
  return op === 'exists' || op === 'not_exists';
}

type FilterParts = {
  FilterExpression?: string;
  ExpressionAttributeNames?: Record<string, string>;
  ExpressionAttributeValues?: Record<string, AttributeValue>;
};

/** AND of scalar comparisons. Values are strings, matching the Console item editor. */
export function buildServerFilter(filters: ServerFilter[]): FilterParts {
  const names: Record<string, string> = {};
  const values: Record<string, AttributeValue> = {};
  const clauses: string[] = [];
  for (const filter of filters) {
    const attr = filter.attr.trim();
    if (!attr) continue;
    if (!isServerFilterOp(filter.op)) {
      throw new Error(
        `Filter operator "${filter.op}" is not supported. Use =, <>, comparisons, contains, begins_with, exists, or not_exists.`,
      );
    }
    const nameKey = `#f${clauses.length}`;
    const valueKey = `:fv${clauses.length}`;
    names[nameKey] = attr;
    switch (filter.op) {
      case 'exists':
        clauses.push(`attribute_exists(${nameKey})`);
        continue;
      case 'not_exists':
        clauses.push(`attribute_not_exists(${nameKey})`);
        continue;
      case 'contains':
      case 'begins_with': {
        if (!filter.value.trim()) {
          throw new Error(`Filter value is required for ${filter.op}`);
        }
        values[valueKey] = stringAttr(filter.value);
        clauses.push(`${filter.op}(${nameKey}, ${valueKey})`);
        continue;
      }
      default:
        values[valueKey] = stringAttr(filter.value);
        clauses.push(`${nameKey} ${filter.op} ${valueKey}`);
    }
  }
  if (clauses.length === 0) return {};
  return {
    FilterExpression: clauses.join(' AND '),
    ExpressionAttributeNames: names,
    ExpressionAttributeValues: values,
  };
}

export async function scanTable(
  tableName: string,
  exclusiveStartKey?: Record<string, AttributeValue>,
  filters?: ServerFilter[],
  indexName?: string,
): Promise<ScanPage> {
  const filter = buildServerFilter(filters ?? []);
  const out = await client.send(
    new ScanCommand({
      TableName: tableName,
      IndexName: indexName?.trim() || undefined,
      Limit: 50,
      ExclusiveStartKey: exclusiveStartKey,
      FilterExpression: filter.FilterExpression,
      ExpressionAttributeNames: filter.ExpressionAttributeNames,
      ExpressionAttributeValues: filter.ExpressionAttributeValues,
    }),
  );
  const items = (out.Items ?? []).map(flattenItem);
  return { items, lastKey: out.LastEvaluatedKey };
}

export type QueryLiteInput = {
  hashValue: string;
  rangeEquals?: string;
  rangeBeginsWith?: string;
  indexName?: string;
  filters?: ServerFilter[];
};

export async function queryTable(
  tableName: string,
  keys: TableKeys,
  input: QueryLiteInput,
  exclusiveStartKey?: Record<string, AttributeValue>,
): Promise<ScanPage> {
  const hashValue = input.hashValue.trim();
  if (!hashValue) {
    throw new Error('Partition key value is required');
  }

  const names: Record<string, string> = { '#pk': keys.hashKey };
  const values: Record<string, AttributeValue> = { ':pk': stringAttr(hashValue) };
  let keyCondition = '#pk = :pk';

  if (keys.rangeKey) {
    const rangeEq = input.rangeEquals?.trim();
    const rangePrefix = input.rangeBeginsWith?.trim();
    if (rangeEq && rangePrefix) {
      throw new Error('Use either sort key equals or begins_with, not both');
    }
    names['#sk'] = keys.rangeKey;
    if (rangeEq) {
      values[':sk'] = stringAttr(rangeEq);
      keyCondition += ' AND #sk = :sk';
    } else if (rangePrefix) {
      values[':skp'] = stringAttr(rangePrefix);
      keyCondition += ' AND begins_with(#sk, :skp)';
    }
  }

  const filter = buildServerFilter(input.filters ?? []);
  const out = await client.send(
    new QueryCommand({
      TableName: tableName,
      IndexName: input.indexName || undefined,
      KeyConditionExpression: keyCondition,
      ExpressionAttributeNames: { ...names, ...filter.ExpressionAttributeNames },
      ExpressionAttributeValues: { ...values, ...filter.ExpressionAttributeValues },
      FilterExpression: filter.FilterExpression,
      Limit: 50,
      ExclusiveStartKey: exclusiveStartKey,
    }),
  );
  const items = (out.Items ?? []).map(flattenItem);
  return { items, lastKey: out.LastEvaluatedKey };
}

export async function putItem(tableName: string, item: Record<string, string>): Promise<void> {
  const attrs: Record<string, AttributeValue> = {};
  for (const [k, v] of Object.entries(item)) {
    if (v !== '') {
      attrs[k] = stringAttr(v);
    }
  }
  await client.send(new PutItemCommand({ TableName: tableName, Item: attrs }));
}

export async function deleteItem(
  tableName: string,
  key: Record<string, string>,
  keys: TableKeys,
): Promise<void> {
  const keyAttr: Record<string, AttributeValue> = {
    [keys.hashKey]: stringAttr(key[keys.hashKey]),
  };
  if (keys.rangeKey) {
    keyAttr[keys.rangeKey] = stringAttr(key[keys.rangeKey]);
  }
  await client.send(new DeleteItemCommand({ TableName: tableName, Key: keyAttr }));
}

export async function updateItem(
  tableName: string,
  key: Record<string, string>,
  attrs: Record<string, string>,
  keys: TableKeys,
): Promise<void> {
  const keyAttr: Record<string, AttributeValue> = {
    [keys.hashKey]: stringAttr(key[keys.hashKey]),
  };
  if (keys.rangeKey) {
    keyAttr[keys.rangeKey] = stringAttr(key[keys.rangeKey]);
  }

  const sets: string[] = [];
  const names: Record<string, string> = {};
  const values: Record<string, AttributeValue> = {};
  let i = 0;
  for (const [k, v] of Object.entries(attrs)) {
    if (k === keys.hashKey || k === keys.rangeKey) continue;
    const nameKey = `#a${i}`;
    const valueKey = `:v${i}`;
    names[nameKey] = k;
    values[valueKey] = stringAttr(v);
    sets.push(`${nameKey} = ${valueKey}`);
    i++;
  }
  if (sets.length === 0) return;

  await client.send(
    new UpdateItemCommand({
      TableName: tableName,
      Key: keyAttr,
      UpdateExpression: `SET ${sets.join(', ')}`,
      ExpressionAttributeNames: names,
      ExpressionAttributeValues: values,
    }),
  );
}

export type ScalarType = 'S' | 'N' | 'B';

export type CreateGsiInput = {
  indexName: string;
  hashKey: string;
  hashKeyType: ScalarType;
  rangeKey?: string;
  rangeKeyType?: ScalarType;
  projection: 'ALL' | 'KEYS_ONLY';
  provisioned?: { read: number; write: number };
};

export async function createGlobalSecondaryIndex(
  tableName: string,
  input: CreateGsiInput,
): Promise<void> {
  const indexName = input.indexName.trim();
  const hashKey = input.hashKey.trim();
  const rangeKey = input.rangeKey?.trim() ?? '';
  if (!indexName) throw new Error('Index name is required');
  if (!hashKey) throw new Error('Partition key is required');
  if (rangeKey && rangeKey === hashKey) {
    throw new Error('Sort key must differ from the partition key');
  }

  const attributeDefinitions: { AttributeName: string; AttributeType: ScalarAttributeType }[] = [
    { AttributeName: hashKey, AttributeType: input.hashKeyType },
  ];
  const keySchema: { AttributeName: string; KeyType: KeyType }[] = [
    { AttributeName: hashKey, KeyType: 'HASH' },
  ];
  if (rangeKey) {
    attributeDefinitions.push({
      AttributeName: rangeKey,
      AttributeType: input.rangeKeyType ?? 'S',
    });
    keySchema.push({ AttributeName: rangeKey, KeyType: 'RANGE' });
  }

  await client.send(
    new UpdateTableCommand({
      TableName: tableName,
      AttributeDefinitions: attributeDefinitions,
      GlobalSecondaryIndexUpdates: [
        {
          Create: {
            IndexName: indexName,
            KeySchema: keySchema,
            Projection: { ProjectionType: input.projection },
            ...(input.provisioned
              ? {
                  ProvisionedThroughput: {
                    ReadCapacityUnits: input.provisioned.read,
                    WriteCapacityUnits: input.provisioned.write,
                  },
                }
              : {}),
          },
        },
      ],
    }),
  );
}

export type StreamViewType = 'KEYS_ONLY' | 'NEW_IMAGE' | 'OLD_IMAGE' | 'NEW_AND_OLD_IMAGES';

export async function updateTableStream(
  tableName: string,
  enabled: boolean,
  streamViewType?: StreamViewType,
): Promise<void> {
  if (enabled) {
    if (!streamViewType) {
      throw new Error('Stream view type is required when enabling a stream');
    }
    await client.send(
      new UpdateTableCommand({
        TableName: tableName,
        StreamSpecification: { StreamEnabled: true, StreamViewType: streamViewType },
      }),
    );
    return;
  }
  await client.send(
    new UpdateTableCommand({
      TableName: tableName,
      StreamSpecification: { StreamEnabled: false },
    }),
  );
}

export async function deleteGlobalSecondaryIndex(
  tableName: string,
  indexName: string,
): Promise<void> {
  const name = indexName.trim();
  if (!name) throw new Error('Index name is required');
  await client.send(
    new UpdateTableCommand({
      TableName: tableName,
      GlobalSecondaryIndexUpdates: [{ Delete: { IndexName: name } }],
    }),
  );
}
