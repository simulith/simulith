import { Sha256 } from '@aws-crypto/sha256-js';
import { HttpRequest } from '@smithy/protocol-http';
import { SignatureV4 } from '@smithy/signature-v4';
import {
  AttachRolePolicyCommand,
  CreatePolicyCommand,
  CreateRoleCommand,
  DeletePolicyCommand,
  DeleteRoleCommand,
  DetachRolePolicyCommand,
  GetPolicyCommand,
  GetRoleCommand,
  IAMClient,
  ListAttachedRolePoliciesCommand,
  ListRolesCommand,
  UpdateRoleCommand,
} from '@aws-sdk/client-iam';
import { awsCredentials, awsRegion, runtimeEndpoint } from '../config';

const client = new IAMClient({
  region: awsRegion,
  endpoint: runtimeEndpoint(),
  credentials: awsCredentials,
});

export const RDS_PROXY_ASSUME_ROLE_DOC = JSON.stringify(
  {
    Version: '2012-10-17',
    Statement: [
      {
        Effect: 'Allow',
        Principal: { Service: 'rds.amazonaws.com' },
        Action: 'sts:AssumeRole',
      },
    ],
  },
  null,
  2,
);

export const RDS_PROXY_POLICY_DOC = JSON.stringify(
  {
    Version: '2012-10-17',
    Statement: [
      {
        Effect: 'Allow',
        Action: ['secretsmanager:GetSecretValue', 'kms:Decrypt'],
        Resource: ['*'],
      },
    ],
  },
  null,
  2,
);

export type RoleSummary = {
  name: string;
  arn: string;
  roleId?: string;
  path?: string;
  description?: string;
  createDate?: string;
  assumeRolePolicyDocument?: string;
};

export type AttachedPolicySummary = {
  policyName: string;
  policyArn: string;
};

export type PolicyDetail = {
  policyName: string;
  policyArn: string;
  defaultVersionId?: string;
  document?: string;
};

function decodePolicyDocument(raw?: string): string | undefined {
  if (!raw) return undefined;
  try {
    return decodeURIComponent(raw);
  } catch {
    return raw;
  }
}

function prettyJson(raw?: string): string | undefined {
  if (!raw) return undefined;
  try {
    return JSON.stringify(JSON.parse(raw), null, 2);
  } catch {
    return raw;
  }
}

async function iamQueryXml(action: string, params: Record<string, string>): Promise<string> {
  const endpoint = runtimeEndpoint();
  const url = new URL(endpoint);
  const body = new URLSearchParams({
    Action: action,
    Version: '2010-05-08',
    ...params,
  }).toString();
  const port = url.port ? Number(url.port) : url.protocol === 'https:' ? 443 : 80;
  const request = new HttpRequest({
    method: 'POST',
    hostname: url.hostname,
    port,
    path: url.pathname || '/',
    headers: {
      'Content-Type': 'application/x-www-form-urlencoded; charset=utf-8',
      host: url.host,
    },
    body,
  });
  const signer = new SignatureV4({
    credentials: awsCredentials,
    region: awsRegion,
    service: 'iam',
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
    throw new Error(`${action} failed (${res.status}): ${text}`);
  }
  return text;
}

function xmlText(xml: string, tag: string): string | undefined {
  const re = new RegExp(`<${tag}>([\\s\\S]*?)</${tag}>`, 'i');
  const match = xml.match(re);
  if (!match?.[1]) return undefined;
  const raw = match[1]
    .replace(/&lt;/g, '<')
    .replace(/&gt;/g, '>')
    .replace(/&quot;/g, '"')
    .replace(/&apos;/g, "'")
    .replace(/&amp;/g, '&');
  return raw.trim();
}

export async function listRoles(): Promise<RoleSummary[]> {
  const out = await client.send(new ListRolesCommand({ MaxItems: 1000 }));
  return (out.Roles ?? [])
    .map((role) => ({
      name: role.RoleName ?? '',
      arn: role.Arn ?? '',
      roleId: role.RoleId,
      path: role.Path,
      description: role.Description,
      createDate: role.CreateDate?.toISOString(),
      assumeRolePolicyDocument: prettyJson(decodePolicyDocument(role.AssumeRolePolicyDocument)),
    }))
    .filter((r) => r.name !== '' && r.arn !== '')
    .sort((a, b) => a.name.localeCompare(b.name));
}

export async function getRole(roleName: string): Promise<RoleSummary> {
  const out = await client.send(new GetRoleCommand({ RoleName: roleName }));
  const role = out.Role;
  if (!role?.RoleName || !role.Arn) {
    throw new Error('GetRole response missing RoleName/Arn');
  }
  return {
    name: role.RoleName,
    arn: role.Arn,
    roleId: role.RoleId,
    path: role.Path,
    description: role.Description,
    createDate: role.CreateDate?.toISOString(),
    assumeRolePolicyDocument: prettyJson(decodePolicyDocument(role.AssumeRolePolicyDocument)),
  };
}

export async function listAttachedRolePolicies(roleName: string): Promise<AttachedPolicySummary[]> {
  const out = await client.send(new ListAttachedRolePoliciesCommand({ RoleName: roleName }));
  return (out.AttachedPolicies ?? [])
    .map((p) => ({
      policyName: p.PolicyName ?? '',
      policyArn: p.PolicyArn ?? '',
    }))
    .filter((p) => p.policyName !== '' && p.policyArn !== '')
    .sort((a, b) => a.policyName.localeCompare(b.policyName));
}

export async function getPolicyDetail(policyArn: string): Promise<PolicyDetail> {
  const out = await client.send(new GetPolicyCommand({ PolicyArn: policyArn }));
  const policy = out.Policy;
  if (!policy?.PolicyName || !policy.Arn) {
    throw new Error('GetPolicy response missing PolicyName/Arn');
  }
  let document: string | undefined;
  try {
    const xml = await iamQueryXml('GetPolicy', { PolicyArn: policyArn });
    document = prettyJson(xmlText(xml, 'Document'));
  } catch {
    document = undefined;
  }
  return {
    policyName: policy.PolicyName,
    policyArn: policy.Arn,
    defaultVersionId: policy.DefaultVersionId,
    document,
  };
}

export async function createRole(
  roleName: string,
  assumeRolePolicyDocument: string,
  description?: string,
): Promise<RoleSummary> {
  const out = await client.send(
    new CreateRoleCommand({
      RoleName: roleName,
      AssumeRolePolicyDocument: assumeRolePolicyDocument,
      Description: description?.trim() || undefined,
    }),
  );
  const role = out.Role;
  if (!role?.RoleName || !role.Arn) {
    throw new Error('CreateRole response missing RoleName/Arn');
  }
  return {
    name: role.RoleName,
    arn: role.Arn,
    roleId: role.RoleId,
    path: role.Path,
    description: role.Description,
    assumeRolePolicyDocument: prettyJson(decodePolicyDocument(role.AssumeRolePolicyDocument)),
  };
}

export async function createPolicy(
  policyName: string,
  policyDocument: string,
  description?: string,
): Promise<PolicyDetail> {
  const out = await client.send(
    new CreatePolicyCommand({
      PolicyName: policyName,
      PolicyDocument: policyDocument,
      Description: description?.trim() || undefined,
    }),
  );
  const policy = out.Policy;
  if (!policy?.PolicyName || !policy.Arn) {
    throw new Error('CreatePolicy response missing PolicyName/Arn');
  }
  return getPolicyDetail(policy.Arn);
}

export async function attachRolePolicy(roleName: string, policyArn: string): Promise<void> {
  await client.send(
    new AttachRolePolicyCommand({
      RoleName: roleName,
      PolicyArn: policyArn,
    }),
  );
}

export async function detachRolePolicy(roleName: string, policyArn: string): Promise<void> {
  await client.send(
    new DetachRolePolicyCommand({
      RoleName: roleName,
      PolicyArn: policyArn,
    }),
  );
}

export async function deleteRole(roleName: string): Promise<void> {
  await client.send(new DeleteRoleCommand({ RoleName: roleName }));
}

export async function updateRoleTrustPolicy(roleName: string, assumeRolePolicyDocument: string): Promise<void> {
  await client.send(
    new UpdateRoleCommand({
      RoleName: roleName,
      AssumeRolePolicyDocument: assumeRolePolicyDocument,
    } as unknown as { RoleName: string; Description?: string }),
  );
}

export async function deletePolicy(policyArn: string): Promise<void> {
  await client.send(new DeletePolicyCommand({ PolicyArn: policyArn }));
}

export function trustedServiceFromAssumeDoc(doc?: string): string | undefined {
  if (!doc) return undefined;
  try {
    const parsed = JSON.parse(doc) as {
      Statement?: { Principal?: { Service?: string | string[] } }[];
    };
    const svc = parsed.Statement?.[0]?.Principal?.Service;
    if (typeof svc === 'string') return svc;
    if (Array.isArray(svc)) return svc[0];
  } catch {
    return undefined;
  }
  return undefined;
}

export async function createRdsProxyRoleBundle(
  roleName: string,
  policyName: string,
): Promise<{ role: RoleSummary; policy: PolicyDetail }> {
  const role = await createRole(roleName, RDS_PROXY_ASSUME_ROLE_DOC, 'RDS Proxy role (Console)');
  const policy = await createPolicy(policyName, RDS_PROXY_POLICY_DOC, 'RDS Proxy Secrets/KMS policy');
  await attachRolePolicy(roleName, policy.policyArn);
  return { role, policy };
}

export async function deleteRoleBundle(roleName: string, policyArn: string): Promise<void> {
  await client.send(
    new DetachRolePolicyCommand({
      RoleName: roleName,
      PolicyArn: policyArn,
    }),
  );
  await client.send(new DeletePolicyCommand({ PolicyArn: policyArn }));
  await client.send(new DeleteRoleCommand({ RoleName: roleName }));
}
