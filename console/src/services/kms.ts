import {
  CreateAliasCommand,
  CreateKeyCommand,
  DecryptCommand,
  DeleteAliasCommand,
  DescribeKeyCommand,
  DisableKeyRotationCommand,
  EnableKeyRotationCommand,
  EncryptCommand,
  GetKeyRotationStatusCommand,
  KMSClient,
  ListAliasesCommand,
  ScheduleKeyDeletionCommand,
  type KeySpec,
  type KeyUsageType,
} from '@aws-sdk/client-kms';
import { awsCredentials, awsRegion, runtimeEndpoint } from '../config';

function bytesToBase64(bytes: Uint8Array): string {
  let binary = '';
  for (let i = 0; i < bytes.length; i++) {
    binary += String.fromCharCode(bytes[i]!);
  }
  return btoa(binary);
}

function base64ToBytes(b64: string): Uint8Array {
  const binary = atob(b64);
  const out = new Uint8Array(binary.length);
  for (let i = 0; i < binary.length; i++) {
    out[i] = binary.charCodeAt(i);
  }
  return out;
}

const client = new KMSClient({
  region: awsRegion,
  endpoint: runtimeEndpoint(),
  credentials: awsCredentials,
});

export type KmsAliasSummary = {
  aliasName: string;
  aliasArn: string;
  targetKeyId: string;
};

export type KmsKeyDetail = {
  keyId: string;
  arn: string;
  description?: string;
  keyState?: string;
  keyUsage?: string;
  keySpec?: string;
  origin?: string;
};

export async function listAliases(): Promise<KmsAliasSummary[]> {
  const out = await client.send(new ListAliasesCommand({}));
  return (out.Aliases ?? [])
    .map((a) => ({
      aliasName: a.AliasName ?? '',
      aliasArn: a.AliasArn ?? '',
      targetKeyId: a.TargetKeyId ?? '',
    }))
    .filter((a) => a.aliasName !== '' && a.targetKeyId !== '')
    .sort((a, b) => a.aliasName.localeCompare(b.aliasName));
}

export async function describeKey(keyId: string): Promise<KmsKeyDetail> {
  const out = await client.send(new DescribeKeyCommand({ KeyId: keyId }));
  const meta = out.KeyMetadata;
  if (!meta?.KeyId || !meta.Arn) {
    throw new Error('DescribeKey response missing KeyId/Arn');
  }
  return {
    keyId: meta.KeyId,
    arn: meta.Arn,
    description: meta.Description,
    keyState: meta.KeyState,
    keyUsage: meta.KeyUsage,
    keySpec: meta.KeySpec,
    origin: meta.Origin,
  };
}

export async function createKey(
  description?: string,
  options?: { keyUsage?: KeyUsageType; keySpec?: KeySpec },
): Promise<KmsKeyDetail> {
  const keyUsage = options?.keyUsage ?? 'ENCRYPT_DECRYPT';
  const out = await client.send(
    new CreateKeyCommand({
      Description: description?.trim() || undefined,
      KeyUsage: keyUsage,
      KeySpec: keyUsage === 'ENCRYPT_DECRYPT' ? (options?.keySpec ?? 'SYMMETRIC_DEFAULT') : 'HMAC_256',
      Origin: 'AWS_KMS',
    }),
  );
  const meta = out.KeyMetadata;
  if (!meta?.KeyId || !meta.Arn) {
    throw new Error('CreateKey response missing KeyId/Arn');
  }
  return {
    keyId: meta.KeyId,
    arn: meta.Arn,
    description: meta.Description,
    keyState: meta.KeyState,
    keyUsage: meta.KeyUsage,
    keySpec: meta.KeySpec,
    origin: meta.Origin,
  };
}

export async function createAlias(aliasName: string, targetKeyId: string): Promise<void> {
  const name = aliasName.trim().startsWith('alias/')
    ? aliasName.trim()
    : `alias/${aliasName.trim()}`;
  await client.send(
    new CreateAliasCommand({
      AliasName: name,
      TargetKeyId: targetKeyId,
    }),
  );
}

export async function encryptPlaintext(keyId: string, plaintext: string): Promise<string> {
  const out = await client.send(
    new EncryptCommand({
      KeyId: keyId,
      Plaintext: new TextEncoder().encode(plaintext),
    }),
  );
  if (!out.CiphertextBlob) {
    throw new Error('Encrypt returned no CiphertextBlob');
  }
  return bytesToBase64(new Uint8Array(out.CiphertextBlob));
}

export async function getKeyRotationEnabled(keyId: string): Promise<boolean> {
  const out = await client.send(new GetKeyRotationStatusCommand({ KeyId: keyId }));
  return out.KeyRotationEnabled === true;
}

export async function enableKeyRotation(keyId: string): Promise<void> {
  await client.send(new EnableKeyRotationCommand({ KeyId: keyId }));
}

export async function disableKeyRotation(keyId: string): Promise<void> {
  await client.send(new DisableKeyRotationCommand({ KeyId: keyId }));
}

export async function deleteAlias(aliasName: string): Promise<void> {
  const name = aliasName.trim().startsWith('alias/') ? aliasName.trim() : `alias/${aliasName.trim()}`;
  await client.send(new DeleteAliasCommand({ AliasName: name }));
}

export async function scheduleKeyDeletion(keyId: string, pendingWindowInDays = 7): Promise<void> {
  const days = Math.min(30, Math.max(7, Math.floor(pendingWindowInDays)));
  await client.send(
    new ScheduleKeyDeletionCommand({
      KeyId: keyId,
      PendingWindowInDays: days,
    }),
  );
}

export async function decryptCiphertext(ciphertextB64: string): Promise<string> {
  const out = await client.send(
    new DecryptCommand({
      CiphertextBlob: base64ToBytes(ciphertextB64),
    }),
  );
  if (!out.Plaintext) {
    throw new Error('Decrypt returned no Plaintext');
  }
  return new TextDecoder().decode(out.Plaintext);
}
