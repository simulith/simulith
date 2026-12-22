import {
  AttachVolumeCommand,
  CreateVolumeCommand,
  DeleteVolumeCommand,
  DetachVolumeCommand,
  DescribeInstancesCommand,
  DescribeVolumesCommand,
  EC2Client,
  RunInstancesCommand,
  TerminateInstancesCommand,
  type _InstanceType,
  type Instance,
  type Volume,
  type VolumeType,
} from '@aws-sdk/client-ec2';
import { awsCredentials, awsRegion, runtimeEndpoint } from '../config';

const client = new EC2Client({
  region: awsRegion,
  endpoint: runtimeEndpoint(),
  credentials: awsCredentials,
});

export type InstanceSummary = {
  id: string;
  name?: string;
  state?: string;
  instanceType?: string;
  imageId?: string;
  privateIp?: string;
  publicIp?: string;
  sshPort?: string;
  subnetId?: string;
  vpcId?: string;
  az?: string;
  keyName?: string;
};

export type VolumeSummary = {
  id: string;
  sizeGiB?: number;
  state?: string;
  volumeType?: string;
  az?: string;
  attachedInstanceId?: string;
  device?: string;
};

function tagName(tags: Instance['Tags'] | Volume['Tags']): string | undefined {
  return tags?.find((t) => t.Key === 'Name')?.Value;
}

function mapInstance(inst: Instance): InstanceSummary | null {
  const id = inst.InstanceId;
  if (!id) return null;
  return {
    id,
    name: tagName(inst.Tags),
    state: inst.State?.Name,
    instanceType: inst.InstanceType,
    imageId: inst.ImageId,
    privateIp: inst.PrivateIpAddress,
    publicIp: inst.PublicIpAddress,
    sshPort: inst.Tags?.find((t) => t.Key === 'simulith:ssh-port')?.Value,
    subnetId: inst.SubnetId,
    vpcId: inst.VpcId,
    az: inst.Placement?.AvailabilityZone,
    keyName: inst.KeyName,
  };
}

function mapVolume(vol: Volume): VolumeSummary | null {
  const id = vol.VolumeId;
  if (!id) return null;
  const att = vol.Attachments?.[0];
  return {
    id,
    sizeGiB: vol.Size,
    state: vol.State,
    volumeType: vol.VolumeType,
    az: vol.AvailabilityZone,
    attachedInstanceId: att?.InstanceId,
    device: att?.Device,
  };
}

export async function listInstances(): Promise<InstanceSummary[]> {
  const out = await client.send(new DescribeInstancesCommand({}));
  const items: InstanceSummary[] = [];
  for (const res of out.Reservations ?? []) {
    for (const inst of res.Instances ?? []) {
      const row = mapInstance(inst);
      if (row) items.push(row);
    }
  }
  return items.sort((a, b) => a.id.localeCompare(b.id));
}

export async function runInstances(input: {
  imageId: string;
  instanceType: string;
  count: number;
  subnetId?: string;
  securityGroupId?: string;
  keyName?: string;
  nameTag?: string;
}): Promise<string[]> {
  const count = Math.min(5, Math.max(1, input.count));
  const cmd = new RunInstancesCommand({
    ImageId: input.imageId,
    InstanceType: input.instanceType as _InstanceType,
    MinCount: count,
    MaxCount: count,
    SubnetId: input.subnetId || undefined,
    SecurityGroupIds: input.securityGroupId ? [input.securityGroupId] : undefined,
    KeyName: input.keyName || undefined,
    TagSpecifications:
      input.nameTag?.trim()
        ? [
            {
              ResourceType: 'instance',
              Tags: [{ Key: 'Name', Value: input.nameTag.trim() }],
            },
          ]
        : undefined,
  });
  const out = await client.send(cmd);
  return (out.Instances ?? [])
    .map((i) => i.InstanceId)
    .filter((id): id is string => Boolean(id));
}

export async function terminateInstances(instanceIds: string[]): Promise<void> {
  if (!instanceIds.length) return;
  await client.send(new TerminateInstancesCommand({ InstanceIds: instanceIds }));
}

export async function listVolumes(): Promise<VolumeSummary[]> {
  const out = await client.send(new DescribeVolumesCommand({}));
  return (out.Volumes ?? [])
    .map(mapVolume)
    .filter((v): v is VolumeSummary => v !== null)
    .sort((a, b) => a.id.localeCompare(b.id));
}

export async function createVolume(input: {
  sizeGiB: number;
  availabilityZone: string;
  volumeType?: string;
}): Promise<string> {
  const out = await client.send(
    new CreateVolumeCommand({
      Size: input.sizeGiB,
      AvailabilityZone: input.availabilityZone,
      VolumeType: (input.volumeType ?? 'gp3') as VolumeType,
    }),
  );
  const id = out.VolumeId;
  if (!id) throw new Error('CreateVolume did not return a volume id');
  return id;
}

export async function deleteVolume(volumeId: string): Promise<void> {
  await client.send(new DeleteVolumeCommand({ VolumeId: volumeId }));
}

export async function attachVolume(input: {
  volumeId: string;
  instanceId: string;
  device?: string;
}): Promise<void> {
  await client.send(
    new AttachVolumeCommand({
      VolumeId: input.volumeId,
      InstanceId: input.instanceId,
      Device: input.device?.trim() || '/dev/sdf',
    }),
  );
}

export async function detachVolume(input: {
  volumeId: string;
  instanceId: string;
}): Promise<void> {
  await client.send(
    new DetachVolumeCommand({
      VolumeId: input.volumeId,
      InstanceId: input.instanceId,
    }),
  );
}
