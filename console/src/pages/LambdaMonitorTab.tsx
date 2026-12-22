import { useCallback, useEffect, useState } from 'react';
import { Link } from 'react-router-dom';
import { Button } from '@/components/ui/button';
import {
  ActionButton,
  DataTable,
  DataTableBody,
  DataTableHead,
  DetailField,
  EmptyState,
  Notice,
  Panel,
  StatusBadge,
} from '@/components/console-ui';
import {
  getMetricStatistics,
  type MetricSummary,
} from '../services/cloudwatchmetrics';
import {
  LAMBDA_METRIC_NAMESPACE,
  loadLambdaMonitor,
  type LambdaMetricSeries,
} from '../services/lambdamonitor';
import type { AlarmSummary } from '../services/cloudwatchalarms';

function formatTs(d?: Date) {
  if (!d) return '—';
  return d.toISOString().slice(11, 19);
}

function formatNum(n?: number) {
  if (n === undefined || Number.isNaN(n)) return '—';
  return String(n);
}

function alarmTone(state: string): 'ok' | 'bad' | 'neutral' {
  if (state === 'OK') return 'ok';
  if (state === 'ALARM') return 'bad';
  return 'neutral';
}

type LambdaMonitorTabProps = {
  functionName: string;
  logGroup: string;
};

export default function LambdaMonitorTab({ functionName, logGroup }: LambdaMonitorTabProps) {
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [standard, setStandard] = useState<LambdaMetricSeries[]>([]);
  const [customMetrics, setCustomMetrics] = useState<MetricSummary[]>([]);
  const [customStats, setCustomStats] = useState<Record<string, LambdaMetricSeries['datapoints']>>(
    {},
  );
  const [alarms, setAlarms] = useState<AlarmSummary[]>([]);

  const refresh = useCallback(async () => {
    if (!functionName) return;
    setError(null);
    setLoading(true);
    try {
      const data = await loadLambdaMonitor(functionName);
      setStandard(data.standard);
      setCustomMetrics(data.customMetrics);
      setAlarms(data.alarms);

      const statsEntries = await Promise.all(
        data.customMetrics.map(async (m) => {
          const dps = await getMetricStatistics(m);
          return [ `${m.namespace}/${m.metricName}`, dps ] as const;
        }),
      );
      setCustomStats(Object.fromEntries(statsEntries));
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to load monitor data');
      setStandard([]);
      setCustomMetrics([]);
      setCustomStats({});
      setAlarms([]);
    } finally {
      setLoading(false);
    }
  }, [functionName]);

  useEffect(() => {
    void refresh();
  }, [refresh]);

  const hasStandardData = standard.some((s) => s.datapoints.length > 0);
  const hasCustomData = Object.values(customStats).some((dps) => dps.length > 0);

  return (
    <>
      <Notice dismissible>
        CloudWatch statistics (last hour) for <code>{LAMBDA_METRIC_NAMESPACE}</code> with{' '}
        <code>FunctionName={functionName}</code>. Simulith does not auto-publish standard Lambda
        metrics on invoke — use{' '}
        <Link to="/cloudwatch" className="underline">
          CloudWatch → Metrics
        </Link>{' '}
        Put metric data or CLI when testing locally.
      </Notice>

      {error && (
        <Notice warning dismissible>
          {error}
        </Notice>
      )}

      <Panel
        title="Monitor"
        actions={
          <div className="inline-actions">
            <ActionButton action="refresh" disabled={loading} onClick={() => void refresh()}>
              Refresh
            </ActionButton>
            <Button size="sm" variant="outline" asChild>
              <Link to={`/cloudwatch?logGroup=${encodeURIComponent(logGroup)}`}>Open logs</Link>
            </Button>
            <Button size="sm" variant="outline" asChild>
              <Link to="/cloudwatch">CloudWatch</Link>
            </Button>
          </div>
        }
      >
        <p className="text-sm text-muted-foreground mb-3">
          Log group: <code>{logGroup}</code>
        </p>

        <h3 className="text-sm font-medium mb-2">Standard metrics</h3>
        {hasStandardData ? (
          <div className="panel-stack mb-4">
            {standard
              .filter((s) => s.datapoints.length > 0)
              .map((s) => (
                <Panel key={s.metricName} title={s.metricName} className="nested-panel">
                  <DataTable>
                    <DataTableHead>
                      <tr>
                        <th>Time</th>
                        <th>Sum</th>
                        <th>Avg</th>
                        <th>Count</th>
                      </tr>
                    </DataTableHead>
                    <DataTableBody>
                      {s.datapoints.map((dp, i) => (
                        <tr key={`${s.metricName}-${i}`}>
                          <td>{formatTs(dp.timestamp)}</td>
                          <td>{formatNum(dp.sum)}</td>
                          <td>{formatNum(dp.average)}</td>
                          <td>{formatNum(dp.sampleCount)}</td>
                        </tr>
                      ))}
                    </DataTableBody>
                  </DataTable>
                </Panel>
              ))}
          </div>
        ) : (
          <EmptyState
            resource="standard metric datapoints"
            action="Publish AWS/Lambda metrics with FunctionName dimension or invoke via CLI/Terraform paths that emit metrics."
          />
        )}

        <h3 className="text-sm font-medium mb-2">Custom metrics (FunctionName dimension)</h3>
        {customMetrics.length ? (
          hasCustomData ? (
            customMetrics.map((m) => {
              const key = `${m.namespace}/${m.metricName}`;
              const dps = customStats[key] ?? [];
              if (!dps.length) return null;
              return (
                <Panel key={key} title={`${m.namespace} / ${m.metricName}`} className="nested-panel mb-2">
                  <DataTable>
                    <DataTableHead>
                      <tr>
                        <th>Time</th>
                        <th>Sum</th>
                        <th>Avg</th>
                      </tr>
                    </DataTableHead>
                    <DataTableBody>
                      {dps.map((dp, i) => (
                        <tr key={i}>
                          <td>{formatTs(dp.timestamp)}</td>
                          <td>{formatNum(dp.sum)}</td>
                          <td>{formatNum(dp.average)}</td>
                        </tr>
                      ))}
                    </DataTableBody>
                  </DataTable>
                </Panel>
              );
            })
          ) : (
            <p className="text-sm text-muted-foreground mb-4">No datapoints in the last hour.</p>
          )
        ) : (
          <p className="text-sm text-muted-foreground mb-4">No custom metrics listed for this function.</p>
        )}

        <h3 className="text-sm font-medium mb-2">Related alarms</h3>
        {alarms.length ? (
          <DataTable>
            <DataTableHead>
              <tr>
                <th>Name</th>
                <th>State</th>
                <th>Condition</th>
              </tr>
            </DataTableHead>
            <DataTableBody>
              {alarms.map((a) => (
                <tr key={a.alarmName}>
                  <td>
                    <code>{a.alarmName}</code>
                  </td>
                  <td>
                    <StatusBadge tone={alarmTone(a.stateValue)}>{a.stateValue}</StatusBadge>
                  </td>
                  <td>
                    {a.metricName} {a.comparisonOperator} {a.threshold}
                  </td>
                </tr>
              ))}
            </DataTableBody>
          </DataTable>
        ) : (
          <EmptyState resource="alarms" action="Create alarms in CloudWatch → Alarms." />
        )}

        <div className="detail-grid mt-4">
          <DetailField label="Metrics API">ListMetrics + GetMetricStatistics</DetailField>
          <DetailField label="Alarms API">DescribeAlarms (filtered client-side)</DetailField>
        </div>
      </Panel>
    </>
  );
}
