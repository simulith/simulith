import {
  CreateEventBusCommand,
  DeleteEventBusCommand,
  DeleteRuleCommand,
  DescribeRuleCommand,
  EventBridgeClient,
  ListEventBusesCommand,
  ListRulesCommand,
  ListTargetsByRuleCommand,
  PutEventsCommand,
  PutRuleCommand,
  PutTargetsCommand,
  RemoveTargetsCommand,
} from '@aws-sdk/client-eventbridge';
import { awsCredentials, awsRegion, runtimeEndpoint } from '../config';

const LOCAL_ACCOUNT_ID = '000000000000';

export function lambdaFunctionArn(functionName: string): string {
  return `arn:aws:lambda:${awsRegion}:${LOCAL_ACCOUNT_ID}:function:${functionName.trim()}`;
}

const client = new EventBridgeClient({
  region: awsRegion,
  endpoint: runtimeEndpoint(),
  credentials: awsCredentials,
});

export type RuleSummary = {
  name: string;
  state?: string;
  scheduleExpression?: string;
  description?: string;
  eventBusName?: string;
};

export type RuleDetail = RuleSummary & {
  arn?: string;
  eventPattern?: string;
};

export type RuleTarget = {
  id: string;
  arn: string;
  input?: string;
};

export async function listRules(): Promise<RuleSummary[]> {
  const out = await client.send(new ListRulesCommand({}));
  return (out.Rules ?? [])
    .map((r) => ({
      name: r.Name ?? '',
      state: r.State,
      scheduleExpression: r.ScheduleExpression,
      description: r.Description,
      eventBusName: r.EventBusName,
    }))
    .filter((r) => r.name !== '')
    .sort((a, b) => a.name.localeCompare(b.name));
}

export async function describeRule(name: string): Promise<RuleDetail> {
  const out = await client.send(new DescribeRuleCommand({ Name: name }));
  if (!out.Name) {
    throw new Error('Rule not found');
  }
  return {
    name: out.Name,
    arn: out.Arn,
    state: out.State,
    scheduleExpression: out.ScheduleExpression,
    eventPattern: out.EventPattern,
    description: out.Description,
    eventBusName: out.EventBusName,
  };
}

export type PutRuleInput = {
  name: string;
  eventBusName?: string;
  scheduleExpression?: string;
  eventPattern?: string;
  description?: string;
  state?: 'ENABLED' | 'DISABLED';
};

export async function putRule(input: PutRuleInput): Promise<string | undefined> {
  const bus = input.eventBusName?.trim();
  const out = await client.send(
    new PutRuleCommand({
      Name: input.name.trim(),
      ScheduleExpression: input.scheduleExpression?.trim() || undefined,
      EventPattern: input.eventPattern?.trim() || undefined,
      Description: input.description?.trim() || undefined,
      State: input.state ?? 'ENABLED',
      ...(bus && bus !== 'default' ? { EventBusName: bus } : {}),
    }),
  );
  return out.RuleArn;
}

export async function deleteRule(name: string, eventBusName?: string, force?: boolean): Promise<void> {
  const bus = eventBusName?.trim();
  await client.send(
    new DeleteRuleCommand({
      Name: name,
      Force: force ?? false,
      ...(bus && bus !== 'default' ? { EventBusName: bus } : {}),
    }),
  );
}

export async function putRuleTargets(
  ruleName: string,
  targets: RuleTarget[],
  eventBusName?: string,
): Promise<void> {
  if (targets.length === 0) return;
  const bus = eventBusName?.trim();
  await client.send(
    new PutTargetsCommand({
      Rule: ruleName,
      Targets: targets.map((t) => ({
        Id: t.id,
        Arn: t.arn,
        Input: t.input,
      })),
      ...(bus && bus !== 'default' ? { EventBusName: bus } : {}),
    }),
  );
}

export async function removeRuleTargets(
  ruleName: string,
  targetIds: string[],
  eventBusName?: string,
): Promise<void> {
  if (targetIds.length === 0) return;
  const bus = eventBusName?.trim();
  await client.send(
    new RemoveTargetsCommand({
      Rule: ruleName,
      Ids: targetIds,
      ...(bus && bus !== 'default' ? { EventBusName: bus } : {}),
    }),
  );
}

export async function listTargets(ruleName: string): Promise<RuleTarget[]> {
  const out = await client.send(new ListTargetsByRuleCommand({ Rule: ruleName }));
  return (out.Targets ?? [])
    .map((t) => ({
      id: t.Id ?? '',
      arn: t.Arn ?? '',
      input: t.Input,
    }))
    .filter((t) => t.id !== '');
}

export async function listEventBuses(): Promise<string[]> {
  const out = await client.send(new ListEventBusesCommand({}));
  const names = (out.EventBuses ?? [])
    .map((b) => b.Name)
    .filter((n): n is string => Boolean(n));
  const set = new Set(names);
  set.add('default');
  return [...set].sort((a, b) => a.localeCompare(b));
}

export async function createEventBus(name: string): Promise<void> {
  const busName = name.trim();
  if (!busName) {
    throw new Error('Event bus name is required');
  }
  if (busName.toLowerCase() === 'default') {
    throw new Error('Cannot create the default event bus');
  }
  await client.send(new CreateEventBusCommand({ Name: busName }));
}

export async function deleteEventBus(name: string): Promise<void> {
  const busName = name.trim();
  if (!busName) {
    throw new Error('Event bus name is required');
  }
  if (busName.toLowerCase() === 'default') {
    throw new Error('Cannot delete the default event bus');
  }
  await client.send(new DeleteEventBusCommand({ Name: busName }));
}

export type PutEventInput = {
  source: string;
  detailType: string;
  detailJson: string;
  eventBusName?: string;
};

export type PutEventsEntryResult = {
  eventId?: string;
  errorCode?: string;
  errorMessage?: string;
};

export type PutEventsResult = {
  failedEntryCount: number;
  entries: PutEventsEntryResult[];
};

export async function putEvents(input: PutEventInput): Promise<PutEventsResult> {
  const bus = input.eventBusName?.trim();
  const out = await client.send(
    new PutEventsCommand({
      Entries: [
        {
          Source: input.source.trim(),
          DetailType: input.detailType.trim(),
          Detail: input.detailJson,
          ...(bus && bus !== 'default' ? { EventBusName: bus } : {}),
        },
      ],
    }),
  );
  const entries = (out.Entries ?? []).map((e) => ({
    eventId: e.EventId,
    errorCode: e.ErrorCode,
    errorMessage: e.ErrorMessage,
  }));
  return {
    failedEntryCount: out.FailedEntryCount ?? 0,
    entries,
  };
}
