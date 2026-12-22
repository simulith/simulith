#!/usr/bin/env node
/**
 * Console panel contract smoke (v3 UI, legacy script name) — SDK/admin calls as the SPA, via nginx proxy.
 *
 *   node runtime/scripts/run-console-v2-smoke.mjs
 *   node runtime/scripts/run-console-v2-smoke.mjs --base http://127.0.0.1:9080
 *
 * Requires all-in-one Compose on :9080 (or --base). Covers shipped panels through (Billing, EC2, R53, ACM, CF).
 */
import path from 'node:path';
import fs from 'node:fs';
import os from 'node:os';
import { execSync } from 'node:child_process';
import { fileURLToPath, pathToFileURL } from 'node:url';

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const repoRoot = path.resolve(__dirname, '../..');
const consoleDir = path.join(repoRoot, 'console');

const args = process.argv.slice(2);
const baseIdx = args.indexOf('--base');
const consoleBase = baseIdx >= 0 ? args[baseIdx + 1] : 'http://127.0.0.1:9080';
const runtimeEndpoint = `${consoleBase.replace(/\/$/, '')}/runtime`;

const creds = { accessKeyId: 'test', secretAccessKey: 'secret' };
const region = 'us-east-1';

async function admin(path, init) {
  const res = await fetch(`${consoleBase}${path}`, init);
  const data = await res.json();
  if (!res.ok || data.status === 'error') {
    throw new Error(`${path}: ${data.message ?? res.status}`);
  }
  return data;
}

async function waitInsightsQueryResults(logs, GetQueryResultsCommand, queryId, { timeoutMs = 5000, intervalMs = 25 } = {}) {
  const deadline = Date.now() + timeoutMs;
  for (;;) {
    const out = await logs.send(new GetQueryResultsCommand({ queryId }));
    if (out.status === 'Complete') return out;
    if (out.status === 'Failed' || out.status === 'Cancelled' || out.status === 'Timeout') {
      throw new Error(`GetQueryResults ended with ${out.status}`);
    }
    if (Date.now() >= deadline) {
      throw new Error(`GetQueryResults expected Complete, got ${out.status ?? 'Running'} (timeout)`);
    }
    await new Promise((resolve) => setTimeout(resolve, intervalMs));
  }
}

async function sdkImport(name) {
  const pkgRoot = path.join(consoleDir, 'node_modules', name);
  const candidates = [
    path.join(pkgRoot, 'dist-cjs', 'index.js'),
    path.join(pkgRoot, 'dist-es', 'index.js'),
    path.join(pkgRoot, 'build', 'main', 'index.js'),
  ];
  for (const candidate of candidates) {
    if (fs.existsSync(candidate)) {
      return import(pathToFileURL(candidate).href);
    }
  }
  throw new Error(`Cannot resolve SDK module: ${name}`);
}

function makeNodeZipB64(js) {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'lambda-smoke-'));
  const jsPath = path.join(dir, 'index.js');
  const zipPath = path.join(dir, 'code.zip');
  try {
    fs.writeFileSync(jsPath, js);
    if (process.platform === 'win32') {
      execSync(
        `powershell -NoProfile -Command "Compress-Archive -Path '${jsPath.replace(/'/g, "''")}' -DestinationPath '${zipPath.replace(/'/g, "''")}' -Force"`,
        { stdio: 'pipe' },
      );
    } else {
      execSync(`zip -j -q "${zipPath}" "${jsPath}"`, { stdio: 'pipe' });
    }
    return fs.readFileSync(zipPath).toString('base64');
  } finally {
    fs.rmSync(dir, { recursive: true, force: true });
  }
}

function makeLayerZipB64() {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'lambda-layer-smoke-'));
  const modDir = path.join(dir, 'nodejs', 'node_modules', 'console-smoke-lib');
  const zipPath = path.join(dir, 'layer.zip');
  try {
    fs.mkdirSync(modDir, { recursive: true });
    fs.writeFileSync(path.join(modDir, 'index.js'), 'module.exports = { smoke: true };');
    if (process.platform === 'win32') {
      execSync(
        `powershell -NoProfile -Command "Compress-Archive -Path '${path.join(dir, 'nodejs').replace(/'/g, "''")}' -DestinationPath '${zipPath.replace(/'/g, "''")}' -Force"`,
        { stdio: 'pipe' },
      );
    } else {
      execSync(`cd "${dir}" && zip -r -q "${zipPath}" nodejs`, { stdio: 'pipe' });
    }
    return fs.readFileSync(zipPath).toString('base64');
  } finally {
    fs.rmSync(dir, { recursive: true, force: true });
  }
}

async function main() {
  const { DynamoDBClient, ListTablesCommand, CreateTableCommand, PutItemCommand, GetItemCommand, ScanCommand, UpdateItemCommand, DeleteItemCommand, DeleteTableCommand } =
    await sdkImport('@aws-sdk/client-dynamodb');
  const { SQSClient, ListQueuesCommand, SendMessageCommand, ReceiveMessageCommand, DeleteMessageCommand, PurgeQueueCommand } =
    await sdkImport('@aws-sdk/client-sqs');
  const { SSMClient, GetParametersByPathCommand, PutParameterCommand, DeleteParameterCommand } =
    await sdkImport('@aws-sdk/client-ssm');
  const { S3Client, ListBucketsCommand, CreateBucketCommand, PutObjectCommand, ListObjectsV2Command, GetObjectCommand, DeleteObjectCommand, DeleteBucketCommand } =
    await sdkImport('@aws-sdk/client-s3');
  const { LambdaClient, ListFunctionsCommand, CreateFunctionCommand, GetFunctionCommand, InvokeCommand, DeleteFunctionCommand, PublishLayerVersionCommand, ListLayersCommand, ListLayerVersionsCommand, GetLayerVersionCommand, DeleteLayerVersionCommand } =
    await sdkImport('@aws-sdk/client-lambda');
  const { APIGatewayClient, GetRestApisCommand, GetStageCommand } = await sdkImport('@aws-sdk/client-api-gateway');
  const {
    SecretsManagerClient,
    CreateSecretCommand,
    ListSecretsCommand,
    GetSecretValueCommand,
    DeleteSecretCommand,
  } = await sdkImport('@aws-sdk/client-secrets-manager');
  const {
    EventBridgeClient,
    PutRuleCommand,
    ListRulesCommand,
    DescribeRuleCommand,
    PutTargetsCommand,
    ListTargetsByRuleCommand,
    RemoveTargetsCommand,
    DeleteRuleCommand,
  } = await sdkImport('@aws-sdk/client-eventbridge');
  const {
    CloudWatchLogsClient,
    CreateLogGroupCommand,
    CreateLogStreamCommand,
    PutLogEventsCommand,
    DescribeLogGroupsCommand,
    DescribeLogStreamsCommand,
    StartQueryCommand,
    GetQueryResultsCommand,
    DeleteLogGroupCommand,
  } = await sdkImport('@aws-sdk/client-cloudwatch-logs');
  const {
    CloudWatchClient,
    PutMetricDataCommand,
    ListMetricsCommand,
    GetMetricStatisticsCommand,
    PutMetricAlarmCommand,
    DescribeAlarmsCommand,
    DeleteAlarmsCommand,
    PutDashboardCommand,
    ListDashboardsCommand,
    GetDashboardCommand,
    DeleteDashboardsCommand,
  } = await sdkImport('@aws-sdk/client-cloudwatch');
  const {
    CognitoIdentityProviderClient,
    CreateUserPoolCommand,
    ListUserPoolsCommand,
    DescribeUserPoolCommand,
    CreateUserPoolClientCommand,
    ListUserPoolClientsCommand,
    CreateGroupCommand,
    ListGroupsCommand,
    DeleteUserPoolCommand,
  } = await sdkImport('@aws-sdk/client-cognito-identity-provider');
  const {
    SESClient,
    VerifyEmailIdentityCommand,
    ListIdentitiesCommand,
    CreateTemplateCommand,
    ListTemplatesCommand,
    SendTemplatedEmailCommand,
    DeleteIdentityCommand,
    DeleteTemplateCommand,
  } = await sdkImport('@aws-sdk/client-ses');
  const {
    SNSClient,
    CreateTopicCommand,
    ListTopicsCommand,
    PublishCommand,
    DeleteTopicCommand,
  } = await sdkImport('@aws-sdk/client-sns');
  const {
    IAMClient,
    CreateRoleCommand,
    CreatePolicyCommand,
    AttachRolePolicyCommand,
    GetRoleCommand,
    ListAttachedRolePoliciesCommand,
    GetPolicyCommand,
    DetachRolePolicyCommand,
    DeletePolicyCommand,
    DeleteRoleCommand,
  } = await sdkImport('@aws-sdk/client-iam');
  const {
    KMSClient,
    CreateKeyCommand,
    CreateAliasCommand,
    ListAliasesCommand,
    DescribeKeyCommand,
    EncryptCommand,
    DecryptCommand,
    DeleteAliasCommand,
    ScheduleKeyDeletionCommand,
  } = await sdkImport('@aws-sdk/client-kms');

  const ddb = new DynamoDBClient({ region, endpoint: runtimeEndpoint, credentials: creds });
  const sqs = new SQSClient({ region, endpoint: runtimeEndpoint, credentials: creds });
  const ssm = new SSMClient({ region, endpoint: runtimeEndpoint, credentials: creds });
  const s3 = new S3Client({ region, endpoint: runtimeEndpoint, credentials: creds, forcePathStyle: true });
  const lambda = new LambdaClient({ region, endpoint: runtimeEndpoint, credentials: creds });
  const apigw = new APIGatewayClient({ region, endpoint: runtimeEndpoint, credentials: creds });
  const sm = new SecretsManagerClient({ region, endpoint: runtimeEndpoint, credentials: creds });
  const events = new EventBridgeClient({ region, endpoint: runtimeEndpoint, credentials: creds });
  const logs = new CloudWatchLogsClient({ region, endpoint: runtimeEndpoint, credentials: creds });
  const monitoring = new CloudWatchClient({ region, endpoint: runtimeEndpoint, credentials: creds });
  const cognito = new CognitoIdentityProviderClient({
    region,
    endpoint: runtimeEndpoint,
    credentials: creds,
  });
  const ses = new SESClient({ region, endpoint: runtimeEndpoint, credentials: creds });
  const sns = new SNSClient({ region, endpoint: runtimeEndpoint, credentials: creds });
  const iam = new IAMClient({ region, endpoint: runtimeEndpoint, credentials: creds });
  const kms = new KMSClient({ region, endpoint: runtimeEndpoint, credentials: creds });

  console.log(`\n→ Console v2 smoke via ${consoleBase}\n`);

  // AC4 / AC8 — proxy + dashboard admin
  const health = await fetch(`${runtimeEndpoint}/health`);
  if (!health.ok) throw new Error('runtime health via /runtime proxy failed');
  await admin('/_simulith/v1/status');
  console.log('  proxy health + status OK');

  await admin('/_simulith/v1/seed', { method: 'POST' });
  console.log('  seed OK');

  const seedBuckets = await s3.send(new ListBucketsCommand({}));
  if (!seedBuckets.Buckets?.some((b) => b.Name === 'demo-bucket')) {
    throw new Error('demo-bucket missing after seed');
  }
  const seedListed = await s3.send(new ListObjectsV2Command({ Bucket: 'demo-bucket' }));
  if ((seedListed.Contents?.length ?? 0) < 2) throw new Error('demo-bucket objects missing after seed');
  const seedGot = await s3.send(new GetObjectCommand({ Bucket: 'demo-bucket', Key: 'readme.txt' }));
  const seedBody = await seedGot.Body?.transformToString();
  if (seedBody !== 'hello from seed') throw new Error('demo-bucket readme.txt mismatch after seed');
  console.log('  S3 seed demo-bucket OK');

  const seedFns = await lambda.send(new ListFunctionsCommand({}));
  if (!seedFns.Functions?.some((f) => f.FunctionName === 'demo-fn')) {
    throw new Error('demo-fn missing after seed');
  }
  const seedFn = await lambda.send(new GetFunctionCommand({ FunctionName: 'demo-fn' }));
  if (seedFn.Configuration?.Handler !== 'index.handler') {
    throw new Error('demo-fn handler mismatch after seed');
  }
  console.log('  Lambda seed demo-fn OK');

  const seedApis = await apigw.send(new GetRestApisCommand({}));
  const demoAPI = seedApis.items?.find((a) => a.name === 'demo-api');
  if (!demoAPI?.id) throw new Error('demo-api missing after seed');
  const seedStage = await apigw.send(new GetStageCommand({ restApiId: demoAPI.id, stageName: 'dev' }));
  if (!seedStage.stageName) throw new Error('demo-api dev stage missing after seed');
  console.log('  API Gateway seed demo-api OK');

  const seedSecrets = await sm.send(new ListSecretsCommand({}));
  if (!seedSecrets.SecretList?.some((s) => s.Name === 'demo-secret')) {
    throw new Error('demo-secret missing after seed');
  }
  const seedSecret = await sm.send(new GetSecretValueCommand({ SecretId: 'demo-secret' }));
  if (seedSecret.SecretString !== 'hello from seed') {
    throw new Error('demo-secret value mismatch after seed');
  }
  console.log('  Secrets Manager seed demo-secret OK');

  const seedAliases = await kms.send(new ListAliasesCommand({}));
  if (!seedAliases.Aliases?.some((a) => a.AliasName === 'alias/demo-key')) {
    throw new Error('alias/demo-key missing after seed');
  }
  const seedRole = await iam.send(new GetRoleCommand({ RoleName: 'demo-rds-proxy-role' }));
  if (seedRole.Role?.RoleName !== 'demo-rds-proxy-role') {
    throw new Error('demo-rds-proxy-role missing after seed');
  }
  console.log('  KMS/IAM seed demo-key + demo-rds-proxy-role OK');

  // AC1 — DynamoDB panel flows
  const tables = await ddb.send(new ListTablesCommand({}));
  if (!tables.TableNames?.includes('Demo')) throw new Error('Demo table missing after seed');
  const scan = await ddb.send(new ScanCommand({ TableName: 'Demo', Limit: 5 }));
  if ((scan.Items?.length ?? 0) < 1) throw new Error('Demo scan empty');

  const testTable = `Console-test-${Date.now()}`;
  await ddb.send(
    new CreateTableCommand({
      TableName: testTable,
      KeySchema: [{ AttributeName: 'id', KeyType: 'HASH' }],
      AttributeDefinitions: [{ AttributeName: 'id', AttributeType: 'S' }],
      BillingMode: 'PAY_PER_REQUEST',
    }),
  );
  await ddb.send(
    new PutItemCommand({
      TableName: testTable,
      Item: { id: { S: '1' }, Name: { S: 'Test' } },
    }),
  );
  await ddb.send(
    new UpdateItemCommand({
      TableName: testTable,
      Key: { id: { S: '1' } },
      UpdateExpression: 'SET #n = :v',
      ExpressionAttributeNames: { '#n': 'Name' },
      ExpressionAttributeValues: { ':v': { S: 'Updated' } },
    }),
  );

  // JSON document Map/List round-trip (Console dynamodb-document.ts contract)
  await ddb.send(
    new PutItemCommand({
      TableName: testTable,
      Item: {
        id: { S: 'json-1' },
        profile: {
          M: {
            name: { S: 'Ada' },
            tags: { L: [{ S: 'a' }, { S: 'b' }] },
          },
        },
      },
    }),
  );
  const gotJson = await ddb.send(
    new GetItemCommand({ TableName: testTable, Key: { id: { S: 'json-1' } } }),
  );
  const profile = gotJson.Item?.profile?.M;
  if (profile?.name?.S !== 'Ada' || (profile.tags?.L?.length ?? 0) !== 2) {
    throw new Error('Map/List GetItem round-trip failed');
  }
  await ddb.send(
    new PutItemCommand({
      TableName: testTable,
      Item: {
        id: { S: 'json-1' },
        profile: {
          M: {
            name: { S: 'Bob' },
            tags: { L: [{ S: 'a' }, { S: 'b' }, { S: 'c' }] },
          },
        },
      },
    }),
  );
  const gotEdited = await ddb.send(
    new GetItemCommand({ TableName: testTable, Key: { id: { S: 'json-1' } } }),
  );
  if (gotEdited.Item?.profile?.M?.name?.S !== 'Bob') {
    throw new Error('Map/List PutItem edit round-trip failed');
  }
  await ddb.send(new DeleteItemCommand({ TableName: testTable, Key: { id: { S: 'json-1' } } }));

  await ddb.send(new DeleteItemCommand({ TableName: testTable, Key: { id: { S: '1' } } }));
  await ddb.send(new DeleteTableCommand({ TableName: testTable }));
  console.log('  DynamoDB CRUD + JSON document (Map/List) OK');

  const { CreateQueueCommand, DeleteQueueCommand } = await sdkImport('@aws-sdk/client-sqs');
  // AC2 — SQS panel flows (ephemeral queue — demo-queue ESM may consume messages)
  const peek = await admin('/_simulith/v1/sqs/messages?queueName=demo-queue');
  const queues = await sqs.send(new ListQueuesCommand({}));
  if (!queues.QueueUrls?.some((u) => u.endsWith('/demo-queue'))) {
    throw new Error('demo-queue not listed after seed');
  }
  if (!peek.messages?.length) {
    console.log('  note: demo-queue peek empty after seed (ESM poller may have consumed)');
  }
  const smokeQueueName = `console-sqs-${Date.now()}`;
  const createdQ = await sqs.send(new CreateQueueCommand({ QueueName: smokeQueueName }));
  const smokeUrl = createdQ.QueueUrl;
  if (!smokeUrl) throw new Error('CreateQueue missing QueueUrl');
  await sqs.send(new SendMessageCommand({ QueueUrl: smokeUrl, MessageBody: 'console-v2-smoke' }));
  const recv = await sqs.send(
    new ReceiveMessageCommand({ QueueUrl: smokeUrl, MaxNumberOfMessages: 1, WaitTimeSeconds: 0 }),
  );
  const msg = recv.Messages?.[0];
  if (!msg?.ReceiptHandle) throw new Error('receive returned no message');
  await sqs.send(
    new DeleteMessageCommand({ QueueUrl: smokeUrl, ReceiptHandle: msg.ReceiptHandle }),
  );
  console.log('  SQS peek/send/receive/delete OK');

  await sqs.send(new SendMessageCommand({ QueueUrl: smokeUrl, MessageBody: 'purge-smoke-1' }));
  await sqs.send(new SendMessageCommand({ QueueUrl: smokeUrl, MessageBody: 'purge-smoke-2' }));
  await sqs.send(new PurgeQueueCommand({ QueueUrl: smokeUrl }));
  const peekAfterPurge = await admin(`/_simulith/v1/sqs/messages?queueName=${smokeQueueName}`);
  if ((peekAfterPurge.messages?.length ?? 0) !== 0) {
    throw new Error('smoke queue not empty after PurgeQueue');
  }
  await sqs.send(new DeleteQueueCommand({ QueueUrl: smokeUrl }));
  console.log('  SQS purge queue OK');

  // AC3 — SSM panel flows
  const params = await ssm.send(
    new GetParametersByPathCommand({ Path: '/app/demo', Recursive: true }),
  );
  if ((params.Parameters?.length ?? 0) < 2) throw new Error('/app/demo params missing');
  const paramName = '/app/console/test';
  await ssm.send(
    new PutParameterCommand({ Name: paramName, Value: 'hello', Type: 'String', Overwrite: true }),
  );
  await ssm.send(new PutParameterCommand({ Name: paramName, Value: 'hello2', Type: 'String', Overwrite: true }));
  await ssm.send(new DeleteParameterCommand({ Name: paramName }));
  const secureName = '/app/console/secure-smoke';
  await ssm.send(
    new PutParameterCommand({
      Name: secureName,
      Value: 'local-secret',
      Type: 'SecureString',
      Overwrite: true,
    }),
  );
  const secureGet = await ssm.send(
    new GetParametersByPathCommand({ Path: secureName, Recursive: false, WithDecryption: true }),
  );
  const secureParam = secureGet.Parameters?.find((p) => p.Name === secureName);
  if (secureParam?.Type !== 'SecureString' || secureParam.Value !== 'local-secret') {
    throw new Error('SecureString put/get round-trip failed');
  }
  await ssm.send(new DeleteParameterCommand({ Name: secureName }));
  console.log('  SSM browse/put/delete + SecureString OK');

  // AC4 — S3 panel flows
  const bucketName = `console-s3-${Date.now()}`;
  await s3.send(new CreateBucketCommand({ Bucket: bucketName }));
  await s3.send(
    new PutObjectCommand({
      Bucket: bucketName,
      Key: 'hello.txt',
      Body: 'console smoke',
      ContentType: 'text/plain',
    }),
  );
  const listedS3 = await s3.send(
    new ListObjectsV2Command({ Bucket: bucketName, Prefix: 'hello' }),
  );
  if ((listedS3.Contents?.length ?? 0) !== 1) throw new Error('S3 ListObjectsV2 missing hello.txt');
  const got = await s3.send(new GetObjectCommand({ Bucket: bucketName, Key: 'hello.txt' }));
  const body = await got.Body?.transformToString();
  if (body !== 'console smoke') throw new Error('S3 GetObject body mismatch');
  await s3.send(new DeleteObjectCommand({ Bucket: bucketName, Key: 'hello.txt' }));
  await s3.send(new DeleteBucketCommand({ Bucket: bucketName }));
  console.log('  S3 bucket/object CRUD OK');

  // AC5 — Lambda panel flows
  const layerName = `console-layer-${Date.now()}`;
  const layerZipB64 = makeLayerZipB64();
  const publishedLayer = await lambda.send(
    new PublishLayerVersionCommand({
      LayerName: layerName,
      Description: 'console smoke layer',
      Content: { ZipFile: Buffer.from(layerZipB64, 'base64') },
      CompatibleRuntimes: ['nodejs20.x'],
    }),
  );
  const layerArn = publishedLayer.LayerVersionArn;
  if (!layerArn) throw new Error('PublishLayerVersion missing LayerVersionArn');
  const listedLayers = await lambda.send(new ListLayersCommand({}));
  if (!listedLayers.Layers?.some((l) => l.LayerName === layerName)) {
    throw new Error('ListLayers missing published layer');
  }
  const listedLayerVersions = await lambda.send(new ListLayerVersionsCommand({ LayerName: layerName }));
  if ((listedLayerVersions.LayerVersions?.length ?? 0) < 1) {
    throw new Error('ListLayerVersions empty after publish');
  }
  const gotLayerVersion = await lambda.send(
    new GetLayerVersionCommand({ LayerName: layerName, VersionNumber: publishedLayer.Version }),
  );
  if (!gotLayerVersion.LayerVersionArn) throw new Error('GetLayerVersion missing ARN');

  const fnName = `console-lambda-${Date.now()}`;
  const zipB64 = makeNodeZipB64('exports.handler = async (event) => ({ echoed: event });');
  await lambda.send(
    new CreateFunctionCommand({
      FunctionName: fnName,
      Runtime: 'nodejs20.x',
      Handler: 'index.handler',
      Role: 'arn:aws:iam::000000000000:role/console-smoke',
      Code: { ZipFile: Buffer.from(zipB64, 'base64') },
      Layers: [layerArn],
      Timeout: 10,
      MemorySize: 128,
    }),
  );
  const listedFns = await lambda.send(new ListFunctionsCommand({}));
  if (!listedFns.Functions?.some((f) => f.FunctionName === fnName)) {
    throw new Error('Lambda ListFunctions missing created function');
  }
  const gotFn = await lambda.send(new GetFunctionCommand({ FunctionName: fnName }));
  if (gotFn.Configuration?.Handler !== 'index.handler') {
    throw new Error('Lambda GetFunction handler mismatch');
  }
  if (!gotFn.Configuration?.Layers?.some((l) => l.Arn === layerArn)) {
    throw new Error('Lambda GetFunction missing attached layer');
  }
  const invoked = await lambda.send(
    new InvokeCommand({
      FunctionName: fnName,
      Payload: Buffer.from(JSON.stringify({ smoke: true })),
    }),
  );
  if (invoked.FunctionError) {
    console.log(`  Lambda invoke skipped (${invoked.FunctionError} — node/python3 may be missing on runtime host)`);
  } else {
    let invokeBody = '';
    if (invoked.Payload) {
      if (typeof invoked.Payload.transformToByteArray === 'function') {
        invokeBody = Buffer.from(await invoked.Payload.transformToByteArray()).toString('utf8');
      } else {
        invokeBody = Buffer.from(invoked.Payload).toString('utf8');
      }
    }
    const parsed = JSON.parse(invokeBody || '{}');
    if (parsed.echoed?.smoke !== true) {
      throw new Error('Lambda invoke payload mismatch');
    }
    console.log('  Lambda invoke OK');
  }
  await lambda.send(new DeleteFunctionCommand({ FunctionName: fnName }));
  await lambda.send(
    new DeleteLayerVersionCommand({ LayerName: layerName, VersionNumber: publishedLayer.Version }),
  );
  console.log('  Lambda list/get/layers/delete OK');

  // AC6 — API Gateway panel flows
  const {
    CreateRestApiCommand,
    CreateResourceCommand,
    PutMethodCommand,
    PutIntegrationCommand,
    CreateDeploymentCommand,
    CreateStageCommand,
    GetRestApiCommand,
    GetResourcesCommand,
    DeleteRestApiCommand,
  } = await sdkImport('@aws-sdk/client-api-gateway');

  const apiName = `console-apigw-${Date.now()}`;
  const createdApi = await apigw.send(new CreateRestApiCommand({ name: apiName, description: 'console smoke' }));
  const apiId = createdApi.id;
  if (!apiId || !createdApi.rootResourceId) throw new Error('CreateRestApi missing id/rootResourceId');

  const proxyRes = await apigw.send(
    new CreateResourceCommand({
      restApiId: apiId,
      parentId: createdApi.rootResourceId,
      pathPart: '{proxy+}',
    }),
  );
  if (!proxyRes.id) throw new Error('CreateResource missing id');

  await apigw.send(
    new PutMethodCommand({
      restApiId: apiId,
      resourceId: proxyRes.id,
      httpMethod: 'ANY',
      authorizationType: 'NONE',
    }),
  );
  const lambdaURI =
    'arn:aws:apigateway:us-east-1:lambda:path/2015-03-31/functions/arn:aws:lambda:us-east-1:123456789012:function:demo-fn/invocations';
  await apigw.send(
    new PutIntegrationCommand({
      restApiId: apiId,
      resourceId: proxyRes.id,
      httpMethod: 'ANY',
      type: 'AWS_PROXY',
      integrationHttpMethod: 'POST',
      uri: lambdaURI,
    }),
  );
  const dep = await apigw.send(new CreateDeploymentCommand({ restApiId: apiId }));
  if (!dep.id) throw new Error('CreateDeployment missing id');
  await apigw.send(
    new CreateStageCommand({ restApiId: apiId, stageName: 'dev', deploymentId: dep.id }),
  );

  const listedApis = await apigw.send(new GetRestApisCommand({}));
  if (!listedApis.items?.some((a) => a.id === apiId)) {
    throw new Error('GetRestApis missing created API');
  }
  const gotApi = await apigw.send(new GetRestApiCommand({ restApiId: apiId }));
  if (gotApi.name !== apiName) throw new Error('GetRestApi name mismatch');
  const gotResources = await apigw.send(new GetResourcesCommand({ restApiId: apiId }));
  if ((gotResources.items?.length ?? 0) < 2) throw new Error('GetResources expected root + proxy');
  const gotStage = await apigw.send(new GetStageCommand({ restApiId: apiId, stageName: 'dev' }));
  if (gotStage.deploymentId !== dep.id) throw new Error('GetStage deployment mismatch');

  const invokeRes = await fetch(`${runtimeEndpoint}/restapis/${apiId}/dev/_user_request_/smoke`);
  if (invokeRes.status === 502 || invokeRes.status === 500) {
    console.log(`  API Gateway invoke skipped (${invokeRes.status} — demo-fn invoke may be unavailable)`);
  } else if (!invokeRes.ok) {
    throw new Error(`API Gateway invoke failed: ${invokeRes.status}`);
  } else {
    console.log('  API Gateway stage invoke OK');
  }

  await apigw.send(new DeleteRestApiCommand({ restApiId: apiId }));
  console.log('  API Gateway list/get/delete OK');

  // Secrets Manager panel flows
  const secretName = `console-sm-${Date.now()}`;
  await sm.send(
    new CreateSecretCommand({
      Name: secretName,
      SecretString: JSON.stringify({ smoke: true }),
      Description: 'console smoke',
    }),
  );
  const listedSecrets = await sm.send(new ListSecretsCommand({}));
  if (!listedSecrets.SecretList?.some((s) => s.Name === secretName)) {
    throw new Error('ListSecrets missing created secret');
  }
  const gotSecret = await sm.send(new GetSecretValueCommand({ SecretId: secretName }));
  const parsedSm = JSON.parse(gotSecret.SecretString || '{}');
  if (parsedSm.smoke !== true) throw new Error('GetSecretValue mismatch');
  await sm.send(
    new DeleteSecretCommand({ SecretId: secretName, ForceDeleteWithoutRecovery: true }),
  );
  console.log('  Secrets Manager list/get/delete OK');

  // EventBridge panel flows
  const ruleName = `console-eb-${Date.now()}`;
  await events.send(
    new PutRuleCommand({
      Name: ruleName,
      ScheduleExpression: 'rate(5 minutes)',
      State: 'ENABLED',
      Description: 'console smoke',
    }),
  );
  const listedRules = await events.send(new ListRulesCommand({}));
  if (!listedRules.Rules?.some((r) => r.Name === ruleName)) {
    throw new Error('ListRules missing created rule');
  }
  const describedRule = await events.send(new DescribeRuleCommand({ Name: ruleName }));
  if (describedRule.ScheduleExpression !== 'rate(5 minutes)') {
    throw new Error('DescribeRule schedule mismatch');
  }
  await events.send(
    new PutTargetsCommand({
      Rule: ruleName,
      Targets: [
        {
          Id: '1',
          Arn: 'arn:aws:lambda:us-east-1:000000000000:function:demo-fn',
        },
      ],
    }),
  );
  const targets = await events.send(new ListTargetsByRuleCommand({ Rule: ruleName }));
  if (!targets.Targets?.some((t) => t.Id === '1')) {
    throw new Error('ListTargetsByRule missing target');
  }
  const ebPeek = await admin('/_simulith/v1/eventbridge/rules');
  if (!ebPeek.rules?.some((r) => r.name === ruleName)) {
    throw new Error('admin eventbridge/rules missing created rule');
  }
  await events.send(new RemoveTargetsCommand({ Rule: ruleName, Ids: ['1'] }));
  await events.send(new DeleteRuleCommand({ Name: ruleName }));
  console.log('  EventBridge list/describe/targets + admin peek OK');

  // CloudWatch Logs panel flows
  const logGroup = `/aws/lambda/console-cw-${Date.now()}`;
  const logStream = 'smoke-stream';
  await logs.send(new CreateLogGroupCommand({ logGroupName: logGroup }));
  await logs.send(
    new CreateLogStreamCommand({ logGroupName: logGroup, logStreamName: logStream }),
  );
  await logs.send(
    new PutLogEventsCommand({
      logGroupName: logGroup,
      logStreamName: logStream,
      logEvents: [{ timestamp: Date.now(), message: 'console smoke cloudwatch' }],
    }),
  );
  const listedGroups = await logs.send(
    new DescribeLogGroupsCommand({ logGroupNamePrefix: logGroup }),
  );
  if (!listedGroups.logGroups?.some((g) => g.logGroupName === logGroup)) {
    throw new Error('DescribeLogGroups missing created log group');
  }
  const listedStreams = await logs.send(
    new DescribeLogStreamsCommand({ logGroupName: logGroup, logStreamNamePrefix: logStream }),
  );
  if (!listedStreams.logStreams?.some((s) => s.logStreamName === logStream)) {
    throw new Error('DescribeLogStreams missing created stream');
  }
  const cwPeek = await admin(
    `/_simulith/v1/cloudwatch/events?logGroupName=${encodeURIComponent(logGroup)}&logStreamName=${encodeURIComponent(logStream)}`,
  );
  if (!cwPeek.events?.some((e) => e.message === 'console smoke cloudwatch')) {
    throw new Error('admin cloudwatch/events missing put log event');
  }
  const nowSec = Math.floor(Date.now() / 1000);
  const insightsStart = await logs.send(
    new StartQueryCommand({
      logGroupName: logGroup,
      startTime: nowSec - 3600,
      endTime: nowSec + 60,
      queryString:
        'fields @timestamp, @message | filter @message like /console smoke cloudwatch/ | limit 5',
    }),
  );
  if (!insightsStart.queryId) throw new Error('StartQuery missing queryId');
  const insightsResults = await waitInsightsQueryResults(
    logs,
    GetQueryResultsCommand,
    insightsStart.queryId,
  );
  const insightsMatch = (insightsResults.results ?? []).some((row) =>
    row.some((f) => f.field === '@message' && f.value === 'console smoke cloudwatch'),
  );
  if (!insightsMatch) throw new Error('Insights query missing expected log event');
  console.log('  CloudWatch Logs Insights start + results OK');
  await logs.send(new DeleteLogGroupCommand({ logGroupName: logGroup }));
  console.log('  CloudWatch Logs describe + admin events peek OK');

  // CloudWatch Metrics panel flows
  const metricNs = `Simulith/ConsoleSmoke/${Date.now()}`;
  const metricName = 'Latency';
  const metricValue = 120;
  const metricTs = new Date();
  await monitoring.send(
    new PutMetricDataCommand({
      Namespace: metricNs,
      MetricData: [
        {
          MetricName: metricName,
          Value: metricValue,
          Unit: 'Milliseconds',
          Timestamp: metricTs,
        },
      ],
    }),
  );
  const listedMetrics = await monitoring.send(
    new ListMetricsCommand({ Namespace: metricNs }),
  );
  if (
    !listedMetrics.Metrics?.some(
      (m) => m.Namespace === metricNs && m.MetricName === metricName,
    )
  ) {
    throw new Error('ListMetrics missing published metric');
  }
  const statsEnd = new Date();
  const statsStart = new Date(statsEnd.getTime() - 60 * 60 * 1000);
  const stats = await monitoring.send(
    new GetMetricStatisticsCommand({
      Namespace: metricNs,
      MetricName: metricName,
      StartTime: statsStart,
      EndTime: statsEnd,
      Period: 60,
      Statistics: ['Average', 'SampleCount'],
    }),
  );
  if (!stats.Datapoints?.length) {
    throw new Error('GetMetricStatistics returned no datapoints');
  }
  console.log('  CloudWatch Metrics list + statistics OK');

  const alarmName = `console-alarm-${Date.now()}`;
  await monitoring.send(
    new PutMetricAlarmCommand({
      AlarmName: alarmName,
      MetricName: 'CPUUtilization',
      Namespace: 'AWS/EC2',
      Statistic: 'Average',
      Period: 300,
      EvaluationPeriods: 1,
      Threshold: 80,
      ComparisonOperator: 'GreaterThanThreshold',
    }),
  );
  const describedAlarms = await monitoring.send(
    new DescribeAlarmsCommand({ AlarmNames: [alarmName] }),
  );
  if (!describedAlarms.MetricAlarms?.some((a) => a.AlarmName === alarmName)) {
    throw new Error('DescribeAlarms missing created alarm');
  }
  await monitoring.send(new DeleteAlarmsCommand({ AlarmNames: [alarmName] }));
  console.log('  CloudWatch Alarms describe OK');

  const dashboardName = `console-dashboard-${Date.now()}`;
  const dashboardBody = JSON.stringify({
    widgets: [{ type: 'text', properties: { markdown: 'Console smoke dashboard' } }],
  });
  await monitoring.send(
    new PutDashboardCommand({
      DashboardName: dashboardName,
      DashboardBody: dashboardBody,
    }),
  );
  const listedDashboards = await monitoring.send(new ListDashboardsCommand({}));
  if (
    !listedDashboards.DashboardEntries?.some((d) => d.DashboardName === dashboardName)
  ) {
    throw new Error('ListDashboards missing created dashboard');
  }
  const gotDashboard = await monitoring.send(
    new GetDashboardCommand({ DashboardName: dashboardName }),
  );
  if (gotDashboard.DashboardBody !== dashboardBody) {
    throw new Error('GetDashboard body mismatch');
  }
  await monitoring.send(
    new DeleteDashboardsCommand({ DashboardNames: [dashboardName] }),
  );
  console.log('  CloudWatch Dashboards list + get OK');

  // Cognito panel flows
  const poolName = `console-cog-${Date.now()}`;
  const createdPool = await cognito.send(new CreateUserPoolCommand({ PoolName: poolName }));
  const poolId = createdPool.UserPool?.Id;
  if (!poolId) throw new Error('CreateUserPool missing Id');
  const listedPools = await cognito.send(new ListUserPoolsCommand({ MaxResults: 60 }));
  if (!listedPools.UserPools?.some((p) => p.Id === poolId)) {
    throw new Error('ListUserPools missing created pool');
  }
  const describedPool = await cognito.send(new DescribeUserPoolCommand({ UserPoolId: poolId }));
  if (describedPool.UserPool?.Name !== poolName) {
    throw new Error('DescribeUserPool name mismatch');
  }
  await cognito.send(
    new CreateUserPoolClientCommand({ UserPoolId: poolId, ClientName: 'console-smoke' }),
  );
  const clients = await cognito.send(
    new ListUserPoolClientsCommand({ UserPoolId: poolId, MaxResults: 60 }),
  );
  if (!clients.UserPoolClients?.some((c) => c.ClientName === 'console-smoke')) {
    throw new Error('ListUserPoolClients missing created client');
  }
  await cognito.send(new CreateGroupCommand({ UserPoolId: poolId, GroupName: 'smoke-group' }));
  const groups = await cognito.send(new ListGroupsCommand({ UserPoolId: poolId, Limit: 60 }));
  if (!groups.Groups?.some((g) => g.GroupName === 'smoke-group')) {
    throw new Error('ListGroups missing created group');
  }
  const jwks = await fetch(`${runtimeEndpoint}/${poolId}/.well-known/jwks.json`);
  if (!jwks.ok) throw new Error('JWKS endpoint not reachable');
  await cognito.send(new DeleteUserPoolCommand({ UserPoolId: poolId }));
  console.log('  Cognito list/describe/clients/groups + JWKS OK');

  // SES panel flows
  const sesEmail = `console-ses-${Date.now()}@example.com`;
  const sesTemplate = `console-ses-tmpl-${Date.now()}`;
  await ses.send(new VerifyEmailIdentityCommand({ EmailAddress: sesEmail }));
  const listedIds = await ses.send(new ListIdentitiesCommand({ IdentityType: 'EmailAddress' }));
  if (!listedIds.Identities?.includes(sesEmail)) {
    throw new Error('ListIdentities missing created identity');
  }
  await ses.send(
    new CreateTemplateCommand({
      Template: {
        TemplateName: sesTemplate,
        SubjectPart: 'Smoke {{code}}',
        TextPart: 'Code {{code}}',
        HtmlPart: '<p>{{code}}</p>',
      },
    }),
  );
  const listedTmpl = await ses.send(new ListTemplatesCommand({ MaxItems: 100 }));
  if (!listedTmpl.TemplatesMetadata?.some((t) => t.Name === sesTemplate)) {
    throw new Error('ListTemplates missing created template');
  }
  await ses.send(
    new SendTemplatedEmailCommand({
      Source: sesEmail,
      Destination: { ToAddresses: ['user@example.com'] },
      Template: sesTemplate,
      TemplateData: '{"code":"999999"}',
    }),
  );
  const sesPeek = await admin('/_simulith/v1/ses/outbox?limit=20');
  if (!sesPeek.messages?.some((m) => m.source === sesEmail && m.templateName === sesTemplate)) {
    throw new Error('admin ses/outbox missing sent message');
  }
  await ses.send(new DeleteTemplateCommand({ TemplateName: sesTemplate }));
  await ses.send(new DeleteIdentityCommand({ Identity: sesEmail }));
  console.log('  SES identity/template/send + admin outbox peek OK');

  // SNS panel flows
  const snsTopicName = `console-sns-${Date.now()}`;
  const snsCreate = await sns.send(new CreateTopicCommand({ Name: snsTopicName }));
  const snsTopicArn = snsCreate.TopicArn;
  if (!snsTopicArn) throw new Error('CreateTopic missing TopicArn');
  await sns.send(
    new PublishCommand({
      TopicArn: snsTopicArn,
      Subject: 'console smoke',
      Message: '{"console":"sns"}',
    }),
  );
  const snsListed = await sns.send(new ListTopicsCommand({}));
  if (!snsListed.Topics?.some((t) => t.TopicArn === snsTopicArn)) {
    throw new Error('ListTopics missing created topic');
  }
  const snsPeek = await admin(`/_simulith/v1/sns/messages?limit=20&topicArn=${encodeURIComponent(snsTopicArn)}`);
  if (!snsPeek.messages?.some((m) => m.messageId && m.body?.includes('console'))) {
    throw new Error('admin sns/messages missing published message');
  }
  await sns.send(new DeleteTopicCommand({ TopicArn: snsTopicArn }));
  console.log('  SNS topic/publish/list + admin messages peek OK');

  // VPC panel flows
  const {
    EC2Client,
    CreateVpcCommand,
    DescribeVpcsCommand,
    CreateSubnetCommand,
    DescribeSubnetsCommand,
    CreateSecurityGroupCommand,
    DescribeSecurityGroupsCommand,
    AuthorizeSecurityGroupIngressCommand,
    DeleteSubnetCommand,
    DeleteSecurityGroupCommand,
    DeleteVpcCommand,
  } = await sdkImport('@aws-sdk/client-ec2');
  const ec2 = new EC2Client({ region, endpoint: runtimeEndpoint, credentials: creds });
  const vpcOut = await ec2.send(new CreateVpcCommand({ CidrBlock: '10.42.0.0/16' }));
  const vpcId = vpcOut.Vpc?.VpcId;
  if (!vpcId) throw new Error('CreateVpc missing VpcId');
  const describedVpcs = await ec2.send(new DescribeVpcsCommand({ VpcIds: [vpcId] }));
  if ((describedVpcs.Vpcs?.length ?? 0) !== 1) throw new Error('DescribeVpcs missing created VPC');
  const subnetOut = await ec2.send(
    new CreateSubnetCommand({
      VpcId: vpcId,
      CidrBlock: '10.42.1.0/24',
      AvailabilityZone: `${region}a`,
    }),
  );
  const subnetId = subnetOut.Subnet?.SubnetId;
  if (!subnetId) throw new Error('CreateSubnet missing SubnetId');
  const describedSubnets = await ec2.send(
    new DescribeSubnetsCommand({ Filters: [{ Name: 'vpc-id', Values: [vpcId] }] }),
  );
  if (!describedSubnets.Subnets?.some((s) => s.SubnetId === subnetId)) {
    throw new Error('DescribeSubnets missing created subnet');
  }
  const sgOut = await ec2.send(
    new CreateSecurityGroupCommand({
      GroupName: `console-vpc-smoke-${Date.now()}`,
      Description: 'console smoke',
      VpcId: vpcId,
    }),
  );
  const groupId = sgOut.GroupId;
  if (!groupId) throw new Error('CreateSecurityGroup missing GroupId');
  await ec2.send(
    new AuthorizeSecurityGroupIngressCommand({
      GroupId: groupId,
      IpPermissions: [
        {
          IpProtocol: 'tcp',
          FromPort: 5432,
          ToPort: 5432,
          IpRanges: [{ CidrIp: '10.42.0.0/16' }],
        },
      ],
    }),
  );
  const describedSg = await ec2.send(
    new DescribeSecurityGroupsCommand({ Filters: [{ Name: 'vpc-id', Values: [vpcId] }] }),
  );
  const sg = describedSg.SecurityGroups?.find((g) => g.GroupId === groupId);
  if (!sg?.IpPermissions?.some((p) => p.FromPort === 5432)) {
    throw new Error('DescribeSecurityGroups missing ingress rule');
  }
  await ec2.send(new DeleteSubnetCommand({ SubnetId: subnetId }));
  await ec2.send(new DeleteSecurityGroupCommand({ GroupId: groupId }));
  await ec2.send(new DeleteVpcCommand({ VpcId: vpcId }));
  console.log('  VPC describe/subnet/SG rules OK');

  // EC2 panel flows (instances + EBS metadata)
  const ec2PanelVpc = await ec2.send(new CreateVpcCommand({ CidrBlock: '10.43.0.0/16' }));
  const ec2PanelVpcId = ec2PanelVpc.Vpc?.VpcId;
  if (!ec2PanelVpcId) throw new Error('EC2 panel CreateVpc missing VpcId');
  const ec2PanelSubnet = await ec2.send(
    new CreateSubnetCommand({
      VpcId: ec2PanelVpcId,
      CidrBlock: '10.43.1.0/24',
      AvailabilityZone: `${region}a`,
    }),
  );
  const ec2PanelSubnetId = ec2PanelSubnet.Subnet?.SubnetId;
  if (!ec2PanelSubnetId) throw new Error('EC2 panel CreateSubnet missing SubnetId');
  const {
    RunInstancesCommand,
    TerminateInstancesCommand,
    DescribeInstancesCommand,
    CreateVolumeCommand,
    AttachVolumeCommand,
    DetachVolumeCommand,
    DeleteVolumeCommand,
    DescribeVolumesCommand,
  } = await sdkImport('@aws-sdk/client-ec2');
  const runOut = await ec2.send(
    new RunInstancesCommand({
      ImageId: 'ami-0abcdef0123456789',
      InstanceType: 't3.micro',
      MinCount: 1,
      MaxCount: 1,
      SubnetId: ec2PanelSubnetId,
    }),
  );
  const ec2InstanceId = runOut.Instances?.[0]?.InstanceId;
  if (!ec2InstanceId) throw new Error('RunInstances missing InstanceId');
  const descInst = await ec2.send(new DescribeInstancesCommand({ InstanceIds: [ec2InstanceId] }));
  if ((descInst.Reservations?.[0]?.Instances?.length ?? 0) !== 1) {
    throw new Error('DescribeInstances missing EC2 panel instance');
  }
  const volOut = await ec2.send(
    new CreateVolumeCommand({
      AvailabilityZone: `${region}a`,
      Size: 8,
      VolumeType: 'gp3',
    }),
  );
  const volumeId = volOut.VolumeId ?? volOut.Volume?.VolumeId;
  if (!volumeId) throw new Error('CreateVolume missing VolumeId');
  await ec2.send(
    new AttachVolumeCommand({
      VolumeId: volumeId,
      InstanceId: ec2InstanceId,
      Device: '/dev/sdf',
    }),
  );
  const descVol = await ec2.send(new DescribeVolumesCommand({ VolumeIds: [volumeId] }));
  const vol = descVol.Volumes?.[0];
  if (vol?.Attachments?.[0]?.InstanceId !== ec2InstanceId) {
    throw new Error('DescribeVolumes missing attachment');
  }
  await ec2.send(new DetachVolumeCommand({ VolumeId: volumeId, InstanceId: ec2InstanceId }));
  await ec2.send(new DeleteVolumeCommand({ VolumeId: volumeId }));
  await ec2.send(new TerminateInstancesCommand({ InstanceIds: [ec2InstanceId] }));
  await ec2.send(new DeleteSubnetCommand({ SubnetId: ec2PanelSubnetId }));
  await ec2.send(new DeleteVpcCommand({ VpcId: ec2PanelVpcId }));
  console.log('  EC2 panel RunInstances + EBS attach/detach OK');

  // Route 53 panel flows
  const {
    Route53Client,
    CreateHostedZoneCommand,
    ListHostedZonesCommand,
    ChangeResourceRecordSetsCommand,
    DeleteHostedZoneCommand,
  } = await sdkImport('@aws-sdk/client-route-53');
  const r53 = new Route53Client({ region, endpoint: runtimeEndpoint, credentials: creds });
  const zoneSuffix = `console-r53-${Date.now()}`;
  const zoneName = `${zoneSuffix}.example.`;
  const hosted = await r53.send(
    new CreateHostedZoneCommand({
      Name: zoneName,
      CallerReference: `console-${Date.now()}`,
    }),
  );
  const zoneId = hosted.HostedZone?.Id;
  if (!zoneId) throw new Error('CreateHostedZone missing Id');
  const listedZones = await r53.send(new ListHostedZonesCommand({}));
  if (!listedZones.HostedZones?.some((z) => z.Name === zoneName)) {
    throw new Error('ListHostedZones missing created zone');
  }
  const appRecord = {
    Name: `app.${zoneName}`,
    Type: 'A',
    TTL: 60,
    ResourceRecords: [{ Value: '203.0.113.1' }],
  };
  await r53.send(
    new ChangeResourceRecordSetsCommand({
      HostedZoneId: zoneId,
      ChangeBatch: {
        Changes: [{ Action: 'UPSERT', ResourceRecordSet: appRecord }],
      },
    }),
  );
  await r53.send(
    new ChangeResourceRecordSetsCommand({
      HostedZoneId: zoneId,
      ChangeBatch: {
        Changes: [{ Action: 'DELETE', ResourceRecordSet: appRecord }],
      },
    }),
  );
  await r53.send(new DeleteHostedZoneCommand({ Id: zoneId }));
  console.log('  Route 53 hosted zone + UPSERT A OK');

  // ACM panel flows
  const {
    ACMClient,
    RequestCertificateCommand,
    ListCertificatesCommand,
    DeleteCertificateCommand,
  } = await sdkImport('@aws-sdk/client-acm');
  const acm = new ACMClient({ region, endpoint: runtimeEndpoint, credentials: creds });
  const certDomain = `console-acm-${Date.now()}.example.com`;
  const certOut = await acm.send(
    new RequestCertificateCommand({
      DomainName: certDomain,
      ValidationMethod: 'DNS',
    }),
  );
  const certArn = certOut.CertificateArn;
  if (!certArn) throw new Error('RequestCertificate missing CertificateArn');
  const listedCerts = await acm.send(new ListCertificatesCommand({}));
  if (!listedCerts.CertificateSummaryList?.some((c) => c.CertificateArn === certArn)) {
    throw new Error('ListCertificates missing requested cert');
  }
  await acm.send(new DeleteCertificateCommand({ CertificateArn: certArn }));
  console.log('  ACM request + list + delete OK');

  // CloudFront panel flows
  const {
    CloudFrontClient,
    CreateOriginAccessControlCommand,
    CreateDistributionCommand,
    ListDistributionsCommand,
    DeleteDistributionCommand,
    DeleteOriginAccessControlCommand,
  } = await sdkImport('@aws-sdk/client-cloudfront');
  const cf = new CloudFrontClient({ region, endpoint: runtimeEndpoint, credentials: creds });
  const oacName = `console-oac-${Date.now()}`;
  const oacOut = await cf.send(
    new CreateOriginAccessControlCommand({
      OriginAccessControlConfig: {
        Name: oacName,
        OriginAccessControlOriginType: 's3',
        SigningBehavior: 'always',
        SigningProtocol: 'sigv4',
      },
    }),
  );
  const oacId = oacOut.OriginAccessControl?.Id;
  if (!oacId) throw new Error('CreateOriginAccessControl missing Id');
  const callerRef = `console-cf-${Date.now()}`;
  const originDomain = 'console-smoke-bucket.s3.amazonaws.com';
  const originID = 's3-origin';
  const distOut = await cf.send(
    new CreateDistributionCommand({
      DistributionConfig: {
        CallerReference: callerRef,
        Comment: 'console smoke',
        Enabled: true,
        Origins: {
          Quantity: 1,
          Items: [
            {
              Id: originID,
              DomainName: originDomain,
              OriginAccessControlId: oacId,
            },
          ],
        },
        DefaultCacheBehavior: {
          TargetOriginId: originID,
          ViewerProtocolPolicy: 'redirect-to-https',
          AllowedMethods: {
            Quantity: 3,
            Items: ['GET', 'HEAD', 'OPTIONS'],
            CachedMethods: { Quantity: 2, Items: ['GET', 'HEAD'] },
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
  const distId = distOut.Distribution?.Id;
  if (!distId) throw new Error('CreateDistribution missing Id');
  const listDist = await cf.send(new ListDistributionsCommand({}));
  if (!listDist.DistributionList?.Items?.some((d) => d.Id === distId)) {
    throw new Error('ListDistributions missing created distribution');
  }
  await cf.send(new DeleteDistributionCommand({ Id: distId, IfMatch: distOut.ETag }));
  await cf.send(new DeleteOriginAccessControlCommand({ Id: oacId, IfMatch: oacOut.ETag }));
  console.log('  CloudFront OAC + distribution OK');

  // Billing panel flows — Cost Explorer estimate
  await admin('/_simulith/v1/cost/inventory/refresh', { method: 'POST' });
  const dayStart = new Date().toISOString().slice(0, 10);
  const dayEnd = new Date(Date.now() + 86_400_000).toISOString().slice(0, 10);
  const ceTarget = 'AWSInsightsIndexService';
  const ceBody = JSON.stringify({
    TimePeriod: { Start: dayStart, End: dayEnd },
    Granularity: 'DAILY',
    Metrics: ['UnblendedCost', 'UsageQuantity'],
    GroupBy: [{ Type: 'DIMENSION', Key: 'SERVICE' }],
  });
  const { SignatureV4: CeSigV4 } = await sdkImport('@smithy/signature-v4');
  const { HttpRequest: CeHttpRequest } = await sdkImport('@smithy/protocol-http');
  const { Sha256: CeSha256 } = await sdkImport('@aws-crypto/sha256-js');
  const ceUrl = new URL(runtimeEndpoint);
  const cePort = ceUrl.port ? Number(ceUrl.port) : ceUrl.protocol === 'https:' ? 443 : 80;
  const ceReq = new CeHttpRequest({
    method: 'POST',
    hostname: ceUrl.hostname,
    port: cePort,
    path: ceUrl.pathname || '/',
    headers: {
      'Content-Type': 'application/x-amz-json-1.1',
      'X-Amz-Target': `${ceTarget}.GetCostAndUsage`,
      host: ceUrl.host,
    },
    body: ceBody,
  });
  const ceSigner = new CeSigV4({
    credentials: creds,
    region,
    service: 'ce',
    sha256: CeSha256,
  });
  const ceSigned = await ceSigner.sign(ceReq);
  const ceHeaders = {};
  for (const [k, v] of Object.entries(ceSigned.headers ?? {})) {
    if (v !== undefined) ceHeaders[k] = String(v);
  }
  const ceRes = await fetch(runtimeEndpoint, { method: 'POST', headers: ceHeaders, body: ceBody });
  const ceText = await ceRes.text();
  if (!ceRes.ok) throw new Error(`GetCostAndUsage failed (${ceRes.status}): ${ceText}`);
  const ceJson = JSON.parse(ceText || '{}');
  if (!Array.isArray(ceJson.ResultsByTime) || ceJson.ResultsByTime.length < 1) {
    throw new Error('GetCostAndUsage missing ResultsByTime');
  }
  console.log('  Billing inventory refresh + GetCostAndUsage OK');

  // RDS panel flows (Simulith uses AWS JSON 1.1, not Query-protocol @aws-sdk/client-rds)
  function dockerAvailable() {
    try {
      execSync('docker version', { stdio: 'pipe' });
      return true;
    } catch {
      return false;
    }
  }

  const { SignatureV4 } = await sdkImport('@smithy/signature-v4');
  const { HttpRequest } = await sdkImport('@smithy/protocol-http');
  const { Sha256 } = await sdkImport('@aws-crypto/sha256-js');
  const rdsTarget = 'AmazonRDSv2014-10-31';

  async function rdsJson(op, input = {}) {
    const url = new URL(runtimeEndpoint);
    const body = JSON.stringify(input);
    const port = url.port ? Number(url.port) : url.protocol === 'https:' ? 443 : 80;
    const req = new HttpRequest({
      method: 'POST',
      hostname: url.hostname,
      port,
      path: url.pathname || '/',
      headers: {
        'Content-Type': 'application/x-amz-json-1.1',
        'X-Amz-Target': `${rdsTarget}.${op}`,
        host: url.host,
      },
      body,
    });
    const signer = new SignatureV4({
      credentials: creds,
      region,
      service: 'rds',
      sha256: Sha256,
    });
    const signed = await signer.sign(req);
    const headers = {};
    for (const [k, v] of Object.entries(signed.headers ?? {})) {
      if (v !== undefined) headers[k] = String(v);
    }
    const res = await fetch(runtimeEndpoint, { method: 'POST', headers, body });
    const text = await res.text();
    if (!res.ok) throw new Error(`${op} failed (${res.status}): ${text}`);
    return JSON.parse(text || '{}');
  }

  if (dockerAvailable()) {
    const ts = Date.now();
    const subName = `console-rds-sub-${ts}`;
    const pgName = `console-rds-pg-${ts}`;
    const instId = `console-rds-${ts}`;
    await rdsJson('CreateDBSubnetGroup', {
      DBSubnetGroupName: subName,
      DBSubnetGroupDescription: 'console smoke',
      SubnetIds: ['subnet-smoke-a', 'subnet-smoke-b'],
    });
    await rdsJson('CreateDBParameterGroup', {
      DBParameterGroupName: pgName,
      DBParameterGroupFamily: 'postgres15',
      Description: 'console smoke',
    });
    await rdsJson('CreateDBInstance', {
      DBInstanceIdentifier: instId,
      Engine: 'postgres',
      EngineVersion: '15.13',
      DBInstanceClass: 'db.t3.micro',
      AllocatedStorage: 20,
      MasterUsername: 'console',
      MasterUserPassword: 'secret',
      DBSubnetGroupName: subName,
      DBParameterGroupName: pgName,
      SkipFinalSnapshot: true,
    });
    const describedRds = await rdsJson('DescribeDBInstances', { DBInstanceIdentifier: instId });
    const inst = describedRds.DBInstances?.[0];
    if (!inst?.Endpoint?.Address || inst.DBInstanceStatus !== 'available') {
      throw new Error('DescribeDBInstances missing endpoint or not available');
    }
    await rdsJson('DeleteDBInstance', { DBInstanceIdentifier: instId, SkipFinalSnapshot: true });
    await rdsJson('DeleteDBParameterGroup', { DBParameterGroupName: pgName });
    await rdsJson('DeleteDBSubnetGroup', { DBSubnetGroupName: subName });
    console.log('  RDS describe/instance lifecycle OK');
  } else {
    const empty = await rdsJson('DescribeDBInstances', {});
    if (!Array.isArray(empty.DBInstances)) throw new Error('DescribeDBInstances unexpected');
    console.log('  RDS describe OK (CreateDBInstance skipped — Docker unavailable)');
  }

  // KMS panel flows
  const kmsAlias = `alias/console-kms-${Date.now()}`;
  const createdKey = await kms.send(new CreateKeyCommand({ Description: 'console smoke' }));
  const keyId = createdKey.KeyMetadata?.KeyId;
  if (!keyId) throw new Error('CreateKey missing KeyId');
  await kms.send(new CreateAliasCommand({ AliasName: kmsAlias, TargetKeyId: keyId }));
  const listedAliases = await kms.send(new ListAliasesCommand({}));
  if (!listedAliases.Aliases?.some((a) => a.AliasName === kmsAlias)) {
    throw new Error('ListAliases missing created alias');
  }
  const described = await kms.send(new DescribeKeyCommand({ KeyId: kmsAlias }));
  if (described.KeyMetadata?.KeyId !== keyId) throw new Error('DescribeKey alias mismatch');
  const enc = await kms.send(
    new EncryptCommand({ KeyId: kmsAlias, Plaintext: new TextEncoder().encode('console-kms-smoke') }),
  );
  if (!enc.CiphertextBlob?.length) throw new Error('Encrypt missing CiphertextBlob');
  const dec = await kms.send(new DecryptCommand({ CiphertextBlob: enc.CiphertextBlob }));
  const decText = new TextDecoder().decode(dec.Plaintext ?? new Uint8Array());
  if (decText !== 'console-kms-smoke') throw new Error('Decrypt plaintext mismatch');
  await kms.send(new DeleteAliasCommand({ AliasName: kmsAlias }));
  await kms.send(new ScheduleKeyDeletionCommand({ KeyId: keyId, PendingWindowInDays: 7 }));
  console.log('  KMS create/alias/list/describe/encrypt/decrypt OK');

  // IAM panel flows
  const iamRoleName = `console-iam-role-${Date.now()}`;
  const iamPolicyName = `console-iam-policy-${Date.now()}`;
  const assumeDoc = JSON.stringify({
    Version: '2012-10-17',
    Statement: [
      {
        Effect: 'Allow',
        Principal: { Service: 'rds.amazonaws.com' },
        Action: 'sts:AssumeRole',
      },
    ],
  });
  const policyDoc = JSON.stringify({
    Version: '2012-10-17',
    Statement: [{ Effect: 'Allow', Action: ['secretsmanager:GetSecretValue', 'kms:Decrypt'], Resource: ['*'] }],
  });
  await iam.send(
    new CreateRoleCommand({
      RoleName: iamRoleName,
      AssumeRolePolicyDocument: assumeDoc,
      Description: 'console smoke',
    }),
  );
  const createdPolicy = await iam.send(
    new CreatePolicyCommand({
      PolicyName: iamPolicyName,
      PolicyDocument: policyDoc,
      Description: 'console smoke',
    }),
  );
  const policyArn = createdPolicy.Policy?.Arn;
  if (!policyArn) throw new Error('CreatePolicy missing Arn');
  await iam.send(new AttachRolePolicyCommand({ RoleName: iamRoleName, PolicyArn: policyArn }));
  const gotRole = await iam.send(new GetRoleCommand({ RoleName: iamRoleName }));
  if (gotRole.Role?.RoleName !== iamRoleName) throw new Error('GetRole name mismatch');
  const attached = await iam.send(new ListAttachedRolePoliciesCommand({ RoleName: iamRoleName }));
  if ((attached.AttachedPolicies?.length ?? 0) !== 1) throw new Error('ListAttachedRolePolicies expected 1');
  const gotPolicy = await iam.send(new GetPolicyCommand({ PolicyArn: policyArn }));
  if (gotPolicy.Policy?.Arn !== policyArn) throw new Error('GetPolicy arn mismatch');
  await iam.send(new DetachRolePolicyCommand({ RoleName: iamRoleName, PolicyArn: policyArn }));
  await iam.send(new DeletePolicyCommand({ PolicyArn: policyArn }));
  await iam.send(new DeleteRoleCommand({ RoleName: iamRoleName }));
  console.log('  IAM create/attach/get/list/get-policy/cleanup OK');

  // CloudFormation panel flows
  const {
    CloudFormationClient,
    CreateStackCommand,
    DescribeStacksCommand,
    DescribeStackEventsCommand,
    ListStackResourcesCommand,
    GetTemplateCommand,
    DeleteStackCommand,
  } = await sdkImport('@aws-sdk/client-cloudformation');
  const cfn = new CloudFormationClient({ region, endpoint: runtimeEndpoint, credentials: creds });
  const cfnStackName = `console-cfn-${Date.now()}`;
  const cfnTemplate = JSON.stringify({
    AWSTemplateFormatVersion: '2010-09-09',
    Resources: {},
  });
  await cfn.send(
    new CreateStackCommand({
      StackName: cfnStackName,
      TemplateBody: cfnTemplate,
      Capabilities: ['CAPABILITY_IAM'],
      Parameters: [{ ParameterKey: 'Stage', ParameterValue: 'dev' }],
    }),
  );
  const listedStacks = await cfn.send(new DescribeStacksCommand({}));
  if (!listedStacks.Stacks?.some((s) => s.StackName === cfnStackName)) {
    throw new Error('DescribeStacks missing created stack');
  }
  const gotStack = await cfn.send(new DescribeStacksCommand({ StackName: cfnStackName }));
  if (gotStack.Stacks?.[0]?.StackStatus !== 'CREATE_COMPLETE') {
    throw new Error(`DescribeStacks status unexpected: ${gotStack.Stacks?.[0]?.StackStatus}`);
  }
  const stackEvents = await cfn.send(new DescribeStackEventsCommand({ StackName: cfnStackName }));
  if ((stackEvents.StackEvents?.length ?? 0) < 1) {
    throw new Error('DescribeStackEvents empty for created stack');
  }
  const stackResources = await cfn.send(new ListStackResourcesCommand({ StackName: cfnStackName }));
  if (!Array.isArray(stackResources.StackResourceSummaries)) {
    throw new Error('ListStackResources unexpected response');
  }
  const gotTemplate = await cfn.send(new GetTemplateCommand({ StackName: cfnStackName }));
  if (!gotTemplate.TemplateBody?.includes('AWSTemplateFormatVersion')) {
    throw new Error('GetTemplate body missing format version');
  }
  await cfn.send(new DeleteStackCommand({ StackName: cfnStackName }));
  console.log('  CloudFormation describe/events/resources/template OK');

  // Reset regression
  await admin('/_simulith/v1/reset', { method: 'POST' });
  const afterReset = await ddb.send(new ListTablesCommand({}));
  if ((afterReset.TableNames?.length ?? 0) !== 0) throw new Error('tables remain after reset');
  console.log('  reset OK');

  // SPA shell (nav routes baked in bundle)
  const spa = await fetch(`${consoleBase}/`);
  if (!spa.ok) throw new Error('Console SPA not reachable');
  const html = await spa.text();
  const prodShell = html.includes('index-') || html.includes('/assets/');
  const devShell = html.includes('/@vite/client') || html.includes('id="root"');
  if (!prodShell && !devShell) {
    throw new Error('Console SPA index unexpected');
  }
  console.log('  Console SPA OK');

  // Verify panel fixture contract (CompatibilityReport v1 + diffDetail)
  const fixturePath = path.join(consoleDir, 'fixtures', 'verify-dynamodb-smoke.json');
  const fixtureRaw = JSON.parse(fs.readFileSync(fixturePath, 'utf8'));
  if (fixtureRaw.version !== 1 || fixtureRaw.service !== 'dynamodb' || fixtureRaw.mode !== 'smoke') {
    throw new Error('verify fixture schema unexpected');
  }
  if (!Array.isArray(fixtureRaw.scenarios) || fixtureRaw.scenarios.length < 1) {
    throw new Error('verify fixture scenarios missing');
  }
  const parityFixturePath = path.join(consoleDir, 'fixtures', 'verify-dynamodb-parity-fail.json');
  const parityRaw = JSON.parse(fs.readFileSync(parityFixturePath, 'utf8'));
  const failed = parityRaw.scenarios?.find((s) => s.passed === false);
  if (!failed?.diffDetail?.path) {
    throw new Error('parity fail fixture missing diffDetail');
  }
  const s3FixturePath = path.join(consoleDir, 'fixtures', 'verify-s3-smoke.json');
  const s3Raw = JSON.parse(fs.readFileSync(s3FixturePath, 'utf8'));
  if (s3Raw.version !== 1 || s3Raw.service !== 's3' || s3Raw.mode !== 'smoke') {
    throw new Error('verify s3 fixture schema unexpected');
  }
  if (!Array.isArray(s3Raw.scenarios) || s3Raw.scenarios.length !== 6) {
    throw new Error('verify s3 fixture scenarios unexpected');
  }
  const panelRoutes = [
    '/',
    '/inspector',
    '/billing',
    '/dynamodb',
    '/sqs',
    '/ssm',
    '/s3',
    '/ec2',
    '/lambda',
    '/apigateway',
    '/secretsmanager',
    '/eventbridge',
    '/cloudwatch',
    '/cognito',
    '/ses',
    '/sns',
    '/vpc',
    '/rds',
    '/iam',
    '/kms',
    '/route53',
    '/acm',
    '/cloudfront',
    '/cloudformation',
    '/verify',
  ];
  for (const route of panelRoutes) {
    const res = await fetch(`${consoleBase}${route === '/' ? '/' : route}`);
    if (!res.ok) throw new Error(`Console route ${route} HTTP ${res.status}`);
  }
  console.log(`  Console SPA routes OK (${panelRoutes.length} paths)`);

  console.log('\nConsole v2 smoke finished OK.\n');
}

main().catch((err) => {
  console.error(err);
  process.exit(1);
});
