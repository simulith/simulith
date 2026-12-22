import { awsJsonRpc } from './awsJsonRpc';

const RDS_TARGET = 'AmazonRDSv2014-10-31';

type DbInstanceRow = {
  DBInstanceIdentifier?: string;
  Engine?: string;
  EngineVersion?: string;
  DBInstanceClass?: string;
  DBInstanceStatus?: string;
  Endpoint?: { Address?: string; Port?: number };
  DBName?: string;
  MasterUsername?: string;
  DBSubnetGroup?: { DBSubnetGroupName?: string };
  AllocatedStorage?: number;
  StorageEncrypted?: boolean;
};

type DescribeDBInstancesOutput = {
  DBInstances?: DbInstanceRow[];
};

export type DbInstanceSummary = {
  id: string;
  engine?: string;
  engineVersion?: string;
  instanceClass?: string;
  status?: string;
  endpointAddress?: string;
  endpointPort?: number;
  dbName?: string;
  masterUsername?: string;
  subnetGroupName?: string;
  allocatedStorage?: number;
  storageEncrypted?: boolean;
};

function toSummary(inst: DbInstanceRow): DbInstanceSummary | null {
  const id = inst.DBInstanceIdentifier;
  if (!id) return null;
  return {
    id,
    engine: inst.Engine,
    engineVersion: inst.EngineVersion,
    instanceClass: inst.DBInstanceClass,
    status: inst.DBInstanceStatus,
    endpointAddress: inst.Endpoint?.Address,
    endpointPort: inst.Endpoint?.Port,
    dbName: inst.DBName,
    masterUsername: inst.MasterUsername,
    subnetGroupName: inst.DBSubnetGroup?.DBSubnetGroupName,
    allocatedStorage: inst.AllocatedStorage,
    storageEncrypted: inst.StorageEncrypted,
  };
}

export async function listDbInstances(): Promise<DbInstanceSummary[]> {
  const out = await awsJsonRpc<DescribeDBInstancesOutput>('rds', RDS_TARGET, 'DescribeDBInstances', {});
  return (out.DBInstances ?? [])
    .map(toSummary)
    .filter((inst): inst is DbInstanceSummary => inst !== null)
    .sort((a, b) => a.id.localeCompare(b.id));
}

export function formatEndpoint(summary: DbInstanceSummary): string {
  if (!summary.endpointAddress) return '—';
  const port = summary.endpointPort ?? 5432;
  return `${summary.endpointAddress}:${port}`;
}

type DbProxyAuthRow = {
  AuthScheme?: string;
  SecretArn?: string;
  IAMAuth?: string;
};

type DbProxyRow = {
  DBProxyName?: string;
  DBProxyArn?: string;
  Status?: string;
  EngineFamily?: string;
  RoleArn?: string;
  Endpoint?: string;
  RequireTLS?: boolean;
  IdleClientTimeout?: number;
  DebugLogging?: boolean;
  DefaultTargetGroup?: string;
  VpcSubnetIds?: string[];
  VpcSecurityGroupIds?: string[];
  Auth?: DbProxyAuthRow[];
  CreatedDate?: string;
};

type DescribeDBProxiesOutput = {
  DBProxies?: DbProxyRow[];
};

type DbProxyTargetRow = {
  TargetGroupName?: string;
  DBInstanceIdentifier?: string;
  Port?: number;
  Type?: string;
  RdsResourceId?: string;
  RegisteredDate?: string;
};

type DescribeDBProxyTargetsOutput = {
  Targets?: DbProxyTargetRow[];
};

type ConnectionPoolConfigRow = {
  MaxConnectionsPercent?: number;
  MaxIdleConnectionsPercent?: number;
  ConnectionBorrowTimeout?: number;
  InitQuery?: string;
  SessionPinningFilters?: string[];
};

type DbProxyTargetGroupRow = {
  TargetGroupName?: string;
  Status?: string;
  IsDefault?: boolean;
  ConnectionPoolConfig?: ConnectionPoolConfigRow;
};

type DescribeDBProxyTargetGroupsOutput = {
  TargetGroups?: DbProxyTargetGroupRow[];
};

export type DbProxySummary = {
  name: string;
  arn?: string;
  status?: string;
  engineFamily?: string;
  roleArn?: string;
  endpoint?: string;
  requireTls?: boolean;
  idleClientTimeout?: number;
  debugLogging?: boolean;
  defaultTargetGroup?: string;
  vpcSubnetIds: string[];
  vpcSecurityGroupIds: string[];
  auth: Array<{ scheme?: string; secretArn?: string; iamAuth?: string }>;
  createdDate?: string;
};

export type DbProxyTargetSummary = {
  targetGroupName?: string;
  dbInstanceIdentifier?: string;
  port?: number;
  type?: string;
  rdsResourceId?: string;
  registeredDate?: string;
};

export type DbProxyTargetGroupSummary = {
  name?: string;
  status?: string;
  isDefault?: boolean;
  connectionPool?: ConnectionPoolConfigRow;
};

function toProxySummary(row: DbProxyRow): DbProxySummary | null {
  const name = row.DBProxyName;
  if (!name) return null;
  return {
    name,
    arn: row.DBProxyArn,
    status: row.Status,
    engineFamily: row.EngineFamily,
    roleArn: row.RoleArn,
    endpoint: row.Endpoint,
    requireTls: row.RequireTLS,
    idleClientTimeout: row.IdleClientTimeout,
    debugLogging: row.DebugLogging,
    defaultTargetGroup: row.DefaultTargetGroup,
    vpcSubnetIds: row.VpcSubnetIds ?? [],
    vpcSecurityGroupIds: row.VpcSecurityGroupIds ?? [],
    auth: (row.Auth ?? []).map((a) => ({
      scheme: a.AuthScheme,
      secretArn: a.SecretArn,
      iamAuth: a.IAMAuth,
    })),
    createdDate: row.CreatedDate,
  };
}

function toProxyTarget(row: DbProxyTargetRow): DbProxyTargetSummary {
  return {
    targetGroupName: row.TargetGroupName,
    dbInstanceIdentifier: row.DBInstanceIdentifier,
    port: row.Port,
    type: row.Type,
    rdsResourceId: row.RdsResourceId,
    registeredDate: row.RegisteredDate,
  };
}

export async function listDbProxies(): Promise<DbProxySummary[]> {
  const out = await awsJsonRpc<DescribeDBProxiesOutput>('rds', RDS_TARGET, 'DescribeDBProxies', {});
  return (out.DBProxies ?? [])
    .map(toProxySummary)
    .filter((proxy): proxy is DbProxySummary => proxy !== null)
    .sort((a, b) => a.name.localeCompare(b.name));
}

export async function listDbProxyTargets(proxyName: string): Promise<DbProxyTargetSummary[]> {
  const out = await awsJsonRpc<DescribeDBProxyTargetsOutput>('rds', RDS_TARGET, 'DescribeDBProxyTargets', {
    DBProxyName: proxyName,
  });
  return (out.Targets ?? []).map(toProxyTarget);
}

export function isValidDbIdentifier(name: string): boolean {
  return /^[a-z][a-z0-9-]{0,62}$/.test(name) && !/--|-$/.test(name);
}

type DbSubnetGroupRow = {
  DBSubnetGroupName?: string;
};

type DescribeDBSubnetGroupsOutput = {
  DBSubnetGroups?: DbSubnetGroupRow[];
};

export async function listDbSubnetGroupNames(): Promise<string[]> {
  const out = await awsJsonRpc<DescribeDBSubnetGroupsOutput>(
    'rds',
    RDS_TARGET,
    'DescribeDBSubnetGroups',
    {},
  );
  return (out.DBSubnetGroups ?? [])
    .map((g) => g.DBSubnetGroupName ?? '')
    .filter(Boolean)
    .sort((a, b) => a.localeCompare(b));
}

export async function createDbInstance(input: {
  identifier: string;
  engine: string;
  instanceClass: string;
  allocatedStorage: number;
  masterUsername: string;
  masterPassword: string;
  dbSubnetGroupName?: string;
  dbName?: string;
}): Promise<string> {
  const out = await awsJsonRpc<{ DBInstance?: DbInstanceRow }>('rds', RDS_TARGET, 'CreateDBInstance', {
    DBInstanceIdentifier: input.identifier.trim(),
    Engine: input.engine,
    DBInstanceClass: input.instanceClass,
    AllocatedStorage: input.allocatedStorage,
    MasterUsername: input.masterUsername.trim(),
    MasterUserPassword: input.masterPassword,
    DBSubnetGroupName: input.dbSubnetGroupName?.trim() || undefined,
    DBName: input.dbName?.trim() || undefined,
    SkipFinalSnapshot: true,
  });
  const id = out.DBInstance?.DBInstanceIdentifier;
  if (!id) throw new Error('CreateDBInstance returned no identifier');
  return id;
}

export async function modifyDbInstance(
  identifier: string,
  instanceClass: string,
  allocatedStorage: number,
): Promise<void> {
  await awsJsonRpc('rds', RDS_TARGET, 'ModifyDBInstance', {
    DBInstanceIdentifier: identifier,
    DBInstanceClass: instanceClass,
    AllocatedStorage: allocatedStorage,
    ApplyImmediately: true,
  });
}

export async function deleteDbInstance(identifier: string): Promise<void> {
  await awsJsonRpc('rds', RDS_TARGET, 'DeleteDBInstance', {
    DBInstanceIdentifier: identifier,
    SkipFinalSnapshot: true,
  });
}

export async function createDbProxy(input: {
  name: string;
  roleArn: string;
  vpcSubnetIds: string[];
  secretArn?: string;
}): Promise<void> {
  await awsJsonRpc('rds', RDS_TARGET, 'CreateDBProxy', {
    DBProxyName: input.name.trim(),
    EngineFamily: 'POSTGRESQL',
    RoleArn: input.roleArn.trim(),
    VpcSubnetIds: input.vpcSubnetIds,
    Auth: input.secretArn?.trim()
      ? [{ AuthScheme: 'SECRETS', SecretArn: input.secretArn.trim(), IAMAuth: 'DISABLED' }]
      : [],
  });
}

export async function deleteDbProxy(name: string): Promise<void> {
  await awsJsonRpc('rds', RDS_TARGET, 'DeleteDBProxy', { DBProxyName: name });
}

export async function registerDbProxyTarget(proxyName: string, dbInstanceIdentifier: string): Promise<void> {
  await awsJsonRpc('rds', RDS_TARGET, 'RegisterDBProxyTargets', {
    DBProxyName: proxyName,
    DBInstanceIdentifiers: [dbInstanceIdentifier],
  });
}

export async function getDbProxyTargetGroup(
  proxyName: string,
  targetGroupName?: string,
): Promise<DbProxyTargetGroupSummary | null> {
  const input: Record<string, string> = { DBProxyName: proxyName };
  if (targetGroupName) {
    input.TargetGroupName = targetGroupName;
  }
  const out = await awsJsonRpc<DescribeDBProxyTargetGroupsOutput>(
    'rds',
    RDS_TARGET,
    'DescribeDBProxyTargetGroups',
    input,
  );
  const group = out.TargetGroups?.[0];
  if (!group) return null;
  return {
    name: group.TargetGroupName,
    status: group.Status,
    isDefault: group.IsDefault,
    connectionPool: group.ConnectionPoolConfig,
  };
}
