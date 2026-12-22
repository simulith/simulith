import {
  CloudWatchClient,
  DeleteAlarmsCommand,
  DescribeAlarmsCommand,
  PutMetricAlarmCommand,
  SetAlarmStateCommand,
  type MetricAlarm,
  type ComparisonOperator,
  type Statistic,
} from '@aws-sdk/client-cloudwatch';
import { awsCredentials, awsRegion, runtimeEndpoint } from '../config';

const client = new CloudWatchClient({
  region: awsRegion,
  endpoint: runtimeEndpoint(),
  credentials: awsCredentials,
});

export type AlarmSummary = {
  alarmName: string;
  alarmArn: string;
  alarmDescription: string;
  stateValue: string;
  stateReason: string;
  metricName: string;
  namespace: string;
  statistic: string;
  period: number;
  evaluationPeriods: number;
  threshold: number;
  comparisonOperator: string;
  dimensions: { name: string; value: string }[];
  actionsEnabled: boolean;
  okActions: string[];
  alarmActions: string[];
  insufficientDataActions: string[];
};

function mapAlarm(a: MetricAlarm): AlarmSummary | null {
  const alarmName = a.AlarmName ?? '';
  if (!alarmName) return null;
  return {
    alarmName,
    alarmArn: a.AlarmArn ?? (a as { AlarmARN?: string }).AlarmARN ?? '',
    alarmDescription: a.AlarmDescription ?? '',
    stateValue: a.StateValue ?? 'INSUFFICIENT_DATA',
    stateReason: a.StateReason ?? '',
    metricName: a.MetricName ?? '',
    namespace: a.Namespace ?? '',
    statistic: a.Statistic ?? '',
    period: a.Period ?? 0,
    evaluationPeriods: a.EvaluationPeriods ?? 0,
    threshold: a.Threshold ?? 0,
    comparisonOperator: a.ComparisonOperator ?? '',
    dimensions: (a.Dimensions ?? [])
      .map((d) => ({ name: d.Name ?? '', value: d.Value ?? '' }))
      .filter((d) => d.name !== '' && d.value !== ''),
    actionsEnabled: a.ActionsEnabled ?? true,
    okActions: a.OKActions ?? [],
    alarmActions: a.AlarmActions ?? [],
    insufficientDataActions: a.InsufficientDataActions ?? [],
  };
}

export async function listAllAlarms(): Promise<AlarmSummary[]> {
  const out = await client.send(new DescribeAlarmsCommand({}));
  const alarms: AlarmSummary[] = [];
  for (const raw of out.MetricAlarms ?? []) {
    const mapped = mapAlarm(raw);
    if (mapped) alarms.push(mapped);
  }
  return alarms.sort((a, b) => a.alarmName.localeCompare(b.alarmName));
}

export type PutMetricAlarmInput = {
  alarmName: string;
  alarmDescription?: string;
  namespace: string;
  metricName: string;
  statistic: Statistic;
  period: number;
  evaluationPeriods: number;
  threshold: number;
  comparisonOperator: ComparisonOperator;
  dimensions?: { name: string; value: string }[];
  okActions?: string[];
  alarmActions?: string[];
  insufficientDataActions?: string[];
  actionsEnabled?: boolean;
};

function normalizeArnList(arns: string[] | undefined): string[] | undefined {
  if (!arns) return undefined;
  const out = arns.map((a) => a.trim()).filter(Boolean);
  return out;
}

export function putInputFromAlarmSummary(
  alarm: AlarmSummary,
  overrides: Partial<
    Pick<
      PutMetricAlarmInput,
      'okActions' | 'alarmActions' | 'insufficientDataActions' | 'actionsEnabled'
    >
  > = {},
): PutMetricAlarmInput {
  return {
    alarmName: alarm.alarmName,
    alarmDescription: alarm.alarmDescription || undefined,
    namespace: alarm.namespace,
    metricName: alarm.metricName,
    statistic: alarm.statistic as Statistic,
    period: alarm.period,
    evaluationPeriods: alarm.evaluationPeriods,
    threshold: alarm.threshold,
    comparisonOperator: alarm.comparisonOperator as ComparisonOperator,
    dimensions: alarm.dimensions.length ? alarm.dimensions : undefined,
    okActions: overrides.okActions ?? alarm.okActions,
    alarmActions: overrides.alarmActions ?? alarm.alarmActions,
    insufficientDataActions: overrides.insufficientDataActions ?? alarm.insufficientDataActions,
    actionsEnabled: overrides.actionsEnabled ?? alarm.actionsEnabled,
  };
}

export async function putMetricAlarm(input: PutMetricAlarmInput): Promise<void> {
  const alarmName = input.alarmName.trim();
  const namespace = input.namespace.trim();
  const metricName = input.metricName.trim();
  if (!alarmName) throw new Error('Alarm name is required');
  if (!namespace) throw new Error('Namespace is required');
  if (!metricName) throw new Error('Metric name is required');
  if (!Number.isFinite(input.threshold)) throw new Error('Threshold must be a number');
  if (!Number.isInteger(input.period) || input.period <= 0) {
    throw new Error('Period must be a positive integer');
  }
  if (!Number.isInteger(input.evaluationPeriods) || input.evaluationPeriods <= 0) {
    throw new Error('Evaluation periods must be a positive integer');
  }

  const dimensions = (input.dimensions ?? [])
    .map((d) => ({ name: d.name.trim(), value: d.value.trim() }))
    .filter((d) => d.name && d.value);

  await client.send(
    new PutMetricAlarmCommand({
      AlarmName: alarmName,
      AlarmDescription: input.alarmDescription?.trim() || undefined,
      Namespace: namespace,
      MetricName: metricName,
      Statistic: input.statistic,
      Period: input.period,
      EvaluationPeriods: input.evaluationPeriods,
      Threshold: input.threshold,
      ComparisonOperator: input.comparisonOperator,
      Dimensions: dimensions.length
        ? dimensions.map((d) => ({ Name: d.name, Value: d.value }))
        : undefined,
      OKActions: normalizeArnList(input.okActions),
      AlarmActions: normalizeArnList(input.alarmActions),
      InsufficientDataActions: normalizeArnList(input.insufficientDataActions),
      ActionsEnabled: input.actionsEnabled,
    }),
  );
}

export async function deleteAlarm(alarmName: string): Promise<void> {
  const name = alarmName.trim();
  if (!name) throw new Error('Alarm name is required');
  await client.send(new DeleteAlarmsCommand({ AlarmNames: [name] }));
}

export const ALARM_STATE_VALUES = ['OK', 'ALARM', 'INSUFFICIENT_DATA'] as const;
export type AlarmStateValue = (typeof ALARM_STATE_VALUES)[number];

export async function setAlarmState(input: {
  alarmName: string;
  stateValue: AlarmStateValue;
  stateReason: string;
}): Promise<void> {
  const alarmName = input.alarmName.trim();
  const stateReason = input.stateReason.trim();
  if (!alarmName) throw new Error('Alarm name is required');
  if (!stateReason) throw new Error('State reason is required');
  if (!ALARM_STATE_VALUES.includes(input.stateValue)) {
    throw new Error('State value must be OK, ALARM, or INSUFFICIENT_DATA');
  }
  await client.send(
    new SetAlarmStateCommand({
      AlarmName: alarmName,
      StateValue: input.stateValue,
      StateReason: stateReason,
    }),
  );
}
