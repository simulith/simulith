/** Console-only metadata (rotation schedule, deletion window) — not persisted in runtime. */

export type SecretRotationMeta = {
  days: number;
  lambda: string;
  next: string;
};

const ROTATION_KEY = 'simulith-secrets-rotation';
const DELETION_KEY = 'simulith-secrets-deletion';

function readJson<T>(key: string): Record<string, T> {
  try {
    const raw = localStorage.getItem(key);
    if (!raw) return {};
    const parsed = JSON.parse(raw) as Record<string, T>;
    return parsed && typeof parsed === 'object' ? parsed : {};
  } catch {
    return {};
  }
}

function writeJson<T>(key: string, data: Record<string, T>) {
  localStorage.setItem(key, JSON.stringify(data));
}

export function getRotationMeta(secretName: string): SecretRotationMeta | null {
  const all = readJson<SecretRotationMeta>(ROTATION_KEY);
  return all[secretName] ?? null;
}

export function setRotationMeta(secretName: string, meta: SecretRotationMeta | null) {
  const all = readJson<SecretRotationMeta>(ROTATION_KEY);
  if (meta) all[secretName] = meta;
  else delete all[secretName];
  writeJson(ROTATION_KEY, all);
}

export function getDeletionDate(secretName: string): string | null {
  const all = readJson<string>(DELETION_KEY);
  return all[secretName] ?? null;
}

export function setDeletionDate(secretName: string, isoDate: string | null) {
  const all = readJson<string>(DELETION_KEY);
  if (isoDate) all[secretName] = isoDate;
  else delete all[secretName];
  writeJson(DELETION_KEY, all);
}

export function addDaysFromNow(days: number): string {
  return new Date(Date.now() + days * 86400000).toISOString().slice(0, 10);
}
