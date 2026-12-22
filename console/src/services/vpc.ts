import {
  AuthorizeSecurityGroupEgressCommand,
  AuthorizeSecurityGroupIngressCommand,
  CreateSecurityGroupCommand,
  CreateSubnetCommand,
  CreateVpcCommand,
  DeleteSecurityGroupCommand,
  DeleteSubnetCommand,
  DeleteVpcCommand,
  DescribeSecurityGroupsCommand,
  DescribeSubnetsCommand,
  DescribeVpcsCommand,
  EC2Client,
  type IpPermission,
  type SecurityGroup,
  type Subnet,
  type Vpc,
} from '@aws-sdk/client-ec2';
import { awsCredentials, awsRegion, runtimeEndpoint } from '../config';

const client = new EC2Client({
  region: awsRegion,
  endpoint: runtimeEndpoint(),
  credentials: awsCredentials,
});

export type VpcSummary = {
  id: string;
  cidr?: string;
  state?: string;
  isDefault?: boolean;
  name?: string;
};

export type SubnetSummary = {
  id: string;
  cidr?: string;
  az?: string;
  state?: string;
  name?: string;
};

export type SecurityGroupSummary = {
  id: string;
  name?: string;
  description?: string;
  ingress: IpPermission[];
  egress: IpPermission[];
};

function tagName(tags: Vpc['Tags'] | Subnet['Tags'] | SecurityGroup['Tags']): string | undefined {
  return tags?.find((t) => t.Key === 'Name')?.Value;
}

export async function listVpcs(): Promise<VpcSummary[]> {
  const out = await client.send(new DescribeVpcsCommand({}));
  return (out.Vpcs ?? [])
    .map((vpc) => ({
      id: vpc.VpcId ?? '',
      cidr: vpc.CidrBlock,
      state: vpc.State,
      isDefault: vpc.IsDefault,
      name: tagName(vpc.Tags),
    }))
    .filter((vpc) => vpc.id !== '')
    .sort((a, b) => a.id.localeCompare(b.id));
}

export async function listSubnets(vpcId: string): Promise<SubnetSummary[]> {
  const out = await client.send(
    new DescribeSubnetsCommand({
      Filters: [{ Name: 'vpc-id', Values: [vpcId] }],
    }),
  );
  return (out.Subnets ?? [])
    .map((subnet) => ({
      id: subnet.SubnetId ?? '',
      cidr: subnet.CidrBlock,
      az: subnet.AvailabilityZone,
      state: subnet.State,
      name: tagName(subnet.Tags),
    }))
    .filter((subnet) => subnet.id !== '')
    .sort((a, b) => a.id.localeCompare(b.id));
}

export async function listSecurityGroups(vpcId: string): Promise<SecurityGroupSummary[]> {
  const out = await client.send(
    new DescribeSecurityGroupsCommand({
      Filters: [{ Name: 'vpc-id', Values: [vpcId] }],
    }),
  );
  return (out.SecurityGroups ?? [])
    .map((sg) => ({
      id: sg.GroupId ?? '',
      name: sg.GroupName,
      description: sg.Description,
      ingress: sg.IpPermissions ?? [],
      egress: sg.IpPermissionsEgress ?? [],
    }))
    .filter((sg) => sg.id !== '')
    .sort((a, b) => (a.name ?? a.id).localeCompare(b.name ?? b.id));
}

export function isValidIpv4Cidr(cidr: string): boolean {
  const m = /^(\d{1,3}\.){3}\d{1,3}\/(\d{1,2})$/.exec(cidr.trim());
  if (!m) return false;
  const prefix = Number(m[2]);
  return prefix >= 16 && prefix <= 28;
}

function parseRuleText(text: string): IpPermission | null {
  const trimmed = text.trim();
  if (!trimmed) return null;
  const lower = trimmed.toLowerCase();
  if (lower.includes('all traffic')) {
    return {
      IpProtocol: '-1',
      IpRanges: [{ CidrIp: lower.includes('0.0.0.0/0') ? '0.0.0.0/0' : '0.0.0.0/0' }],
    };
  }
  const cidrMatch = trimmed.match(/(\d{1,3}(?:\.\d{1,3}){3}\/\d{1,2})/);
  const cidr = cidrMatch?.[1] ?? '0.0.0.0/0';
  let proto = 'tcp';
  if (/\budp\b/i.test(trimmed)) proto = 'udp';
  const portMatch = trimmed.match(/(?:TCP|UDP)\s+(\d+)/i);
  const port = portMatch ? Number(portMatch[1]) : 443;
  return {
    IpProtocol: proto,
    FromPort: port,
    ToPort: port,
    IpRanges: [{ CidrIp: cidr }],
  };
}

export async function createVpc(cidrBlock: string, name?: string): Promise<string> {
  const out = await client.send(
    new CreateVpcCommand({
      CidrBlock: cidrBlock.trim(),
      TagSpecifications: name?.trim()
        ? [{ ResourceType: 'vpc', Tags: [{ Key: 'Name', Value: name.trim() }] }]
        : undefined,
    }),
  );
  const id = out.Vpc?.VpcId;
  if (!id) throw new Error('CreateVpc returned no VPC ID');
  return id;
}

export async function deleteVpc(vpcId: string): Promise<void> {
  await client.send(new DeleteVpcCommand({ VpcId: vpcId }));
}

export async function createSubnet(
  vpcId: string,
  cidrBlock: string,
  availabilityZone: string,
  name?: string,
): Promise<string> {
  const out = await client.send(
    new CreateSubnetCommand({
      VpcId: vpcId,
      CidrBlock: cidrBlock.trim(),
      AvailabilityZone: availabilityZone,
      TagSpecifications: name?.trim()
        ? [{ ResourceType: 'subnet', Tags: [{ Key: 'Name', Value: name.trim() }] }]
        : undefined,
    }),
  );
  const id = out.Subnet?.SubnetId;
  if (!id) throw new Error('CreateSubnet returned no subnet ID');
  return id;
}

export async function deleteSubnet(subnetId: string): Promise<void> {
  await client.send(new DeleteSubnetCommand({ SubnetId: subnetId }));
}

export async function createSecurityGroup(
  vpcId: string,
  groupName: string,
  ingressText: string,
  egressText: string,
): Promise<string> {
  const out = await client.send(
    new CreateSecurityGroupCommand({
      GroupName: groupName.trim(),
      Description: `Simulith console: ${groupName.trim()}`,
      VpcId: vpcId,
    }),
  );
  const groupId = out.GroupId;
  if (!groupId) throw new Error('CreateSecurityGroup returned no group ID');
  const ingress = parseRuleText(ingressText);
  const egress = parseRuleText(egressText);
  if (ingress) {
    await client.send(
      new AuthorizeSecurityGroupIngressCommand({ GroupId: groupId, IpPermissions: [ingress] }),
    );
  }
  if (egress) {
    await client.send(
      new AuthorizeSecurityGroupEgressCommand({ GroupId: groupId, IpPermissions: [egress] }),
    );
  }
  return groupId;
}

export async function deleteSecurityGroup(groupId: string): Promise<void> {
  await client.send(new DeleteSecurityGroupCommand({ GroupId: groupId }));
}

export function formatIpPermission(rule: IpPermission): string {
  const proto = rule.IpProtocol ?? '?';
  const from = rule.FromPort ?? '*';
  const to = rule.ToPort ?? '*';
  const port =
    from === to ? String(from) : `${from}-${to}`;
  const cidrs = (rule.IpRanges ?? [])
    .map((r) => r.CidrIp)
    .filter(Boolean)
    .join(', ');
  const groups = (rule.UserIdGroupPairs ?? [])
    .map((g) => g.GroupId)
    .filter(Boolean)
    .join(', ');
  const dest = cidrs || groups || '—';
  return `${proto} ${port} → ${dest}`;
}
