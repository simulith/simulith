import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { useSearchParams } from 'react-router-dom';
import { toast } from 'sonner';
import { Input } from '@/components/ui/input';
import { Textarea } from '@/components/ui/textarea';
import {
  ActionButton,
  ClickableRow,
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
import LambdaMonitorTab from './LambdaMonitorTab';
import {
  createEventSourceMapping,
  createFunctionUrlConfig,
  deleteEventSourceMapping,
  deleteFunction,
  deleteFunctionUrlConfig,
  deleteLayerVersion,
  getEventSourceMapping,
  getFunction,
  getFunctionUrlConfig,
  listFunctionVersions,
  getLayerVersion,
  invokeFunction,
  lambdaCloudWatchLogGroup,
  listEventSourceMappings,
  listFunctions,
  listLayers,
  listLayerVersions,
  publishLayerVersion,
  updateFunctionCode,
  updateFunctionConfiguration,
  type EventSourceMappingDetail,
  type EventSourceMappingSummary,
  type FunctionDetail,
  type FunctionUrlConfig,
  type FunctionVersionSummary,
  type FunctionSummary,
  type InvokeResult,
  type LayerSummary,
  type LayerVersionDetail,
  type LayerVersionSummary,
} from '../services/lambda';
import { getRecentEventsFromLatestStream, type LogEventSummary } from '../services/cloudwatchlogs';
import { listQueues, sqsQueueArn, type QueueInfo } from '../services/sqs';
import { formatDateTime } from '../utils/format';

const CW_LOG_POLL_MS = [400, 900, 1600] as const;

async function pollLambdaCloudWatchLines(logGroup: string): Promise<LogEventSummary[]> {
  for (const delayMs of CW_LOG_POLL_MS) {
    await new Promise((resolve) => setTimeout(resolve, delayMs));
    const events = await getRecentEventsFromLatestStream(logGroup, 30);
    if (events.length > 0) return events;
  }
  return getRecentEventsFromLatestStream(logGroup, 30);
}

const DEFAULT_PAYLOAD = '{\n  "hello": "console"\n}';

const LAYER_NAME_PATTERN = /^[a-zA-Z0-9-_]+$/;

const COMPATIBLE_RUNTIMES = ['nodejs20.x', 'nodejs18.x', 'python3.12', 'python3.11', 'python3.9'] as const;

const LAYER_PUBLISH_CLI = `aws lambda publish-layer-version \\
  --layer-name my-deps \\
  --zip-file fileb://layer.zip \\
  --compatible-runtimes nodejs20.x \\
  --endpoint-url http://127.0.0.1:4566`;

const MAIN_TABS = ['Functions', 'Layers'] as const;

const FUNCTION_DETAIL_TABS = [
  'Code',
  'Test',
  'Configuration',
  'Triggers',
  'Versions and aliases',
  'Monitor',
] as const;

function formatListMemory(mb?: number): string {
  if (mb == null) return '—';
  return `${mb} MB`;
}

function formatListTimeout(seconds?: number): string {
  if (seconds == null) return '—';
  return `${seconds}s`;
}

function sqsSourceLabel(arn: string): string {
  const parts = arn.split(':');
  const name = parts[parts.length - 1] ?? arn;
  return `SQS · ${name}`;
}

type MainTab = 'functions' | 'layers';

function prettyJson(text: string): string {
  const trimmed = text.trim();
  if (!trimmed) return '(empty)';
  try {
    return JSON.stringify(JSON.parse(trimmed), null, 2);
  } catch {
    return text;
  }
}

function formatBytes(size?: number): string {
  if (size == null) return '—';
  if (size < 1024) return `${size} B`;
  if (size < 1024 * 1024) return `${(size / 1024).toFixed(1)} KB`;
  return `${(size / (1024 * 1024)).toFixed(2)} MB`;
}

function formatRuntimes(runtimes: string[]): string {
  return runtimes.length > 0 ? runtimes.join(', ') : '—';
}

function mainTabFromLabel(label: string): MainTab {
  if (label === 'Layers') return 'layers';
  return 'functions';
}

function mainTabLabel(tab: MainTab): string {
  if (tab === 'layers') return 'Layers';
  return 'Functions';
}

function stateTone(state?: string): 'ok' | 'warn' | 'bad' | 'neutral' {
  const value = (state ?? '').toLowerCase();
  if (!value) return 'neutral';
  if (value === 'active' || value === 'enabled') return 'ok';
  if (value.includes('fail') || value.includes('error')) return 'bad';
  return 'warn';
}

function detailCode(value?: string | number) {
  if (value == null || value === '') return <code>—</code>;
  return <code>{value}</code>;
}

function detailTabFromQuery(tab: string | null): string {
  if (tab && (FUNCTION_DETAIL_TABS as readonly string[]).includes(tab)) return tab;
  return 'Code';
}

export default function LambdaPage() {
  const [searchParams] = useSearchParams();
  const [mainTab, setMainTab] = useState<MainTab>('functions');

  const [functions, setFunctions] = useState<FunctionSummary[]>([]);
  const [selectedName, setSelectedName] = useState(() => searchParams.get('function') ?? '');
  const [detail, setDetail] = useState<FunctionDetail | null>(null);
  const [functionUrl, setFunctionUrl] = useState<FunctionUrlConfig | null>(null);
  const [functionUrlLoading, setFunctionUrlLoading] = useState(false);
  const [deleteFunctionUrlOpen, setDeleteFunctionUrlOpen] = useState(false);
  const [functionVersions, setFunctionVersions] = useState<FunctionVersionSummary[]>([]);
  const [versionsLoading, setVersionsLoading] = useState(false);
  const [payload, setPayload] = useState(DEFAULT_PAYLOAD);
  const [invokeResult, setInvokeResult] = useState<InvokeResult | null>(null);
  const [showCloudWatchAfterInvoke, setShowCloudWatchAfterInvoke] = useState(true);
  const [cloudWatchLines, setCloudWatchLines] = useState<LogEventSummary[] | null>(null);
  const [cloudWatchLinesLoading, setCloudWatchLinesLoading] = useState(false);
  const [deleteDialog, setDeleteDialog] = useState(false);
  const [editConfigOpen, setEditConfigOpen] = useState(false);
  const [editTimeout, setEditTimeout] = useState('3');
  const [editMemory, setEditMemory] = useState('128');
  const [editRuntime, setEditRuntime] = useState('nodejs20.x');
  const [editHandler, setEditHandler] = useState('');
  const [editEnvJson, setEditEnvJson] = useState('{}');

  const [layers, setLayers] = useState<LayerSummary[]>([]);
  const [selectedLayer, setSelectedLayer] = useState('');
  const [layerVersions, setLayerVersions] = useState<LayerVersionSummary[]>([]);
  const [selectedVersion, setSelectedVersion] = useState<number | null>(null);
  const [layerDetail, setLayerDetail] = useState<LayerVersionDetail | null>(null);
  const [publishOpen, setPublishOpen] = useState(false);
  const [publishFormKey, setPublishFormKey] = useState(0);
  const [publishLayerName, setPublishLayerName] = useState('');
  const [publishDescription, setPublishDescription] = useState('');
  const [publishZip, setPublishZip] = useState<File | null>(null);
  const [publishRuntimes, setPublishRuntimes] = useState<string[]>(['nodejs20.x']);
  const [deleteLayerVersionDialog, setDeleteLayerVersionDialog] = useState(false);

  const [triggerMappings, setTriggerMappings] = useState<EventSourceMappingSummary[]>([]);
  const [selectedMappingUuid, setSelectedMappingUuid] = useState('');
  const [mappingDetail, setMappingDetail] = useState<EventSourceMappingDetail | null>(null);
  const [deleteMappingDialog, setDeleteMappingDialog] = useState(false);
  const [createMappingOpen, setCreateMappingOpen] = useState(false);
  const [createMappingQueues, setCreateMappingQueues] = useState<QueueInfo[]>([]);
  const [createMappingQueueName, setCreateMappingQueueName] = useState('');
  const [createMappingBatchSize, setCreateMappingBatchSize] = useState('10');
  const [createMappingEnabled, setCreateMappingEnabled] = useState(true);

  const [loading, setLoading] = useState(false);
  const [functionsLoading, setFunctionsLoading] = useState(false);
  const [functionDetailLoading, setFunctionDetailLoading] = useState(false);
  const [actionBusy, setActionBusy] = useState(false);
  const [functionDetailTab, setFunctionDetailTab] = useState<string>(() =>
    detailTabFromQuery(searchParams.get('tab')),
  );
  const [codeZip, setCodeZip] = useState<File | null>(null);
  const [codeUploadKey, setCodeUploadKey] = useState(0);
  const [error, setError] = useState<string | null>(null);
  const [functionFilter, setFunctionFilter] = useState('');
  const [layerFilter, setLayerFilter] = useState('');

  const filteredFunctions = useMemo(() => {
    const q = functionFilter.trim().toLowerCase();
    if (!q) return functions;
    return functions.filter((f) => f.name.toLowerCase().includes(q));
  }, [functions, functionFilter]);

  const filteredLayers = useMemo(() => {
    const q = layerFilter.trim().toLowerCase();
    if (!q) return layers;
    return layers.filter((l) => l.name.toLowerCase().includes(q));
  }, [layers, layerFilter]);

  const loadFunctions = useCallback(async () => {
    setError(null);
    setFunctionsLoading(true);
    try {
      const list = await listFunctions();
      setFunctions(list);
      setSelectedName((prev) => {
        if (list.length === 0) return '';
        if (prev && list.some((f) => f.name === prev)) return prev;
        return list[0]!.name;
      });
      if (list.length === 0) {
        setDetail(null);
        setInvokeResult(null);
      }
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to list functions');
    } finally {
      setFunctionsLoading(false);
    }
  }, []);

  const loadLayers = useCallback(async () => {
    setError(null);
    setLoading(true);
    try {
      const list = await listLayers();
      setLayers(list);
      if (list.length > 0 && !list.some((l) => l.name === selectedLayer)) {
        setSelectedLayer(list[0]!.name);
      }
      if (list.length === 0) {
        setSelectedLayer('');
        setLayerVersions([]);
        setSelectedVersion(null);
        setLayerDetail(null);
      }
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to list layers');
      setLayers([]);
      setSelectedLayer('');
    } finally {
      setLoading(false);
    }
  }, [selectedLayer]);

  const selectedMappingUuidRef = useRef(selectedMappingUuid);
  selectedMappingUuidRef.current = selectedMappingUuid;

  const loadTriggerMappings = useCallback(async (functionName: string) => {
    if (!functionName) {
      setTriggerMappings([]);
      setSelectedMappingUuid('');
      setMappingDetail(null);
      return;
    }
    setError(null);
    setLoading(true);
    try {
      const list = await listEventSourceMappings(functionName);
      setTriggerMappings(list);
      const current = selectedMappingUuidRef.current;
      if (list.length > 0 && !list.some((m) => m.uuid === current)) {
        setSelectedMappingUuid(list[0]!.uuid);
      }
      if (list.length === 0) {
        setSelectedMappingUuid('');
        setMappingDetail(null);
      }
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to list event source mappings');
      setTriggerMappings([]);
      setSelectedMappingUuid('');
      setMappingDetail(null);
    } finally {
      setLoading(false);
    }
  }, []);

  const loadFunctionVersions = useCallback(async (name: string) => {
    if (!name) {
      setFunctionVersions([]);
      return;
    }
    setVersionsLoading(true);
    try {
      setFunctionVersions(await listFunctionVersions(name));
    } catch (err) {
      setFunctionVersions([]);
      setError(err instanceof Error ? err.message : 'Failed to list function versions');
    } finally {
      setVersionsLoading(false);
    }
  }, []);

  const loadFunctionUrl = useCallback(async (name: string) => {
    if (!name) {
      setFunctionUrl(null);
      return;
    }
    setFunctionUrlLoading(true);
    try {
      setFunctionUrl(await getFunctionUrlConfig(name));
    } catch (err) {
      setFunctionUrl(null);
      setError(err instanceof Error ? err.message : 'Failed to load function URL');
    } finally {
      setFunctionUrlLoading(false);
    }
  }, []);

  const loadDetail = useCallback(async (name: string) => {
    if (!name) {
      setDetail(null);
      setFunctionUrl(null);
      setFunctionVersions([]);
      return;
    }
    setError(null);
    setFunctionDetailLoading(true);
    try {
      const fn = await getFunction(name);
      setDetail(fn);
      void loadFunctionUrl(name);
      void loadFunctionVersions(name);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to load function');
      setDetail(null);
      setFunctionUrl(null);
      setFunctionVersions([]);
    } finally {
      setFunctionDetailLoading(false);
    }
  }, [loadFunctionUrl, loadFunctionVersions]);

  useEffect(() => {
    if (mainTab === 'functions') {
      void loadFunctions();
    } else {
      void loadLayers();
    }
  }, [mainTab, loadFunctions, loadLayers]);

  useEffect(() => {
    if (mainTab !== 'functions' || !selectedName) return;
    void loadDetail(selectedName);
    setInvokeResult(null);
    setFunctionDetailTab('Configuration');
  }, [mainTab, selectedName, loadDetail]);

  const triggersSurface = mainTab === 'functions' && functionDetailTab === 'Triggers';

  useEffect(() => {
    if (!triggersSurface || !selectedName) return;
    void loadTriggerMappings(selectedName);
  }, [triggersSurface, selectedName, loadTriggerMappings]);

  useEffect(() => {
    if (triggersSurface) return;
    setTriggerMappings([]);
    setSelectedMappingUuid('');
    setMappingDetail(null);
  }, [triggersSurface]);

  useEffect(() => {
    if (!triggersSurface || !selectedMappingUuid) {
      if (!triggersSurface) setMappingDetail(null);
      return;
    }
    let cancelled = false;
    (async () => {
      setLoading(true);
      setError(null);
      try {
        const detailOut = await getEventSourceMapping(selectedMappingUuid);
        if (!cancelled) setMappingDetail(detailOut);
      } catch (err) {
        if (!cancelled) {
          setMappingDetail(null);
          setError(err instanceof Error ? err.message : 'Failed to load event source mapping');
        }
      } finally {
        if (!cancelled) setLoading(false);
      }
    })();
    return () => {
      cancelled = true;
    };
  }, [triggersSurface, selectedMappingUuid]);

  useEffect(() => {
    if (mainTab !== 'layers' || !selectedLayer) {
      setLayerVersions([]);
      setSelectedVersion(null);
      setLayerDetail(null);
      return;
    }
    let cancelled = false;
    (async () => {
      setLoading(true);
      setError(null);
      try {
        const versions = await listLayerVersions(selectedLayer);
        if (cancelled) return;
        setLayerVersions(versions);
        const nextVersion = versions[0]?.version ?? null;
        setSelectedVersion(nextVersion);
      } catch (err) {
        if (cancelled) return;
        setLayerVersions([]);
        setSelectedVersion(null);
        setLayerDetail(null);
        setError(err instanceof Error ? err.message : 'Failed to list layer versions');
      } finally {
        if (!cancelled) setLoading(false);
      }
    })();
    return () => {
      cancelled = true;
    };
  }, [mainTab, selectedLayer]);

  useEffect(() => {
    if (mainTab !== 'layers' || !selectedLayer || selectedVersion == null) {
      setLayerDetail(null);
      return;
    }
    let cancelled = false;
    (async () => {
      setLoading(true);
      setError(null);
      try {
        const detailOut = await getLayerVersion(selectedLayer, selectedVersion);
        if (!cancelled) setLayerDetail(detailOut);
      } catch (err) {
        if (!cancelled) {
          setLayerDetail(null);
          setError(err instanceof Error ? err.message : 'Failed to load layer version');
        }
      } finally {
        if (!cancelled) setLoading(false);
      }
    })();
    return () => {
      cancelled = true;
    };
  }, [mainTab, selectedLayer, selectedVersion]);

  async function handleInvoke() {
    if (!selectedName) return;
    let parsed: unknown;
    try {
      parsed = JSON.parse(payload);
      if (parsed === null || typeof parsed !== 'object' || Array.isArray(parsed)) {
        throw new Error('Payload must be a JSON object');
      }
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Invalid JSON payload');
      return;
    }
    void parsed;

    setActionBusy(true);
    setError(null);
    setInvokeResult(null);
    setCloudWatchLines(null);
    try {
      const result = await invokeFunction(selectedName, payload);
      setInvokeResult(result);
      if (result.functionError) {
        toast.warning(`Invoke completed with function error: ${result.functionError}`);
      } else {
        toast.success('Invoke succeeded');
      }
      if (showCloudWatchAfterInvoke) {
        setCloudWatchLinesLoading(true);
        try {
          const logGroup = lambdaCloudWatchLogGroup(selectedName);
          const lines = await pollLambdaCloudWatchLines(logGroup);
          setCloudWatchLines(lines);
        } catch {
          setCloudWatchLines([]);
        } finally {
          setCloudWatchLinesLoading(false);
        }
      }
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to invoke function');
    } finally {
      setActionBusy(false);
    }
  }

  function openEditConfigDialog() {
    if (!detail) return;
    setEditTimeout(String(detail.timeout ?? 3));
    setEditMemory(String(detail.memorySize ?? 128));
    setEditRuntime(detail.runtime ?? 'nodejs20.x');
    setEditHandler(detail.handler ?? '');
    setEditEnvJson(JSON.stringify(detail.environment, null, 2));
    setEditConfigOpen(true);
  }

  async function handleSaveConfiguration(): Promise<boolean> {
    if (!selectedName) return false;
    const timeout = Number.parseInt(editTimeout, 10);
    const memorySize = Number.parseInt(editMemory, 10);
    if (!Number.isFinite(timeout) || timeout <= 0) {
      setError('Timeout must be a positive number (seconds)');
      return false;
    }
    if (!Number.isFinite(memorySize) || memorySize <= 0) {
      setError('Memory must be a positive number (MB)');
      return false;
    }
    const handler = editHandler.trim();
    if (!handler) {
      setError('Handler is required');
      return false;
    }
    const runtime = editRuntime.trim();
    if (!runtime) {
      setError('Runtime is required');
      return false;
    }
    let environment: Record<string, string>;
    const envTrim = editEnvJson.trim();
    if (!envTrim) {
      environment = {};
    } else {
      try {
        const parsed: unknown = JSON.parse(envTrim);
        if (typeof parsed !== 'object' || parsed === null || Array.isArray(parsed)) {
          setError('Environment must be a JSON object (key → string value)');
          return false;
        }
        environment = Object.fromEntries(
          Object.entries(parsed as Record<string, unknown>).map(([key, value]) => [
            key,
            String(value),
          ]),
        );
      } catch {
        setError('Environment JSON is invalid');
        return false;
      }
    }
    setActionBusy(true);
    setError(null);
    try {
      await updateFunctionConfiguration(selectedName, {
        timeout,
        memorySize,
        runtime,
        handler,
        environment,
      });
      toast.success(`Updated configuration for ${selectedName}`);
      await loadDetail(selectedName);
      return true;
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to update function configuration');
      return false;
    } finally {
      setActionBusy(false);
    }
  }

  async function handleDelete() {
    if (!selectedName) return;
    setActionBusy(true);
    setError(null);
    try {
      await deleteFunction(selectedName);
      toast.success(`Function "${selectedName}" deleted`);
      setSelectedName('');
      setDetail(null);
      setInvokeResult(null);
      await loadFunctions();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to delete function');
    } finally {
      setActionBusy(false);
      setDeleteDialog(false);
    }
  }

  async function handleDeleteMapping() {
    if (!selectedMappingUuid) return;
    setLoading(true);
    setError(null);
    try {
      await deleteEventSourceMapping(selectedMappingUuid);
      toast.success('Event source mapping deleted');
      setSelectedMappingUuid('');
      setMappingDetail(null);
      if (selectedName) await loadTriggerMappings(selectedName);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to delete event source mapping');
    } finally {
      setLoading(false);
      setDeleteMappingDialog(false);
    }
  }

  async function openCreateMappingDialog() {
    setError(null);
    setCreateMappingBatchSize('10');
    setCreateMappingEnabled(true);
    setLoading(true);
    try {
      const queues = await listQueues();
      setCreateMappingQueues(queues);
      setCreateMappingQueueName(queues[0]?.name ?? '');
      setCreateMappingOpen(true);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to list SQS queues');
    } finally {
      setLoading(false);
    }
  }

  async function handleCreateMapping(): Promise<boolean> {
    if (!selectedName) return false;
    const queueName = createMappingQueueName.trim();
    if (!queueName) {
      setError('Select an SQS queue');
      return false;
    }
    const batchSize = Number.parseInt(createMappingBatchSize, 10);
    if (!Number.isFinite(batchSize) || batchSize < 1 || batchSize > 10) {
      setError('Batch size must be between 1 and 10 (Simulith runtime cap)');
      return false;
    }
    setLoading(true);
    setError(null);
    try {
      const created = await createEventSourceMapping({
        functionName: selectedName,
        eventSourceArn: sqsQueueArn(queueName),
        batchSize,
        enabled: createMappingEnabled,
      });
      toast.success('Event source mapping created');
      setCreateMappingOpen(false);
      await loadTriggerMappings(selectedName);
      setSelectedMappingUuid(created.uuid);
      return true;
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to create event source mapping');
      return false;
    } finally {
      setLoading(false);
    }
  }

  async function handleUploadFunctionCode(): Promise<boolean> {
    if (!selectedName || !codeZip) {
      setError('Choose a .zip file to upload.');
      return false;
    }
    setLoading(true);
    setError(null);
    try {
      const zipBytes = new Uint8Array(await codeZip.arrayBuffer());
      await updateFunctionCode(selectedName, zipBytes);
      toast.success(`Uploaded code for ${selectedName}`);
      setCodeZip(null);
      setCodeUploadKey((key) => key + 1);
      await loadDetail(selectedName);
      await loadFunctions();
      return true;
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to upload function code');
      return false;
    } finally {
      setLoading(false);
    }
  }

  async function handlePublishLayer(): Promise<boolean> {
    const layerName = publishLayerName.trim();
    if (!layerName || !publishZip || publishRuntimes.length === 0) {
      setError('Layer name, zip file, and at least one compatible runtime are required');
      return false;
    }
    if (!LAYER_NAME_PATTERN.test(layerName)) {
      setError('Layer name may contain letters, numbers, hyphens, and underscores only');
      return false;
    }
    setLoading(true);
    setError(null);
    try {
      const zipBytes = new Uint8Array(await publishZip.arrayBuffer());
      const result = await publishLayerVersion({
        layerName,
        zipBytes,
        description: publishDescription.trim() || undefined,
        compatibleRuntimes: publishRuntimes,
      });
      toast.success(`Published ${result.layerName} version ${result.version}`);
      setPublishLayerName('');
      setPublishDescription('');
      setPublishZip(null);
      setPublishRuntimes(['nodejs20.x']);
      setPublishFormKey((key) => key + 1);
      setSelectedLayer(result.layerName);
      await loadLayers();
      return true;
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to publish layer version');
      return false;
    } finally {
      setLoading(false);
    }
  }

  function togglePublishRuntime(runtime: string) {
    setPublishRuntimes((prev) =>
      prev.includes(runtime) ? prev.filter((r) => r !== runtime) : [...prev, runtime],
    );
  }

  async function handleDeleteLayerVersion() {
    if (!selectedLayer || selectedVersion == null) return;
    const layerName = selectedLayer;
    const version = selectedVersion;
    setLoading(true);
    setError(null);
    try {
      await deleteLayerVersion(layerName, version);
      toast.success(`Deleted ${layerName} version ${version}`);
      const versions = await listLayerVersions(layerName);
      setLayerVersions(versions);
      if (versions.length === 0) {
        setSelectedVersion(null);
        setLayerDetail(null);
        await loadLayers();
      } else {
        setSelectedVersion(versions[0]!.version);
      }
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to delete layer version');
    } finally {
      setLoading(false);
      setDeleteLayerVersionDialog(false);
    }
  }

  function handleRefresh() {
    if (mainTab === 'layers') {
      void loadLayers();
      return;
    }
    void loadFunctions();
    if (!selectedName) return;
    void loadDetail(selectedName);
    if (functionDetailTab === 'Triggers') void loadTriggerMappings(selectedName);
  }

  const envEntries = Object.entries(detail?.environment ?? {}).sort(([a], [b]) => a.localeCompare(b));

  const functionPickerPanel = (
    <>
      {filteredFunctions.length ? (
        <DataTable>
          <DataTableHead>
            <tr>
              <th>Function name</th>
              <th>Runtime</th>
              <th>Memory</th>
              <th>Timeout</th>
            </tr>
          </DataTableHead>
          <DataTableBody>
            {filteredFunctions.map((fn) => (
              <ClickableRow
                key={fn.name}
                selected={fn.name === selectedName}
                onSelect={() => {
                  setSelectedName(fn.name);
                  setInvokeResult(null);
                }}
              >
                <td>
                  <code>{fn.name}</code>
                </td>
                <td>{fn.runtime ?? '—'}</td>
                <td>{formatListMemory(fn.memorySize)}</td>
                <td>{formatListTimeout(fn.timeout)}</td>
              </ClickableRow>
            ))}
          </DataTableBody>
        </DataTable>
      ) : functions.length === 0 ? (
        <EmptyState
          resource="functions"
          action="Seed demo data on the Dashboard for demo-fn, or create one with the AWS CLI or Terraform."
        />
      ) : (
        <EmptyState resource="functions" action="No functions match the filter." />
      )}
    </>
  );

  const functionTriggersBody = (
    <>
      <div className="inline-actions mb-3">
        <ActionButton
          action="create"
          disabled={loading || !selectedName}
          onClick={() => void openCreateMappingDialog()}
        >
          Add trigger
        </ActionButton>
      </div>
      {selectedName && triggerMappings.length > 0 && (
        <DataTable>
          <DataTableHead>
            <tr>
              <th>Source</th>
              <th>State</th>
              <th>Batch size</th>
              <th />
            </tr>
          </DataTableHead>
          <DataTableBody>
            {triggerMappings.map((mapping) => (
              <tr
                key={mapping.uuid}
                className={
                  mapping.uuid === selectedMappingUuid
                    ? 'clickable-row selected'
                    : 'clickable-row'
                }
                onClick={() => setSelectedMappingUuid(mapping.uuid)}
              >
                <td>
                  <code>{sqsSourceLabel(mapping.eventSourceArn)}</code>
                </td>
                <td>
                  {mapping.state ? (
                    <StatusBadge tone={stateTone(mapping.state)}>{mapping.state}</StatusBadge>
                  ) : (
                    <code>—</code>
                  )}
                </td>
                <td>{mapping.batchSize ?? '—'}</td>
                <td>
                  <div className="form-row">
                    <ActionButton
                      action="delete"
                      iconOnly
                      title="Delete trigger"
                      aria-label="Delete trigger"
                      disabled={loading}
                      onClick={(e) => {
                        e.stopPropagation();
                        setSelectedMappingUuid(mapping.uuid);
                        setDeleteMappingDialog(true);
                      }}
                    />
                  </div>
                </td>
              </tr>
            ))}
          </DataTableBody>
        </DataTable>
      )}
      {selectedName && triggerMappings.length === 0 && !loading && (
        <EmptyState
          resource="triggers"
          action={`No event source mappings for ${selectedName}. Add an SQS trigger above, use Seed, or Terraform examples/terraform/lambda.`}
        />
      )}
      {mappingDetail && (
        <div className="detail-grid action-panel">
          <DetailField label="UUID">
            <div className="copy-value">
              <code>{mappingDetail.uuid}</code>
              <CopyButton value={mappingDetail.uuid} label="UUID" />
            </div>
          </DetailField>
          <DetailField label="Source type">{detailCode(mappingDetail.sourceType)}</DetailField>
          <DetailField label="Event source ARN">{detailCode(mappingDetail.eventSourceArn)}</DetailField>
          <DetailField label="Function ARN">{detailCode(mappingDetail.functionArn)}</DetailField>
          <DetailField label="State">
            {mappingDetail.state ? (
              <StatusBadge tone={stateTone(mappingDetail.state)}>{mappingDetail.state}</StatusBadge>
            ) : (
              <code>—</code>
            )}
          </DetailField>
          <DetailField label="Batch size">{detailCode(mappingDetail.batchSize)}</DetailField>
        </div>
      )}
    </>
  );

  return (
    <>
      <PageHeader
        title="Lambda"
        description="Create functions, edit code and configuration, test, add triggers, and publish layers."
        actions={
          <div className="flex flex-wrap items-center gap-2">
            {mainTab === 'layers' ? (
              <ActionButton
                action="create"
                onClick={() => {
                  setPublishOpen(true);
                  setError(null);
                }}
              >
                Publish layer version
              </ActionButton>
            ) : null}
            <ActionButton
              action="refresh"
              disabled={
                mainTab === 'functions'
                  ? functionsLoading || functionDetailLoading
                  : loading
              }
              onClick={handleRefresh}
            >
              Refresh
            </ActionButton>
          </div>
        }
      />

      <Notice dismissible>
        Functions: list, inspect, invoke, delete. A function's Triggers tab lists SQS event source mappings (list, create, detail, delete).
        Layers: catalog, version drill-down, and publish layer version from zip. Seed loads <code>demo-fn</code> with
        an SQS trigger to <code>demo-queue</code>. Create functions via AWS CLI, Terraform, or{' '}
        <a href="https://www.npmjs.com/package/serverless-simulith" target="_blank" rel="noreferrer">
          serverless-simulith
        </a>{' '}
        deploy.
      </Notice>

      <Notice warning>
        Sync invoke requires <code>node</code> or <code>python3</code> on the Simulith runtime host PATH (not in the
        default runtime Docker image). Invoke output is also stored in <a href="/cloudwatch">CloudWatch → Logs</a>{' '}
        under <code>/aws/lambda/&lt;name&gt;</code>.
      </Notice>

      {error && (
        <Notice warning key={error}>
          {error}
        </Notice>
      )}

      <Tabs
        tabs={[...MAIN_TABS]}
        active={mainTabLabel(mainTab)}
        onChange={(tab) => {
          setMainTab(mainTabFromLabel(tab));
          setError(null);
        }}
      />

      {mainTab === 'functions' && (
        <>
          <Panel
            title="Functions"
            actions={
              <div className="flex flex-wrap items-center gap-2">
                <SearchInput
                  value={functionFilter}
                  onChange={setFunctionFilter}
                  placeholder="Filter functions"
                />
                <span className="count">{functions.length}</span>
              </div>
            }
          >
            {functionPickerPanel}
          </Panel>

          {!selectedName ? null : functionDetailLoading && !detail ? (
            <Panel className="panel-stack mt-4">
              <EmptyState resource={selectedName} action="Loading function configuration…" />
            </Panel>
          ) : !detail ? (
              <Panel className="panel-stack mt-4">
                <EmptyState resource={selectedName} action="Could not load this function." />
              </Panel>
            ) : (
              <div className="panel-stack" style={{ marginTop: 16 }}>
              <Panel
                title={detail.functionName}
                actions={
                  <ActionButton
                    action="delete"
                    iconOnly
                    title="Delete function"
                    aria-label="Delete function"
                    disabled={actionBusy || functionsLoading}
                    onClick={() => setDeleteDialog(true)}
                  />
                }
              >
                <div className="detail-grid">
                  {detail.functionArn ? (
                    <CopyField label="Function ARN" value={detail.functionArn} />
                  ) : null}
                  <DetailField label="Triggers">
                    <code>
                      {triggerMappings.length
                        ? triggerMappings.map((m) => sqsSourceLabel(m.eventSourceArn)).join(', ')
                        : 'None'}
                    </code>
                  </DetailField>
                  <DetailField label="Layers">
                    <code>
                      {detail.layers.length
                        ? detail.layers.map((l) => l.arn.split(':').pop() ?? l.arn).join(', ')
                        : 'None'}
                    </code>
                  </DetailField>
                </div>
                <Tabs
                  tabs={[...FUNCTION_DETAIL_TABS]}
                  active={functionDetailTab}
                  onChange={setFunctionDetailTab}
                />
                {functionDetailTab === 'Configuration' && (
                  <>
                    <div className="inline-actions mb-3">
                      <ActionButton
                        action="edit"
                        disabled={actionBusy || functionDetailLoading}
                        onClick={() => openEditConfigDialog()}
                      >
                        Edit configuration
                      </ActionButton>
                    </div>
                    <div className="detail-grid">
                      <DetailField label="Runtime">{detailCode(detail.runtime)}</DetailField>
                      <DetailField label="Handler">{detailCode(detail.handler)}</DetailField>
                      <DetailField label="Role">{detailCode(detail.role)}</DetailField>
                      <DetailField label="Timeout">
                        {detailCode(detail.timeout != null ? `${detail.timeout}s` : undefined)}
                      </DetailField>
                      <DetailField label="Memory">
                        {detailCode(detail.memorySize != null ? `${detail.memorySize} MB` : undefined)}
                      </DetailField>
                      <DetailField label="Code size">{detailCode(detail.codeSize)}</DetailField>
                      <DetailField label="State">
                        {detail.state ? (
                          <StatusBadge tone={stateTone(detail.state)}>{detail.state}</StatusBadge>
                        ) : (
                          <code>—</code>
                        )}
                      </DetailField>
                      <DetailField label="Last modified">{detailCode(detail.lastModified)}</DetailField>
                    </div>
                    <div className="section-heading">
                      <h2>Attached layers</h2>
                    </div>
                    {detail.layers.length === 0 ? (
                      <EmptyState resource="layers" action="No layers attached to this function." />
                    ) : (
                      <div className="table-scroll">
                        <table>
                          <thead>
                            <tr>
                              <th>Layer version ARN</th>
                              <th>Code size</th>
                            </tr>
                          </thead>
                          <tbody>
                            {detail.layers.map((layer) => (
                              <tr key={layer.arn}>
                                <td>
                                  <code>{layer.arn}</code>
                                </td>
                                <td>
                                  <code>{formatBytes(layer.codeSize)}</code>
                                </td>
                              </tr>
                            ))}
                          </tbody>
                        </table>
                      </div>
                    )}
                    <div className="section-heading">
                      <h2>Environment variables</h2>
                    </div>
                    {envEntries.length === 0 ? (
                      <EmptyState
                        resource="environment variables"
                        action="This function has no environment variables."
                      />
                    ) : (
                      <div className="table-scroll">
                        <table>
                          <thead>
                            <tr>
                              <th>Key</th>
                              <th>Value</th>
                            </tr>
                          </thead>
                          <tbody>
                            {envEntries.map(([key, value]) => (
                              <tr key={key}>
                                <td>
                                  <code>{key}</code>
                                </td>
                                <td>
                                  <code>{value}</code>
                                </td>
                              </tr>
                            ))}
                          </tbody>
                        </table>
                      </div>
                    )}
                    <div className="action-panel">
                      <h3>Function URL</h3>
                      {functionUrlLoading ? (
                        <p className="muted text-sm">Loading function URL…</p>
                      ) : functionUrl ? (
                        <>
                          <CopyField label="URL" value={functionUrl.functionUrl} />
                          <p className="muted text-sm">
                            Auth type: {functionUrl.authType ?? 'NONE'} · invoke via HTTP POST with a JSON body
                          </p>
                          <div className="inline-actions">
                            <ActionButton
                              action="delete"
                              disabled={actionBusy}
                              onClick={() => setDeleteFunctionUrlOpen(true)}
                            >
                              Delete URL
                            </ActionButton>
                          </div>
                        </>
                      ) : (
                        <>
                          <p className="muted text-sm">No function URL configured.</p>
                          <ActionButton
                            action="create"
                            disabled={actionBusy || functionDetailLoading}
                            onClick={() =>
                              void (async () => {
                                if (!selectedName) return;
                                setActionBusy(true);
                                setError(null);
                                try {
                                  const cfg = await createFunctionUrlConfig(selectedName);
                                  setFunctionUrl(cfg);
                                  toast.success('Function URL created');
                                } catch (err) {
                                  setError(
                                    err instanceof Error ? err.message : 'Failed to create function URL',
                                  );
                                } finally {
                                  setActionBusy(false);
                                }
                              })()
                            }
                          >
                            Create function URL
                          </ActionButton>
                        </>
                      )}
                    </div>
                  </>
                )}
                {functionDetailTab === 'Test' && (
                  <div className="action-panel">
                    <h3>Test event</h3>
                    <Field label="JSON payload">
                      <Textarea
                        id="payload"
                        rows={7}
                        spellCheck={false}
                        className="font-mono text-sm"
                        value={payload}
                        onChange={(e) => setPayload(e.target.value)}
                      />
                    </Field>
                    <div className="form-row">
                      <ActionButton
                        action="run"
                        disabled={actionBusy}
                        onClick={() => void handleInvoke()}
                      >
                        Test
                      </ActionButton>
                        <label className="flex items-center gap-2 text-sm text-muted-foreground">
                          <input
                            type="checkbox"
                            checked={showCloudWatchAfterInvoke}
                            onChange={(e) => setShowCloudWatchAfterInvoke(e.target.checked)}
                          />
                          Show CloudWatch logs after invoke
                        </label>
                      </div>
                      {invokeResult && (
                        <div className="form-stack">
                          <div className="form-row">
                            <StatusBadge tone="neutral">Status: {invokeResult.statusCode ?? '—'}</StatusBadge>
                            {invokeResult.executedVersion && (
                              <StatusBadge tone="neutral">Version: {invokeResult.executedVersion}</StatusBadge>
                            )}
                            {invokeResult.functionError && (
                              <StatusBadge tone="warn">Function error: {invokeResult.functionError}</StatusBadge>
                            )}
                            <a
                              href={`/cloudwatch?logGroup=${encodeURIComponent(lambdaCloudWatchLogGroup(selectedName))}`}
                            >
                              View CloudWatch logs
                            </a>
                          </div>
                          {invokeResult.logResultText ? (
                            <div>
                              <p className="text-xs text-muted-foreground">
                                Log result (handler output — stderr and stdout such as Node{' '}
                                <code>console.log</code>, excluding the JSON return)
                              </p>
                              <div className="code-wrap">
                                <CopyButton value={invokeResult.logResultText} label="Log result" />
                                <pre>{invokeResult.logResultText}</pre>
                              </div>
                            </div>
                          ) : null}
                          {showCloudWatchAfterInvoke && invokeResult && (
                            <div>
                              <p className="text-xs text-muted-foreground">
                                CloudWatch Logs — latest stream on{' '}
                                <code>{lambdaCloudWatchLogGroup(selectedName)}</code> (best-effort poll after
                                invoke)
                              </p>
                              {cloudWatchLinesLoading ? (
                                <p className="text-sm text-muted-foreground">Loading log events…</p>
                              ) : cloudWatchLines && cloudWatchLines.length > 0 ? (
                                <div className="code-wrap">
                                  <pre className="text-xs">
                                    {cloudWatchLines.map((ev, i) => (
                                      <span key={`${ev.timestampMs ?? i}-${i}`}>
                                        {ev.timestampMs != null ? (
                                          <span className="text-muted-foreground">
                                            {formatDateTime(ev.timestampMs)} ·{' '}
                                          </span>
                                        ) : null}
                                        {ev.message}
                                        {'\n'}
                                      </span>
                                    ))}
                                  </pre>
                                </div>
                              ) : cloudWatchLines ? (
                                <p className="text-sm text-muted-foreground">
                                  No log events yet — use{' '}
                                  <a
                                    href={`/cloudwatch?logGroup=${encodeURIComponent(lambdaCloudWatchLogGroup(selectedName))}`}
                                  >
                                    CloudWatch Logs
                                  </a>{' '}
                                  or invoke again.
                                </p>
                              ) : null}
                            </div>
                          )}
                          <CodeBlock value={prettyJson(invokeResult.payloadText)} />
                        </div>
                      )}
                  </div>
                )}
                {functionDetailTab === 'Code' && (
                  <div className="action-panel">
                    <h3>
                      Code source · <code>{detail.handler ?? '—'}</code>
                    </h3>
                    <p className="muted">
                      Upload a deployment package (.zip). Replaces the function code with{' '}
                      <code>UpdateFunctionCode</code>.
                    </p>
                    <div className="detail-grid">
                      <DetailField label="Code size">
                        {detailCode(detail.codeSize != null ? formatBytes(detail.codeSize) : undefined)}
                      </DetailField>
                      <DetailField label="Last modified">{detailCode(detail.lastModified)}</DetailField>
                    </div>
                    <Field label="Deployment package (.zip)">
                      <Input
                        key={codeUploadKey}
                        id="function-code-zip"
                        type="file"
                        accept=".zip,application/zip"
                        disabled={loading}
                        onChange={(e) => setCodeZip(e.target.files?.[0] ?? null)}
                      />
                    </Field>
                    <div className="inline-actions">
                      <ActionButton
                        action="deploy"
                        disabled={loading || !codeZip}
                        onClick={() => void handleUploadFunctionCode()}
                      >
                        Deploy
                      </ActionButton>
                    </div>
                  </div>
                )}
                {functionDetailTab === 'Triggers' && functionTriggersBody}
                {functionDetailTab === 'Versions and aliases' && (
                  <>
                    <div className="inline-actions mb-3">
                      <ActionButton
                        action="create"
                        disabled
                        title="PublishVersion is not supported in the Simulith runtime (use CloudFormation AWS::Lambda::Version for numbered snapshots)"
                      >
                        Publish new version
                      </ActionButton>
                      <ActionButton
                        action="create"
                        disabled
                        title="CreateAlias is not supported in the Simulith runtime"
                      >
                        Create alias
                      </ActionButton>
                    </div>
                    <div className="section-heading">
                      <h2>Versions</h2>
                    </div>
                    {versionsLoading ? (
                      <p className="muted text-sm">Loading versions…</p>
                    ) : (
                      <div className="table-scroll">
                        <table>
                          <thead>
                            <tr>
                              <th>Version</th>
                              <th>Created</th>
                              <th>Memory / timeout</th>
                              <th>ARN</th>
                            </tr>
                          </thead>
                          <tbody>
                            {functionVersions.map((v) => (
                              <tr key={v.version}>
                                <td>
                                  <code>{v.version}</code>
                                </td>
                                <td>
                                  {v.lastModified
                                    ? v.lastModified.slice(0, 19).replace('T', ' ')
                                    : '—'}
                                </td>
                                <td>
                                  {v.memorySize != null && v.timeout != null
                                    ? `${v.memorySize} MB / ${v.timeout}s`
                                    : '—'}
                                </td>
                                <td>
                                  <code className="cell-value">{v.functionArn ?? '—'}</code>
                                </td>
                              </tr>
                            ))}
                          </tbody>
                        </table>
                      </div>
                    )}
                    <div className="section-heading">
                      <h2>Aliases</h2>
                    </div>
                    <EmptyState
                      resource="aliases"
                      action="Publish a version, then create an alias that points to it."
                    />
                  </>
                )}
                {functionDetailTab === 'Monitor' && (
                  <LambdaMonitorTab
                    functionName={selectedName}
                    logGroup={lambdaCloudWatchLogGroup(selectedName)}
                  />
                )}
              </Panel>
              </div>
            )}
        </>
      )}

      {mainTab === 'layers' && (
        <>
          <Panel
            title="Layers"
            actions={
              <div className="flex flex-wrap items-center gap-2">
                <SearchInput
                  value={layerFilter}
                  onChange={setLayerFilter}
                  placeholder="Filter layers"
                />
                <span className="count">{layers.length}</span>
              </div>
            }
          >
            {filteredLayers.length ? (
              <DataTable>
                <DataTableHead>
                  <tr>
                    <th>Name</th>
                    <th>Version</th>
                    <th>Compatible runtimes</th>
                    <th>Description</th>
                  </tr>
                </DataTableHead>
                <DataTableBody>
                  {filteredLayers.map((layer) => (
                    <ClickableRow
                      key={layer.name}
                      selected={layer.name === selectedLayer}
                      onSelect={() => setSelectedLayer(layer.name)}
                    >
                      <td>
                        <code>{layer.name}</code>
                      </td>
                      <td>{layer.latestVersion != null ? layer.latestVersion : '—'}</td>
                      <td>{formatRuntimes(layer.compatibleRuntimes)}</td>
                      <td>{layer.description || '—'}</td>
                    </ClickableRow>
                  ))}
                </DataTableBody>
              </DataTable>
            ) : layers.length === 0 ? (
              <>
                <EmptyState resource="layers" action="Publish a layer version or use the AWS CLI." />
                {!loading && (
                  <div className="form-stack">
                    <p className="text-sm text-muted-foreground">
                      Publish with the AWS CLI or deploy Serverless services that define layers (e.g. a shared{' '}
                      <code>runtime-lib</code> layer):
                    </p>
                    <div className="code-wrap">
                      <CopyButton value={LAYER_PUBLISH_CLI} label="Copy CLI" />
                      <pre>{LAYER_PUBLISH_CLI}</pre>
                    </div>
                    <p className="text-sm text-muted-foreground">
                      Or use Publish layer version. See{' '}
                      <a
                        href="https://github.com/simulith/simulith-docs/blob/main/lambda.md"
                        target="_blank"
                        rel="noreferrer"
                      >
                        Lambda guide (simulith-docs)
                      </a>{' '}
                      ·{' '}
                      <a href="https://www.npmjs.com/package/serverless-simulith" target="_blank" rel="noreferrer">
                        serverless-simulith (npm)
                      </a>
                      .
                    </p>
                  </div>
                )}
              </>
            ) : (
              <EmptyState resource="layers" action="No layers match the filter." />
            )}
          </Panel>

          {selectedLayer && (
            <div className="panel-stack" style={{ marginTop: 16 }}>
              <Panel
                title={
                  layerDetail
                    ? `${layerDetail.layerName} version ${layerDetail.version}`
                    : selectedLayer
                }
                actions={
                  layerDetail ? (
                    <ActionButton
                      action="delete"
                      iconOnly
                      title="Delete version"
                      aria-label="Delete version"
                      disabled={loading}
                      onClick={() => setDeleteLayerVersionDialog(true)}
                    />
                  ) : undefined
                }
              >
                {layerVersions.length > 0 && (
                  <div className="form-row flex-wrap mb-3">
                    <Field label="Version">
                      <ConsoleSelect
                        value={selectedVersion != null ? String(selectedVersion) : ''}
                        aria-label="Layer version"
                        onChange={(e) => setSelectedVersion(Number.parseInt(e.target.value, 10))}
                      >
                        {layerVersions.map((v) => (
                          <option key={v.version} value={String(v.version)}>
                            {v.version}
                          </option>
                        ))}
                      </ConsoleSelect>
                    </Field>
                  </div>
                )}

            {layerDetail ? (
              <div className="detail-grid">
                {layerDetail.layerVersionArn ? (
                  <CopyField label="Version ARN" value={layerDetail.layerVersionArn} />
                ) : (
                  <DetailField label="Version ARN">{detailCode(undefined)}</DetailField>
                )}
                <DetailField label="Description">{detailCode(layerDetail.description)}</DetailField>
                <DetailField label="Compatible runtimes">
                  {detailCode(formatRuntimes(layerDetail.compatibleRuntimes))}
                </DetailField>
                <DetailField label="Code size">{detailCode(formatBytes(layerDetail.codeSize))}</DetailField>
                <DetailField label="Created">
                  {detailCode(layerDetail.createdDate ? formatDateTime(layerDetail.createdDate) : undefined)}
                </DetailField>
                <DetailField label="License">{detailCode(layerDetail.licenseInfo)}</DetailField>
                <DetailField label="All versions">
                  <code>{layerVersions.map((v) => v.version).join(', ') || '—'}</code>
                </DetailField>
              </div>
            ) : (
              <EmptyState
                resource="layer version"
                action={
                  selectedLayer
                    ? loading
                      ? 'Loading layer version…'
                      : 'Select a version to inspect.'
                    : 'Select a layer to inspect versions.'
                }
              />
            )}

            {selectedLayer && layerVersions.length > 1 && (
              <>
                <div className="section-heading">
                  <h2>All versions</h2>
                </div>
                <DataTable>
                  <DataTableHead>
                    <tr>
                      <th>Version</th>
                      <th>ARN</th>
                      <th>Size</th>
                      <th>Created</th>
                    </tr>
                  </DataTableHead>
                  <DataTableBody>
                    {layerVersions.map((v) => (
                      <ClickableRow
                        key={v.version}
                        selected={v.version === selectedVersion}
                        onSelect={() => setSelectedVersion(v.version)}
                      >
                        <td>
                          <code>{v.version}</code>
                        </td>
                        <td>
                          <code className="cell-value">{v.layerVersionArn ?? '—'}</code>
                        </td>
                        <td>{formatBytes(v.codeSize)}</td>
                        <td>{v.createdDate ? formatDateTime(v.createdDate) : '—'}</td>
                      </ClickableRow>
                    ))}
                  </DataTableBody>
                </DataTable>
              </>
            )}
              </Panel>
            </div>
          )}
        </>
      )}

      <FormDialog
        open={publishOpen}
        onOpenChange={setPublishOpen}
        title="Publish layer version"
        description="Upload a layer zip and choose compatible runtimes."
        submitLabel="Publish"
        busy={loading}
        onSubmit={() => handlePublishLayer()}
      >
        <FormSection title="Layer">
          <Field fullWidth label="Name">
            <Input
              id="publish-layer-name"
              value={publishLayerName}
              placeholder="my-deps"
              onChange={(e) => setPublishLayerName(e.target.value)}
            />
          </Field>
          <Field fullWidth label="Description">
            <Input
              id="publish-layer-description"
              value={publishDescription}
              onChange={(e) => setPublishDescription(e.target.value)}
            />
          </Field>
          <Field fullWidth label="Layer zip">
            <Input
              id="publish-layer-zip"
              key={publishFormKey}
              type="file"
              accept=".zip,application/zip"
              onChange={(e) => setPublishZip(e.target.files?.[0] ?? null)}
            />
          </Field>
          <Field fullWidth label="Compatible runtimes">
            <div className="checkbox-list">
              {COMPATIBLE_RUNTIMES.map((runtime) => (
                <label key={runtime}>
                  <input
                    type="checkbox"
                    checked={publishRuntimes.includes(runtime)}
                    onChange={() => togglePublishRuntime(runtime)}
                  />{' '}
                  {runtime}
                </label>
              ))}
            </div>
          </Field>
        </FormSection>
      </FormDialog>

      <FormDialog
        open={createMappingOpen}
        onOpenChange={setCreateMappingOpen}
        title="Add trigger"
        description={`Create an event source mapping for ${selectedName || 'the selected function'}. Only SQS queues in this Simulith instance are supported.`}
        submitLabel="Create mapping"
        busy={loading}
        onSubmit={async () => {
          const ok = await handleCreateMapping();
          if (ok) setCreateMappingOpen(false);
          return ok;
        }}
      >
        <FormSection title="Trigger">
          <Field label="SQS queue">
            {createMappingQueues.length > 0 ? (
              <ConsoleSelect
                value={createMappingQueueName}
                aria-label="SQS queue"
                onChange={(e) => setCreateMappingQueueName(e.target.value)}
              >
                {createMappingQueues.map((q) => (
                  <option key={q.url} value={q.name}>
                    {q.name}
                  </option>
                ))}
              </ConsoleSelect>
            ) : (
              <p className="text-sm text-muted-foreground">
                No queues found — create one on the SQS page or run Seed demo data.
              </p>
            )}
          </Field>
          {createMappingQueueName ? (
            <Field fullWidth label="Event source ARN">
              <code className="text-xs">{sqsQueueArn(createMappingQueueName)}</code>
            </Field>
          ) : null}
          <Field label="Batch size" hint="Simulith accepts 1–10 (AWS default is 10).">
            <Input
              type="number"
              min={1}
              max={10}
              value={createMappingBatchSize}
              onChange={(e) => setCreateMappingBatchSize(e.target.value)}
              className="font-mono max-w-[8rem]"
            />
          </Field>
          <Field label="State">
            <label className="inline-actions text-sm">
              <input
                type="checkbox"
                checked={createMappingEnabled}
                onChange={(e) => setCreateMappingEnabled(e.target.checked)}
              />
              Enabled
            </label>
          </Field>
        </FormSection>
      </FormDialog>

      <FormDialog
        open={editConfigOpen}
        onOpenChange={setEditConfigOpen}
        title="Edit function configuration"
        submitLabel="Save configuration"
        busy={actionBusy}
        onSubmit={async () => {
          const ok = await handleSaveConfiguration();
          if (ok) setEditConfigOpen(false);
          return ok;
        }}
      >
        <FormSection title="General configuration">
          <Field label="Handler">
            <Input
              value={editHandler}
              onChange={(e) => setEditHandler(e.target.value)}
              className="font-mono"
              placeholder="index.handler"
            />
          </Field>
          <Field label="Memory (MB)">
            <Input
              type="number"
              min={1}
              value={editMemory}
              onChange={(e) => setEditMemory(e.target.value)}
              className="font-mono max-w-[8rem]"
            />
          </Field>
          <Field label="Timeout (seconds)">
            <Input
              type="number"
              min={1}
              value={editTimeout}
              onChange={(e) => setEditTimeout(e.target.value)}
              className="font-mono max-w-[8rem]"
            />
          </Field>
          <Field label="Runtime">
            <ConsoleSelect
              value={editRuntime}
              aria-label="Runtime"
              onChange={(e) => setEditRuntime(e.target.value)}
            >
              {[...new Set([editRuntime, ...COMPATIBLE_RUNTIMES].filter(Boolean))].map((runtime) => (
                <option key={runtime} value={runtime}>
                  {runtime}
                </option>
              ))}
            </ConsoleSelect>
          </Field>
          <Field
            fullWidth
            label="Environment (JSON object)"
            hint="Keys map to string values; use {} to clear all variables."
          >
            <Textarea
              rows={4}
              className="font-mono text-sm"
              value={editEnvJson}
              onChange={(e) => setEditEnvJson(e.target.value)}
            />
          </Field>
        </FormSection>
      </FormDialog>

      <ConfirmDialog
        open={deleteFunctionUrlOpen}
        onOpenChange={setDeleteFunctionUrlOpen}
        title="Delete function URL?"
        consequence="The URL stops routing HTTP requests to this function."
        confirmLabel="Delete URL"
        tone="bad"
        busy={actionBusy}
        onConfirm={() =>
          void (async () => {
            if (!selectedName) return;
            setActionBusy(true);
            setError(null);
            try {
              await deleteFunctionUrlConfig(selectedName);
              setFunctionUrl(null);
              setDeleteFunctionUrlOpen(false);
              toast.success('Function URL deleted');
            } catch (err) {
              setError(err instanceof Error ? err.message : 'Failed to delete function URL');
            } finally {
              setActionBusy(false);
            }
          })()
        }
      />

      <ConfirmDialog
        open={deleteDialog}
        onOpenChange={setDeleteDialog}
        title="Delete function"
        consequence={`Delete "${selectedName}"? Event source mappings for this function are removed too.`}
        confirmLabel="Delete"
        tone="bad"
        busy={actionBusy}
        onConfirm={() => void handleDelete()}
      />

      <ConfirmDialog
        open={deleteMappingDialog}
        onOpenChange={setDeleteMappingDialog}
        title="Delete trigger"
        consequence={`Delete event source mapping ${selectedMappingUuid}? The Lambda function is not deleted.`}
        confirmLabel="Delete"
        tone="bad"
        busy={loading}
        onConfirm={() => void handleDeleteMapping()}
      />

      <ConfirmDialog
        open={deleteLayerVersionDialog}
        onOpenChange={setDeleteLayerVersionDialog}
        title="Delete layer version"
        consequence={
          selectedLayer && selectedVersion != null
            ? `Delete ${selectedLayer} version ${selectedVersion}? Functions already using this version ARN may fail until updated.`
            : 'Delete this layer version?'
        }
        confirmLabel="Delete"
        tone="bad"
        busy={loading}
        onConfirm={() => void handleDeleteLayerVersion()}
      />
    </>
  );
}
