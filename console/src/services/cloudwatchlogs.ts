import {
  CloudWatchLogsClient,
  CreateLogGroupCommand,
  CreateLogStreamCommand,
  DeleteLogGroupCommand,
  DeleteLogStreamCommand,
  DescribeLogGroupsCommand,
  DescribeLogStreamsCommand,
  FilterLogEventsCommand,
  GetLogEventsCommand,
  PutLogEventsCommand,
} from '@aws-sdk/client-cloudwatch-logs';
import { awsCredentials, awsRegion, runtimeEndpoint } from '../config';

const client = new CloudWatchLogsClient({
  region: awsRegion,
  endpoint: runtimeEndpoint(),
  credentials: awsCredentials,
});

export type LogGroupSummary = {
  name: string;
  arn: string;
  creationTime?: number;
};

export type LogStreamSummary = {
  name: string;
  arn: string;
  creationTime?: number;
  lastEventTimestamp?: number;
};

export type LogEventSummary = {
  timestampMs?: number;
  message: string;
};

export async function createLogGroup(logGroupName: string): Promise<void> {
  const name = logGroupName.trim();
  if (!name) {
    throw new Error('Log group name is required');
  }
  await client.send(new CreateLogGroupCommand({ logGroupName: name }));
}

export async function deleteLogGroup(logGroupName: string): Promise<void> {
  const name = logGroupName.trim();
  if (!name) {
    throw new Error('Log group name is required');
  }
  await client.send(new DeleteLogGroupCommand({ logGroupName: name }));
}

export async function deleteLogStream(logGroupName: string, logStreamName: string): Promise<void> {
  const group = logGroupName.trim();
  const stream = logStreamName.trim();
  if (!group || !stream) {
    throw new Error('Log group and stream names are required');
  }
  await client.send(
    new DeleteLogStreamCommand({ logGroupName: group, logStreamName: stream }),
  );
}

export async function createLogStream(logGroupName: string, logStreamName: string): Promise<void> {
  const group = logGroupName.trim();
  const stream = logStreamName.trim();
  if (!group || !stream) {
    throw new Error('Log group and stream names are required');
  }
  await client.send(
    new CreateLogStreamCommand({ logGroupName: group, logStreamName: stream }),
  );
}

/** Appends one event; creates the stream first when it does not exist. */
export async function putLogEvent(
  logGroupName: string,
  logStreamName: string,
  message: string,
): Promise<void> {
  const group = logGroupName.trim();
  const stream = logStreamName.trim();
  const body = message.trim();
  if (!group || !stream) {
    throw new Error('Select or enter a log stream');
  }
  if (!body) {
    throw new Error('Message is required');
  }

  const send = () =>
    client.send(
      new PutLogEventsCommand({
        logGroupName: group,
        logStreamName: stream,
        logEvents: [{ message: body, timestamp: Date.now() }],
      }),
    );

  try {
    await send();
  } catch (err) {
    const msg = err instanceof Error ? err.message : String(err);
    if (!/not found|ResourceNotFound/i.test(msg)) {
      throw err;
    }
    await createLogStream(group, stream);
    await send();
  }
}

export async function listLogGroups(): Promise<LogGroupSummary[]> {
  const out = await client.send(new DescribeLogGroupsCommand({ limit: 50 }));
  return (out.logGroups ?? [])
    .map((g) => ({
      name: g.logGroupName ?? '',
      arn: g.arn ?? '',
      creationTime: g.creationTime,
    }))
    .filter((g) => g.name !== '')
    .sort((a, b) => a.name.localeCompare(b.name));
}

export async function listLogStreams(logGroupName: string): Promise<LogStreamSummary[]> {
  const out = await client.send(
    new DescribeLogStreamsCommand({
      logGroupName,
      orderBy: 'LastEventTime',
      descending: true,
      limit: 50,
    }),
  );
  return (out.logStreams ?? [])
    .map((s) => ({
      name: s.logStreamName ?? '',
      arn: s.arn ?? '',
      creationTime: s.creationTime,
      lastEventTimestamp: s.lastEventTimestamp,
    }))
    .filter((s) => s.name !== '')
    .sort((a, b) => a.name.localeCompare(b.name));
}

export async function getLogEvents(
  logGroupName: string,
  logStreamName: string,
  limit = 50,
): Promise<LogEventSummary[]> {
  const out = await client.send(
    new GetLogEventsCommand({
      logGroupName,
      logStreamName,
      limit,
      startFromHead: false,
    }),
  );
  return (out.events ?? [])
    .map((ev) => ({
      timestampMs: ev.timestamp,
      message: ev.message ?? '',
    }))
    .filter((ev) => ev.message !== '')
    .reverse();
}

/** Latest stream by LastEventTime (API order), then most recent events (tail). */
export async function getRecentEventsFromLatestStream(
  logGroupName: string,
  limit = 30,
): Promise<LogEventSummary[]> {
  const out = await client.send(
    new DescribeLogStreamsCommand({
      logGroupName,
      orderBy: 'LastEventTime',
      descending: true,
      limit: 1,
    }),
  );
  const streamName = out.logStreams?.[0]?.logStreamName;
  if (!streamName) return [];
  return getLogEvents(logGroupName, streamName, limit);
}

export async function filterLogEvents(
  logGroupName: string,
  filterPattern?: string,
  limit = 50,
): Promise<LogEventSummary[]> {
  const out = await client.send(
    new FilterLogEventsCommand({
      logGroupName,
      filterPattern: filterPattern?.trim() || undefined,
      limit,
    }),
  );
  return (out.events ?? [])
    .map((ev) => ({
      timestampMs: ev.timestamp,
      message: ev.message ?? '',
    }))
    .filter((ev) => ev.message !== '')
    .reverse();
}
