import {
  APIGatewayClient,
  CreateDeploymentCommand,
  CreateResourceCommand,
  CreateRestApiCommand,
  CreateStageCommand,
  DeleteRestApiCommand,
  GetBasePathMappingsCommand,
  GetDomainNameCommand,
  GetDomainNamesCommand,
  GetRestApiCommand,
  GetResourcesCommand,
  GetRestApisCommand,
  GetStageCommand,
  PutIntegrationCommand,
  PutMethodCommand,
} from '@aws-sdk/client-api-gateway';
import {
  ApiGatewayV2Client,
  GetApiMappingsCommand,
} from '@aws-sdk/client-apigatewayv2';
import { awsCredentials, awsRegion, runtimeBase, runtimeEndpoint } from '../config';

const client = new APIGatewayClient({
  region: awsRegion,
  endpoint: runtimeEndpoint(),
  credentials: awsCredentials,
});

const v2Client = new ApiGatewayV2Client({
  region: awsRegion,
  endpoint: runtimeEndpoint(),
  credentials: awsCredentials,
});

export type RestApiSummary = {
  id: string;
  name: string;
  description?: string;
};

export type RestApiDetail = {
  id: string;
  name: string;
  description?: string;
  rootResourceId?: string;
  createdDate?: Date;
};

export type ResourceSummary = {
  id: string;
  path: string;
  pathPart?: string;
  parentId?: string;
};

export type StageDetail = {
  stageName: string;
  deploymentId?: string;
  createdDate?: Date;
};

export type HttpInvokeResult = {
  status: number;
  statusText: string;
  bodyText: string;
};

export type CustomDomainSummary = {
  domainName: string;
  endpointType?: string;
  domainNameStatus?: string;
};

export type CustomDomainDetail = {
  domainName: string;
  certificateArn?: string;
  securityPolicy?: string;
  endpointType?: string;
  domainNameStatus?: string;
  regionalDomainName?: string;
  regionalHostedZoneId?: string;
  distributionDomainName?: string;
  distributionHostedZoneId?: string;
};

export type BasePathMapping = {
  basePath: string;
  restApiId: string;
  stage: string;
};

export type ApiMapping = {
  apiMappingId: string;
  apiId: string;
  apiMappingKey: string;
  stage: string;
};

export async function listRestApis(): Promise<RestApiSummary[]> {
  const out = await client.send(new GetRestApisCommand({}));
  return (out.items ?? [])
    .map((api) => ({
      id: api.id ?? '',
      name: api.name ?? '',
      description: api.description,
    }))
    .filter((api) => api.id !== '')
    .sort((a, b) => a.name.localeCompare(b.name));
}

export async function createRestApi(name: string, description?: string): Promise<RestApiSummary> {
  const trimmed = name.trim();
  const desc = description?.trim();
  const out = await client.send(
    new CreateRestApiCommand({
      name: trimmed,
      description: desc ? desc : undefined,
    }),
  );
  const id = out.id ?? '';
  if (!id) throw new Error('CreateRestApi did not return id');
  return {
    id,
    name: out.name ?? trimmed,
    description: out.description,
  };
}

export async function getRestApi(id: string): Promise<RestApiDetail> {
  const out = await client.send(new GetRestApiCommand({ restApiId: id }));
  if (!out.id || !out.name) {
    throw new Error('REST API configuration missing');
  }
  return {
    id: out.id,
    name: out.name,
    description: out.description,
    rootResourceId: out.rootResourceId,
    createdDate: out.createdDate,
  };
}

export async function listResources(restApiId: string): Promise<ResourceSummary[]> {
  const out = await client.send(new GetResourcesCommand({ restApiId }));
  return (out.items ?? [])
    .map((res) => ({
      id: res.id ?? '',
      path: res.path ?? '',
      pathPart: res.pathPart,
      parentId: res.parentId,
    }))
    .filter((res) => res.id !== '')
    .sort((a, b) => a.path.localeCompare(b.path));
}

export async function getStage(restApiId: string, stageName: string): Promise<StageDetail> {
  const out = await client.send(new GetStageCommand({ restApiId, stageName }));
  if (!out.stageName) {
    throw new Error('Stage configuration missing');
  }
  return {
    stageName: out.stageName,
    deploymentId: out.deploymentId,
    createdDate: out.createdDate,
  };
}

export async function deleteRestApi(id: string): Promise<void> {
  await client.send(new DeleteRestApiCommand({ restApiId: id }));
}

const LOCAL_ACCOUNT_ID = '000000000000';

/** Lambda AWS_PROXY integration URI (matches seed / Terraform green path). */
export function lambdaProxyIntegrationUri(functionName: string): string {
  const fnArn = `arn:aws:lambda:${awsRegion}:${LOCAL_ACCOUNT_ID}:function:${functionName.trim()}`;
  return `arn:aws:apigateway:${awsRegion}:lambda:path/2015-03-31/functions/${fnArn}/invocations`;
}

export async function createResource(
  restApiId: string,
  parentId: string,
  pathPart: string,
): Promise<ResourceSummary> {
  const out = await client.send(
    new CreateResourceCommand({
      restApiId,
      parentId,
      pathPart: pathPart.trim(),
    }),
  );
  const id = out.id ?? '';
  if (!id) throw new Error('CreateResource did not return id');
  return {
    id,
    path: out.path ?? '',
    pathPart: out.pathPart,
    parentId: out.parentId,
  };
}

export async function putMethod(
  restApiId: string,
  resourceId: string,
  httpMethod: string,
  authorizationType = 'NONE',
): Promise<void> {
  await client.send(
    new PutMethodCommand({
      restApiId,
      resourceId,
      httpMethod,
      authorizationType,
    }),
  );
}

export async function putLambdaProxyIntegration(
  restApiId: string,
  resourceId: string,
  httpMethod: string,
  functionName: string,
): Promise<void> {
  await client.send(
    new PutIntegrationCommand({
      restApiId,
      resourceId,
      httpMethod,
      type: 'AWS_PROXY',
      integrationHttpMethod: 'POST',
      uri: lambdaProxyIntegrationUri(functionName),
    }),
  );
}

export async function createDeployment(
  restApiId: string,
  description?: string,
): Promise<string> {
  const out = await client.send(
    new CreateDeploymentCommand({
      restApiId,
      description: description?.trim() || undefined,
    }),
  );
  const id = out.id;
  if (!id) throw new Error('CreateDeployment did not return id');
  return id;
}

export async function createStage(
  restApiId: string,
  stageName: string,
  deploymentId: string,
): Promise<void> {
  await client.send(
    new CreateStageCommand({
      restApiId,
      stageName: stageName.trim(),
      deploymentId,
    }),
  );
}

export async function listCustomDomains(): Promise<CustomDomainSummary[]> {
  const out = await client.send(new GetDomainNamesCommand({}));
  return (out.items ?? [])
    .map((item) => ({
      domainName: item.domainName ?? '',
      endpointType: item.endpointConfiguration?.types?.[0],
      domainNameStatus: item.domainNameStatus,
    }))
    .filter((item) => item.domainName !== '')
    .sort((a, b) => a.domainName.localeCompare(b.domainName));
}

export async function getCustomDomain(domainName: string): Promise<CustomDomainDetail> {
  const out = await client.send(new GetDomainNameCommand({ domainName }));
  if (!out.domainName) {
    throw new Error('Domain configuration missing');
  }
  const endpointType = out.endpointConfiguration?.types?.[0];
  return {
    domainName: out.domainName,
    certificateArn: out.certificateArn,
    securityPolicy: out.securityPolicy,
    endpointType,
    domainNameStatus: out.domainNameStatus,
    regionalDomainName: out.regionalDomainName,
    regionalHostedZoneId: out.regionalHostedZoneId,
    distributionDomainName: out.distributionDomainName,
    distributionHostedZoneId: out.distributionHostedZoneId,
  };
}

export async function listBasePathMappings(domainName: string): Promise<BasePathMapping[]> {
  const out = await client.send(new GetBasePathMappingsCommand({ domainName }));
  return (out.items ?? [])
    .map((item) => ({
      basePath: item.basePath ?? '',
      restApiId: item.restApiId ?? '',
      stage: item.stage ?? '',
    }))
    .filter((item) => item.restApiId !== '' && item.stage !== '')
    .sort((a, b) => a.basePath.localeCompare(b.basePath));
}

export async function listApiMappings(domainName: string): Promise<ApiMapping[]> {
  const out = await v2Client.send(new GetApiMappingsCommand({ DomainName: domainName }));
  return (out.Items ?? [])
    .map((item) => ({
      apiMappingId: item.ApiMappingId ?? '',
      apiId: item.ApiId ?? '',
      apiMappingKey: item.ApiMappingKey ?? '',
      stage: item.Stage ?? '',
    }))
    .filter((item) => item.apiMappingId !== '')
    .sort((a, b) => a.apiMappingKey.localeCompare(b.apiMappingKey));
}

/** Local invoke URL for a custom domain mapping (Host header / hosts-file routing). */
export function customDomainInvokeUrl(
  domainName: string,
  mappingKey: string,
  pathSuffix = '',
): string {
  const key = mappingKey.replace(/^\/|\/$/g, '');
  const prefix = key ? `/${key}` : '';
  const suffix = pathSuffix
    ? pathSuffix.startsWith('/')
      ? pathSuffix
      : `/${pathSuffix}`
    : '';
  return `http://${domainName}:4566${prefix}${suffix}`;
}

/** Build browser-reachable stage invoke URL (via Console `/runtime` proxy). */
export function stageInvokeUrl(restApiId: string, stageName: string, path: string): string {
  const cleanPath = path.replace(/^\//, '');
  const base = runtimeBase.replace(/\/$/, '');
  const rel = `${base}/restapis/${restApiId}/${stageName}/_user_request_/${cleanPath}`;
  if (/^https?:\/\//i.test(rel)) {
    return rel;
  }
  if (typeof window !== 'undefined') {
    return `${window.location.origin}${rel.startsWith('/') ? rel : `/${rel}`}`;
  }
  return rel;
}

function buildInvokeHeaders(
  method: 'GET' | 'POST',
  extra?: Record<string, string>,
): Record<string, string> | undefined {
  const headers: Record<string, string> = { ...(extra ?? {}) };
  if (method === 'POST' && !headers['Content-Type'] && !headers['content-type']) {
    headers['Content-Type'] = 'application/json';
  }
  return Object.keys(headers).length > 0 ? headers : undefined;
}

export async function invokeStageHttp(
  restApiId: string,
  stageName: string,
  path: string,
  method: 'GET' | 'POST',
  body?: string,
  headers?: Record<string, string>,
): Promise<HttpInvokeResult> {
  const url = stageInvokeUrl(restApiId, stageName, path);
  const res = await fetch(url, {
    method,
    headers: buildInvokeHeaders(method, headers),
    body: method === 'POST' ? body : undefined,
  });
  const bodyText = await res.text();
  return { status: res.status, statusText: res.statusText, bodyText };
}

/** Invoke a path on the current host (custom domain / mapped base path). */
export async function invokeDirectHttp(
  path: string,
  method: 'GET' | 'POST',
  body?: string,
  headers?: Record<string, string>,
): Promise<HttpInvokeResult> {
  const cleanPath = path.startsWith('/') ? path : `/${path}`;
  const origin =
    typeof window !== 'undefined' ? window.location.origin : 'http://127.0.0.1:4566';
  const res = await fetch(`${origin}${cleanPath}`, {
    method,
    headers: buildInvokeHeaders(method, headers),
    body: method === 'POST' ? body : undefined,
  });
  const bodyText = await res.text();
  return { status: res.status, statusText: res.statusText, bodyText };
}
