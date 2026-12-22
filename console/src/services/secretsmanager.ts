import {
  CreateSecretCommand,
  DeleteSecretCommand,
  DescribeSecretCommand,
  GetSecretValueCommand,
  ListSecretsCommand,
  PutSecretValueCommand,
  SecretsManagerClient,
} from '@aws-sdk/client-secrets-manager';
import { awsCredentials, awsRegion, runtimeEndpoint } from '../config';

const client = new SecretsManagerClient({
  region: awsRegion,
  endpoint: runtimeEndpoint(),
  credentials: awsCredentials,
});

export type SecretSummary = {
  name: string;
  arn: string;
  description?: string;
  lastChangedDate?: Date;
};

export type SecretDetail = SecretSummary & {
  kmsKeyId?: string;
  createdDate?: Date;
  versionId?: string;
};

export type SecretValue = {
  name: string;
  arn: string;
  secretString: string;
  versionId?: string;
};

export async function listSecrets(): Promise<SecretSummary[]> {
  const out = await client.send(new ListSecretsCommand({}));
  return (out.SecretList ?? [])
    .map((sec) => ({
      name: sec.Name ?? '',
      arn: sec.ARN ?? '',
      description: sec.Description,
      lastChangedDate: sec.LastChangedDate,
    }))
    .filter((sec) => sec.name !== '')
    .sort((a, b) => a.name.localeCompare(b.name));
}

export async function getSecretValue(secretId: string): Promise<SecretValue> {
  const out = await client.send(new GetSecretValueCommand({ SecretId: secretId }));
  if (!out.Name || !out.ARN) {
    throw new Error('Secret value response missing name/ARN');
  }
  return {
    name: out.Name,
    arn: out.ARN,
    secretString: out.SecretString ?? '',
    versionId: out.VersionId,
  };
}

export async function describeSecret(secretId: string): Promise<SecretDetail> {
  const out = await client.send(new DescribeSecretCommand({ SecretId: secretId }));
  if (!out.Name || !out.ARN) {
    throw new Error('DescribeSecret response missing name/ARN');
  }
  let versionId: string | undefined;
  const stages = out.VersionIdsToStages;
  if (stages) {
    for (const [vid] of Object.entries(stages)) {
      versionId = vid;
      break;
    }
  }
  return {
    name: out.Name,
    arn: out.ARN,
    description: out.Description,
    kmsKeyId: out.KmsKeyId,
    createdDate: out.CreatedDate,
    lastChangedDate: out.LastChangedDate,
    versionId,
  };
}

export async function createSecret(
  name: string,
  secretString: string,
  description?: string,
  kmsKeyId?: string,
): Promise<void> {
  await client.send(
    new CreateSecretCommand({
      Name: name.trim(),
      SecretString: secretString,
      Description: description?.trim() || undefined,
      KmsKeyId: kmsKeyId?.trim() || undefined,
    }),
  );
}

export async function putSecretValue(secretId: string, secretString: string): Promise<string> {
  const out = await client.send(
    new PutSecretValueCommand({
      SecretId: secretId,
      SecretString: secretString,
    }),
  );
  return out.VersionId ?? '';
}

export async function deleteSecret(secretId: string): Promise<void> {
  await client.send(
    new DeleteSecretCommand({
      SecretId: secretId,
      ForceDeleteWithoutRecovery: true,
    }),
  );
}
