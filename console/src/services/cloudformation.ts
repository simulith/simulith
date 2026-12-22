import {
  CloudFormationClient,
  CreateStackCommand,
  DeleteStackCommand,
  DescribeStackEventsCommand,
  DescribeStacksCommand,
  GetTemplateCommand,
  ListStackResourcesCommand,
  UpdateStackCommand,
} from '@aws-sdk/client-cloudformation';
import { awsCredentials, awsRegion, runtimeEndpoint } from '../config';

const client = new CloudFormationClient({
  region: awsRegion,
  endpoint: runtimeEndpoint(),
  credentials: awsCredentials,
});

export type StackSummary = {
  name: string;
  stackId?: string;
  status?: string;
  creationTime?: Date;
  lastUpdatedTime?: Date;
};

export type StackDetail = StackSummary & {
  description?: string;
  statusReason?: string;
  parameters: Array<{ key: string; value?: string }>;
  capabilities: string[];
};

export type StackResource = {
  logicalId: string;
  physicalId?: string;
  resourceType?: string;
  status?: string;
  statusReason?: string;
  timestamp?: Date;
};

export type StackEvent = {
  logicalId?: string;
  resourceType?: string;
  status?: string;
  reason?: string;
  timestamp?: Date;
};

function mapStack(stack: {
  StackName?: string;
  StackId?: string;
  StackStatus?: string;
  CreationTime?: Date;
  LastUpdatedTime?: Date;
  Description?: string;
  StackStatusReason?: string;
  Parameters?: Array<{ ParameterKey?: string; ParameterValue?: string }>;
  Capabilities?: string[];
}): StackDetail {
  return {
    name: stack.StackName ?? '',
    stackId: stack.StackId,
    status: stack.StackStatus,
    creationTime: stack.CreationTime,
    lastUpdatedTime: stack.LastUpdatedTime,
    description: stack.Description,
    statusReason: stack.StackStatusReason,
    parameters: (stack.Parameters ?? [])
      .filter((p) => p.ParameterKey)
      .map((p) => ({ key: p.ParameterKey!, value: p.ParameterValue })),
    capabilities: stack.Capabilities ?? [],
  };
}

export async function listStacks(): Promise<StackSummary[]> {
  const out = await client.send(new DescribeStacksCommand({}));
  return (out.Stacks ?? [])
    .map((s) => mapStack(s))
    .filter((s) => s.name !== '')
    .sort((a, b) => a.name.localeCompare(b.name));
}

export async function describeStack(name: string): Promise<StackDetail> {
  const out = await client.send(new DescribeStacksCommand({ StackName: name }));
  const stack = out.Stacks?.[0];
  if (!stack?.StackName) {
    throw new Error(`Stack "${name}" not found`);
  }
  return mapStack(stack);
}

export async function listStackResources(name: string): Promise<StackResource[]> {
  const out = await client.send(new ListStackResourcesCommand({ StackName: name }));
  return (out.StackResourceSummaries ?? [])
    .map((r) => ({
      logicalId: r.LogicalResourceId ?? '',
      physicalId: r.PhysicalResourceId,
      resourceType: r.ResourceType,
      status: r.ResourceStatus,
      statusReason: r.ResourceStatusReason,
      timestamp: r.LastUpdatedTimestamp,
    }))
    .filter((r) => r.logicalId !== '')
    .sort((a, b) => a.logicalId.localeCompare(b.logicalId));
}

export async function describeStackEvents(name: string): Promise<StackEvent[]> {
  const out = await client.send(new DescribeStackEventsCommand({ StackName: name }));
  return (out.StackEvents ?? [])
    .map((e) => ({
      logicalId: e.LogicalResourceId,
      resourceType: e.ResourceType,
      status: e.ResourceStatus,
      reason: e.ResourceStatusReason,
      timestamp: e.Timestamp,
    }))
    .sort((a, b) => {
      const ta = a.timestamp?.getTime() ?? 0;
      const tb = b.timestamp?.getTime() ?? 0;
      return tb - ta;
    });
}

export async function getStackTemplate(name: string): Promise<string> {
  const out = await client.send(
    new GetTemplateCommand({ StackName: name, TemplateStage: 'Original' }),
  );
  return out.TemplateBody ?? '';
}

function mapParametersRecord(params: Record<string, string>) {
  return Object.entries(params).map(([ParameterKey, ParameterValue]) => ({
    ParameterKey,
    ParameterValue,
  }));
}

export async function createStack(input: {
  stackName: string;
  templateBody: string;
  parameters?: Record<string, string>;
}): Promise<string | undefined> {
  const out = await client.send(
    new CreateStackCommand({
      StackName: input.stackName,
      TemplateBody: input.templateBody,
      Parameters: mapParametersRecord(input.parameters ?? {}),
    }),
  );
  return out.StackId;
}

export async function updateStack(input: {
  stackName: string;
  templateBody: string;
  parameters?: Record<string, string>;
}): Promise<string | undefined> {
  const out = await client.send(
    new UpdateStackCommand({
      StackName: input.stackName,
      TemplateBody: input.templateBody,
      Parameters: mapParametersRecord(input.parameters ?? {}),
    }),
  );
  return out.StackId;
}

export async function deleteStack(stackName: string): Promise<void> {
  await client.send(new DeleteStackCommand({ StackName: stackName }));
}
