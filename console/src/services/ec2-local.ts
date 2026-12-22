export type EC2InstanceState = 'running' | 'stopped' | 'terminated' | 'pending' | 'stopping';

export type EC2InstanceRecord = {
  id: string;
  name: string;
  state: EC2InstanceState;
  instanceType: string;
  ami: string;
  keyPair?: string;
  securityGroup?: string;
  subnet?: string;
  vpcId?: string;
  privateIp?: string;
  publicIp?: string;
  launched?: string;
  userData?: string;
  lastReboot?: string;
};

export type EC2KeyPairRecord = {
  id: string;
  name: string;
  keyType: string;
  fingerprint: string;
  created: string;
};

export type EC2LocalState = {
  instances: EC2InstanceRecord[];
  keyPairs: EC2KeyPairRecord[];
};

const STORAGE_KEY = 'simulith-console-ec2-v1';

function emptyState(): EC2LocalState {
  return { instances: [], keyPairs: [] };
}

export function loadEC2LocalState(): EC2LocalState {
  if (typeof localStorage === 'undefined') return emptyState();
  try {
    const raw = localStorage.getItem(STORAGE_KEY);
    if (!raw) return emptyState();
    const parsed = JSON.parse(raw) as EC2LocalState;
    return {
      instances: Array.isArray(parsed.instances) ? parsed.instances : [],
      keyPairs: Array.isArray(parsed.keyPairs) ? parsed.keyPairs : [],
    };
  } catch {
    return emptyState();
  }
}

export function saveEC2LocalState(state: EC2LocalState): void {
  if (typeof localStorage === 'undefined') return;
  localStorage.setItem(STORAGE_KEY, JSON.stringify(state));
}

export function randomHex(length: number): string {
  const bytes = new Uint8Array(Math.ceil(length / 2));
  crypto.getRandomValues(bytes);
  return Array.from(bytes, (b) => b.toString(16).padStart(2, '0'))
    .join('')
    .slice(0, length);
}

export function newInstanceId(): string {
  return `i-0${randomHex(16)}`;
}

export function newKeyPairId(): string {
  return `key-${randomHex(8)}`;
}

export function fakeFingerprint(): string {
  return `SHA256:${btoa(randomHex(32)).slice(0, 43)}`;
}

export function fakePrivateKeyMaterial(): string {
  const chunk = btoa(randomHex(96));
  const lines = chunk.match(/.{1,70}/g) ?? [chunk];
  return `-----BEGIN OPENSSH PRIVATE KEY-----\n${lines.join('\n')}\n-----END OPENSSH PRIVATE KEY-----`;
}
