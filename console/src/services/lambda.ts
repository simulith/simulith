import {
  CreateEventSourceMappingCommand,
  CreateFunctionUrlConfigCommand,
  DeleteEventSourceMappingCommand,
  DeleteFunctionCommand,
  DeleteFunctionUrlConfigCommand,
  GetFunctionUrlConfigCommand,
  DeleteLayerVersionCommand,
  GetEventSourceMappingCommand,
  GetFunctionCommand,
  GetLayerVersionCommand,
  InvokeCommand,
  LambdaClient,
  ListEventSourceMappingsCommand,
  ListFunctionsCommand,
  ListLayersCommand,
  ListLayerVersionsCommand,
  ListVersionsByFunctionCommand,
  PublishLayerVersionCommand,
  UpdateFunctionCodeCommand,
  UpdateFunctionConfigurationCommand,
  type Runtime,
} from '@aws-sdk/client-lambda';
import { awsCredentials, awsRegion, runtimeEndpoint } from '../config';
import { toIsoDateString } from '../utils/format';

const client = new LambdaClient({
  region: awsRegion,
  endpoint: runtimeEndpoint(),
  credentials: awsCredentials,
});

export type FunctionSummary = {
  name: string;
  runtime?: string;
  handler?: string;
  memorySize?: number;
  timeout?: number;
  lastModified?: string;
};

export type AttachedLayer = {
  arn: string;
  codeSize?: number;
};

export type FunctionDetail = {
  functionName: string;
  functionArn?: string;
  runtime?: string;
  handler?: string;
  role?: string;
  timeout?: number;
  memorySize?: number;
  codeSize?: number;
  lastModified?: string;
  state?: string;
  environment: Record<string, string>;
  layers: AttachedLayer[];
};

export type LayerSummary = {
  name: string;
  latestVersion?: number;
  layerArn?: string;
  compatibleRuntimes: string[];
  codeSize?: number;
  createdDate?: string;
  description?: string;
};

export type LayerVersionSummary = {
  version: number;
  layerVersionArn?: string;
  description?: string;
  compatibleRuntimes: string[];
  codeSize?: number;
  createdDate?: string;
};

export type LayerVersionDetail = LayerVersionSummary & {
  layerName: string;
  licenseInfo?: string;
};

export type FunctionVersionSummary = {
  version: string;
  functionArn?: string;
  lastModified?: string;
  memorySize?: number;
  timeout?: number;
};

export type FunctionUrlConfig = {
  functionUrl: string;
  authType?: string;
  creationTime?: string;
};

export type InvokeResult = {
  statusCode?: number;
  payloadText: string;
  functionError?: string;
  executedVersion?: string;
  /** Decoded X-Amz-Log-Result (stderr from last invoke). */
  logResultText?: string;
};

/** CloudWatch log group Simulith creates per function on invoke. */
export function lambdaCloudWatchLogGroup(functionName: string): string {
  return `/aws/lambda/${functionName}`;
}

function decodeLogResult(b64?: string): string | undefined {
  if (!b64) return undefined;
  try {
    const binary = atob(b64);
    const bytes = Uint8Array.from(binary, (c) => c.charCodeAt(0));
    return new TextDecoder().decode(bytes);
  } catch {
    return undefined;
  }
}

export type EventSourceMappingSummary = {
  uuid: string;
  eventSourceArn: string;
  functionArn?: string;
  state?: string;
  batchSize?: number;
  enabled: boolean;
  lastModified?: string;
  sourceType: string;
};

export type EventSourceMappingDetail = EventSourceMappingSummary & {
  functionName?: string;
};

function eventSourceTypeFromArn(arn: string): string {
  const parts = arn.split(':');
  if (parts.length >= 3 && parts[0] === 'arn' && parts[1] === 'aws') {
    const service = parts[2];
    if (service === 'sqs') return 'SQS';
    if (service === 'kinesis') return 'Kinesis';
    if (service === 'dynamodb') return 'DynamoDB';
    if (service === 'kafka') return 'Kafka';
    return service;
  }
  return 'Unknown';
}

function mapEventSourceMapping(m: {
  UUID?: string;
  EventSourceArn?: string;
  FunctionArn?: string;
  State?: string;
  BatchSize?: number;
  LastModified?: Date | number | string;
}): EventSourceMappingSummary {
  const eventSourceArn = m.EventSourceArn ?? '';
  const state = m.State;
  const lastModified = toIsoDateString(m.LastModified as Date | string | number | undefined);
  return {
    uuid: m.UUID ?? '',
    eventSourceArn,
    functionArn: m.FunctionArn,
    state,
    batchSize: m.BatchSize,
    enabled: state ? state === 'Enabled' : true,
    lastModified,
    sourceType: eventSourceTypeFromArn(eventSourceArn),
  };
}

export async function listFunctions(): Promise<FunctionSummary[]> {
  const out = await client.send(new ListFunctionsCommand({}));
  return (out.Functions ?? [])
    .map((fn) => ({
      name: fn.FunctionName ?? '',
      runtime: fn.Runtime,
      handler: fn.Handler,
      memorySize: fn.MemorySize,
      timeout: fn.Timeout,
      lastModified: fn.LastModified,
    }))
    .filter((fn) => fn.name !== '')
    .sort((a, b) => a.name.localeCompare(b.name));
}

export type UpdateFunctionConfigurationInput = {
  timeout?: number;
  memorySize?: number;
  runtime?: string;
  handler?: string;
  environment?: Record<string, string>;
};

export async function updateFunctionConfiguration(
  functionName: string,
  input: UpdateFunctionConfigurationInput,
): Promise<FunctionDetail> {
  const name = functionName.trim();
  if (!name) {
    throw new Error('Function name is required');
  }
  await client.send(
    new UpdateFunctionConfigurationCommand({
      FunctionName: name,
      Timeout: input.timeout,
      MemorySize: input.memorySize,
      Runtime: input.runtime as Runtime | undefined,
      Handler: input.handler,
      Environment:
        input.environment !== undefined ? { Variables: input.environment } : undefined,
    }),
  );
  return getFunction(name);
}

export async function listFunctionVersions(functionName: string): Promise<FunctionVersionSummary[]> {
  const name = functionName.trim();
  if (!name) throw new Error('Function name is required');
  const out = await client.send(new ListVersionsByFunctionCommand({ FunctionName: name }));
  return (out.Versions ?? [])
    .map((v) => ({
      version: v.Version ?? '',
      functionArn: v.FunctionArn,
      lastModified: v.LastModified,
      memorySize: v.MemorySize,
      timeout: v.Timeout,
    }))
    .filter((v) => v.version !== '');
}

export async function getFunction(name: string): Promise<FunctionDetail> {
  const out = await client.send(new GetFunctionCommand({ FunctionName: name }));
  const cfg = out.Configuration;
  if (!cfg?.FunctionName) {
    throw new Error('Function configuration missing');
  }
  return {
    functionName: cfg.FunctionName,
    functionArn: cfg.FunctionArn,
    runtime: cfg.Runtime,
    handler: cfg.Handler,
    role: cfg.Role,
    timeout: cfg.Timeout,
    memorySize: cfg.MemorySize,
    codeSize: cfg.CodeSize,
    lastModified: cfg.LastModified,
    state: cfg.State,
    environment: cfg.Environment?.Variables ?? {},
    layers: (cfg.Layers ?? [])
      .filter((l) => l.Arn)
      .map((l) => ({ arn: l.Arn!, codeSize: l.CodeSize })),
  };
}

export async function listLayers(): Promise<LayerSummary[]> {
  const out = await client.send(new ListLayersCommand({}));
  return (out.Layers ?? [])
    .map((layer) => {
      const latest = layer.LatestMatchingVersion;
      return {
        name: layer.LayerName ?? '',
        latestVersion: latest?.Version,
        layerArn: latest?.LayerVersionArn,
        compatibleRuntimes: latest?.CompatibleRuntimes ?? [],
        codeSize: (latest as { CodeSize?: number })?.CodeSize,
        createdDate: toIsoDateString(latest?.CreatedDate as Date | string | number | undefined),
        description: latest?.Description,
      };
    })
    .filter((l) => l.name !== '')
    .sort((a, b) => a.name.localeCompare(b.name));
}

export async function listLayerVersions(layerName: string): Promise<LayerVersionSummary[]> {
  const out = await client.send(new ListLayerVersionsCommand({ LayerName: layerName }));
  return (out.LayerVersions ?? [])
    .map((v) => ({
      version: v.Version ?? 0,
      layerVersionArn: v.LayerVersionArn,
      description: v.Description,
      compatibleRuntimes: v.CompatibleRuntimes ?? [],
      codeSize: (v as { CodeSize?: number }).CodeSize,
      createdDate: toIsoDateString(v.CreatedDate as Date | string | number | undefined),
    }))
    .filter((v) => v.version > 0)
    .sort((a, b) => b.version - a.version);
}

export async function getLayerVersion(layerName: string, version: number): Promise<LayerVersionDetail> {
  const out = await client.send(
    new GetLayerVersionCommand({ LayerName: layerName, VersionNumber: version }),
  );
  const content = out.Content;
  if (!out.LayerVersionArn || !out.Version) {
    throw new Error('Layer version not found');
  }
  return {
    layerName,
    version: out.Version,
    layerVersionArn: out.LayerVersionArn,
    description: out.Description,
    compatibleRuntimes: out.CompatibleRuntimes ?? [],
    codeSize: content?.CodeSize,
    createdDate: toIsoDateString(out.CreatedDate as Date | string | number | undefined),
    licenseInfo: out.LicenseInfo,
  };
}

export async function invokeFunction(name: string, payloadJson: string): Promise<InvokeResult> {
  const payload = new TextEncoder().encode(payloadJson);
  const out = await client.send(
    new InvokeCommand({
      FunctionName: name,
      Payload: payload,
    }),
  );
  let payloadText = '';
  if (out.Payload) {
    if (out.Payload instanceof Uint8Array) {
      payloadText = new TextDecoder().decode(out.Payload);
    } else if (typeof (out.Payload as { transformToString?: () => Promise<string> }).transformToString === 'function') {
      payloadText = await (out.Payload as { transformToString: () => Promise<string> }).transformToString();
    } else if (typeof (out.Payload as { transformToByteArray?: () => Promise<Uint8Array> }).transformToByteArray === 'function') {
      const bytes = await (out.Payload as { transformToByteArray: () => Promise<Uint8Array> }).transformToByteArray();
      payloadText = new TextDecoder().decode(bytes);
    }
  }
  return {
    statusCode: out.StatusCode,
    payloadText,
    functionError: out.FunctionError,
    executedVersion: out.ExecutedVersion,
    logResultText: decodeLogResult(out.LogResult),
  };
}

export async function deleteFunction(name: string): Promise<void> {
  await client.send(new DeleteFunctionCommand({ FunctionName: name }));
}

function isFunctionUrlNotFound(err: unknown): boolean {
  if (!err || typeof err !== 'object') return false;
  const name = 'name' in err ? String(err.name) : '';
  const code = 'Code' in err ? String((err as { Code?: string }).Code) : '';
  return (
    name === 'ResourceNotFoundException' ||
    code === 'ResourceNotFoundException' ||
    name === 'ResourceNotFound'
  );
}

export async function getFunctionUrlConfig(functionName: string): Promise<FunctionUrlConfig | null> {
  const name = functionName.trim();
  if (!name) throw new Error('Function name is required');
  try {
    const out = await client.send(new GetFunctionUrlConfigCommand({ FunctionName: name }));
    const functionUrl = out.FunctionUrl ?? '';
    if (!functionUrl) return null;
    return {
      functionUrl,
      authType: out.AuthType,
      creationTime: out.CreationTime,
    };
  } catch (err) {
    if (isFunctionUrlNotFound(err)) return null;
    throw err;
  }
}

export async function createFunctionUrlConfig(functionName: string): Promise<FunctionUrlConfig> {
  const name = functionName.trim();
  if (!name) throw new Error('Function name is required');
  const out = await client.send(
    new CreateFunctionUrlConfigCommand({
      FunctionName: name,
      AuthType: 'NONE',
    }),
  );
  const functionUrl = out.FunctionUrl ?? '';
  if (!functionUrl) throw new Error('CreateFunctionUrlConfig returned no FunctionUrl');
  return {
    functionUrl,
    authType: out.AuthType,
    creationTime: out.CreationTime,
  };
}

export async function deleteFunctionUrlConfig(functionName: string): Promise<void> {
  const name = functionName.trim();
  if (!name) throw new Error('Function name is required');
  await client.send(new DeleteFunctionUrlConfigCommand({ FunctionName: name }));
}

export async function createEventSourceMapping(input: {
  functionName: string;
  eventSourceArn: string;
  batchSize?: number;
  enabled?: boolean;
}): Promise<EventSourceMappingDetail> {
  const out = await client.send(
    new CreateEventSourceMappingCommand({
      FunctionName: input.functionName,
      EventSourceArn: input.eventSourceArn,
      BatchSize: input.batchSize,
      Enabled: input.enabled,
    }),
  );
  const uuid = out.UUID;
  if (!uuid) {
    throw new Error('CreateEventSourceMapping did not return a UUID');
  }
  return getEventSourceMapping(uuid);
}

export async function listEventSourceMappings(functionName: string): Promise<EventSourceMappingSummary[]> {
  const out = await client.send(new ListEventSourceMappingsCommand({ FunctionName: functionName }));
  return (out.EventSourceMappings ?? [])
    .map((m) => mapEventSourceMapping(m))
    .filter((m) => m.uuid !== '')
    .sort((a, b) => a.eventSourceArn.localeCompare(b.eventSourceArn));
}

export async function getEventSourceMapping(uuid: string): Promise<EventSourceMappingDetail> {
  const out = await client.send(new GetEventSourceMappingCommand({ UUID: uuid }));
  const mapped = mapEventSourceMapping(out);
  if (!mapped.uuid) {
    throw new Error('Event source mapping not found');
  }
  const functionName = out.FunctionArn?.split(':').pop();
  return { ...mapped, functionName };
}

export async function deleteEventSourceMapping(uuid: string): Promise<void> {
  await client.send(new DeleteEventSourceMappingCommand({ UUID: uuid }));
}

export type PublishLayerVersionInput = {
  layerName: string;
  zipBytes: Uint8Array;
  description?: string;
  compatibleRuntimes: string[];
  licenseInfo?: string;
};

export type PublishLayerVersionResult = {
  layerName: string;
  version: number;
  layerVersionArn?: string;
  codeSize?: number;
};

export async function updateFunctionCode(
  functionName: string,
  zipBytes: Uint8Array,
): Promise<{ codeSize?: number }> {
  const out = await client.send(
    new UpdateFunctionCodeCommand({
      FunctionName: functionName,
      ZipFile: zipBytes,
    }),
  );
  return { codeSize: out.CodeSize };
}

export async function deleteLayerVersion(layerName: string, versionNumber: number): Promise<void> {
  await client.send(
    new DeleteLayerVersionCommand({
      LayerName: layerName,
      VersionNumber: versionNumber,
    }),
  );
}

export async function publishLayerVersion(input: PublishLayerVersionInput): Promise<PublishLayerVersionResult> {
  const out = await client.send(
    new PublishLayerVersionCommand({
      LayerName: input.layerName,
      Description: input.description,
      Content: { ZipFile: input.zipBytes },
      CompatibleRuntimes: input.compatibleRuntimes as Runtime[] | undefined,
      LicenseInfo: input.licenseInfo,
    }),
  );
  const layerName = (out as { LayerName?: string }).LayerName || input.layerName;
  if (!out.Version) {
    throw new Error('PublishLayerVersion returned incomplete response');
  }
  return {
    layerName,
    version: out.Version,
    layerVersionArn: out.LayerVersionArn,
    codeSize: out.Content?.CodeSize,
  };
}
