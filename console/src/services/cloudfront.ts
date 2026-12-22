import {
  CloudFrontClient,
  CreateDistributionCommand,
  CreateOriginAccessControlCommand,
  DeleteDistributionCommand,
  GetDistributionCommand,
  GetOriginAccessControlCommand,
  ListDistributionsCommand,
  type OriginAccessControlOriginTypes,
  type OriginAccessControlSigningBehaviors,
  type OriginAccessControlSigningProtocols,
} from '@aws-sdk/client-cloudfront';
import { awsCredentials, awsRegion, runtimeEndpoint } from '../config';

const client = new CloudFrontClient({
  region: awsRegion,
  endpoint: runtimeEndpoint(),
  credentials: awsCredentials,
});

export type DistributionSummary = {
  id: string;
  arn?: string;
  domainName?: string;
  status?: string;
  comment?: string;
  enabled?: boolean;
};

export type OriginSummary = {
  id?: string;
  domainName?: string;
  originAccessControlId?: string;
};

export type DistributionDetail = DistributionSummary & {
  etag?: string;
  lastModifiedTime?: Date;
  defaultRootObject?: string;
  origins: OriginSummary[];
  targetOriginId?: string;
};

export type OriginAccessControlSummary = {
  id: string;
  name?: string;
  description?: string;
  originType?: string;
  signingBehavior?: string;
  signingProtocol?: string;
};

export async function listDistributions(): Promise<DistributionSummary[]> {
  const out = await client.send(new ListDistributionsCommand({}));
  return (out.DistributionList?.Items ?? [])
    .map((item) => ({
      id: item.Id ?? '',
      arn: item.ARN,
      domainName: item.DomainName,
      status: item.Status,
      comment: item.Comment,
      enabled: item.Enabled,
    }))
    .filter((item) => item.id !== '')
    .sort((a, b) => (a.domainName ?? a.id).localeCompare(b.domainName ?? b.id));
}

export async function getDistribution(id: string): Promise<DistributionDetail> {
  const trimmedId = id.trim();
  if (!trimmedId) {
    throw new Error('Distribution id is required');
  }
  const out = await client.send(new GetDistributionCommand({ Id: trimmedId }));
  const dist = out.Distribution;
  const cfg = dist?.DistributionConfig;
  if (!dist?.Id) {
    throw new Error('GetDistribution response missing Id');
  }
  const origins: OriginSummary[] = (cfg?.Origins?.Items ?? []).map((origin) => ({
    id: origin.Id,
    domainName: origin.DomainName,
    originAccessControlId: origin.OriginAccessControlId,
  }));
  return {
    id: dist.Id,
    arn: dist.ARN,
    domainName: dist.DomainName,
    status: dist.Status,
    comment: cfg?.Comment,
    enabled: cfg?.Enabled,
    etag: out.ETag,
    lastModifiedTime: dist.LastModifiedTime,
    defaultRootObject: cfg?.DefaultRootObject,
    origins,
    targetOriginId: cfg?.DefaultCacheBehavior?.TargetOriginId,
  };
}

export async function getOriginAccessControl(id: string): Promise<OriginAccessControlSummary> {
  const trimmedId = id.trim();
  if (!trimmedId) {
    throw new Error('Origin Access Control id is required');
  }
  const out = await client.send(new GetOriginAccessControlCommand({ Id: trimmedId }));
  const oac = out.OriginAccessControl;
  const cfg = oac?.OriginAccessControlConfig;
  if (!oac?.Id) {
    throw new Error('GetOriginAccessControl response missing Id');
  }
  return {
    id: oac.Id,
    name: cfg?.Name,
    description: cfg?.Description,
    originType: cfg?.OriginAccessControlOriginType,
    signingBehavior: cfg?.SigningBehavior,
    signingProtocol: cfg?.SigningProtocol,
  };
}

export async function createOriginAccessControl(
  name: string,
  description?: string,
): Promise<OriginAccessControlSummary> {
  const trimmedName = name.trim();
  if (!trimmedName) {
    throw new Error('OAC name is required');
  }
  const out = await client.send(
    new CreateOriginAccessControlCommand({
      OriginAccessControlConfig: {
        Name: trimmedName,
        Description: description?.trim() || `Console OAC ${trimmedName}`,
        OriginAccessControlOriginType: 's3' as OriginAccessControlOriginTypes,
        SigningBehavior: 'always' as OriginAccessControlSigningBehaviors,
        SigningProtocol: 'sigv4' as OriginAccessControlSigningProtocols,
      },
    }),
  );
  const oac = out.OriginAccessControl;
  const cfg = oac?.OriginAccessControlConfig;
  if (!oac?.Id) {
    throw new Error('CreateOriginAccessControl response missing Id');
  }
  return {
    id: oac.Id,
    name: cfg?.Name,
    description: cfg?.Description,
    originType: cfg?.OriginAccessControlOriginType,
    signingBehavior: cfg?.SigningBehavior,
    signingProtocol: cfg?.SigningProtocol,
  };
}

export async function createDistribution(input: {
  oacId: string;
  originDomain: string;
  originId?: string;
  comment?: string;
}): Promise<DistributionDetail> {
  const oacId = input.oacId.trim();
  const originDomain = input.originDomain.trim();
  const originId = (input.originId?.trim() || 's3-origin').trim();
  if (!oacId) {
    throw new Error('Origin Access Control id is required');
  }
  if (!originDomain) {
    throw new Error('Origin domain name is required');
  }
  const out = await client.send(
    new CreateDistributionCommand({
      DistributionConfig: {
        CallerReference: `console-${Date.now()}`,
        Comment: input.comment?.trim() || 'Console demo distribution',
        Enabled: true,
        DefaultRootObject: 'index.html',
        Origins: {
          Quantity: 1,
          Items: [
            {
              Id: originId,
              DomainName: originDomain,
              OriginAccessControlId: oacId,
            },
          ],
        },
        DefaultCacheBehavior: {
          TargetOriginId: originId,
          ViewerProtocolPolicy: 'redirect-to-https',
          AllowedMethods: {
            Quantity: 3,
            Items: ['GET', 'HEAD', 'OPTIONS'],
            CachedMethods: {
              Quantity: 2,
              Items: ['GET', 'HEAD'],
            },
          },
          Compress: true,
          ForwardedValues: {
            QueryString: false,
            Cookies: { Forward: 'none' },
          },
        },
        ViewerCertificate: {
          CloudFrontDefaultCertificate: true,
        },
      },
    }),
  );
  const dist = out.Distribution;
  if (!dist?.Id) {
    throw new Error('CreateDistribution response missing Id');
  }
  return getDistribution(dist.Id);
}

export async function deleteDistribution(id: string, ifMatch: string): Promise<void> {
  const trimmedId = id.trim();
  const etag = ifMatch.trim();
  if (!trimmedId) {
    throw new Error('Distribution id is required');
  }
  if (!etag) {
    throw new Error('ETag is required — load distribution detail before delete');
  }
  await client.send(
    new DeleteDistributionCommand({
      Id: trimmedId,
      IfMatch: etag,
    }),
  );
}
