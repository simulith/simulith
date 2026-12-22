import {
  CopyObjectCommand,
  CreateBucketCommand,
  DeleteBucketCommand,
  DeleteBucketCorsCommand,
  DeleteBucketEncryptionCommand,
  DeleteBucketPolicyCommand,
  DeleteBucketTaggingCommand,
  DeleteObjectCommand,
  DeleteObjectsCommand,
  GetBucketCorsCommand,
  GetBucketEncryptionCommand,
  GetBucketPolicyCommand,
  GetBucketTaggingCommand,
  GetBucketVersioningCommand,
  GetPublicAccessBlockCommand,
  GetObjectCommand,
  ListBucketsCommand,
  ListObjectsV2Command,
  PutBucketCorsCommand,
  PutBucketEncryptionCommand,
  PutBucketPolicyCommand,
  PutBucketTaggingCommand,
  PutBucketVersioningCommand,
  PutPublicAccessBlockCommand,
  PutObjectCommand,
  CreateMultipartUploadCommand,
  UploadPartCommand,
  CompleteMultipartUploadCommand,
  AbortMultipartUploadCommand,
  S3Client,
  type CORSRule,
} from '@aws-sdk/client-s3';
import { awsCredentials, awsRegion, runtimeEndpoint } from '../config';

const client = new S3Client({
  region: awsRegion,
  endpoint: runtimeEndpoint(),
  credentials: awsCredentials,
  forcePathStyle: true,
});

export type BucketInfo = {
  name: string;
  createdAt?: Date;
};

export type ObjectInfo = {
  key: string;
  size: number;
  lastModified?: Date;
  etag?: string;
};

export type ObjectListPage = {
  objects: ObjectInfo[];
  continuationToken?: string;
  isTruncated: boolean;
};

export type ObjectBrowseEntry =
  | { kind: 'folder'; prefix: string }
  | { kind: 'object'; object: ObjectInfo };

export type ObjectBrowsePage = {
  entries: ObjectBrowseEntry[];
  continuationToken?: string;
  isTruncated: boolean;
};

export async function listBuckets(): Promise<BucketInfo[]> {
  const out = await client.send(new ListBucketsCommand({}));
  return (out.Buckets ?? [])
    .map((b) => ({
      name: b.Name ?? '',
      createdAt: b.CreationDate,
    }))
    .filter((b) => b.name !== '')
    .sort((a, b) => a.name.localeCompare(b.name));
}

export async function createBucket(name: string): Promise<void> {
  await client.send(new CreateBucketCommand({ Bucket: name }));
}

export async function deleteBucket(name: string): Promise<void> {
  await client.send(new DeleteBucketCommand({ Bucket: name }));
}

export async function listObjects(
  bucket: string,
  prefix?: string,
  continuationToken?: string,
): Promise<ObjectListPage> {
  const out = await client.send(
    new ListObjectsV2Command({
      Bucket: bucket,
      Prefix: prefix || undefined,
      ContinuationToken: continuationToken,
      MaxKeys: 100,
    }),
  );
  const objects = (out.Contents ?? [])
    .map((o) => ({
      key: o.Key ?? '',
      size: o.Size ?? 0,
      lastModified: o.LastModified,
      etag: o.ETag,
    }))
    .filter((o) => o.key !== '');
  return {
    objects,
    continuationToken: out.NextContinuationToken,
    isTruncated: out.IsTruncated ?? false,
  };
}

/** AWS Console–style folder browse (Delimiter `/`). */
export async function listObjectsBrowse(
  bucket: string,
  prefix: string,
  continuationToken?: string,
): Promise<ObjectBrowsePage> {
  const normalizedPrefix = prefix && !prefix.endsWith('/') ? `${prefix}/` : prefix;
  const out = await client.send(
    new ListObjectsV2Command({
      Bucket: bucket,
      Prefix: normalizedPrefix || undefined,
      Delimiter: '/',
      ContinuationToken: continuationToken,
      MaxKeys: 100,
    }),
  );
  const entries: ObjectBrowseEntry[] = [];
  for (const cp of out.CommonPrefixes ?? []) {
    const p = cp.Prefix ?? '';
    if (p) entries.push({ kind: 'folder', prefix: p });
  }
  for (const o of out.Contents ?? []) {
    const key = o.Key ?? '';
    if (!key) continue;
    if (normalizedPrefix && key === normalizedPrefix) continue;
    if (key.endsWith('/') && key !== normalizedPrefix) {
      if (!entries.some((e) => e.kind === 'folder' && e.prefix === key)) {
        entries.push({ kind: 'folder', prefix: key });
      }
      continue;
    }
    entries.push({
      kind: 'object',
      object: {
        key,
        size: o.Size ?? 0,
        lastModified: o.LastModified,
        etag: o.ETag,
      },
    });
  }
  entries.sort((a, b) => {
    const ak = a.kind === 'folder' ? a.prefix : a.object.key;
    const bk = b.kind === 'folder' ? b.prefix : b.object.key;
    return ak.localeCompare(bk);
  });
  return {
    entries,
    continuationToken: out.NextContinuationToken,
    isTruncated: out.IsTruncated ?? false,
  };
}

/** AWS minimum part size for multipart (except last part). */
export const S3_MULTIPART_THRESHOLD_BYTES = 5 * 1024 * 1024;
const S3_MULTIPART_PART_BYTES = 5 * 1024 * 1024;

export async function putObject(
  bucket: string,
  key: string,
  body: Uint8Array,
  contentType?: string,
): Promise<void> {
  await client.send(
    new PutObjectCommand({
      Bucket: bucket,
      Key: key,
      Body: body,
      ContentType: contentType,
    }),
  );
}

export type UploadObjectResult = { multipart: boolean };

export async function uploadObject(
  bucket: string,
  key: string,
  body: Uint8Array,
  contentType?: string,
): Promise<UploadObjectResult> {
  if (body.length < S3_MULTIPART_THRESHOLD_BYTES) {
    await putObject(bucket, key, body, contentType);
    return { multipart: false };
  }

  const create = await client.send(
    new CreateMultipartUploadCommand({
      Bucket: bucket,
      Key: key,
      ContentType: contentType,
    }),
  );
  const uploadId = create.UploadId;
  if (!uploadId) throw new Error('CreateMultipartUpload returned no UploadId');

  const parts: { ETag: string; PartNumber: number }[] = [];
  try {
    let partNumber = 1;
    for (let offset = 0; offset < body.length; offset += S3_MULTIPART_PART_BYTES, partNumber++) {
      const chunk = body.subarray(offset, Math.min(offset + S3_MULTIPART_PART_BYTES, body.length));
      const uploaded = await client.send(
        new UploadPartCommand({
          Bucket: bucket,
          Key: key,
          UploadId: uploadId,
          PartNumber: partNumber,
          Body: chunk,
        }),
      );
      const etag = uploaded.ETag;
      if (!etag) throw new Error(`UploadPart ${partNumber} returned no ETag`);
      parts.push({ ETag: etag, PartNumber: partNumber });
    }
    await client.send(
      new CompleteMultipartUploadCommand({
        Bucket: bucket,
        Key: key,
        UploadId: uploadId,
        MultipartUpload: { Parts: parts },
      }),
    );
    return { multipart: true };
  } catch (err) {
    try {
      await client.send(
        new AbortMultipartUploadCommand({
          Bucket: bucket,
          Key: key,
          UploadId: uploadId,
        }),
      );
    } catch {
      // ignore abort errors while surfacing original failure
    }
    throw err;
  }
}

export async function getObjectBytes(bucket: string, key: string): Promise<Uint8Array> {
  const out = await client.send(new GetObjectCommand({ Bucket: bucket, Key: key }));
  if (!out.Body) throw new Error('Empty object body');
  const bytes = await out.Body.transformToByteArray();
  return bytes;
}

export async function deleteObject(bucket: string, key: string): Promise<void> {
  await client.send(new DeleteObjectCommand({ Bucket: bucket, Key: key }));
}

export async function listAllObjectKeys(bucket: string): Promise<string[]> {
  const keys: string[] = [];
  let token: string | undefined;
  do {
    const page = await listObjects(bucket, undefined, token);
    keys.push(...page.objects.map((o) => o.key));
    token = page.continuationToken;
  } while (token);
  return keys;
}

export async function deleteObjects(bucket: string, keys: string[]): Promise<number> {
  const unique = [...new Set(keys.map((k) => k.trim()).filter(Boolean))];
  if (unique.length === 0) return 0;
  const out = await client.send(
    new DeleteObjectsCommand({
      Bucket: bucket,
      Delete: {
        Objects: unique.map((Key) => ({ Key })),
        Quiet: false,
      },
    }),
  );
  const errors = out.Errors ?? [];
  if (errors.length > 0) {
    const detail = errors.map((e) => `${e.Key ?? '?'}: ${e.Message ?? 'error'}`).join('; ');
    throw new Error(detail);
  }
  return (out.Deleted ?? []).length;
}

function encodeCopySource(bucket: string, key: string): string {
  return `${encodeURIComponent(bucket)}/${key.split('/').map(encodeURIComponent).join('/')}`;
}

export type BucketTag = { key: string; value: string };

export type BucketVersioningStatus = '' | 'Enabled' | 'Suspended';

export async function getBucketVersioning(bucket: string): Promise<BucketVersioningStatus> {
  const out = await client.send(new GetBucketVersioningCommand({ Bucket: bucket }));
  const status = out.Status ?? '';
  if (status === 'Enabled' || status === 'Suspended') return status;
  return '';
}

export async function putBucketVersioning(
  bucket: string,
  status: 'Enabled' | 'Suspended',
): Promise<void> {
  await client.send(
    new PutBucketVersioningCommand({
      Bucket: bucket,
      VersioningConfiguration: { Status: status },
    }),
  );
}

export type BucketEncryptionMode = 'AES256' | 'aws:kms' | null;

export type BucketEncryptionSummary = {
  mode: BucketEncryptionMode;
  kmsMasterKeyId?: string;
};

export async function getBucketEncryption(bucket: string): Promise<BucketEncryptionSummary> {
  try {
    const out = await client.send(new GetBucketEncryptionCommand({ Bucket: bucket }));
    const rule = out.ServerSideEncryptionConfiguration?.Rules?.[0]?.ApplyServerSideEncryptionByDefault;
    const algo = rule?.SSEAlgorithm;
    if (algo === 'AES256') return { mode: 'AES256' };
    if (algo === 'aws:kms') {
      return { mode: 'aws:kms', kmsMasterKeyId: rule?.KMSMasterKeyID };
    }
    return { mode: null };
  } catch (err) {
    if (isS3Error(err, 'ServerSideEncryptionConfigurationNotFoundError')) return { mode: null };
    throw err;
  }
}

export async function putBucketEncryption(
  bucket: string,
  mode: 'AES256' | 'aws:kms',
  kmsMasterKeyId?: string,
): Promise<void> {
  const applyDefault =
    mode === 'aws:kms'
      ? { SSEAlgorithm: 'aws:kms' as const, KMSMasterKeyID: kmsMasterKeyId?.trim() || undefined }
      : { SSEAlgorithm: 'AES256' as const };
  await client.send(
    new PutBucketEncryptionCommand({
      Bucket: bucket,
      ServerSideEncryptionConfiguration: {
        Rules: [{ ApplyServerSideEncryptionByDefault: applyDefault }],
      },
    }),
  );
}

export async function deleteBucketEncryption(bucket: string): Promise<void> {
  await client.send(new DeleteBucketEncryptionCommand({ Bucket: bucket }));
}

export type PublicAccessBlock = {
  blockPublicAcls: boolean;
  ignorePublicAcls: boolean;
  blockPublicPolicy: boolean;
  restrictPublicBuckets: boolean;
};

export const BLOCK_ALL_PUBLIC_ACCESS: PublicAccessBlock = {
  blockPublicAcls: true,
  ignorePublicAcls: true,
  blockPublicPolicy: true,
  restrictPublicBuckets: true,
};

export function blocksAllPublicAccess(cfg: PublicAccessBlock | null): boolean {
  if (!cfg) return false;
  return cfg.blockPublicAcls && cfg.ignorePublicAcls && cfg.blockPublicPolicy && cfg.restrictPublicBuckets;
}

export async function getPublicAccessBlock(bucket: string): Promise<PublicAccessBlock | null> {
  try {
    const out = await client.send(new GetPublicAccessBlockCommand({ Bucket: bucket }));
    const cfg = out.PublicAccessBlockConfiguration;
    if (!cfg) return null;
    return {
      blockPublicAcls: cfg.BlockPublicAcls ?? false,
      ignorePublicAcls: cfg.IgnorePublicAcls ?? false,
      blockPublicPolicy: cfg.BlockPublicPolicy ?? false,
      restrictPublicBuckets: cfg.RestrictPublicBuckets ?? false,
    };
  } catch (err) {
    if (isS3Error(err, 'NoSuchPublicAccessBlockConfiguration')) return null;
    throw err;
  }
}

export async function putPublicAccessBlock(bucket: string, cfg: PublicAccessBlock): Promise<void> {
  await client.send(
    new PutPublicAccessBlockCommand({
      Bucket: bucket,
      PublicAccessBlockConfiguration: {
        BlockPublicAcls: cfg.blockPublicAcls,
        IgnorePublicAcls: cfg.ignorePublicAcls,
        BlockPublicPolicy: cfg.blockPublicPolicy,
        RestrictPublicBuckets: cfg.restrictPublicBuckets,
      },
    }),
  );
}

export type BucketCorsRule = {
  ID?: string;
  AllowedOrigins: string[];
  AllowedMethods: string[];
  AllowedHeaders?: string[];
  ExposeHeaders?: string[];
  MaxAgeSeconds?: number;
};

export function isS3Error(err: unknown, code: string): boolean {
  if (!err || typeof err !== 'object' || !('name' in err)) return false;
  return (err as { name?: string }).name === code;
}

export async function getBucketPolicy(bucket: string): Promise<string | null> {
  try {
    const out = await client.send(new GetBucketPolicyCommand({ Bucket: bucket }));
    return out.Policy ?? null;
  } catch (err) {
    if (isS3Error(err, 'NoSuchBucketPolicy')) return null;
    throw err;
  }
}

export async function putBucketPolicy(bucket: string, policy: string): Promise<void> {
  await client.send(new PutBucketPolicyCommand({ Bucket: bucket, Policy: policy }));
}

export async function deleteBucketPolicy(bucket: string): Promise<void> {
  await client.send(new DeleteBucketPolicyCommand({ Bucket: bucket }));
}

export async function getBucketTagging(bucket: string): Promise<BucketTag[]> {
  try {
    const out = await client.send(new GetBucketTaggingCommand({ Bucket: bucket }));
    return (out.TagSet ?? [])
      .map((tag) => ({ key: tag.Key ?? '', value: tag.Value ?? '' }))
      .filter((tag) => tag.key !== '');
  } catch (err) {
    if (isS3Error(err, 'NoSuchTagSet')) return [];
    throw err;
  }
}

export async function putBucketTagging(bucket: string, tags: BucketTag[]): Promise<void> {
  await client.send(
    new PutBucketTaggingCommand({
      Bucket: bucket,
      Tagging: { TagSet: tags.map((tag) => ({ Key: tag.key, Value: tag.value })) },
    }),
  );
}

export async function deleteBucketTagging(bucket: string): Promise<void> {
  await client.send(new DeleteBucketTaggingCommand({ Bucket: bucket }));
}

export async function getBucketCors(bucket: string): Promise<BucketCorsRule[]> {
  try {
    const out = await client.send(new GetBucketCorsCommand({ Bucket: bucket }));
    return (out.CORSRules ?? []).map(toBucketCorsRule);
  } catch (err) {
    if (isS3Error(err, 'NoSuchCORSConfiguration')) return [];
    throw err;
  }
}

export async function putBucketCors(bucket: string, rules: BucketCorsRule[]): Promise<void> {
  await client.send(
    new PutBucketCorsCommand({
      Bucket: bucket,
      CORSConfiguration: { CORSRules: rules.map(toSdkCorsRule) },
    }),
  );
}

export async function deleteBucketCors(bucket: string): Promise<void> {
  await client.send(new DeleteBucketCorsCommand({ Bucket: bucket }));
}

function toBucketCorsRule(rule: CORSRule): BucketCorsRule {
  return {
    ID: rule.ID,
    AllowedOrigins: rule.AllowedOrigins ?? [],
    AllowedMethods: rule.AllowedMethods ?? [],
    AllowedHeaders: rule.AllowedHeaders,
    ExposeHeaders: rule.ExposeHeaders,
    MaxAgeSeconds: rule.MaxAgeSeconds,
  };
}

function toSdkCorsRule(rule: BucketCorsRule): CORSRule {
  return {
    ID: rule.ID,
    AllowedOrigins: rule.AllowedOrigins,
    AllowedMethods: rule.AllowedMethods,
    AllowedHeaders: rule.AllowedHeaders,
    ExposeHeaders: rule.ExposeHeaders,
    MaxAgeSeconds: rule.MaxAgeSeconds,
  };
}

export async function copyObject(
  sourceBucket: string,
  sourceKey: string,
  destinationBucket: string,
  destinationKey: string,
): Promise<void> {
  await client.send(
    new CopyObjectCommand({
      Bucket: destinationBucket,
      Key: destinationKey,
      CopySource: encodeCopySource(sourceBucket, sourceKey),
    }),
  );
}
