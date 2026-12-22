import {
  CloudWatchClient,
  DeleteDashboardsCommand,
  GetDashboardCommand,
  ListDashboardsCommand,
  PutDashboardCommand,
} from '@aws-sdk/client-cloudwatch';
import { awsCredentials, awsRegion, runtimeEndpoint } from '../config';

const client = new CloudWatchClient({
  region: awsRegion,
  endpoint: runtimeEndpoint(),
  credentials: awsCredentials,
});

export type DashboardSummary = {
  dashboardName: string;
  dashboardArn: string;
  lastModified?: Date;
  size?: number;
};

export type DashboardDetail = DashboardSummary & {
  dashboardBody: string;
};

function mapSummary(entry: {
  DashboardName?: string;
  DashboardArn?: string;
  LastModified?: Date;
  Size?: number;
}): DashboardSummary | null {
  const dashboardName = entry.DashboardName ?? '';
  if (!dashboardName) return null;
  return {
    dashboardName,
    dashboardArn: entry.DashboardArn ?? '',
    lastModified: entry.LastModified,
    size: entry.Size,
  };
}

export async function listAllDashboards(): Promise<DashboardSummary[]> {
  const out = await client.send(new ListDashboardsCommand({}));
  const dashboards: DashboardSummary[] = [];
  for (const raw of out.DashboardEntries ?? []) {
    const mapped = mapSummary(raw);
    if (mapped) dashboards.push(mapped);
  }
  return dashboards.sort((a, b) => a.dashboardName.localeCompare(b.dashboardName));
}

export async function getDashboard(dashboardName: string): Promise<DashboardDetail> {
  const out = await client.send(new GetDashboardCommand({ DashboardName: dashboardName }));
  const summary = mapSummary({
    DashboardName: out.DashboardName,
    DashboardArn: out.DashboardArn,
    LastModified: (out as { LastModified?: Date }).LastModified,
  });
  if (!summary) {
    throw new Error('GetDashboard returned empty dashboard name');
  }
  return {
    ...summary,
    dashboardBody: out.DashboardBody ?? '',
  };
}

export async function putDashboard(dashboardName: string, dashboardBody: string): Promise<void> {
  const name = dashboardName.trim();
  const body = dashboardBody.trim();
  if (!name) throw new Error('Dashboard name is required');
  if (!body) throw new Error('Dashboard body is required');
  await client.send(
    new PutDashboardCommand({
      DashboardName: name,
      DashboardBody: body,
    }),
  );
}

export async function deleteDashboard(dashboardName: string): Promise<void> {
  const name = dashboardName.trim();
  if (!name) throw new Error('Dashboard name is required');
  await client.send(new DeleteDashboardsCommand({ DashboardNames: [name] }));
}
