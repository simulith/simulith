import {
  CloudWatchClient,
  GetMetricDataCommand,
  GetMetricStatisticsCommand,
  ListMetricsCommand,
  PutMetricDataCommand,
  type Datapoint,
  type Metric,
  type StandardUnit,
} from '@aws-sdk/client-cloudwatch';
import { awsCredentials, awsRegion, runtimeEndpoint } from '../config';

const client = new CloudWatchClient({
  region: awsRegion,
  endpoint: runtimeEndpoint(),
  credentials: awsCredentials,
});

export type MetricSummary = {
  namespace: string;
  metricName: string;
  dimensions: { name: string; value: string }[];
};

export type MetricDatapointSummary = {
  timestamp?: Date;
  average?: number;
  sum?: number;
  sampleCount?: number;
  minimum?: number;
  maximum?: number;
  unit?: string;
};

function mapMetric(m: Metric): MetricSummary | null {
  const namespace = m.Namespace ?? '';
  const metricName = m.MetricName ?? '';
  if (!namespace || !metricName) return null;
  return {
    namespace,
    metricName,
    dimensions: (m.Dimensions ?? [])
      .map((d) => ({ name: d.Name ?? '', value: d.Value ?? '' }))
      .filter((d) => d.name !== '' && d.value !== ''),
  };
}

function metricKey(m: MetricSummary): string {
  const dims = m.dimensions
    .map((d) => `${d.name}=${d.value}`)
    .sort()
    .join(',');
  return `${m.namespace}\0${m.metricName}\0${dims}`;
}

export async function listAllMetrics(): Promise<MetricSummary[]> {
  const out = await client.send(new ListMetricsCommand({}));
  const seen = new Set<string>();
  const metrics: MetricSummary[] = [];
  for (const raw of out.Metrics ?? []) {
    const m = mapMetric(raw);
    if (!m) continue;
    const key = metricKey(m);
    if (seen.has(key)) continue;
    seen.add(key);
    metrics.push(m);
  }
  return metrics.sort((a, b) => {
    const ns = a.namespace.localeCompare(b.namespace);
    if (ns !== 0) return ns;
    return a.metricName.localeCompare(b.metricName);
  });
}

export type GetMetricDataSeries = {
  queryId: string;
  stat: string;
  points: { timestamp: Date; value: number }[];
};

function mapGetMetricDataResults(
  results: { Id?: string; Timestamps?: Date[]; Values?: number[] }[] | undefined,
): GetMetricDataSeries[] {
  const out: GetMetricDataSeries[] = [];
  for (const row of results ?? []) {
    const id = row.Id ?? 'query';
    const timestamps = row.Timestamps ?? [];
    const values = row.Values ?? [];
    const points: { timestamp: Date; value: number }[] = [];
    const len = Math.min(timestamps.length, values.length);
    for (let i = 0; i < len; i += 1) {
      const ts = timestamps[i];
      const val = values[i];
      if (ts === undefined || val === undefined) continue;
      points.push({ timestamp: ts, value: val });
    }
    points.sort((a, b) => a.timestamp.getTime() - b.timestamp.getTime());
    const stat = id === 'sum' ? 'Sum' : 'Average';
    out.push({ queryId: id, stat, points });
  }
  return out;
}

/** Batch GetMetricData for one metric — Average + Sum queries (last hour). */
export async function getMetricDataForMetric(
  metric: MetricSummary,
  hoursBack = 1,
): Promise<{ average: GetMetricDataSeries; sum: GetMetricDataSeries }> {
  const end = new Date();
  const start = new Date(end.getTime() - hoursBack * 60 * 60 * 1000);
  const dimensions =
    metric.dimensions.length > 0
      ? metric.dimensions.map((d) => ({ Name: d.name, Value: d.value }))
      : undefined;

  const metricDef = {
    Namespace: metric.namespace,
    MetricName: metric.metricName,
    Dimensions: dimensions,
  };

  const out = await client.send(
    new GetMetricDataCommand({
      StartTime: start,
      EndTime: end,
      MetricDataQueries: [
        {
          Id: 'avg',
          MetricStat: { Metric: metricDef, Period: 60, Stat: 'Average' },
        },
        {
          Id: 'sum',
          MetricStat: { Metric: metricDef, Period: 60, Stat: 'Sum' },
        },
      ],
    }),
  );

  const series = mapGetMetricDataResults(out.MetricDataResults);
  const average = series.find((s) => s.queryId === 'avg') ?? { queryId: 'avg', stat: 'Average', points: [] };
  const sum = series.find((s) => s.queryId === 'sum') ?? { queryId: 'sum', stat: 'Sum', points: [] };
  return { average, sum };
}

export function mergeGetMetricDataSeries(
  average: GetMetricDataSeries,
  sum: GetMetricDataSeries,
): MetricDatapointSummary[] {
  const byTime = new Map<number, MetricDatapointSummary>();
  for (const p of average.points) {
    const key = p.timestamp.getTime();
    const row = byTime.get(key) ?? { timestamp: p.timestamp };
    row.average = p.value;
    byTime.set(key, row);
  }
  for (const p of sum.points) {
    const key = p.timestamp.getTime();
    const row = byTime.get(key) ?? { timestamp: p.timestamp };
    row.sum = p.value;
    byTime.set(key, row);
  }
  return [...byTime.values()].sort(
    (a, b) => (a.timestamp?.getTime() ?? 0) - (b.timestamp?.getTime() ?? 0),
  );
}

export async function getMetricStatistics(
  metric: MetricSummary,
  hoursBack = 1,
): Promise<MetricDatapointSummary[]> {
  const end = new Date();
  const start = new Date(end.getTime() - hoursBack * 60 * 60 * 1000);
  const out = await client.send(
    new GetMetricStatisticsCommand({
      Namespace: metric.namespace,
      MetricName: metric.metricName,
      Dimensions: metric.dimensions.map((d) => ({ Name: d.name, Value: d.value })),
      StartTime: start,
      EndTime: end,
      Period: 60,
      Statistics: ['Average', 'Sum', 'SampleCount', 'Minimum', 'Maximum'],
    }),
  );
  return (out.Datapoints ?? [])
    .map(mapDatapoint)
    .sort((a, b) => (a.timestamp?.getTime() ?? 0) - (b.timestamp?.getTime() ?? 0));
}

function mapDatapoint(dp: Datapoint): MetricDatapointSummary {
  return {
    timestamp: dp.Timestamp,
    average: dp.Average,
    sum: dp.Sum,
    sampleCount: dp.SampleCount,
    minimum: dp.Minimum,
    maximum: dp.Maximum,
    unit: dp.Unit,
  };
}

export type PutMetricDataInput = {
  namespace: string;
  metricName: string;
  value: number;
  unit?: StandardUnit;
  dimensions?: { name: string; value: string }[];
};

export async function putMetricData(input: PutMetricDataInput): Promise<void> {
  const namespace = input.namespace.trim();
  const metricName = input.metricName.trim();
  if (!namespace) throw new Error('Namespace is required');
  if (!metricName) throw new Error('Metric name is required');
  if (!Number.isFinite(input.value)) throw new Error('Value must be a number');

  const dimensions = (input.dimensions ?? [])
    .map((d) => ({ name: d.name.trim(), value: d.value.trim() }))
    .filter((d) => d.name && d.value);

  await client.send(
    new PutMetricDataCommand({
      Namespace: namespace,
      MetricData: [
        {
          MetricName: metricName,
          Value: input.value,
          Unit: input.unit,
          Dimensions: dimensions.length
            ? dimensions.map((d) => ({ Name: d.name, Value: d.value }))
            : undefined,
        },
      ],
    }),
  );
}

export function groupMetricsByNamespace(metrics: MetricSummary[]): Map<string, MetricSummary[]> {
  const map = new Map<string, MetricSummary[]>();
  for (const m of metrics) {
    const list = map.get(m.namespace) ?? [];
    list.push(m);
    map.set(m.namespace, list);
  }
  return map;
}
