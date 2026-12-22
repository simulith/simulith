/** English-only display formatting for Console UI (avoid browser locale). */
const EN_LOCALE = 'en-US';

/** Normalize AWS SDK / Simulith date fields (Date, epoch ms, or ISO string). */
export function toIsoDateString(value: Date | string | number | undefined | null): string | undefined {
  if (value == null) return undefined;
  if (value instanceof Date) return value.toISOString();
  if (typeof value === 'number') return new Date(value).toISOString();
  if (typeof value === 'string') return value;
  return undefined;
}

export function formatDateTime(value: Date | string | number): string {
  const date = value instanceof Date ? value : new Date(value);
  if (Number.isNaN(date.getTime())) {
    return typeof value === 'string' ? value : '—';
  }
  return date.toLocaleString(EN_LOCALE, {
    year: 'numeric',
    month: 'short',
    day: 'numeric',
    hour: 'numeric',
    minute: '2-digit',
    second: '2-digit',
  });
}
