import { useCallback, useEffect, useMemo, useState } from 'react';
import { toast } from 'sonner';
import { Textarea } from '@/components/ui/textarea';
import {
  ActionButton,
  ConsoleSelect,
  DataTable,
  DataTableBody,
  DataTableHead,
  EmptyState,
  Field,
  Notice,
  Panel,
  SearchInput,
} from '@/components/console-ui';
import { listLogGroups, type LogGroupSummary } from '../services/cloudwatchlogs';
import { runInsightsQuery, type InsightsQueryResult } from '../services/cloudwatchinsights';

const DEFAULT_QUERY =
  'fields @timestamp, @message, @logStream | sort @timestamp desc | limit 50';

type TimeRange = '1h' | '24h' | '7d';

function rangeSeconds(range: TimeRange): { start: number; end: number } {
  const end = Math.floor(Date.now() / 1000);
  const hours = range === '1h' ? 1 : range === '24h' ? 24 : 24 * 7;
  return { start: end - hours * 3600, end };
}

const TIME_RANGE_LABEL: Record<TimeRange, string> = {
  '1h': 'Last hour',
  '24h': 'Last 24 hours',
  '7d': 'Last 7 days',
};

export default function CloudWatchInsightsPanel() {
  const [groups, setGroups] = useState<LogGroupSummary[]>([]);
  const [groupFilter, setGroupFilter] = useState('');
  const [selectedGroup, setSelectedGroup] = useState('');
  const [timeRange, setTimeRange] = useState<TimeRange>('24h');
  const [queryString, setQueryString] = useState(DEFAULT_QUERY);
  const [result, setResult] = useState<InsightsQueryResult | null>(null);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const filteredGroups = useMemo(() => {
    const q = groupFilter.trim().toLowerCase();
    if (!q) return groups;
    return groups.filter((g) => g.name.toLowerCase().includes(q));
  }, [groups, groupFilter]);

  const loadGroups = useCallback(async () => {
    setError(null);
    setLoading(true);
    try {
      const listed = await listLogGroups();
      setGroups(listed);
      if (listed.length > 0 && !listed.some((g) => g.name === selectedGroup)) {
        setSelectedGroup(listed[0]!.name);
      }
      if (listed.length === 0) {
        setSelectedGroup('');
      }
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to list log groups');
      setGroups([]);
    } finally {
      setLoading(false);
    }
  }, [selectedGroup]);

  useEffect(() => {
    void loadGroups();
  }, [loadGroups]);

  const runQuery = async () => {
    if (!selectedGroup) return;
    setError(null);
    setLoading(true);
    setResult(null);
    try {
      const { start, end } = rangeSeconds(timeRange);
      const out = await runInsightsQuery({
        logGroupName: selectedGroup,
        startTimeSec: start,
        endTimeSec: end,
        queryString: queryString.trim(),
      });
      setResult(out);
      toast.success(`Query ${out.status} — ${out.rows.length} row(s)`);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to run query');
    } finally {
      setLoading(false);
    }
  };

  const columns =
    result && result.rows.length > 0
      ? Array.from(new Set(result.rows.flatMap((row) => Object.keys(row))))
      : ['@timestamp', '@message', '@logStream'];

  return (
    <>
      <Notice dismissible>
        Run Logs Insights queries via StartQuery and GetQueryResults. Supports fields, filter @message, limit,
        and sort (CWLI subset).
      </Notice>

      {error && (
        <Notice warning dismissible>
          {error}
        </Notice>
      )}

      <Panel
        title="Logs Insights query"
        actions={
          <ActionButton action="refresh" disabled={loading} onClick={() => void loadGroups()}>
            Refresh groups
          </ActionButton>
        }
      >
        {groups.length ? (
          <>
            <SearchInput value={groupFilter} onChange={setGroupFilter} placeholder="Filter log groups…" />
            <div className="form-row flex-wrap">
              <Field label="Log group">
                <ConsoleSelect
                  value={selectedGroup}
                  aria-label="Log group"
                  onChange={(e) => {
                    setSelectedGroup(e.target.value);
                    setResult(null);
                  }}
                >
                  {filteredGroups.map((g) => (
                    <option key={g.name} value={g.name}>
                      {g.name}
                    </option>
                  ))}
                </ConsoleSelect>
              </Field>
              <Field label="Time range">
                <ConsoleSelect
                  value={timeRange}
                  aria-label="Time range"
                  onChange={(e) => setTimeRange(e.target.value as TimeRange)}
                >
                  {(Object.keys(TIME_RANGE_LABEL) as TimeRange[]).map((key) => (
                    <option key={key} value={key}>
                      {TIME_RANGE_LABEL[key]}
                    </option>
                  ))}
                </ConsoleSelect>
              </Field>
            </div>

            <Field
              label="Query"
              hint="Supports filter @message like /regex/, sort @timestamp desc, limit N"
            >
              <Textarea
                rows={6}
                className="mono font-mono text-xs"
                value={queryString}
                onChange={(e) => setQueryString(e.target.value)}
                spellCheck={false}
              />
            </Field>

            <ActionButton
              action="run"
              disabled={loading || !selectedGroup || !queryString.trim()}
              onClick={() => void runQuery()}
            >
              Run query
            </ActionButton>

            {result ? (
              result.rows.length ? (
                <DataTable className="mt-4">
                  <DataTableHead>
                    <tr>
                      {columns.map((col) => (
                        <th key={col}>{col}</th>
                      ))}
                    </tr>
                  </DataTableHead>
                  <DataTableBody>
                    {result.rows.map((row, i) => (
                      <tr key={`${result.queryId}-${i}`}>
                        {columns.map((col) => (
                          <td key={col}>
                            <code className="cell-value">{row[col] ?? '—'}</code>
                          </td>
                        ))}
                      </tr>
                    ))}
                  </DataTableBody>
                </DataTable>
              ) : (
                <EmptyState resource="matching records" action="Adjust the filter and run again." />
              )
            ) : null}
          </>
        ) : (
          <EmptyState resource="log groups" action="Create a log group before running queries." />
        )}
      </Panel>
    </>
  );
}
