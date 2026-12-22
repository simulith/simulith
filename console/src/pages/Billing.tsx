import { useCallback, useEffect, useMemo, useState } from 'react';
import { ActionButton, Notice, PageHeader, Panel, StatusBadge } from '@/components/console-ui';
import { Button } from '@/components/ui/button';
import {
  fetchCostMonths,
  getCostAndUsage,
  serviceBreakdown,
  usageTypeBreakdown,
  sumUnblendedCost,
  timePeriodForPreset,
  type CostPreset,
  type CostResultByTime,
} from '@/services/costexplorer';

function formatUsd(n: number): string {
  if (n === 0) return '$0.00';
  if (n < 0.01) return `< $0.01`;
  return new Intl.NumberFormat('en-US', { style: 'currency', currency: 'USD' }).format(n);
}

const PRESETS: { id: CostPreset; label: string }[] = [
  { id: 'today', label: 'Today' },
  { id: '7d', label: 'Last 7 days' },
  { id: '30d', label: 'Last 30 days' },
  { id: 'month', label: 'This month' },
];

export default function BillingPage() {
  const [preset, setPreset] = useState<CostPreset>('month');
  const [monthYm, setMonthYm] = useState(() => new Date().toISOString().slice(0, 7));
  const [months, setMonths] = useState<string[]>([]);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [daily, setDaily] = useState<CostResultByTime[]>([]);
  const [dailyByUsage, setDailyByUsage] = useState<CostResultByTime[]>([]);

  const period = useMemo(
    () => timePeriodForPreset(preset, preset === 'month' ? monthYm : undefined),
    [preset, monthYm],
  );

  const load = useCallback(async () => {
    setLoading(true);
    setError(null);
    try {
      const [byService, byUsage] = await Promise.all([
        getCostAndUsage({
          TimePeriod: period,
          Granularity: 'DAILY',
          GroupBy: [{ Type: 'DIMENSION', Key: 'SERVICE' }],
        }),
        getCostAndUsage({
          TimePeriod: period,
          Granularity: 'DAILY',
          GroupBy: [{ Type: 'DIMENSION', Key: 'USAGE_TYPE' }],
        }),
      ]);
      setDaily(byService.ResultsByTime ?? []);
      setDailyByUsage(byUsage.ResultsByTime ?? []);
    } catch (err) {
      setDaily([]);
      setDailyByUsage([]);
      setError(err instanceof Error ? err.message : 'Failed to load cost data');
    } finally {
      setLoading(false);
    }
  }, [period]);

  useEffect(() => {
    void fetchCostMonths().then(setMonths);
  }, []);

  useEffect(() => {
    void load();
  }, [load]);

  const total = sumUnblendedCost(daily);
  const breakdown = serviceBreakdown(daily);
  const usageBreakdown = usageTypeBreakdown(dailyByUsage);

  return (
    <div className="space-y-6">
      <PageHeader
        title="Billing"
        description="Estimated AWS spend for activity against this local runtime (Cost Explorer subset)."
      />

      <Notice>
        <strong>Estimate only.</strong> Costs use public on-demand reference prices for us-east-1. This is not your real
        AWS bill or a Simulith license charge.
      </Notice>

      <Panel title="Date range">
        <div className="flex flex-wrap items-center gap-2">
          {PRESETS.map((p) => (
            <Button
              key={p.id}
              size="sm"
              variant={preset === p.id ? 'default' : 'outline'}
              onClick={() => setPreset(p.id)}
            >
              {p.label}
            </Button>
          ))}
          {preset === 'month' && (
            <select
              className="rounded-md border border-border bg-background px-3 py-2 text-sm"
              value={monthYm}
              onChange={(e) => setMonthYm(e.target.value)}
            >
              <option value={new Date().toISOString().slice(0, 7)}>Current month</option>
              {months.map((m) => (
                <option key={m} value={m}>
                  {m}
                </option>
              ))}
            </select>
          )}
          <ActionButton action="refresh" disabled={loading} onClick={() => void load()}>
            Refresh
          </ActionButton>
          <ActionButton
            action="reset"
            disabled={loading}
            onClick={async () => {
              setLoading(true);
              try {
                await fetch('/_simulith/v1/cost/inventory/refresh', { method: 'POST' });
                await load();
              } catch (err) {
                setError(err instanceof Error ? err.message : 'Inventory refresh failed');
              } finally {
                setLoading(false);
              }
            }}
          >
            Sync inventory
          </ActionButton>
        </div>
        <p className="mt-2 text-xs text-muted-foreground">
          Period {period.Start} → {period.End} (end exclusive, UTC)
        </p>
      </Panel>

      <Panel title="Estimated total">
        <div className="flex items-baseline gap-3">
          <span className="text-3xl font-semibold tabular-nums">{formatUsd(total)}</span>
          {loading ? <StatusBadge tone="neutral">Loading</StatusBadge> : <StatusBadge tone="ok">Live</StatusBadge>}
        </div>
        {error ? <p className="mt-2 text-sm text-destructive">{error}</p> : null}
      </Panel>

      <Panel title="Costs by service">
        {breakdown.length === 0 ? (
          <p className="text-sm text-muted-foreground">
            No metered usage in this range yet. Call AWS APIs against the runtime, then refresh.
          </p>
        ) : (
          <table className="w-full text-sm">
            <thead>
              <tr className="border-b border-border text-left text-muted-foreground">
                <th className="py-2 pr-4 font-medium">Service</th>
                <th className="py-2 font-medium text-right">Est. cost (USD)</th>
              </tr>
            </thead>
            <tbody>
              {breakdown.map((row) => (
                <tr key={row.service} className="border-b border-border/60">
                  <td className="py-2 pr-4">{row.service}</td>
                  <td className="py-2 text-right tabular-nums">{formatUsd(row.cost)}</td>
                </tr>
              ))}
            </tbody>
          </table>
        )}
      </Panel>

      <Panel title="Costs by usage type">
        {usageBreakdown.length === 0 ? (
          <p className="text-sm text-muted-foreground">
            Invoke Lambda functions or call APIs to see usage types (e.g. ReadRequestUnits, Lambda-GB-Second).
          </p>
        ) : (
          <table className="w-full text-sm">
            <thead>
              <tr className="border-b border-border text-left text-muted-foreground">
                <th className="py-2 pr-4 font-medium">Usage type</th>
                <th className="py-2 font-medium text-right">Est. cost (USD)</th>
              </tr>
            </thead>
            <tbody>
              {usageBreakdown.map((row) => (
                <tr key={row.usageType} className="border-b border-border/60">
                  <td className="py-2 pr-4 font-mono text-xs">{row.usageType}</td>
                  <td className="py-2 text-right tabular-nums">{formatUsd(row.cost)}</td>
                </tr>
              ))}
            </tbody>
          </table>
        )}
      </Panel>

      <Panel title="Daily trend">
        {daily.length === 0 ? (
          <p className="text-sm text-muted-foreground">—</p>
        ) : (
          <ul className="space-y-1 text-sm">
            {daily.map((slice) => {
              const day = slice.TimePeriod.Start;
              const dayTotal = sumUnblendedCost([slice]);
              return (
                <li key={day} className="flex justify-between tabular-nums">
                  <span>{day}</span>
                  <span>{formatUsd(dayTotal)}</span>
                </li>
              );
            })}
          </ul>
        )}
      </Panel>
    </div>
  );
}
