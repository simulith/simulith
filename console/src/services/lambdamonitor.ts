import { listAllAlarms, type AlarmSummary } from './cloudwatchalarms';
import {
  getMetricStatistics,
  listAllMetrics,
  type MetricDatapointSummary,
  type MetricSummary,
} from './cloudwatchmetrics';

export const LAMBDA_METRIC_NAMESPACE = 'AWS/Lambda';

export const LAMBDA_STANDARD_METRICS = [
  'Invocations',
  'Errors',
  'Duration',
  'Throttles',
  'ConcurrentExecutions',
] as const;

export type LambdaMetricSeries = {
  metricName: string;
  datapoints: MetricDatapointSummary[];
};

function functionDimension(functionName: string) {
  return [{ name: 'FunctionName', value: functionName }];
}

function alarmMatchesFunction(alarm: AlarmSummary, functionName: string): boolean {
  return alarm.dimensions.some((d) => d.name === 'FunctionName' && d.value === functionName);
}

export async function loadLambdaMonitor(functionName: string): Promise<{
  standard: LambdaMetricSeries[];
  customMetrics: MetricSummary[];
  alarms: AlarmSummary[];
}> {
  const name = functionName.trim();
  const dims = functionDimension(name);

  const standard = await Promise.all(
    LAMBDA_STANDARD_METRICS.map(async (metricName) => ({
      metricName,
      datapoints: await getMetricStatistics({
        namespace: LAMBDA_METRIC_NAMESPACE,
        metricName,
        dimensions: dims,
      }),
    })),
  );

  const allMetrics = await listAllMetrics();
  const customMetrics = allMetrics.filter((m) =>
    m.dimensions.some((d) => d.name === 'FunctionName' && d.value === name),
  );

  const allAlarms = await listAllAlarms();
  const alarms = allAlarms.filter((a) => alarmMatchesFunction(a, name));

  return { standard, customMetrics, alarms };
}
