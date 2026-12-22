export type VerifyMode = 'parity' | 'smoke';

export interface VerifySummary {
  total: number;
  passed: number;
  failed: number;
  compatibilityPercent?: number;
}

export interface DiffDetail {
  path: string;
  aws: string;
  simulith: string;
}

export interface ScenarioRecord {
  name: string;
  passed: boolean;
  error?: string;
  diff?: string;
  diffDetail?: DiffDetail;
}

export interface CompatibilityReport {
  version: number;
  service: string;
  mode: VerifyMode;
  timestamp: string;
  region?: string;
  simulithEndpoint?: string;
  summary: VerifySummary;
  scenarios: ScenarioRecord[];
  cleanupFailed?: string[];
}

export class VerifyReportParseError extends Error {
  constructor(message: string) {
    super(message);
    this.name = 'VerifyReportParseError';
  }
}

const REPORT_VERSION = 1;
const MAX_JSON_BYTES = 2 * 1024 * 1024;

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null && !Array.isArray(value);
}

function readString(obj: Record<string, unknown>, key: string, required = true): string | undefined {
  const value = obj[key];
  if (value === undefined || value === null) {
    if (required) throw new VerifyReportParseError(`Missing required field "${key}".`);
    return undefined;
  }
  if (typeof value !== 'string' || value.trim() === '') {
    throw new VerifyReportParseError(`Field "${key}" must be a non-empty string.`);
  }
  return value;
}

function readNumber(obj: Record<string, unknown>, key: string): number {
  const value = obj[key];
  if (typeof value !== 'number' || !Number.isFinite(value)) {
    throw new VerifyReportParseError(`Field "${key}" must be a number.`);
  }
  return value;
}

function readMode(value: unknown): VerifyMode {
  if (value === 'parity' || value === 'smoke') return value;
  throw new VerifyReportParseError(`Field "mode" must be "parity" or "smoke" (got ${String(value)}).`);
}

function readSummary(obj: unknown): VerifySummary {
  if (!isRecord(obj)) throw new VerifyReportParseError('Field "summary" must be an object.');
  const summary: VerifySummary = {
    total: readNumber(obj, 'total'),
    passed: readNumber(obj, 'passed'),
    failed: readNumber(obj, 'failed'),
  };
  if (obj.compatibilityPercent !== undefined && obj.compatibilityPercent !== null) {
    if (typeof obj.compatibilityPercent !== 'number' || !Number.isFinite(obj.compatibilityPercent)) {
      throw new VerifyReportParseError('Field "summary.compatibilityPercent" must be a number.');
    }
    summary.compatibilityPercent = obj.compatibilityPercent;
  }
  return summary;
}

function readDiffDetail(obj: Record<string, unknown>, name: string): DiffDetail | undefined {
  const value = obj.diffDetail;
  if (value === undefined || value === null) return undefined;
  if (!isRecord(value)) {
    throw new VerifyReportParseError(`Scenario "${name}" diffDetail must be an object.`);
  }
  return {
    path: readString(value, 'path')!,
    aws: readString(value, 'aws')!,
    simulith: readString(value, 'simulith')!,
  };
}

function readScenarios(obj: unknown): ScenarioRecord[] {
  if (!Array.isArray(obj)) throw new VerifyReportParseError('Field "scenarios" must be an array.');
  return obj.map((item, index) => {
    if (!isRecord(item)) {
      throw new VerifyReportParseError(`Scenario at index ${index} must be an object.`);
    }
    const name = readString(item, 'name');
    if (typeof item.passed !== 'boolean') {
      throw new VerifyReportParseError(`Scenario "${name}" must include boolean "passed".`);
    }
    const record: ScenarioRecord = { name: name!, passed: item.passed };
    if (item.error !== undefined && item.error !== null) {
      if (typeof item.error !== 'string') {
        throw new VerifyReportParseError(`Scenario "${name}" error must be a string.`);
      }
      record.error = item.error;
    }
    if (item.diff !== undefined && item.diff !== null) {
      if (typeof item.diff !== 'string') {
        throw new VerifyReportParseError(`Scenario "${name}" diff must be a string.`);
      }
      record.diff = item.diff;
    }
    const detail = readDiffDetail(item, name!);
    if (detail) record.diffDetail = detail;
    return record;
  });
}

export function parseCompatibilityReport(text: string, sourceLabel = 'report'): CompatibilityReport {
  if (text.length > MAX_JSON_BYTES) {
    throw new VerifyReportParseError(`${sourceLabel}: file exceeds ${MAX_JSON_BYTES} byte limit.`);
  }

  let raw: unknown;
  try {
    raw = JSON.parse(text);
  } catch {
    throw new VerifyReportParseError(`${sourceLabel}: invalid JSON.`);
  }

  if (!isRecord(raw)) {
    throw new VerifyReportParseError(`${sourceLabel}: root value must be a JSON object.`);
  }

  const version = readNumber(raw, 'version');
  if (version !== REPORT_VERSION) {
    throw new VerifyReportParseError(
      `${sourceLabel}: unsupported report version ${version} (expected ${REPORT_VERSION}).`,
    );
  }

  const service = readString(raw, 'service')!;
  const mode = readMode(raw.mode);
  const timestamp = readString(raw, 'timestamp')!;

  const report: CompatibilityReport = {
    version,
    service,
    mode,
    timestamp,
    summary: readSummary(raw.summary),
    scenarios: readScenarios(raw.scenarios),
  };

  const region = readString(raw, 'region', false);
  if (region) report.region = region;

  const endpoint = readString(raw, 'simulithEndpoint', false);
  if (endpoint) report.simulithEndpoint = endpoint;

  if (raw.cleanupFailed !== undefined) {
    if (!Array.isArray(raw.cleanupFailed) || raw.cleanupFailed.some((v) => typeof v !== 'string')) {
      throw new VerifyReportParseError('Field "cleanupFailed" must be an array of strings.');
    }
    report.cleanupFailed = raw.cleanupFailed as string[];
  }

  return report;
}

export function reportKey(report: CompatibilityReport, fallback: string): string {
  return report.service || fallback;
}

import { formatDateTime } from '../utils/format';

export function formatTimestamp(iso: string): string {
  return formatDateTime(iso);
}

export function compatibilityLabel(report: CompatibilityReport): string {
  if (report.mode === 'smoke') return 'N/A (smoke)';
  const pct = report.summary.compatibilityPercent;
  if (pct === undefined) return '—';
  return `${pct.toFixed(1)}%`;
}

export function summaryLine(report: CompatibilityReport): string {
  const { passed, total, failed } = report.summary;
  const base = `${report.service} ${report.mode}: ${passed}/${total} passed`;
  if (report.mode === 'smoke') return base;
  const pct = report.summary.compatibilityPercent;
  if (pct === undefined) return `${base}, ${failed} failed`;
  return `${base}, ${failed} failed, ${pct.toFixed(1)}% compatibility`;
}
