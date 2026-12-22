import {
  DeleteParameterCommand,
  DeleteParametersCommand,
  DescribeParametersCommand,
  GetParametersCommand,
  GetParametersByPathCommand,
  PutParameterCommand,
  SSMClient,
} from '@aws-sdk/client-ssm';
import { awsCredentials, awsRegion, runtimeEndpoint } from '../config';

const client = new SSMClient({
  region: awsRegion,
  endpoint: runtimeEndpoint(),
  credentials: awsCredentials,
});

export type SSMParameter = {
  name: string;
  value: string;
  type?: string;
  version?: number;
};

export type SSMParameterType = 'String' | 'StringList' | 'SecureString';

export type DescribeNameFilterOption = 'Equals' | 'BeginsWith';

export async function describeParametersWithValues(
  option: DescribeNameFilterOption,
  filterValue: string,
): Promise<SSMParameter[]> {
  const value = filterValue.trim();
  if (!value) throw new Error('Filter value is required');
  const names: string[] = [];
  let nextToken: string | undefined;
  do {
    const out = await client.send(
      new DescribeParametersCommand({
        ParameterFilters: [{ Key: 'Name', Option: option, Values: [value] }],
        NextToken: nextToken,
      }),
    );
    for (const p of out.Parameters ?? []) {
      if (p.Name) names.push(p.Name);
    }
    nextToken = out.NextToken;
  } while (nextToken);

  if (names.length === 0) return [];

  const params: SSMParameter[] = [];
  for (let i = 0; i < names.length; i += 10) {
    const chunk = names.slice(i, i + 10);
    const got = await client.send(
      new GetParametersCommand({ Names: chunk, WithDecryption: true }),
    );
    for (const p of got.Parameters ?? []) {
      if (p.Name) {
        params.push({
          name: p.Name,
          value: p.Value ?? '',
          type: p.Type,
          version: p.Version,
        });
      }
    }
  }
  return params.sort((a, b) => a.name.localeCompare(b.name));
}

export async function listParametersByPath(
  path: string,
  recursive = true,
): Promise<SSMParameter[]> {
  const params: SSMParameter[] = [];
  let nextToken: string | undefined;
  do {
    const out = await client.send(
      new GetParametersByPathCommand({
        Path: path,
        Recursive: recursive,
        WithDecryption: true,
        NextToken: nextToken,
      }),
    );
    for (const p of out.Parameters ?? []) {
      if (p.Name) {
        params.push({
          name: p.Name,
          value: p.Value ?? '',
          type: p.Type,
          version: p.Version,
        });
      }
    }
    nextToken = out.NextToken;
  } while (nextToken);
  return params.sort((a, b) => a.name.localeCompare(b.name));
}

export async function putParameter(
  name: string,
  value: string,
  type: SSMParameterType = 'String',
): Promise<void> {
  await client.send(
    new PutParameterCommand({
      Name: name,
      Value: value,
      Type: type,
      Overwrite: true,
    }),
  );
}

export async function deleteParameter(name: string): Promise<void> {
  await client.send(new DeleteParameterCommand({ Name: name }));
}

export async function deleteParameters(names: string[]): Promise<number> {
  const unique = [...new Set(names.map((n) => n.trim()).filter(Boolean))];
  if (unique.length === 0) return 0;
  const out = await client.send(new DeleteParametersCommand({ Names: unique }));
  const invalid = out.InvalidParameters ?? [];
  const deleted = out.DeletedParameters?.length ?? 0;
  if (invalid.length > 0 && deleted === 0) {
    throw new Error(`Invalid parameters: ${invalid.join(', ')}`);
  }
  if (invalid.length > 0) {
    throw new Error(`Deleted ${deleted}; invalid: ${invalid.join(', ')}`);
  }
  return deleted;
}
