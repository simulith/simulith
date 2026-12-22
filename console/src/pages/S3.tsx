import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { ChevronRight, File, Folder, Upload } from 'lucide-react';
import { toast } from 'sonner';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { Textarea } from '@/components/ui/textarea';
import {
  ActionButton,
  CodeBlock,
  ConfirmDialog,
  ConsoleSelect,
  CopyButton,
  CopyField,
  DataTable,
  DataTableBody,
  DataTableHead,
  DetailField,
  EmptyState,
  Field,
  FormDialog,
  FormSection,
  Notice,
  PageHeader,
  Panel,
  SearchInput,
  StatusBadge,
  Tabs,
} from '@/components/console-ui';
import {
  copyObject,
  createBucket,
  deleteBucket,
  BLOCK_ALL_PUBLIC_ACCESS,
  blocksAllPublicAccess,
  deleteBucketCors,
  deleteBucketEncryption,
  deleteBucketPolicy,
  deleteBucketTagging,
  deleteObject,
  deleteObjects,
  getBucketCors,
  getBucketEncryption,
  getBucketPolicy,
  getPublicAccessBlock,
  getBucketTagging,
  getBucketVersioning,
  getObjectBytes,
  listAllObjectKeys,
  listBuckets,
  listObjectsBrowse,
  putBucketCors,
  putBucketEncryption,
  putBucketPolicy,
  putBucketTagging,
  putBucketVersioning,
  putPublicAccessBlock,
  putObject,
  uploadObject,
  type BucketCorsRule,
  type BucketEncryptionMode,
  type BucketInfo,
  type PublicAccessBlock,
  type BucketTag,
  type BucketVersioningStatus,
  type ObjectBrowseEntry,
  type ObjectInfo,
} from '../services/s3';
import { awsRegion } from '../config';
import { formatDateTime } from '../utils/format';

const BUCKET_NAME_PATTERN = /^[a-z0-9][a-z0-9.-]{1,61}[a-z0-9]$/;
const OBJECT_PAGE_SIZE = 25;

function fileTypeLabel(key: string): string {
  const base = key.split('/').pop() ?? key;
  const dot = base.lastIndexOf('.');
  return dot > 0 ? base.slice(dot + 1) : '—';
}

function formatBytes(size: number): string {
  if (size < 1024) return `${size} B`;
  if (size < 1024 * 1024) return `${(size / 1024).toFixed(1)} KB`;
  return `${(size / (1024 * 1024)).toFixed(1)} MB`;
}

function versioningDisplay(status: BucketVersioningStatus): {
  label: string;
  tone: 'ok' | 'neutral' | 'warn';
} {
  if (status === 'Enabled') return { label: 'Enabled', tone: 'ok' };
  if (status === 'Suspended') return { label: 'Suspended', tone: 'warn' };
  return { label: 'Disabled', tone: 'neutral' };
}

function prettyJSON(raw: string): string {
  try {
    return JSON.stringify(JSON.parse(raw), null, 2);
  } catch {
    return raw;
  }
}

function stringList(value: unknown): string[] {
  if (!Array.isArray(value)) return [];
  return value.filter((item): item is string => typeof item === 'string' && item.trim() !== '');
}

function parseCorsDraft(raw: string): BucketCorsRule[] {
  const trimmed = raw.trim();
  if (!trimmed || trimmed === '[]') return [];
  const parsed: unknown = JSON.parse(trimmed);
  if (!Array.isArray(parsed)) {
    throw new Error('CORS configuration must be a JSON array of rules.');
  }
  return parsed.map((item, index) => {
    if (!item || typeof item !== 'object') {
      throw new Error(`CORS rule ${index + 1} must be an object.`);
    }
    const rule = item as Record<string, unknown>;
    const origins = stringList(rule.AllowedOrigins);
    const methods = stringList(rule.AllowedMethods);
    if (origins.length === 0 || methods.length === 0) {
      throw new Error(`CORS rule ${index + 1} needs AllowedOrigins and AllowedMethods.`);
    }
    const draft: BucketCorsRule = { AllowedOrigins: origins, AllowedMethods: methods };
    const headers = stringList(rule.AllowedHeaders);
    const expose = stringList(rule.ExposeHeaders);
    if (headers.length) draft.AllowedHeaders = headers;
    if (expose.length) draft.ExposeHeaders = expose;
    if (typeof rule.ID === 'string' && rule.ID.trim()) draft.ID = rule.ID.trim();
    if (typeof rule.MaxAgeSeconds === 'number') draft.MaxAgeSeconds = rule.MaxAgeSeconds;
    return draft;
  });
}

const EMPTY_CORS_DRAFT = `[
  {
    "AllowedOrigins": ["*"],
    "AllowedMethods": ["GET", "HEAD"],
    "AllowedHeaders": ["*"]
  }
]`;

const EMPTY_POLICY_DRAFT = `{
  "Version": "2012-10-17",
  "Statement": []
}`;

export default function S3Page() {
  const [buckets, setBuckets] = useState<BucketInfo[]>([]);
  const [selectedBucket, setSelectedBucket] = useState('');
  const [activeBucket, setActiveBucket] = useState<string | null>(null);
  const [folderPrefix, setFolderPrefix] = useState('');
  const [findFilter, setFindFilter] = useState('');
  const [bucketTab, setBucketTab] = useState('Objects');
  const [bucketFilter, setBucketFilter] = useState('');
  const [listPick, setListPick] = useState('');
  const [entries, setEntries] = useState<ObjectBrowseEntry[]>([]);
  const [objectDetail, setObjectDetail] = useState<ObjectInfo | null>(null);
  const [objects, setObjects] = useState<ObjectInfo[]>([]);
  const [continuationToken, setContinuationToken] = useState<string | undefined>();
  const [hasMore, setHasMore] = useState(false);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const [createOpen, setCreateOpen] = useState(false);
  const [newBucketName, setNewBucketName] = useState('');

  const [uploadKey, setUploadKey] = useState('');
  const uploadInputRef = useRef<HTMLInputElement>(null);

  const [deleteBucketDialog, setDeleteBucketDialog] = useState(false);
  const [deleteObjectTarget, setDeleteObjectTarget] = useState<ObjectInfo | null>(null);
  const [selectedObjectKeys, setSelectedObjectKeys] = useState<Set<string>>(() => new Set());
  const [batchDeleteOpen, setBatchDeleteOpen] = useState(false);
  const [copySource, setCopySource] = useState<ObjectInfo | null>(null);
  const [copyDestBucket, setCopyDestBucket] = useState('');
  const [copyDestKey, setCopyDestKey] = useState('');
  const [folderCreateOpen, setFolderCreateOpen] = useState(false);
  const [newFolderName, setNewFolderName] = useState('');
  const [objectPage, setObjectPage] = useState(0);
  const [objectCountByBucket, setObjectCountByBucket] = useState<Record<string, number>>({});
  const [emptyBucketTarget, setEmptyBucketTarget] = useState<string | null>(null);
  const [transferOpen, setTransferOpen] = useState(false);
  const [transferMode, setTransferMode] = useState<'copy' | 'move'>('copy');
  const [transferDestBucket, setTransferDestBucket] = useState('');
  const [transferDestPrefix, setTransferDestPrefix] = useState('');
  const [renameOpen, setRenameOpen] = useState(false);
  const [renameNewKey, setRenameNewKey] = useState('');
  const [createBlockPublic, setCreateBlockPublic] = useState(true);
  const [createVersioning, setCreateVersioning] = useState('Disabled');
  const [createEncryption, setCreateEncryption] = useState('SSE-S3');
  const [objectPreview, setObjectPreview] = useState<string | null>(null);
  const [previewLoading, setPreviewLoading] = useState(false);
  const [bucketPolicy, setBucketPolicy] = useState<string | null>(null);
  const [bucketTags, setBucketTags] = useState<BucketTag[]>([]);
  const [bucketCors, setBucketCors] = useState<BucketCorsRule[]>([]);
  const [bucketVersioning, setBucketVersioning] = useState<BucketVersioningStatus>('');
  const [bucketEncryption, setBucketEncryption] = useState<BucketEncryptionMode>(null);
  const [bucketKmsKeyId, setBucketKmsKeyId] = useState('');
  const [createKmsKeyId, setCreateKmsKeyId] = useState('');
  const [publicAccess, setPublicAccess] = useState<PublicAccessBlock | null>(null);
  const [pabOpen, setPabOpen] = useState(false);
  const [pabDraft, setPabDraft] = useState<PublicAccessBlock>(BLOCK_ALL_PUBLIC_ACCESS);
  const [versioningByBucket, setVersioningByBucket] = useState<Record<string, BucketVersioningStatus>>(
    {},
  );
  const [policyOpen, setPolicyOpen] = useState(false);
  const [policyDraft, setPolicyDraft] = useState('');
  const [corsOpen, setCorsOpen] = useState(false);
  const [corsDraft, setCorsDraft] = useState('');
  const [tagsOpen, setTagsOpen] = useState(false);
  const [tagDraft, setTagDraft] = useState<BucketTag[]>([{ key: '', value: '' }]);

  const loadBuckets = useCallback(async () => {
    setError(null);
    setLoading(true);
    try {
      const list = await listBuckets();
      setBuckets(list);
      const versioningMap: Record<string, BucketVersioningStatus> = {};
      await Promise.all(
        list.map(async (b) => {
          try {
            versioningMap[b.name] = await getBucketVersioning(b.name);
          } catch {
            versioningMap[b.name] = '';
          }
        }),
      );
      setVersioningByBucket(versioningMap);
      if (list.length > 0 && !list.some((b) => b.name === selectedBucket)) {
        setSelectedBucket(list[0].name);
      }
      if (list.length === 0) {
        setSelectedBucket('');
        setObjects([]);
      }
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to list buckets');
    } finally {
      setLoading(false);
    }
  }, [selectedBucket]);

  useEffect(() => {
    setSelectedObjectKeys(new Set());
  }, [activeBucket, folderPrefix, findFilter]);

  const loadObjects = useCallback(
    async (append = false, token?: string) => {
      if (!activeBucket) {
        setEntries([]);
        setObjects([]);
        setHasMore(false);
        return;
      }
      setError(null);
      setLoading(true);
      try {
        const page = await listObjectsBrowse(activeBucket, folderPrefix, token);
        setEntries((prev) => {
          const next = append ? [...prev, ...page.entries] : page.entries;
          setObjects(
            next
              .filter((e): e is { kind: 'object'; object: ObjectInfo } => e.kind === 'object')
              .map((e) => e.object),
          );
          return next;
        });
        setContinuationToken(page.continuationToken);
        setHasMore(page.isTruncated);
        setObjectCountByBucket((prev) => ({
          ...prev,
          [activeBucket]: append
            ? (prev[activeBucket] ?? 0) +
              page.entries.filter((e) => e.kind === 'object').length
            : page.entries.filter((e) => e.kind === 'object').length,
        }));
      } catch (err) {
        setError(err instanceof Error ? err.message : 'Failed to list objects');
        if (!append) {
          setEntries([]);
          setObjects([]);
        }
      } finally {
        setLoading(false);
      }
    },
    [activeBucket, folderPrefix],
  );

  useEffect(() => {
    void loadBuckets();
  }, [loadBuckets]);

  useEffect(() => {
    if (activeBucket) {
      void loadObjects(false);
    }
  }, [activeBucket, folderPrefix, loadObjects]);

  const loadBucketConfig = useCallback(async (bucket: string) => {
    const [policy, tags, cors, versioning, encryption, access] = await Promise.all([
      getBucketPolicy(bucket),
      getBucketTagging(bucket),
      getBucketCors(bucket),
      getBucketVersioning(bucket),
      getBucketEncryption(bucket),
      getPublicAccessBlock(bucket),
    ]);
    setBucketPolicy(policy);
    setBucketTags(tags);
    setBucketCors(cors);
    setBucketVersioning(versioning);
    setBucketEncryption(encryption.mode);
    setBucketKmsKeyId(encryption.kmsMasterKeyId ?? '');
    setPublicAccess(access);
    setVersioningByBucket((prev) => ({ ...prev, [bucket]: versioning }));
  }, []);

  useEffect(() => {
    if (!activeBucket) {
      setBucketPolicy(null);
      setBucketTags([]);
      setBucketCors([]);
      setBucketVersioning('');
      setBucketEncryption(null);
      setBucketKmsKeyId('');
      setPublicAccess(null);
      return;
    }
    let cancelled = false;
    void (async () => {
      try {
        const [policy, tags, cors, versioning, encryption, access] = await Promise.all([
          getBucketPolicy(activeBucket),
          getBucketTagging(activeBucket),
          getBucketCors(activeBucket),
          getBucketVersioning(activeBucket),
          getBucketEncryption(activeBucket),
          getPublicAccessBlock(activeBucket),
        ]);
        if (cancelled) return;
        setBucketPolicy(policy);
        setBucketTags(tags);
        setBucketCors(cors);
        setBucketVersioning(versioning);
        setBucketEncryption(encryption.mode);
        setBucketKmsKeyId(encryption.kmsMasterKeyId ?? '');
        setPublicAccess(access);
        setVersioningByBucket((prev) => ({ ...prev, [activeBucket]: versioning }));
      } catch (err) {
        if (!cancelled) {
          setError(err instanceof Error ? err.message : 'Failed to load bucket settings');
        }
      }
    })();
    return () => {
      cancelled = true;
    };
  }, [activeBucket]);

  async function saveBucketPolicy(): Promise<boolean> {
    if (!activeBucket) return false;
    const raw = policyDraft.trim();
    setError(null);
    setLoading(true);
    try {
      if (!raw) {
        await deleteBucketPolicy(activeBucket);
        toast.success('Bucket policy removed');
      } else {
        const parsed: unknown = JSON.parse(raw);
        if (parsed === null || typeof parsed !== 'object' || Array.isArray(parsed)) {
          setError('Bucket policy must be a JSON object.');
          return false;
        }
        await putBucketPolicy(activeBucket, raw);
        toast.success('Bucket policy saved');
      }
      await loadBucketConfig(activeBucket);
      return true;
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to save bucket policy');
      return false;
    } finally {
      setLoading(false);
    }
  }

  async function saveBucketCors(): Promise<boolean> {
    if (!activeBucket) return false;
    setError(null);
    setLoading(true);
    try {
      const rules = parseCorsDraft(corsDraft);
      if (rules.length === 0) {
        await deleteBucketCors(activeBucket);
        toast.success('CORS configuration removed');
      } else {
        await putBucketCors(activeBucket, rules);
        toast.success('CORS configuration saved');
      }
      await loadBucketConfig(activeBucket);
      return true;
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to save CORS configuration');
      return false;
    } finally {
      setLoading(false);
    }
  }

  async function applyBucketVersioning(status: 'Enabled' | 'Suspended'): Promise<void> {
    if (!activeBucket) return;
    setError(null);
    setLoading(true);
    try {
      await putBucketVersioning(activeBucket, status);
      toast.success(status === 'Enabled' ? 'Bucket versioning enabled' : 'Bucket versioning suspended');
      await loadBucketConfig(activeBucket);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to update bucket versioning');
    } finally {
      setLoading(false);
    }
  }

  async function applyBucketEncryptionChoice(choice: string): Promise<void> {
    if (!activeBucket) return;
    setError(null);
    setLoading(true);
    try {
      if (choice === 'Disabled') {
        await deleteBucketEncryption(activeBucket);
        toast.success('Default encryption removed');
      } else if (choice === 'SSE-S3') {
        await putBucketEncryption(activeBucket, 'AES256');
        toast.success('Default encryption set to SSE-S3');
      } else if (choice === 'SSE-KMS') {
        await putBucketEncryption(activeBucket, 'aws:kms', bucketKmsKeyId);
        toast.success('Default encryption set to SSE-KMS');
      }
      await loadBucketConfig(activeBucket);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to update default encryption');
    } finally {
      setLoading(false);
    }
  }

  async function savePublicAccess(): Promise<boolean> {
    if (!activeBucket) return false;
    setError(null);
    setLoading(true);
    try {
      await putPublicAccessBlock(activeBucket, pabDraft);
      toast.success('Block public access settings saved');
      await loadBucketConfig(activeBucket);
      return true;
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to update block public access');
      return false;
    } finally {
      setLoading(false);
    }
  }

  function setPabFlag(key: keyof PublicAccessBlock, value: boolean) {
    setPabDraft((prev) => ({ ...prev, [key]: value }));
  }

  async function saveBucketTags(): Promise<boolean> {
    if (!activeBucket) return false;
    const tags = tagDraft
      .map((tag) => ({ key: tag.key.trim(), value: tag.value }))
      .filter((tag) => tag.key !== '' || tag.value !== '');
    if (tags.some((tag) => tag.key === '')) {
      setError('Each tag needs a key.');
      return false;
    }
    const seen = new Set<string>();
    for (const tag of tags) {
      if (seen.has(tag.key)) {
        setError(`Duplicate tag key "${tag.key}".`);
        return false;
      }
      seen.add(tag.key);
    }
    setError(null);
    setLoading(true);
    try {
      if (tags.length === 0) {
        await deleteBucketTagging(activeBucket);
        toast.success('Bucket tags removed');
      } else {
        await putBucketTagging(activeBucket, tags);
        toast.success('Bucket tags saved');
      }
      await loadBucketConfig(activeBucket);
      return true;
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to save bucket tags');
      return false;
    } finally {
      setLoading(false);
    }
  }

  const filteredBuckets = buckets.filter((b) =>
    b.name.toLowerCase().includes(bucketFilter.toLowerCase()),
  );

  const visibleEntries = entries.filter((e) => {
    const label =
      e.kind === 'folder' ? e.prefix.slice(folderPrefix.length) : e.object.key.slice(folderPrefix.length);
    return label.toLowerCase().startsWith(findFilter.toLowerCase());
  });

  const objectPageCount = Math.max(1, Math.ceil(visibleEntries.length / OBJECT_PAGE_SIZE));
  const pagedEntries = useMemo(
    () =>
      visibleEntries.slice(
        objectPage * OBJECT_PAGE_SIZE,
        (objectPage + 1) * OBJECT_PAGE_SIZE,
      ),
    [visibleEntries, objectPage],
  );

  const selectedFileKeys = useMemo(
    () => [...selectedObjectKeys].filter((k) => !k.endsWith('/')),
    [selectedObjectKeys],
  );

  const selectedFileObjects = useMemo(
    () => objects.filter((o) => selectedFileKeys.includes(o.key)),
    [objects, selectedFileKeys],
  );

  const hasFolderInSelection = useMemo(
    () => [...selectedObjectKeys].some((k) => k.endsWith('/')),
    [selectedObjectKeys],
  );

  function openBucket(name: string) {
    setActiveBucket(name);
    setSelectedBucket(name);
    setFolderPrefix('');
    setFindFilter('');
    setObjectDetail(null);
    setBucketTab('Objects');
    setSelectedObjectKeys(new Set());
    setObjectPage(0);
    void listAllObjectKeys(name).then((keys) =>
      setObjectCountByBucket((prev) => ({ ...prev, [name]: keys.length })),
    );
  }

  function goFolder(prefix: string) {
    setFolderPrefix(prefix);
    setFindFilter('');
    setObjectDetail(null);
    setSelectedObjectKeys(new Set());
    setObjectPage(0);
  }

  async function handleCreateFolder(name: string): Promise<boolean> {
    if (!activeBucket) return false;
    const trimmed = name.trim().replace(/\/+$/, '');
    if (!trimmed || trimmed.includes('/')) {
      setError('Enter a folder name without slashes.');
      return false;
    }
    const key = `${folderPrefix}${trimmed}/`;
    setLoading(true);
    setError(null);
    try {
      await putObject(activeBucket, key, new Uint8Array(0), 'application/x-directory');
      toast.success(`Folder ${trimmed}/ created`);
      await loadObjects(false);
      return true;
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to create folder');
      return false;
    } finally {
      setLoading(false);
    }
  }

  async function handleCreateBucket(): Promise<boolean> {
    const name = newBucketName.trim().toLowerCase();
    if (!BUCKET_NAME_PATTERN.test(name)) {
      setError('Bucket name must be 3–63 chars, lowercase, DNS-compliant.');
      return false;
    }
    setLoading(true);
    setError(null);
    try {
      await createBucket(name);
      if (createVersioning === 'Enabled') {
        await putBucketVersioning(name, 'Enabled');
      }
      if (createEncryption === 'SSE-S3') {
        await putBucketEncryption(name, 'AES256');
      } else if (createEncryption === 'SSE-KMS') {
        await putBucketEncryption(name, 'aws:kms', createKmsKeyId);
      }
      if (createBlockPublic) {
        await putPublicAccessBlock(name, BLOCK_ALL_PUBLIC_ACCESS);
      }
      toast.success(`Bucket ${name} created`);
      setNewBucketName('');
      openBucket(name);
      await loadBuckets();
      return true;
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to create bucket');
      return false;
    } finally {
      setLoading(false);
    }
  }

  async function handleDeleteBucket() {
    if (!activeBucket) return;
    setLoading(true);
    setError(null);
    try {
      await deleteBucket(activeBucket);
      toast.success(`Bucket ${activeBucket} deleted`);
      setActiveBucket(null);
      setSelectedBucket('');
      await loadBuckets();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to delete bucket');
    } finally {
      setLoading(false);
      setDeleteBucketDialog(false);
    }
  }

  async function handleUpload(file: File) {
    if (!activeBucket) return;
    const key = uploadKey.trim() || `${folderPrefix}${file.name}`;
    setLoading(true);
    setError(null);
    try {
      const bytes = new Uint8Array(await file.arrayBuffer());
      const { multipart } = await uploadObject(activeBucket, key, bytes, file.type || undefined);
      toast.success(multipart ? `Uploaded ${key} (multipart)` : `Uploaded ${key}`);
      setUploadKey('');
      if (uploadInputRef.current) uploadInputRef.current.value = '';
      await loadObjects(false);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to upload object');
    } finally {
      setLoading(false);
    }
  }

  async function handleDownload(obj: ObjectInfo) {
    if (!activeBucket) return;
    setLoading(true);
    setError(null);
    try {
      const bytes = await getObjectBytes(activeBucket, obj.key);
      const blob = new Blob([bytes as BlobPart]);
      const url = URL.createObjectURL(blob);
      const a = document.createElement('a');
      a.href = url;
      a.download = obj.key.split('/').pop() ?? obj.key;
      a.click();
      URL.revokeObjectURL(url);
      toast.success('Download started');
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to download object');
    } finally {
      setLoading(false);
    }
  }

  function openCopyDialog(obj: ObjectInfo) {
    setCopySource(obj);
    setCopyDestBucket(activeBucket ?? '');
    setCopyDestKey(obj.key);
    setError(null);
  }

  async function handleCopyObject(): Promise<boolean> {
    if (!activeBucket || !copySource) return false;
    const destBucket = copyDestBucket.trim();
    const destKey = copyDestKey.trim();
    if (!destBucket || !destKey) {
      setError('Destination bucket and key are required.');
      return false;
    }
    setLoading(true);
    setError(null);
    try {
      await copyObject(activeBucket, copySource.key, destBucket, destKey);
      toast.success(`Copied to s3://${destBucket}/${destKey}`);
      if (destBucket === activeBucket) {
        await loadObjects(false);
      }
      setCopySource(null);
      return true;
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to copy object');
      return false;
    } finally {
      setLoading(false);
    }
  }

  async function handleDeleteObject() {
    if (!activeBucket || !deleteObjectTarget) return;
    setLoading(true);
    setError(null);
    try {
      await deleteObject(activeBucket, deleteObjectTarget.key);
      toast.success(`Deleted ${deleteObjectTarget.key}`);
      await loadObjects(false);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to delete object');
    } finally {
      setLoading(false);
      setDeleteObjectTarget(null);
    }
  }

  function toggleObjectSelected(key: string, checked: boolean) {
    setSelectedObjectKeys((prev) => {
      const next = new Set(prev);
      if (checked) next.add(key);
      else next.delete(key);
      return next;
    });
  }

  function toggleSelectAllVisible(checked: boolean) {
    const keys = pagedEntries
      .filter((e): e is { kind: 'object'; object: ObjectInfo } => e.kind === 'object')
      .map((e) => e.object.key);
    if (!checked) {
      setSelectedObjectKeys(new Set());
      return;
    }
    setSelectedObjectKeys(new Set(keys));
  }

  async function handleDeleteSelectedObjects() {
    if (!activeBucket || selectedObjectKeys.size === 0) return;
    setLoading(true);
    setError(null);
    try {
      const keys = [...selectedObjectKeys];
      const deleted = await deleteObjects(activeBucket, keys);
      toast.success(`Deleted ${deleted} object${deleted === 1 ? '' : 's'}`);
      setSelectedObjectKeys(new Set());
      await loadObjects(false);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to delete objects');
    } finally {
      setLoading(false);
      setBatchDeleteOpen(false);
    }
  }

  async function handleEmptyBucket(bucketName: string) {
    setLoading(true);
    setError(null);
    try {
      const keys = await listAllObjectKeys(bucketName);
      if (keys.length === 0) {
        toast.message(`Bucket ${bucketName} is already empty`);
        return;
      }
      for (let i = 0; i < keys.length; i += 1000) {
        await deleteObjects(bucketName, keys.slice(i, i + 1000));
      }
      toast.success(`Emptied ${bucketName}`);
      setObjectCountByBucket((prev) => ({ ...prev, [bucketName]: 0 }));
      if (activeBucket === bucketName) await loadObjects(false);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to empty bucket');
    } finally {
      setLoading(false);
      setEmptyBucketTarget(null);
    }
  }

  function openTransfer(mode: 'copy' | 'move') {
    if (!activeBucket || selectedFileKeys.length === 0) return;
    setTransferMode(mode);
    setTransferDestBucket(activeBucket);
    setTransferDestPrefix(folderPrefix);
    setTransferOpen(true);
  }

  async function handleTransferSelected(): Promise<boolean> {
    if (!activeBucket || selectedFileKeys.length === 0) return false;
    const destBucket = transferDestBucket.trim();
    let prefix = transferDestPrefix.trim();
    if (prefix && !prefix.endsWith('/')) prefix += '/';
    if (!destBucket) {
      setError('Choose a destination bucket.');
      return false;
    }
    setLoading(true);
    setError(null);
    try {
      for (const key of selectedFileKeys) {
        const base = key.split('/').pop() ?? key;
        const destKey = `${prefix}${base}`;
        await copyObject(activeBucket, key, destBucket, destKey);
      }
      if (transferMode === 'move') {
        await deleteObjects(activeBucket, selectedFileKeys);
      }
      toast.success(
        `${transferMode === 'move' ? 'Moved' : 'Copied'} ${selectedFileKeys.length} object(s)`,
      );
      setSelectedObjectKeys(new Set());
      if (destBucket === activeBucket || transferMode === 'move') {
        await loadObjects(false);
      }
      return true;
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Transfer failed');
      return false;
    } finally {
      setLoading(false);
    }
  }

  async function handleRenameObject(): Promise<boolean> {
    if (!activeBucket || selectedFileObjects.length !== 1) return false;
    const src = selectedFileObjects[0]!;
    const key = renameNewKey.trim();
    if (!key || key.endsWith('/')) {
      setError('Enter a valid object key.');
      return false;
    }
    if (objects.some((o) => o.key === key)) {
      setError('An object with this key already exists.');
      return false;
    }
    setLoading(true);
    setError(null);
    try {
      await copyObject(activeBucket, src.key, activeBucket, key);
      await deleteObject(activeBucket, src.key);
      toast.success('Object renamed');
      setSelectedObjectKeys(new Set());
      await loadObjects(false);
      return true;
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to rename object');
      return false;
    } finally {
      setLoading(false);
    }
  }

  useEffect(() => {
    if (!activeBucket || !objectDetail) {
      setObjectPreview(null);
      return;
    }
    let cancelled = false;
    setPreviewLoading(true);
    void (async () => {
      try {
        const bytes = await getObjectBytes(activeBucket, objectDetail.key);
        if (cancelled) return;
        if (bytes.length > 512_000) {
          setObjectPreview(`[Binary or large object — ${formatBytes(bytes.length)}. Download to inspect.]`);
        } else {
          setObjectPreview(new TextDecoder('utf-8', { fatal: false }).decode(bytes));
        }
      } catch {
        if (!cancelled) setObjectPreview(null);
      } finally {
        if (!cancelled) setPreviewLoading(false);
      }
    })();
    return () => {
      cancelled = true;
    };
  }, [activeBucket, objectDetail]);

  return (
    <>
      <PageHeader
        title="S3"
        description="Buckets, folders, objects, properties, and permissions — stored locally."
        actions={
          !activeBucket ? (
            <>
              <ActionButton action="refresh" disabled={loading} onClick={() => void loadBuckets()}>
                Refresh
              </ActionButton>
              <ActionButton action="create" onClick={() => setCreateOpen(true)}>
                Create bucket
              </ActionButton>
            </>
          ) : undefined
        }
      />

      <Notice dismissible>
        Objects over 5 MiB upload via multipart (CreateMultipartUpload / UploadPart / Complete).
        Buckets must be empty before delete.
      </Notice>

      {error && (
        <Notice warning dismissible>
          {error}
        </Notice>
      )}

      <nav className="breadcrumbs" aria-label="Location">
        <button type="button" onClick={() => { setActiveBucket(null); setObjectDetail(null); }}>
          Amazon S3
        </button>
        {activeBucket && (
          <>
            <ChevronRight className="h-3 w-3" />
            <button type="button" onClick={() => { goFolder(''); setObjectDetail(null); }}>
              {activeBucket}
            </button>
          </>
        )}
        {activeBucket &&
          folderPrefix
            .split('/')
            .filter(Boolean)
            .map((seg, i, arr) => (
              <span key={`${seg}-${i}`} className="crumb">
                <ChevronRight className="h-3 w-3" />
                <button
                  type="button"
                  onClick={() => goFolder(`${arr.slice(0, i + 1).join('/')}/`)}
                >
                  {seg}/
                </button>
              </span>
            ))}
        {objectDetail && (
          <>
            <ChevronRight className="h-3 w-3" />
            <span>{objectDetail.key.split('/').pop()}</span>
          </>
        )}
      </nav>

      {!activeBucket && (
        <Panel
          title={`General purpose buckets (${buckets.length})`}
          description="Buckets are containers for data stored in S3."
          actions={
            <div className="inline-actions">
              <CopyButton
                value={listPick ? `arn:aws:s3:::${listPick}` : ''}
                label="Copy ARN"
              />
              <ActionButton
                action="purge"
                disabled={!listPick || loading}
                onClick={() => listPick && setEmptyBucketTarget(listPick)}
              >
                Empty
              </ActionButton>
              <ActionButton
                action="delete"
                disabled={!listPick || loading}
                onClick={() => {
                  if (!listPick) return;
                  if ((objectCountByBucket[listPick] ?? 0) > 0) {
                    setError(`Bucket ${listPick} is not empty. Empty the bucket before deleting it.`);
                    return;
                  }
                  openBucket(listPick);
                  setDeleteBucketDialog(true);
                }}
              >
                Delete
              </ActionButton>
            </div>
          }
        >
          <SearchInput
            value={bucketFilter}
            onChange={setBucketFilter}
            placeholder="Find buckets by name"
          />
          {filteredBuckets.length ? (
            <DataTable>
              <DataTableHead>
                <tr>
                  <th className="check-cell" aria-label="Select" />
                  <th>Name</th>
                  <th>AWS Region</th>
                  <th>Versioning</th>
                  <th>Objects</th>
                  <th>Creation date</th>
                </tr>
              </DataTableHead>
              <DataTableBody>
                {filteredBuckets.map((bucket) => (
                  <tr key={bucket.name} className={listPick === bucket.name ? 'row-checked' : ''}>
                    <td className="check-cell">
                      <input
                        type="radio"
                        name="bucket-pick"
                        aria-label={`Select ${bucket.name}`}
                        checked={listPick === bucket.name}
                        onChange={() => setListPick(bucket.name)}
                      />
                    </td>
                    <td>
                      <button
                        type="button"
                        className="link-button"
                        onClick={() => openBucket(bucket.name)}
                      >
                        {bucket.name}
                      </button>
                    </td>
                    <td>
                      US East (N. Virginia) <code>{awsRegion}</code>
                    </td>
                    <td>
                      <StatusBadge tone={versioningDisplay(versioningByBucket[bucket.name] ?? '').tone}>
                        {versioningDisplay(versioningByBucket[bucket.name] ?? '').label}
                      </StatusBadge>
                    </td>
                    <td>{objectCountByBucket[bucket.name] ?? '—'}</td>
                    <td>
                      <code>
                        {bucket.createdAt ? formatDateTime(bucket.createdAt) : '—'}
                      </code>
                    </td>
                  </tr>
                ))}
              </DataTableBody>
            </DataTable>
          ) : (
            <EmptyState
              resource="buckets"
              action={
                buckets.length
                  ? 'No bucket matches this filter.'
                  : 'Create a bucket or seed demo data from the Dashboard.'
              }
            />
          )}
        </Panel>
      )}

      {activeBucket && !objectDetail && (
        <>
          <div className="object-head">
            <div>
              <h2>{activeBucket}</h2>
              <span className="muted">
                {blocksAllPublicAccess(publicAccess)
                  ? 'Block all public access is on'
                  : 'Block all public access is off'}
              </span>
            </div>
          </div>
          <Tabs
            tabs={['Objects', 'Properties', 'Permissions']}
            active={bucketTab}
            onChange={setBucketTab}
          />
          {bucketTab === 'Properties' && (
            <>
              <Panel title="Bucket overview">
                <div className="detail-grid">
                  <DetailField label="AWS Region">
                    <code>
                      US East (N. Virginia) {awsRegion}
                    </code>
                  </DetailField>
                  <CopyField label="Amazon Resource Name (ARN)" value={`arn:aws:s3:::${activeBucket}`} />
                  <DetailField label="Creation date">
                    <code>
                      {buckets.find((b) => b.name === activeBucket)?.createdAt
                        ? formatDateTime(buckets.find((b) => b.name === activeBucket)!.createdAt!)
                        : '—'}
                    </code>
                  </DetailField>
                  <CopyField label="Endpoint" value={`/runtime/${activeBucket}`} />
                </div>
              </Panel>
              <Panel
                title="Bucket Versioning"
                description="Keep multiple variants of an object in the same bucket."
                actions={
                  bucketVersioning === 'Enabled' ? (
                    <Button
                      size="sm"
                      variant="outline"
                      disabled={loading}
                      onClick={() => void applyBucketVersioning('Suspended')}
                    >
                      Suspend
                    </Button>
                  ) : (
                    <Button
                      size="sm"
                      variant="outline"
                      disabled={loading}
                      onClick={() => void applyBucketVersioning('Enabled')}
                    >
                      Enable
                    </Button>
                  )
                }
              >
                <StatusBadge tone={versioningDisplay(bucketVersioning).tone}>
                  {versioningDisplay(bucketVersioning).label}
                </StatusBadge>
              </Panel>
              <Panel
                title={`Tags (${bucketTags.length})`}
                description="Track storage cost or other criteria by tagging your bucket."
                actions={
                  <Button
                    size="sm"
                    variant="outline"
                    onClick={() => {
                      setTagDraft(bucketTags.length ? bucketTags.map((tag) => ({ ...tag })) : [{ key: '', value: '' }]);
                      setTagsOpen(true);
                    }}
                  >
                    Edit
                  </Button>
                }
              >
                {bucketTags.length === 0 ? (
                  <EmptyState resource="tags" action="Use Edit to add key=value tags." />
                ) : (
                  <DataTable>
                    <DataTableHead>
                      <tr>
                        <th>Key</th>
                        <th>Value</th>
                      </tr>
                    </DataTableHead>
                    <DataTableBody>
                      {bucketTags.map((tag) => (
                        <tr key={tag.key}>
                          <td>
                            <code>{tag.key}</code>
                          </td>
                          <td>
                            <code>{tag.value}</code>
                          </td>
                        </tr>
                      ))}
                    </DataTableBody>
                  </DataTable>
                )}
              </Panel>
              <Panel
                title="Default encryption"
                actions={
                  <select
                    className="native-select w-56"
                    aria-label="Encryption type"
                    disabled={loading}
                    value={
                      bucketEncryption === 'AES256'
                        ? 'SSE-S3'
                        : bucketEncryption === 'aws:kms'
                          ? 'SSE-KMS'
                          : 'Disabled'
                    }
                    onChange={(e) => void applyBucketEncryptionChoice(e.target.value)}
                  >
                    <option value="Disabled">Disabled</option>
                    <option value="SSE-S3">SSE-S3 (Amazon S3 managed keys)</option>
                    <option value="SSE-KMS">SSE-KMS (KMS key)</option>
                  </select>
                }
              >
                {bucketEncryption === 'aws:kms' ? (
                  <Field label="KMS key ID or ARN (optional)">
                    <Input
                      value={bucketKmsKeyId}
                      onChange={(e) => setBucketKmsKeyId(e.target.value)}
                      placeholder="alias/simulith-demo or key ARN"
                      className="font-mono max-w-md"
                      aria-label="KMS key ID or ARN"
                    />
                    <p className="text-xs text-muted-foreground mt-1">
                      Change key then re-select SSE-KMS in the menu to apply. Empty uses default aws:kms with no key id.
                    </p>
                  </Field>
                ) : (
                  <span className="muted">
                    SSE-S3 uses AES256. SSE-KMS uses PutBucketEncryption with aws:kms (validates KMS key when set).
                  </span>
                )}
              </Panel>
            </>
          )}
          {bucketTab === 'Permissions' && (
            <>
              <Panel
                title="Block public access (bucket settings)"
                actions={
                  <Button
                    size="sm"
                    variant="outline"
                    disabled={loading}
                    onClick={() => {
                      setPabDraft(publicAccess ?? {
                        blockPublicAcls: false,
                        ignorePublicAcls: false,
                        blockPublicPolicy: false,
                        restrictPublicBuckets: false,
                      });
                      setPabOpen(true);
                    }}
                  >
                    Edit
                  </Button>
                }
              >
                <StatusBadge tone={blocksAllPublicAccess(publicAccess) ? 'ok' : 'neutral'}>
                  {blocksAllPublicAccess(publicAccess)
                    ? 'Block all public access: On'
                    : 'Block all public access: Off'}
                </StatusBadge>
              </Panel>
              <Panel
                title="Bucket policy"
                description="Written in JSON; controls access to objects in this bucket."
                actions={
                  <Button
                    size="sm"
                    variant="outline"
                    onClick={() => {
                      setPolicyDraft(bucketPolicy ? prettyJSON(bucketPolicy) : EMPTY_POLICY_DRAFT);
                      setPolicyOpen(true);
                    }}
                  >
                    Edit
                  </Button>
                }
              >
                {bucketPolicy ? (
                  <CodeBlock value={prettyJSON(bucketPolicy)} />
                ) : (
                  <span className="muted">No bucket policy to display.</span>
                )}
              </Panel>
              <Panel
                title="Cross-origin resource sharing (CORS)"
                description="JSON array of CORS rules."
                actions={
                  <Button
                    size="sm"
                    variant="outline"
                    onClick={() => {
                      setCorsDraft(bucketCors.length ? JSON.stringify(bucketCors, null, 2) : EMPTY_CORS_DRAFT);
                      setCorsOpen(true);
                    }}
                  >
                    Edit
                  </Button>
                }
              >
                {bucketCors.length ? (
                  <CodeBlock value={bucketCors} />
                ) : (
                  <span className="muted">No CORS configuration to display.</span>
                )}
              </Panel>
            </>
          )}
          {bucketTab === 'Objects' && (
            <Panel
              title={`Objects (${visibleEntries.length})`}
              description="Objects are the fundamental entities stored in S3."
              actions={
                <div className="inline-actions flex-wrap">
                  <CopyButton
                    value={
                      selectedFileKeys[0]
                        ? `s3://${activeBucket}/${selectedFileKeys[0]}`
                        : `s3://${activeBucket}/${folderPrefix}`
                    }
                    label="Copy S3 URI"
                  />
                  <ActionButton
                    action="download"
                    disabled={selectedFileObjects.length !== 1 || hasFolderInSelection || loading}
                    onClick={() =>
                      selectedFileObjects[0] && void handleDownload(selectedFileObjects[0])
                    }
                  >
                    Download
                  </ActionButton>
                  <ActionButton
                    action="copy"
                    disabled={!selectedFileKeys.length || hasFolderInSelection || loading}
                    onClick={() => openTransfer('copy')}
                  >
                    Copy
                  </ActionButton>
                  <ActionButton
                    action="move"
                    disabled={!selectedFileKeys.length || hasFolderInSelection || loading}
                    onClick={() => openTransfer('move')}
                  >
                    Move
                  </ActionButton>
                  <ActionButton
                    action="edit"
                    disabled={selectedFileObjects.length !== 1 || hasFolderInSelection || loading}
                    onClick={() => {
                      setRenameNewKey(selectedFileObjects[0]?.key ?? '');
                      setRenameOpen(true);
                    }}
                  >
                    Rename
                  </ActionButton>
                  <ActionButton
                    action="delete"
                    disabled={selectedObjectKeys.size === 0 || loading}
                    onClick={() => setBatchDeleteOpen(true)}
                  >
                    Delete
                  </ActionButton>
                  <ActionButton action="create" onClick={() => setFolderCreateOpen(true)}>
                    Create folder
                  </ActionButton>
                  <label className="button-like primary-like">
                    <Upload className="h-4 w-4" />
                    Upload
                    <input
                      ref={uploadInputRef}
                      type="file"
                      disabled={loading}
                      onChange={(event) => {
                        const file = event.target.files?.[0];
                        if (file) void handleUpload(file);
                      }}
                    />
                  </label>
                </div>
              }
            >
              <SearchInput
                value={findFilter}
                onChange={(v) => {
                  setFindFilter(v);
                  setObjectPage(0);
                }}
                placeholder="Find objects by prefix"
              />
              {pagedEntries.length ? (
                <>
                  <DataTable>
                    <DataTableHead>
                      <tr>
                        <th className="check-cell">
                          <input
                            type="checkbox"
                            aria-label="Select all"
                            checked={
                              pagedEntries
                                .filter((e) => e.kind === 'object')
                                .every((e) =>
                                  selectedObjectKeys.has(
                                    e.kind === 'object' ? e.object.key : '',
                                  ),
                                ) &&
                              pagedEntries.some((e) => e.kind === 'object')
                            }
                            onChange={(e) => toggleSelectAllVisible(e.target.checked)}
                          />
                        </th>
                        <th>Name</th>
                        <th>Type</th>
                        <th>Last modified</th>
                        <th>Size</th>
                        <th>Storage class</th>
                      </tr>
                    </DataTableHead>
                    <DataTableBody>
                      {pagedEntries.map((entry) =>
                        entry.kind === 'folder' ? (
                          <tr key={entry.prefix}>
                            <td className="check-cell" />
                            <td>
                              <button
                                type="button"
                                className="link-button with-icon"
                                onClick={() => goFolder(entry.prefix)}
                              >
                                <Folder className="h-4 w-4" />
                                {entry.prefix.slice(folderPrefix.length)}
                              </button>
                            </td>
                            <td>Folder</td>
                            <td>
                              <code>—</code>
                            </td>
                            <td>—</td>
                            <td>—</td>
                          </tr>
                        ) : (
                          <tr
                            key={entry.object.key}
                            className={
                              selectedObjectKeys.has(entry.object.key) ? 'row-checked' : undefined
                            }
                          >
                            <td className="check-cell">
                              <input
                                type="checkbox"
                                aria-label={`Select ${entry.object.key}`}
                                checked={selectedObjectKeys.has(entry.object.key)}
                                onChange={(e) =>
                                  toggleObjectSelected(entry.object.key, e.target.checked)
                                }
                              />
                            </td>
                            <td>
                              <button
                                type="button"
                                className="link-button with-icon"
                                onClick={() => setObjectDetail(entry.object)}
                              >
                                <File className="h-4 w-4" />
                                {entry.object.key.slice(folderPrefix.length)}
                              </button>
                            </td>
                            <td>{fileTypeLabel(entry.object.key)}</td>
                            <td>
                              <code>
                                {entry.object.lastModified
                                  ? formatDateTime(entry.object.lastModified)
                                  : '—'}
                              </code>
                            </td>
                            <td>{formatBytes(entry.object.size)}</td>
                            <td>Standard</td>
                          </tr>
                        ),
                      )}
                    </DataTableBody>
                  </DataTable>
                  <div className="pagination">
                    <ActionButton
                      action="previous"
                      disabled={objectPage === 0}
                      onClick={() => setObjectPage((p) => p - 1)}
                    >
                      Previous
                    </ActionButton>
                    <span>
                      Page {objectPage + 1} of {objectPageCount}
                      {hasMore ? ' · more in bucket' : ''}
                    </span>
                    <ActionButton
                      action="next"
                      disabled={objectPage + 1 >= objectPageCount && !hasMore}
                      onClick={() => {
                        if (objectPage + 1 < objectPageCount) {
                          setObjectPage((p) => p + 1);
                        } else if (hasMore) {
                          void loadObjects(true, continuationToken);
                        }
                      }}
                    >
                      Next
                    </ActionButton>
                  </div>
                </>
              ) : (
                <EmptyState
                  resource="objects"
                  action={
                    loading
                      ? 'Listing objects…'
                      : findFilter
                        ? 'No objects match this prefix.'
                        : 'Upload files or create a folder here.'
                  }
                />
              )}
            </Panel>
          )}
          <div className="danger-row">
            <ActionButton action="purge" disabled={loading} onClick={() => setEmptyBucketTarget(activeBucket)}>
              Empty bucket
            </ActionButton>
            <ActionButton
              action="delete"
              disabled={loading}
              onClick={() => {
                if (objects.length > 0) {
                  setError(`Bucket ${activeBucket} is not empty. Empty the bucket before deleting it.`);
                } else {
                  setDeleteBucketDialog(true);
                }
              }}
            >
              Delete bucket
            </ActionButton>
          </div>
        </>
      )}

      {activeBucket && objectDetail && (
        <>
          <div className="object-head">
            <div>
              <h2>{objectDetail.key.split('/').pop()}</h2>
            </div>
            <div className="inline-actions">
              <CopyButton
                value={`s3://${activeBucket}/${objectDetail.key}`}
                label="Copy S3 URI"
              />
              <ActionButton action="download" onClick={() => void handleDownload(objectDetail)}>
                Download
              </ActionButton>
              <ActionButton action="copy" onClick={() => openCopyDialog(objectDetail)}>
                Copy
              </ActionButton>
              <ActionButton action="back" onClick={() => setObjectDetail(null)}>
                Back to objects
              </ActionButton>
            </div>
          </div>
          <Panel title="Object overview">
            <div className="detail-grid">
              {(
                [
                  ['Key', objectDetail.key],
                  ['Size', formatBytes(objectDetail.size)],
                  ['Last modified', objectDetail.lastModified ? formatDateTime(objectDetail.lastModified) : '—'],
                  ['Entity tag (Etag)', objectDetail.etag ?? '—'],
                  ['Storage class', 'Standard'],
                  ['Version ID', 'null'],
                ] as const
              ).map(([k, v]) => (
                <DetailField key={k} label={k}>
                  <code>{v}</code>
                </DetailField>
              ))}
              <CopyField label="S3 URI" value={`s3://${activeBucket}/${objectDetail.key}`} />
              <CopyField label="Object URL" value={`/runtime/${activeBucket}/${objectDetail.key}`} />
            </div>
          </Panel>
          <Panel title="Preview">
            {previewLoading ? (
              <p className="text-sm text-muted-foreground">Loading preview…</p>
            ) : objectPreview ? (
              <CodeBlock value={objectPreview} />
            ) : (
              <span className="muted">No preview available.</span>
            )}
          </Panel>
          <Panel
            title="Versions (1)"
            description="Enable Bucket Versioning to keep previous versions."
          >
            <DataTable>
              <DataTableHead>
                <tr>
                  <th>Version ID</th>
                  <th>Last modified</th>
                  <th>Size</th>
                </tr>
              </DataTableHead>
              <DataTableBody>
                <tr>
                  <td>
                    <code>null</code> <StatusBadge tone="blue">Current</StatusBadge>
                  </td>
                  <td>
                    <code>
                      {objectDetail.lastModified ? formatDateTime(objectDetail.lastModified) : '—'}
                    </code>
                  </td>
                  <td>{formatBytes(objectDetail.size)}</td>
                </tr>
              </DataTableBody>
            </DataTable>
          </Panel>
        </>
      )}

      <FormDialog
        open={createOpen}
        onOpenChange={setCreateOpen}
        title="Create bucket"
        submitLabel="Create bucket"
        busy={loading}
        onSubmit={() => handleCreateBucket()}
      >
        <FormSection title="General configuration">
          <Field label="AWS Region">
            <Input value={`US East (N. Virginia) ${awsRegion}`} readOnly />
          </Field>
          <Field fullWidth label="Bucket name" hint="Must be unique; lowercase letters, numbers, dots, hyphens.">
            <Input
              value={newBucketName}
              placeholder="my-bucket"
              onChange={(e) => setNewBucketName(e.target.value)}
            />
          </Field>
          <label className="check-line">
            <input
              type="checkbox"
              checked={createBlockPublic}
              onChange={(e) => setCreateBlockPublic(e.target.checked)}
            />
            Block all public access
          </label>
        </FormSection>
        <FormSection title="Bucket Versioning">
          <Field label="Bucket Versioning">
            <ConsoleSelect
              value={createVersioning}
              aria-label="Bucket Versioning"
              onChange={(e) => setCreateVersioning(e.target.value)}
            >
              <option value="Disabled">Disable</option>
              <option value="Enabled">Enable</option>
            </ConsoleSelect>
          </Field>
        </FormSection>
        <FormSection title="Default encryption">
          <Field label="Default encryption">
            <ConsoleSelect
              value={createEncryption}
              aria-label="Default encryption"
              onChange={(e) => setCreateEncryption(e.target.value)}
            >
              <option value="Disabled">Disabled</option>
              <option value="SSE-S3">SSE-S3</option>
              <option value="SSE-KMS">SSE-KMS</option>
            </ConsoleSelect>
          </Field>
          {createEncryption === 'SSE-KMS' ? (
            <Field label="KMS key ID or ARN (optional)">
              <Input
                value={createKmsKeyId}
                onChange={(e) => setCreateKmsKeyId(e.target.value)}
                placeholder="alias/… or arn:aws:kms:…"
                className="font-mono"
                aria-label="KMS key for new bucket"
              />
            </Field>
          ) : null}
        </FormSection>
        <Notice dismissible>
          Enable applies bucket versioning. Default encryption (SSE-S3 or SSE-KMS) and block public access apply on
          create when selected.
        </Notice>
      </FormDialog>

      <FormDialog
        open={pabOpen}
        onOpenChange={setPabOpen}
        title="Edit block public access"
        submitLabel="Save changes"
        busy={loading}
        onSubmit={() => savePublicAccess()}
      >
        <label className="check-line">
          <input
            type="checkbox"
            checked={blocksAllPublicAccess(pabDraft)}
            onChange={(e) => {
              const on = e.target.checked;
              setPabDraft({
                blockPublicAcls: on,
                ignorePublicAcls: on,
                blockPublicPolicy: on,
                restrictPublicBuckets: on,
              });
            }}
          />
          Block all public access
        </label>
        <label className="check-line">
          <input
            type="checkbox"
            checked={pabDraft.blockPublicAcls}
            onChange={(e) => setPabFlag('blockPublicAcls', e.target.checked)}
          />
          Block public ACLs
        </label>
        <label className="check-line">
          <input
            type="checkbox"
            checked={pabDraft.ignorePublicAcls}
            onChange={(e) => setPabFlag('ignorePublicAcls', e.target.checked)}
          />
          Ignore public ACLs
        </label>
        <label className="check-line">
          <input
            type="checkbox"
            checked={pabDraft.blockPublicPolicy}
            onChange={(e) => setPabFlag('blockPublicPolicy', e.target.checked)}
          />
          Block public bucket policies
        </label>
        <label className="check-line">
          <input
            type="checkbox"
            checked={pabDraft.restrictPublicBuckets}
            onChange={(e) => setPabFlag('restrictPublicBuckets', e.target.checked)}
          />
          Restrict public buckets
        </label>
      </FormDialog>

      <FormDialog
        open={transferOpen}
        onOpenChange={setTransferOpen}
        title={`${transferMode === 'move' ? 'Move' : 'Copy'} ${selectedFileKeys.length} object(s)`}
        submitLabel={transferMode === 'move' ? 'Move' : 'Copy'}
        busy={loading}
        onSubmit={async () => {
          const ok = await handleTransferSelected();
          if (ok) setTransferOpen(false);
          return ok;
        }}
      >
        <Field label="Destination bucket">
          <select
            className="native-select"
            value={transferDestBucket}
            onChange={(e) => setTransferDestBucket(e.target.value)}
          >
            {buckets.map((b) => (
              <option key={b.name} value={b.name}>
                {b.name}
              </option>
            ))}
          </select>
        </Field>
        <Field label="Destination prefix" hint="Leave empty for the bucket root.">
          <Input
            value={transferDestPrefix}
            placeholder="backup/"
            onChange={(e) => setTransferDestPrefix(e.target.value)}
          />
        </Field>
      </FormDialog>

      <FormDialog
        open={renameOpen}
        onOpenChange={setRenameOpen}
        title="Rename object"
        submitLabel="Save changes"
        busy={loading}
        onSubmit={async () => {
          const ok = await handleRenameObject();
          if (ok) setRenameOpen(false);
          return ok;
        }}
      >
        <Field label="New object key">
          <Input value={renameNewKey} onChange={(e) => setRenameNewKey(e.target.value)} />
        </Field>
      </FormDialog>

      <ConfirmDialog
        open={emptyBucketTarget !== null}
        onOpenChange={(open) => !open && setEmptyBucketTarget(null)}
        title={emptyBucketTarget ? `Empty bucket ${emptyBucketTarget}?` : 'Empty bucket?'}
        consequence="Every object in this bucket is deleted. This cannot be undone."
        confirmLabel="Empty"
        tone="bad"
        busy={loading}
        onConfirm={() => emptyBucketTarget && void handleEmptyBucket(emptyBucketTarget)}
      />

      <FormDialog
        open={copySource !== null}
        onOpenChange={(open) => !open && setCopySource(null)}
        title="Copy object"
        submitLabel="Copy"
        busy={loading}
        onSubmit={() => handleCopyObject()}
      >
        {copySource && activeBucket && (
          <Notice dismissible>
            Source: s3://{activeBucket}/{copySource.key}
          </Notice>
        )}
        <Field label="Destination bucket">
          <select
            className="mt-1 w-full rounded-md border border-input bg-background px-3 py-2 text-sm"
            value={copyDestBucket}
            onChange={(e) => setCopyDestBucket(e.target.value)}
          >
            {buckets.map((b) => (
              <option key={b.name} value={b.name}>
                {b.name}
              </option>
            ))}
          </select>
        </Field>
        <Field label="Destination key">
          <Input value={copyDestKey} onChange={(e) => setCopyDestKey(e.target.value)} />
        </Field>
      </FormDialog>

      <FormDialog
        open={folderCreateOpen}
        onOpenChange={setFolderCreateOpen}
        title="Create folder"
        submitLabel="Create folder"
        busy={loading}
        onSubmit={async () => {
          const ok = await handleCreateFolder(newFolderName);
          if (ok) {
            setNewFolderName('');
            setFolderCreateOpen(false);
          }
          return ok;
        }}
      >
        <Field label="Folder name">
          <Input
            value={newFolderName}
            placeholder="reports"
            onChange={(e) => setNewFolderName(e.target.value)}
          />
        </Field>
      </FormDialog>

      <ConfirmDialog
        open={deleteBucketDialog}
        onOpenChange={setDeleteBucketDialog}
        title="Delete bucket?"
        consequence={
          activeBucket
            ? `Delete "${activeBucket}"? The bucket must be empty (delete all objects first).`
            : 'Delete this bucket?'
        }
        confirmLabel="Delete bucket"
        tone="bad"
        busy={loading}
        onConfirm={() => void handleDeleteBucket()}
      />

      <ConfirmDialog
        open={deleteObjectTarget !== null}
        onOpenChange={(open) => !open && setDeleteObjectTarget(null)}
        title="Delete object?"
        consequence={
          deleteObjectTarget
            ? `Permanently delete "${deleteObjectTarget.key}"?`
            : 'Delete this object?'
        }
        confirmLabel="Delete object"
        tone="bad"
        busy={loading}
        onConfirm={() => void handleDeleteObject()}
      />

      <FormDialog
        open={policyOpen}
        onOpenChange={setPolicyOpen}
        title="Edit bucket policy"
        description="JSON policy document. Leave the editor empty to remove the policy."
        submitLabel="Save"
        busy={loading}
        onSubmit={() => saveBucketPolicy()}
      >
        <Field label="Policy JSON">
          <Textarea
            rows={12}
            className="font-mono text-sm"
            spellCheck={false}
            value={policyDraft}
            onChange={(e) => setPolicyDraft(e.target.value)}
          />
        </Field>
      </FormDialog>

      <FormDialog
        open={corsOpen}
        onOpenChange={setCorsOpen}
        title="Edit CORS configuration"
        description="JSON array of rules. Use [] or leave empty to remove CORS."
        submitLabel="Save"
        busy={loading}
        onSubmit={() => saveBucketCors()}
      >
        <Field label="CORS rules">
          <Textarea
            rows={12}
            className="font-mono text-sm"
            spellCheck={false}
            value={corsDraft}
            onChange={(e) => setCorsDraft(e.target.value)}
          />
        </Field>
      </FormDialog>

      <FormDialog
        open={tagsOpen}
        onOpenChange={setTagsOpen}
        title="Edit bucket tags"
        description="Remove every row to clear the tag set."
        submitLabel="Save"
        busy={loading}
        onSubmit={() => saveBucketTags()}
      >
        {tagDraft.map((tag, index) => (
          <div key={index} className="inline-actions flex-wrap">
            <Input
              aria-label={`Tag key ${index + 1}`}
              placeholder="Key"
              value={tag.key}
              onChange={(e) =>
                setTagDraft((rows) =>
                  rows.map((row, i) => (i === index ? { ...row, key: e.target.value } : row)),
                )
              }
            />
            <Input
              aria-label={`Tag value ${index + 1}`}
              placeholder="Value"
              value={tag.value}
              onChange={(e) =>
                setTagDraft((rows) =>
                  rows.map((row, i) => (i === index ? { ...row, value: e.target.value } : row)),
                )
              }
            />
            <Button
              size="sm"
              variant="outline"
              type="button"
              onClick={() => setTagDraft((rows) => rows.filter((_, i) => i !== index))}
            >
              Remove
            </Button>
          </div>
        ))}
        <Button
          size="sm"
          variant="outline"
          type="button"
          onClick={() => setTagDraft((rows) => [...rows, { key: '', value: '' }])}
        >
          Add tag
        </Button>
      </FormDialog>

      <ConfirmDialog
        open={batchDeleteOpen}
        onOpenChange={setBatchDeleteOpen}
        title="Delete selected objects?"
        consequence={
          selectedObjectKeys.size > 0
            ? `Permanently delete ${selectedObjectKeys.size} object(s) via DeleteObjects? ${[...selectedObjectKeys]
                .slice(0, 3)
                .map((k) => `"${k}"`)
                .join(', ')}${selectedObjectKeys.size > 3 ? ` and ${selectedObjectKeys.size - 3} more` : ''}.`
            : 'Delete selected objects?'
        }
        confirmLabel="Delete objects"
        tone="bad"
        busy={loading}
        onConfirm={() => void handleDeleteSelectedObjects()}
      />
    </>
  );
}
