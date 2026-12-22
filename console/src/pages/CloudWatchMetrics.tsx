import type { StandardUnit } from '@aws-sdk/client-cloudwatch';
import { useCallback, useEffect, useMemo, useState } from 'react';
import { toast } from 'sonner';
import { Input } from '@/components/ui/input';
import {
  ActionButton,
  ConsoleSelect,
  DataTable,
  DataTableBody,
  DataTableHead,
  DetailField,
  EmptyState,
  Field,
  FormDialog,
  FormSection,
  Notice,
  Panel,
  SearchInput,
} from '@/components/console-ui';
import {
  getMetricDataForMetric,
  groupMetricsByNamespace,
  listAllMetrics,
  mergeGetMetricDataSeries,
  putMetricData,
  type MetricDatapointSummary,
  type MetricSummary,
} from '../services/cloudwatchmetrics';

const METRIC_UNITS = [
  '',
  'Seconds',
  'Microseconds',
  'Milliseconds',
  'Bytes',
  'Kilobytes',
  'Megabytes',
  'Gigabytes',
  'Terabytes',
  'Bits',
  'Kilobits',
  'Megabits',
  'Gigabits',
  'Terabits',
  'Percent',
  'Count',
  'Bytes/Second',
  'Count/Second',
  'None',
] as const;

function formatMetricLabel(m: MetricSummary): string {
  if (m.dimensions.length === 0) return m.metricName;
  const dims = m.dimensions.map((d) => `${d.name}=${d.value}`).join(', ');
  return `${m.metricName} (${dims})`;
}

function metricKey(m: MetricSummary): string {
  return `${m.namespace}\0${formatMetricLabel(m)}`;
}

function formatTs(d?: Date) {
  if (!d) return '—';
  return d.toISOString().slice(11, 19);
}

function formatNum(n?: number) {
  if (n === undefined || Number.isNaN(n)) return '—';
  return String(n);
}

export default function CloudWatchMetricsPanel() {
  const [metrics, setMetrics] = useState<MetricSummary[]>([]);
  const [metricFilter, setMetricFilter] = useState('');
  const [selectedMetricKey, setSelectedMetricKey] = useState('');
  const [datapoints, setDatapoints] = useState<MetricDatapointSummary[]>([]);
  const [loading, setLoading] = useState(false);
  const [putBusy, setPutBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [putOpen, setPutOpen] = useState(false);
  const [pendingSelectKey, setPendingSelectKey] = useState<string | null>(null);

  const [putNamespace, setPutNamespace] = useState('');
  const [putMetricName, setPutMetricName] = useState('');
  const [putValue, setPutValue] = useState('');
  const [putUnit, setPutUnit] = useState('Milliseconds');
  const [putDimName, setPutDimName] = useState('');
  const [putDimValue, setPutDimValue] = useState('');

  const byNamespace = useMemo(() => groupMetricsByNamespace(metrics), [metrics]);

  const flatMetrics = useMemo(() => {
    const out: MetricSummary[] = [];
    for (const ns of [...byNamespace.keys()].sort((a, b) => a.localeCompare(b))) {
      out.push(...(byNamespace.get(ns) ?? []));
    }
    return out;
  }, [byNamespace]);

  const filteredMetrics = useMemo(() => {
    const q = metricFilter.trim().toLowerCase();
    if (!q) return flatMetrics;
    return flatMetrics.filter(
      (m) =>
        m.namespace.toLowerCase().includes(q) ||
        formatMetricLabel(m).toLowerCase().includes(q),
    );
  }, [flatMetrics, metricFilter]);

  const selectedMetric = useMemo(() => {
    if (!selectedMetricKey) return null;
    return metrics.find((m) => metricKey(m) === selectedMetricKey) ?? null;
  }, [metrics, selectedMetricKey]);

  const loadMetrics = useCallback(async () => {
    setError(null);
    setLoading(true);
    try {
      const listed = await listAllMetrics();
      setMetrics(listed);
      return listed;
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to list metrics');
      setMetrics([]);
      return [];
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void loadMetrics();
  }, [loadMetrics]);

  useEffect(() => {
    if (pendingSelectKey && metrics.some((m) => metricKey(m) === pendingSelectKey)) {
      setSelectedMetricKey(pendingSelectKey);
      setPendingSelectKey(null);
      return;
    }
    if (flatMetrics.length === 0) {
      setSelectedMetricKey('');
      return;
    }
    setSelectedMetricKey((prev) => {
      const valid = flatMetrics.some((m) => metricKey(m) === prev);
      if (valid) return prev;
      return metricKey(flatMetrics[0]!);
    });
  }, [flatMetrics, metrics, pendingSelectKey]);

  useEffect(() => {
    if (!selectedMetric) {
      setDatapoints([]);
      return;
    }
    let cancelled = false;
    (async () => {
      setLoading(true);
      setError(null);
      try {
        const batch = await getMetricDataForMetric(selectedMetric);
        const dps = mergeGetMetricDataSeries(batch.average, batch.sum);
        if (cancelled) return;
        setDatapoints(dps);
      } catch (err) {
        if (cancelled) return;
        setDatapoints([]);
        setError(err instanceof Error ? err.message : 'Failed to load metric data (GetMetricData)');
      } finally {
        if (!cancelled) setLoading(false);
      }
    })();
    return () => {
      cancelled = true;
    };
  }, [selectedMetric]);

  async function handlePutMetric(): Promise<boolean> {
    const value = Number(putValue);
    if (!Number.isFinite(value)) {
      setError('Metric value must be a number.');
      return false;
    }
    const dimensions =
      putDimName.trim() && putDimValue.trim()
        ? [{ name: putDimName.trim(), value: putDimValue.trim() }]
        : undefined;
    if ((putDimName.trim() && !putDimValue.trim()) || (!putDimName.trim() && putDimValue.trim())) {
      setError('Dimension name and value must both be set or both empty.');
      return false;
    }

    setError(null);
    setPutBusy(true);
    try {
      await putMetricData({
        namespace: putNamespace,
        metricName: putMetricName,
        value,
        unit: (putUnit ? putUnit : undefined) as StandardUnit | undefined,
        dimensions,
      });
      toast.success('Metric datapoint published');
      const summary: MetricSummary = {
        namespace: putNamespace.trim(),
        metricName: putMetricName.trim(),
        dimensions: dimensions ?? [],
      };
      setPendingSelectKey(metricKey(summary));
      await loadMetrics();
      return true;
    } catch (err) {
      setError(err instanceof Error ? err.message : 'PutMetricData failed');
      return false;
    } finally {
      setPutBusy(false);
    }
  }

  const metricReadout = selectedMetric
    ? `${selectedMetric.namespace} / ${formatMetricLabel(selectedMetric)}`
    : '';

  return (
    <>
      <Notice dismissible>
        Custom metrics via ListMetrics, GetMetricData (Average + Sum, last hour), and PutMetricData.
      </Notice>

      {error && (
        <Notice warning dismissible>
          {error}
        </Notice>
      )}

      <Panel
        title="Metrics"
        actions={
          <div className="inline-actions">
            <ActionButton action="refresh" disabled={loading} onClick={() => void loadMetrics()}>
              Refresh
            </ActionButton>
            <ActionButton action="create" disabled={putBusy} onClick={() => setPutOpen(true)}>
              Put metric data
            </ActionButton>
          </div>
        }
      >
        {flatMetrics.length ? (
          <>
            <SearchInput value={metricFilter} onChange={setMetricFilter} placeholder="Filter metrics…" />
            <div className="form-row flex-wrap">
              <Field label="Metric">
                <ConsoleSelect
                  value={selectedMetricKey}
                  aria-label="Select metric"
                  onChange={(e) => setSelectedMetricKey(e.target.value)}
                >
                  {filteredMetrics.map((m) => {
                    const key = metricKey(m);
                    return (
                      <option key={key} value={key}>
                        {m.namespace} — {formatMetricLabel(m)}
                      </option>
                    );
                  })}
                </ConsoleSelect>
              </Field>
              <Field label="Selected">
                <Input value={metricReadout} readOnly className="font-mono text-xs" />
              </Field>
            </div>

            {selectedMetric ? (
              <>
                <div className="detail-grid mb-3">
                  <DetailField label="Namespace">{selectedMetric.namespace}</DetailField>
                  <DetailField label="Dimensions">
                    {selectedMetric.dimensions.length === 0
                      ? '—'
                      : selectedMetric.dimensions.map((d) => `${d.name}=${d.value}`).join(', ')}
                  </DetailField>
                </div>

                {datapoints.length ? (
                  <DataTable>
                    <DataTableHead>
                      <tr>
                        <th>Time</th>
                        <th>Sum</th>
                        <th>Average</th>
                      </tr>
                    </DataTableHead>
                    <DataTableBody>
                      {datapoints.map((dp, i) => (
                        <tr key={`${formatTs(dp.timestamp)}-${i}`}>
                          <td>{formatTs(dp.timestamp)}</td>
                          <td>{formatNum(dp.sum)}</td>
                          <td>{formatNum(dp.average)}</td>
                        </tr>
                      ))}
                    </DataTableBody>
                  </DataTable>
                ) : (
                  <EmptyState
                    resource="datapoints"
                    action="No GetMetricData datapoints in the last hour."
                  />
                )}
              </>
            ) : (
              <EmptyState resource="metric" action="Select a metric." />
            )}
          </>
        ) : (
          <EmptyState resource="metrics" action="Use Put metric data or publish via CLI/SDK." />
        )}
      </Panel>

      <FormDialog
        open={putOpen}
        onOpenChange={setPutOpen}
        title="Put metric data"
        description="Publishes one datapoint via PutMetricData (same API as aws cloudwatch put-metric-data)."
        submitLabel="Put"
        busy={putBusy}
        onSubmit={() => handlePutMetric()}
      >
        <FormSection title="Metric">
          <Field label="Namespace">
            <Input
              value={putNamespace}
              onChange={(e) => setPutNamespace(e.target.value)}
              className="font-mono"
              placeholder="Simulith/Demo"
            />
          </Field>
          <Field label="Metric name">
            <Input
              value={putMetricName}
              onChange={(e) => setPutMetricName(e.target.value)}
              className="font-mono"
              placeholder="Latency"
            />
          </Field>
          <Field label="Dimensions (optional)">
            <Input
              value={putDimName && putDimValue ? `${putDimName}=${putDimValue}` : ''}
              onChange={(e) => {
                const raw = e.target.value;
                const idx = raw.indexOf('=');
                if (idx <= 0) {
                  setPutDimName(raw.trim());
                  setPutDimValue('');
                  return;
                }
                setPutDimName(raw.slice(0, idx).trim());
                setPutDimValue(raw.slice(idx + 1).trim());
              }}
              placeholder="Function=demo-fn"
              className="font-mono"
            />
          </Field>
          <Field label="Value">
            <Input
              type="number"
              value={putValue}
              onChange={(e) => setPutValue(e.target.value)}
              className="font-mono"
              placeholder="120"
            />
          </Field>
          <Field label="Unit" hint="Optional">
            <ConsoleSelect
              value={putUnit}
              aria-label="Metric unit"
              onChange={(e) => setPutUnit(e.target.value)}
            >
              {METRIC_UNITS.map((u) => (
                <option key={u || 'none'} value={u}>
                  {u || '(none)'}
                </option>
              ))}
            </ConsoleSelect>
          </Field>
        </FormSection>
      </FormDialog>
    </>
  );
}
