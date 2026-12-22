import { awsJsonRpc } from './awsJsonRpc';

export type CostTimePeriod = { Start: string; End: string };

export type CostGroup = {
  Keys: string[];
  Metrics: Record<string, { Amount: string; Unit: string }>;
};

export type CostResultByTime = {
  TimePeriod: CostTimePeriod;
  Total?: Record<string, { Amount: string; Unit: string }>;
  Groups?: CostGroup[];
  Estimated?: boolean;
};

export type GetCostAndUsageOutput = {
  ResultsByTime: CostResultByTime[];
};

export async function getCostAndUsage(input: {
  TimePeriod: CostTimePeriod;
  Granularity: 'DAILY' | 'MONTHLY';
  Metrics?: string[];
  GroupBy?: { Type: 'DIMENSION'; Key: string }[];
}): Promise<GetCostAndUsageOutput> {
  return awsJsonRpc<GetCostAndUsageOutput>(
    'ce',
    'AWSInsightsIndexService',
    'GetCostAndUsage',
    {
      Metrics: ['UnblendedCost', 'UsageQuantity'],
      ...input,
    },
  );
}

export type CostMonthsResponse = { status: string; months: string[] };

export async function fetchCostMonths(): Promise<string[]> {
  const res = await fetch('/_simulith/v1/cost/months');
  if (!res.ok) {
    return [];
  }
  const data = (await res.json()) as CostMonthsResponse;
  return data.months ?? [];
}

export type CostPreset = 'today' | '7d' | '30d' | 'month';

function formatDay(d: Date): string {
  return d.toISOString().slice(0, 10);
}

/** End is exclusive (AWS CE style). */
export function timePeriodForPreset(preset: CostPreset, monthYm?: string): CostTimePeriod {
  const now = new Date();
  const end = new Date(Date.UTC(now.getUTCFullYear(), now.getUTCMonth(), now.getUTCDate()));
  end.setUTCDate(end.getUTCDate() + 1);

  switch (preset) {
    case 'today': {
      const start = new Date(end);
      start.setUTCDate(start.getUTCDate() - 1);
      return { Start: formatDay(start), End: formatDay(end) };
    }
    case '7d': {
      const start = new Date(end);
      start.setUTCDate(start.getUTCDate() - 7);
      return { Start: formatDay(start), End: formatDay(end) };
    }
    case '30d': {
      const start = new Date(end);
      start.setUTCDate(start.getUTCDate() - 30);
      return { Start: formatDay(start), End: formatDay(end) };
    }
    case 'month': {
      const ym = monthYm ?? formatDay(now).slice(0, 7);
      const [y, m] = ym.split('-').map(Number);
      const start = new Date(Date.UTC(y, m - 1, 1));
      const monthEnd = new Date(Date.UTC(y, m, 1));
      const capEnd = monthEnd < end ? monthEnd : end;
      return { Start: formatDay(start), End: formatDay(capEnd) };
    }
    default:
      return timePeriodForPreset('30d');
  }
}

export function sumUnblendedCost(results: CostResultByTime[]): number {
  let total = 0;
  for (const slice of results) {
    if (slice.Groups?.length) {
      for (const g of slice.Groups) {
        const amt = parseFloat(g.Metrics.UnblendedCost?.Amount ?? '0');
        if (!Number.isNaN(amt)) total += amt;
      }
    } else {
      const amt = parseFloat(slice.Total?.UnblendedCost?.Amount ?? '0');
      if (!Number.isNaN(amt)) total += amt;
    }
  }
  return total;
}

export function serviceBreakdown(results: CostResultByTime[]): { service: string; cost: number }[] {
  return dimensionBreakdown(results, 0);
}

export function usageTypeBreakdown(results: CostResultByTime[]): { usageType: string; cost: number }[] {
  return dimensionBreakdown(results, 0).map((row) => ({
    usageType: row.service,
    cost: row.cost,
  }));
}

function dimensionBreakdown(results: CostResultByTime[], keyIndex: number): { service: string; cost: number }[] {
  const map = new Map<string, number>();
  for (const slice of results) {
    for (const g of slice.Groups ?? []) {
      const name = g.Keys[keyIndex] ?? 'Unknown';
      const amt = parseFloat(g.Metrics.UnblendedCost?.Amount ?? '0');
      map.set(name, (map.get(name) ?? 0) + (Number.isNaN(amt) ? 0 : amt));
    }
  }
  return [...map.entries()]
    .map(([service, cost]) => ({ service, cost }))
    .sort((a, b) => b.cost - a.cost);
}
