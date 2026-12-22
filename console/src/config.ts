/** Relative path for fetch() via nginx/Vite proxy. */
export const runtimeBase = import.meta.env.VITE_RUNTIME_BASE ?? '/runtime';

/** Absolute URL for AWS SDK (SDK rejects path-only endpoints). */
export function runtimeEndpoint(): string {
  const base = import.meta.env.VITE_RUNTIME_BASE ?? '/runtime';
  if (/^https?:\/\//i.test(base)) {
    return base.replace(/\/$/, '');
  }
  const path = base.startsWith('/') ? base : `/${base}`;
  if (typeof window !== 'undefined') {
    return `${window.location.origin}${path}`.replace(/\/$/, '');
  }
  return 'http://127.0.0.1:4566';
}

export const awsRegion = import.meta.env.VITE_AWS_REGION ?? 'us-east-1';

export const awsCredentials = {
  accessKeyId: 'test',
  secretAccessKey: 'secret',
};

export const supportEmail = 'simulithcloud@gmail.com';

export function supportMailto(subject = 'Simulith Console feedback'): string {
  return `mailto:${supportEmail}?subject=${encodeURIComponent(subject)}`;
}
