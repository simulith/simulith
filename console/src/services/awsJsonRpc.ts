import { Sha256 } from '@aws-crypto/sha256-js';
import { HttpRequest } from '@smithy/protocol-http';
import { SignatureV4 } from '@smithy/signature-v4';
import { awsCredentials, awsRegion, runtimeEndpoint } from '../config';

/** Simulith RDS (and similar) AWS JSON 1.1 RPC — not the official Query-protocol SDK. */
export async function awsJsonRpc<T>(
  service: string,
  targetPrefix: string,
  operation: string,
  input: Record<string, unknown> = {},
): Promise<T> {
  const endpoint = runtimeEndpoint();
  const url = new URL(endpoint);
  const body = JSON.stringify(input);
  const port = url.port ? Number(url.port) : url.protocol === 'https:' ? 443 : 80;
  const request = new HttpRequest({
    method: 'POST',
    hostname: url.hostname,
    port,
    path: url.pathname || '/',
    headers: {
      'Content-Type': 'application/x-amz-json-1.1',
      'X-Amz-Target': `${targetPrefix}.${operation}`,
      host: url.host,
    },
    body,
  });
  const signer = new SignatureV4({
    credentials: awsCredentials,
    region: awsRegion,
    service,
    sha256: Sha256,
  });
  const signed = await signer.sign(request);
  const headers: Record<string, string> = {};
  for (const [key, value] of Object.entries(signed.headers ?? {})) {
    if (value !== undefined) headers[key] = String(value);
  }
  const res = await fetch(endpoint, { method: 'POST', headers, body });
  const text = await res.text();
  if (!res.ok) {
    throw new Error(`${operation} failed (${res.status}): ${text}`);
  }
  return JSON.parse(text || '{}') as T;
}
