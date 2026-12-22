import { useMemo, useState } from 'react';
import { useSearchParams } from 'react-router-dom';
import { Notice, PageHeader, Tabs } from '@/components/console-ui';
import CloudWatchAlarmsPanel from './CloudWatchAlarms';
import CloudWatchDashboardsPanel from './CloudWatchDashboards';
import CloudWatchInsightsPanel from './CloudWatchInsights';
import CloudWatchLogsPanel from './CloudWatchLogs';
import CloudWatchMetricsPanel from './CloudWatchMetrics';

const TABS = ['Logs', 'Metrics', 'Alarms', 'Dashboards', 'Insights'] as const;

export default function CloudWatchPage() {
  const [searchParams] = useSearchParams();
  const initialLogGroup = useMemo(
    () => searchParams.get('logGroup')?.trim() || undefined,
    [searchParams],
  );
  const [tab, setTab] = useState<(typeof TABS)[number]>('Logs');

  return (
    <>
      <PageHeader
        title="CloudWatch"
        description="Manage local logs, metrics, alarms, dashboards, and queries."
      />

      <Notice>
        Manage local logs, metrics, alarms, dashboards, and queries from this panel where wired; otherwise
        use the CLI, SDK, or Terraform (Lambda creates log groups on invoke).
      </Notice>

      <Tabs tabs={[...TABS]} active={tab} onChange={(t) => setTab(t as (typeof TABS)[number])} />

      {tab === 'Logs' ? (
        <CloudWatchLogsPanel
          initialLogGroup={initialLogGroup}
          preferLatestStream={Boolean(initialLogGroup)}
        />
      ) : tab === 'Metrics' ? (
        <CloudWatchMetricsPanel />
      ) : tab === 'Alarms' ? (
        <CloudWatchAlarmsPanel />
      ) : tab === 'Dashboards' ? (
        <CloudWatchDashboardsPanel />
      ) : (
        <CloudWatchInsightsPanel />
      )}
    </>
  );
}
