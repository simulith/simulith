import { listCertificates } from './acm';
import { listRestApis } from './apigateway';
import { listStacks } from './cloudformation';
import { listDistributions } from './cloudfront';
import { listAllAlarms } from './cloudwatchalarms';
import { listAllDashboards } from './cloudwatchdashboards';
import { listLogGroups } from './cloudwatchlogs';
import { listAllMetrics } from './cloudwatchmetrics';
import { listUserPools } from './cognito';
import { listTables } from './dynamodb';
import { listRules } from './eventbridge';
import { listAliases } from './kms';
import { listFunctions } from './lambda';
import { listDbInstances, listDbProxies } from './rds';
import { listRoles } from './iam';
import { listHostedZones } from './route53';
import { listBuckets } from './s3';
import { listSecrets } from './secretsmanager';
import { listIdentities, listTemplates } from './ses';
import { listTopics } from './sns';
import { listQueues } from './sqs';
import { listParametersByPath } from './ssm';
import { listInstances, listVolumes } from './ec2-compute';
import { listVpcs } from './vpc';

/** Best-effort counts for Dashboard service cards (not AWS Console parity). */
export type ServiceCounts = Record<string, number | null>;

const INVENTORY_TIMEOUT_MS = 12_000;

type Counter = {
  key: string;
  count: () => Promise<number>;
};

async function withTimeout<T>(promise: Promise<T>, ms: number): Promise<T> {
  let timer: ReturnType<typeof setTimeout> | undefined;
  try {
    return await Promise.race([
      promise,
      new Promise<T>((_, reject) => {
        timer = setTimeout(() => reject(new Error('inventory timeout')), ms);
      }),
    ]);
  } finally {
    if (timer) clearTimeout(timer);
  }
}

async function safeCount(fn: () => Promise<number>): Promise<number | null> {
  try {
    return await withTimeout(fn(), INVENTORY_TIMEOUT_MS);
  } catch {
    return null;
  }
}

async function lengthOf<T>(fn: () => Promise<T[]>): Promise<number> {
  const list = await fn();
  return list.length;
}

const COUNTERS: Counter[] = [
  { key: 'dynamodb', count: () => lengthOf(listTables) },
  { key: 's3', count: () => lengthOf(listBuckets) },
  { key: 'sqs', count: () => lengthOf(listQueues) },
  { key: 'sns', count: () => lengthOf(listTopics) },
  { key: 'eventbridge', count: () => lengthOf(listRules) },
  {
    key: 'ses',
    count: async () => {
      const [identities, templates] = await Promise.all([listIdentities(), listTemplates()]);
      return identities.length + templates.length;
    },
  },
  { key: 'lambda', count: () => lengthOf(listFunctions) },
  { key: 'apigateway', count: () => lengthOf(listRestApis) },
  { key: 'ssm', count: () => lengthOf(() => listParametersByPath('/')) },
  { key: 'cloudformation', count: () => lengthOf(listStacks) },
  {
    key: 'cloudwatch',
    count: async () => {
      const [logs, metrics, alarms, dashboards] = await Promise.all([
        listLogGroups(),
        listAllMetrics(),
        listAllAlarms(),
        listAllDashboards(),
      ]);
      return logs.length + metrics.length + alarms.length + dashboards.length;
    },
  },
  { key: 'secretsmanager', count: () => lengthOf(listSecrets) },
  { key: 'cognito', count: () => lengthOf(listUserPools) },
  { key: 'kms', count: () => lengthOf(listAliases) },
  { key: 'vpc', count: () => lengthOf(listVpcs) },
  {
    key: 'ec2',
    count: async () => {
      const [instances, vols] = await Promise.all([listInstances(), listVolumes()]);
      return instances.length + vols.length;
    },
  },
  {
    key: 'rds',
    count: async () => {
      const [instances, proxies] = await Promise.all([listDbInstances(), listDbProxies()]);
      return instances.length + proxies.length;
    },
  },
  { key: 'route53', count: () => lengthOf(listHostedZones) },
  { key: 'acm', count: () => lengthOf(listCertificates) },
  { key: 'cloudfront', count: () => lengthOf(listDistributions) },
  { key: 'iam', count: () => lengthOf(listRoles) },
];

export function formatResourceCount(count: number | null | undefined, loading: boolean): string {
  if (loading) return '…';
  if (count === null || count === undefined) return '—';
  return count === 1 ? '1 resource' : `${count} resources`;
}

export async function fetchServiceCounts(): Promise<ServiceCounts> {
  const pairs = await Promise.all(
    COUNTERS.map(async ({ key, count }) => [key, await safeCount(count)] as const),
  );
  return Object.fromEntries(pairs);
}
