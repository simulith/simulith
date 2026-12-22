import {
  CloudWatchLogsClient,
  GetQueryResultsCommand,
  StartQueryCommand,
  StopQueryCommand,
} from '@aws-sdk/client-cloudwatch-logs';
import { awsCredentials, awsRegion, runtimeEndpoint } from '../config';

const client = new CloudWatchLogsClient({
  region: awsRegion,
  endpoint: runtimeEndpoint(),
  credentials: awsCredentials,
});

export type InsightsResultRow = Record<string, string>;

export type InsightsQueryResult = {
  queryId: string;
  status: string;
  rows: InsightsResultRow[];
  recordsMatched?: number;
  recordsScanned?: number;
};

const INSIGHTS_POLL_MS = 25;
const INSIGHTS_POLL_TIMEOUT_MS = 5000;

async function waitInsightsQueryResults(queryId: string) {
  const deadline = Date.now() + INSIGHTS_POLL_TIMEOUT_MS;
  for (;;) {
    const out = await client.send(new GetQueryResultsCommand({ queryId }));
    const status = out.status ?? 'Unknown';
    if (status === 'Complete') return out;
    if (status === 'Failed' || status === 'Cancelled' || status === 'Timeout') {
      throw new Error(`GetQueryResults ended with ${status}`);
    }
    if (Date.now() >= deadline) {
      throw new Error(`GetQueryResults timed out (last status: ${status})`);
    }
    await new Promise((resolve) => setTimeout(resolve, INSIGHTS_POLL_MS));
  }
}

function mapResultRow(fields: { field?: string; value?: string }[]): InsightsResultRow {
  const row: InsightsResultRow = {};
  for (const f of fields) {
    if (f.field) row[f.field] = f.value ?? '';
  }
  return row;
}

export async function runInsightsQuery(params: {
  logGroupName: string;
  startTimeSec: number;
  endTimeSec: number;
  queryString: string;
}): Promise<InsightsQueryResult> {
  const startOut = await client.send(
    new StartQueryCommand({
      logGroupName: params.logGroupName,
      startTime: params.startTimeSec,
      endTime: params.endTimeSec,
      queryString: params.queryString,
    }),
  );
  const queryId = startOut.queryId ?? '';
  if (!queryId) throw new Error('StartQuery returned empty queryId');

  const resultsOut = await waitInsightsQueryResults(queryId);
  return {
    queryId,
    status: resultsOut.status ?? 'Unknown',
    rows: (resultsOut.results ?? []).map((row) => mapResultRow(row)),
    recordsMatched: resultsOut.statistics?.recordsMatched,
    recordsScanned: resultsOut.statistics?.recordsScanned,
  };
}

export async function stopInsightsQuery(queryId: string): Promise<void> {
  await client.send(new StopQueryCommand({ queryId }));
}
