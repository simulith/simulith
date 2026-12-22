import {
  ChangeResourceRecordSetsCommand,
  CreateHostedZoneCommand,
  ListHostedZonesCommand,
  ListResourceRecordSetsCommand,
  Route53Client,
  type RRType,
} from '@aws-sdk/client-route-53';
import { awsCredentials, awsRegion, runtimeEndpoint } from '../config';

const client = new Route53Client({
  region: awsRegion,
  endpoint: runtimeEndpoint(),
  credentials: awsCredentials,
});

export type HostedZoneSummary = {
  id: string;
  zoneId: string;
  name: string;
  callerReference?: string;
  recordSetCount?: number;
  comment?: string;
  privateZone?: boolean;
};

export type Route53RecordType = 'A' | 'CNAME';

export type ResourceRecordSetSummary = {
  name: string;
  type: string;
  ttl: number;
  values: string[];
  /** NS/SOA are zone defaults — hide delete in UI */
  deletable: boolean;
};

function zoneIdFromHostedZoneId(id?: string): string {
  if (!id) return '';
  return id.replace(/^\/hostedzone\//, '');
}

export async function listHostedZones(): Promise<HostedZoneSummary[]> {
  const out = await client.send(new ListHostedZonesCommand({}));
  return (out.HostedZones ?? [])
    .map((zone) => ({
      id: zone.Id ?? '',
      zoneId: zoneIdFromHostedZoneId(zone.Id),
      name: zone.Name ?? '',
      callerReference: zone.CallerReference,
      recordSetCount: zone.ResourceRecordSetCount,
      comment: zone.Config?.Comment,
      privateZone: zone.Config?.PrivateZone,
    }))
    .filter((zone) => zone.id !== '' && zone.name !== '')
    .sort((a, b) => a.name.localeCompare(b.name));
}

export async function createHostedZone(
  name: string,
  comment?: string,
): Promise<HostedZoneSummary> {
  const trimmedName = name.trim();
  if (!trimmedName) {
    throw new Error('Zone name is required');
  }
  const out = await client.send(
    new CreateHostedZoneCommand({
      Name: trimmedName,
      CallerReference: `console-${Date.now()}`,
      HostedZoneConfig: comment?.trim()
        ? { Comment: comment.trim(), PrivateZone: false }
        : { PrivateZone: false },
    }),
  );
  const zone = out.HostedZone;
  if (!zone?.Id || !zone.Name) {
    throw new Error('CreateHostedZone response missing Id/Name');
  }
  return {
    id: zone.Id,
    zoneId: zoneIdFromHostedZoneId(zone.Id),
    name: zone.Name,
    callerReference: zone.CallerReference,
    recordSetCount: zone.ResourceRecordSetCount,
    comment: zone.Config?.Comment,
    privateZone: zone.Config?.PrivateZone,
  };
}

function hostedZoneIdParam(hostedZoneId: string): string {
  return zoneIdFromHostedZoneId(hostedZoneId.trim()) || hostedZoneId.trim();
}

export async function listResourceRecordSets(
  hostedZoneId: string,
): Promise<ResourceRecordSetSummary[]> {
  const zoneId = hostedZoneIdParam(hostedZoneId);
  if (!zoneId) {
    throw new Error('Hosted zone ID is required');
  }
  const out = await client.send(
    new ListResourceRecordSetsCommand({
      HostedZoneId: zoneId,
    }),
  );
  return (out.ResourceRecordSets ?? [])
    .map((record) => {
      const type = record.Type ?? '';
      const values = (record.ResourceRecords ?? [])
        .map((rr) => rr.Value ?? '')
        .filter(Boolean);
      return {
        name: record.Name ?? '',
        type,
        ttl: record.TTL ?? 300,
        values,
        deletable: type !== 'NS' && type !== 'SOA',
      };
    })
    .filter((record) => record.name !== '' && record.type !== '')
    .sort((a, b) => a.name.localeCompare(b.name) || a.type.localeCompare(b.type));
}

async function changeResourceRecordSet(
  hostedZoneId: string,
  action: 'UPSERT' | 'DELETE',
  recordName: string,
  type: Route53RecordType | string,
  values: string[],
  ttl: number,
): Promise<void> {
  const zoneId = hostedZoneIdParam(hostedZoneId);
  const name = recordName.trim();
  const trimmedValues = values.map((v) => v.trim()).filter(Boolean);
  if (!zoneId) {
    throw new Error('Hosted zone ID is required');
  }
  if (!name) {
    throw new Error('Record name is required');
  }
  if (trimmedValues.length === 0) {
    throw new Error('At least one record value is required');
  }
  if (!Number.isFinite(ttl) || ttl <= 0) {
    throw new Error('TTL must be a positive number');
  }
  await client.send(
    new ChangeResourceRecordSetsCommand({
      HostedZoneId: zoneId,
      ChangeBatch: {
        Changes: [
          {
            Action: action,
            ResourceRecordSet: {
              Name: name,
              Type: type as RRType,
              TTL: ttl,
              ResourceRecords: trimmedValues.map((Value) => ({ Value })),
            },
          },
        ],
      },
    }),
  );
}

export async function upsertResourceRecord(
  hostedZoneId: string,
  recordName: string,
  type: Route53RecordType,
  value: string,
  ttl = 300,
): Promise<void> {
  const trimmed = value.trim();
  if (!trimmed) {
    throw new Error(`${type} record value is required`);
  }
  await changeResourceRecordSet(hostedZoneId, 'UPSERT', recordName, type, [trimmed], ttl);
}

export async function changeARecord(
  hostedZoneId: string,
  recordName: string,
  value: string,
  ttl = 300,
): Promise<void> {
  await upsertResourceRecord(hostedZoneId, recordName, 'A', value, ttl);
}

export async function changeCnameRecord(
  hostedZoneId: string,
  recordName: string,
  target: string,
  ttl = 300,
): Promise<void> {
  await upsertResourceRecord(hostedZoneId, recordName, 'CNAME', target, ttl);
}

export async function deleteResourceRecordSet(
  hostedZoneId: string,
  record: Pick<ResourceRecordSetSummary, 'name' | 'type' | 'ttl' | 'values'>,
): Promise<void> {
  await changeResourceRecordSet(
    hostedZoneId,
    'DELETE',
    record.name,
    record.type,
    record.values,
    record.ttl,
  );
}
