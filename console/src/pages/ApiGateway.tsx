import { useCallback, useEffect, useState } from 'react';
import { toast } from 'sonner';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { Textarea } from '@/components/ui/textarea';
import {
  ActionButton,
  ClickableRow,
  CodeBlock,
  ConfirmDialog,
  ConsoleSelect,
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
  StatusBadge,
  Tabs,
} from '@/components/console-ui';
import { listFunctions, type FunctionSummary } from '../services/lambda';
import {
  createDeployment,
  createResource,
  createRestApi,
  createStage,
  customDomainInvokeUrl,
  deleteRestApi,
  getCustomDomain,
  getRestApi,
  getStage,
  invokeDirectHttp,
  invokeStageHttp,
  listApiMappings,
  listBasePathMappings,
  listCustomDomains,
  listResources,
  listRestApis,
  putLambdaProxyIntegration,
  putMethod,
  stageInvokeUrl,
  type ApiMapping,
  type BasePathMapping,
  type CustomDomainDetail,
  type CustomDomainSummary,
  type HttpInvokeResult,
  type ResourceSummary,
  type RestApiDetail,
  type RestApiSummary,
  type StageDetail,
} from '../services/apigateway';

type InvokeMode = 'stage' | 'direct';
type PanelTab = 'apis' | 'domains';
type ApiSubTab = 'Resources' | 'Stages' | 'Test';

const PANEL_TABS = ['APIs', 'Custom domains'] as const;
const API_SUB_TABS = ['Resources', 'Stages', 'Test'] as const;

function parseHeaderLines(text: string): Record<string, string> {
  const headers: Record<string, string> = {};
  for (const line of text.split('\n')) {
    const trimmed = line.trim();
    if (!trimmed || trimmed.startsWith('#')) continue;
    const idx = trimmed.indexOf('=');
    if (idx <= 0) continue;
    const key = trimmed.slice(0, idx).trim();
    const value = trimmed.slice(idx + 1).trim();
    if (key) headers[key] = value;
  }
  return headers;
}

function mappingPath(mappingKey: string, suffix = 'hello'): string {
  const key = mappingKey.replace(/^\/|\/$/g, '');
  const prefix = key ? `/${key}` : '';
  const tail = suffix.startsWith('/') ? suffix : `/${suffix}`;
  return `${prefix}${tail}`.replace(/\/+/g, '/');
}

function detailCode(value?: string | number) {
  if (value == null || value === '') return <code>—</code>;
  return <code>{value}</code>;
}

async function copyText(text: string): Promise<void> {
  if (navigator.clipboard?.writeText) {
    await navigator.clipboard.writeText(text);
    return;
  }
  throw new Error('Clipboard unavailable');
}

export default function ApiGatewayPage() {
  const [panelTab, setPanelTab] = useState<PanelTab>('apis');
  const [apis, setApis] = useState<RestApiSummary[]>([]);
  const [selectedId, setSelectedId] = useState('');
  const [detail, setDetail] = useState<RestApiDetail | null>(null);
  const [resources, setResources] = useState<ResourceSummary[]>([]);
  const [stageName, setStageName] = useState('dev');
  const [stage, setStage] = useState<StageDetail | null>(null);
  const [invokeMode, setInvokeMode] = useState<InvokeMode>('stage');
  const [invokePath, setInvokePath] = useState('hello');
  const [invokeMethod, setInvokeMethod] = useState<'GET' | 'POST'>('GET');
  const [invokeBody, setInvokeBody] = useState('{\n  "hello": "console"\n}');
  const [invokeHeaders, setInvokeHeaders] = useState('');
  const [invokeResult, setInvokeResult] = useState<HttpInvokeResult | null>(null);
  const [domains, setDomains] = useState<CustomDomainSummary[]>([]);
  const [selectedDomain, setSelectedDomain] = useState('');
  const [domainDetail, setDomainDetail] = useState<CustomDomainDetail | null>(null);
  const [basePathMappings, setBasePathMappings] = useState<BasePathMapping[]>([]);
  const [apiMappings, setApiMappings] = useState<ApiMapping[]>([]);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [deleteDialog, setDeleteDialog] = useState(false);
  const [createApiOpen, setCreateApiOpen] = useState(false);
  const [createApiName, setCreateApiName] = useState('');
  const [createApiDescription, setCreateApiDescription] = useState('');
  const [addRouteOpen, setAddRouteOpen] = useState(false);
  const [routeParentId, setRouteParentId] = useState('');
  const [routePathPart, setRoutePathPart] = useState('hello');
  const [routeMethod, setRouteMethod] = useState('GET');
  const [routeLambda, setRouteLambda] = useState('');
  const [lambdaOptions, setLambdaOptions] = useState<FunctionSummary[]>([]);
  const [deployDescription, setDeployDescription] = useState('Console deployment');
  const [lastDeploymentId, setLastDeploymentId] = useState('');
  const [newStageName, setNewStageName] = useState('');
  const [createStageOpen, setCreateStageOpen] = useState(false);
  const [apiSubTab, setApiSubTab] = useState<ApiSubTab>('Resources');
  const [selectedResourcePath, setSelectedResourcePath] = useState('/');

  const loadApis = useCallback(async () => {
    setError(null);
    setLoading(true);
    try {
      const list = await listRestApis();
      setApis(list);
      if (list.length > 0 && !list.some((a) => a.id === selectedId)) {
        setSelectedId(list[0]!.id);
      }
      if (list.length === 0) {
        setSelectedId('');
        setDetail(null);
        setResources([]);
        setStage(null);
        setInvokeResult(null);
      }
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to list REST APIs');
    } finally {
      setLoading(false);
    }
  }, [selectedId]);

  const loadDomains = useCallback(async () => {
    setError(null);
    setLoading(true);
    try {
      const list = await listCustomDomains();
      setDomains(list);
      if (list.length > 0 && !list.some((d) => d.domainName === selectedDomain)) {
        setSelectedDomain(list[0]!.domainName);
      }
      if (list.length === 0) {
        setSelectedDomain('');
        setDomainDetail(null);
        setBasePathMappings([]);
        setApiMappings([]);
      }
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to list custom domain names');
    } finally {
      setLoading(false);
    }
  }, [selectedDomain]);

  const loadDomainDetail = useCallback(async (domainName: string) => {
    if (!domainName) {
      setDomainDetail(null);
      setBasePathMappings([]);
      setApiMappings([]);
      return;
    }
    setError(null);
    setLoading(true);
    try {
      const [detailOut, v1Mappings, v2Mappings] = await Promise.all([
        getCustomDomain(domainName),
        listBasePathMappings(domainName).catch(() => [] as BasePathMapping[]),
        listApiMappings(domainName).catch(() => [] as ApiMapping[]),
      ]);
      setDomainDetail(detailOut);
      setBasePathMappings(v1Mappings);
      setApiMappings(v2Mappings);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to load custom domain');
      setDomainDetail(null);
      setBasePathMappings([]);
      setApiMappings([]);
    } finally {
      setLoading(false);
    }
  }, []);

  const loadDetail = useCallback(async (id: string) => {
    if (!id) {
      setDetail(null);
      setResources([]);
      return;
    }
    setError(null);
    setLoading(true);
    try {
      const [api, resList] = await Promise.all([getRestApi(id), listResources(id)]);
      setDetail(api);
      setResources(resList);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to load REST API');
      setDetail(null);
      setResources([]);
    } finally {
      setLoading(false);
    }
  }, []);

  const loadStage = useCallback(async (id: string, name: string) => {
    if (!id || !name.trim()) {
      setStage(null);
      return;
    }
    setError(null);
    setLoading(true);
    try {
      const st = await getStage(id, name.trim());
      setStage(st);
      toast.success(`Stage "${st.stageName}" loaded`);
    } catch (err) {
      setStage(null);
      setError(err instanceof Error ? err.message : 'Failed to load stage');
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void loadApis();
    void loadDomains();
  }, [loadApis, loadDomains]);

  useEffect(() => {
    if (selectedId) {
      void loadDetail(selectedId);
      setStage(null);
      setInvokeResult(null);
      setLastDeploymentId('');
      setApiSubTab('Resources');
      setSelectedResourcePath('/');
    }
  }, [selectedId, loadDetail]);

  useEffect(() => {
    if (resources.length === 0) return;
    if (!resources.some((r) => r.path === selectedResourcePath)) {
      const root = resources.find((r) => r.path === '/') ?? resources[0];
      if (root) setSelectedResourcePath(root.path);
    }
  }, [resources, selectedResourcePath]);

  useEffect(() => {
    if (!addRouteOpen) return;
    let cancelled = false;
    (async () => {
      try {
        const fns = await listFunctions();
        if (cancelled) return;
        setLambdaOptions(fns);
        if (fns.length > 0 && !fns.some((f) => f.name === routeLambda)) {
          setRouteLambda(fns[0]!.name);
        }
      } catch {
        if (!cancelled) setLambdaOptions([]);
      }
    })();
    return () => {
      cancelled = true;
    };
  }, [addRouteOpen, routeLambda]);

  useEffect(() => {
    if (detail?.rootResourceId && resources.length > 0 && !routeParentId) {
      setRouteParentId(detail.rootResourceId);
    }
  }, [detail?.rootResourceId, resources.length, routeParentId]);

  useEffect(() => {
    if (selectedDomain) {
      void loadDomainDetail(selectedDomain);
    }
  }, [selectedDomain, loadDomainDetail]);

  async function handleInvoke() {
    if (invokeMode === 'stage' && (!selectedId || !stageName.trim())) return;
    setLoading(true);
    setError(null);
    setInvokeResult(null);
    const headers = parseHeaderLines(invokeHeaders);
    try {
      const result =
        invokeMode === 'direct'
          ? await invokeDirectHttp(
              invokePath,
              invokeMethod,
              invokeMethod === 'POST' ? invokeBody : undefined,
              headers,
            )
          : await invokeStageHttp(
              selectedId,
              stageName.trim(),
              invokePath,
              invokeMethod,
              invokeMethod === 'POST' ? invokeBody : undefined,
              headers,
            );
      setInvokeResult(result);
      toast.success(`HTTP ${result.status} ${result.statusText}`);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to invoke URL');
    } finally {
      setLoading(false);
    }
  }

  async function handleCreateApi(): Promise<boolean> {
    const name = createApiName.trim();
    if (!name) {
      setError('API name is required.');
      return false;
    }
    setLoading(true);
    setError(null);
    try {
      const created = await createRestApi(name, createApiDescription);
      const list = await listRestApis();
      setApis(list);
      setSelectedId(created.id);
      setCreateApiName('');
      setCreateApiDescription('');
      toast.success(`REST API "${created.name}" created`);
      return true;
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to create REST API');
      return false;
    } finally {
      setLoading(false);
    }
  }

  async function handleAddRoute(): Promise<boolean> {
    if (!selectedId || !routeParentId.trim() || !routePathPart.trim() || !routeLambda.trim()) {
      setError('Parent resource, path part, and Lambda function are required.');
      return false;
    }
    setLoading(true);
    setError(null);
    try {
      const resource = await createResource(selectedId, routeParentId.trim(), routePathPart.trim());
      await putMethod(selectedId, resource.id, routeMethod);
      await putLambdaProxyIntegration(selectedId, resource.id, routeMethod, routeLambda.trim());
      toast.success(`Route ${resource.path} (${routeMethod}) → ${routeLambda}`);
      await loadDetail(selectedId);
      return true;
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to add route');
      return false;
    } finally {
      setLoading(false);
    }
  }

  async function handleCreateDeployment() {
    if (!selectedId) return;
    setLoading(true);
    setError(null);
    try {
      const depId = await createDeployment(selectedId, deployDescription);
      setLastDeploymentId(depId);
      toast.success(`Deployment ${depId} created — attach to a stage to invoke new routes.`);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to create deployment');
    } finally {
      setLoading(false);
    }
  }

  async function handleCreateStageFromDeployment(): Promise<boolean> {
    if (!selectedId || !lastDeploymentId || !newStageName.trim()) {
      setError('Create a deployment first, then enter a new stage name.');
      return false;
    }
    setLoading(true);
    setError(null);
    try {
      await createStage(selectedId, newStageName.trim(), lastDeploymentId);
      toast.success(`Stage "${newStageName.trim()}" created`);
      setStageName(newStageName.trim());
      setCreateStageOpen(false);
      await loadStage(selectedId, newStageName.trim());
      return true;
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to create stage');
      return false;
    } finally {
      setLoading(false);
    }
  }

  async function handleDelete() {
    if (!selectedId) return;
    setLoading(true);
    setError(null);
    try {
      await deleteRestApi(selectedId);
      toast.success(`REST API "${selectedId}" deleted`);
      setSelectedId('');
      setDetail(null);
      setResources([]);
      setStage(null);
      setInvokeResult(null);
      await loadApis();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to delete REST API');
    } finally {
      setLoading(false);
      setDeleteDialog(false);
    }
  }

  function openRestApiFromMapping(restApiId: string, stage: string) {
    setPanelTab('apis');
    setSelectedId(restApiId);
    setStageName(stage);
    toast.success(`Selected REST API ${restApiId} (stage ${stage})`);
  }

  function useMappingInDirectInvoke(mappingKey: string, sampleSuffix = 'hello') {
    setPanelTab('apis');
    setInvokeMode('direct');
    setInvokePath(mappingPath(mappingKey, sampleSuffix));
    setInvokeResult(null);
    toast.success(
      'Direct-path invoke pre-filled — open Console from the mapped host or use curl with Host header.',
    );
  }

  async function handleCopyInvokeUrl(domainName: string, mappingKey: string) {
    const url = customDomainInvokeUrl(domainName, mappingKey, 'hello');
    try {
      await copyText(url);
      toast.success(`Copied ${url}`);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to copy URL');
    }
  }

  function handleRefresh() {
    if (panelTab === 'domains') {
      void loadDomains();
      if (selectedDomain) void loadDomainDetail(selectedDomain);
      return;
    }
    void loadApis();
    if (selectedId) void loadDetail(selectedId);
  }

  const invokeBaseUrl =
    selectedId && stageName.trim()
      ? stageInvokeUrl(selectedId, stageName.trim(), '').replace(/\/$/, '')
      : '';

  const resourceRows = [...resources].sort((a, b) => a.path.localeCompare(b.path));

  return (
    <>
      <PageHeader
        title="API Gateway"
        description="Build REST APIs: resources, methods, integrations, deployments, and custom domains."
        actions={
          <div className="flex flex-wrap items-center gap-2">
            {panelTab === 'apis' ? (
              <ActionButton action="create" disabled={loading} onClick={() => setCreateApiOpen(true)}>
                Create API
              </ActionButton>
            ) : null}
            <ActionButton action="refresh" disabled={loading} onClick={handleRefresh}>
              Refresh
            </ActionButton>
          </div>
        }
      />

      <Notice dismissible>
        REST APIs, custom domain names, stage invoke URLs, and local HTTP smoke tests. Add routes (resource + method +
        Lambda proxy) and create deployments from this panel; existing stages are not updated automatically (use a new
        stage name or CLI).
      </Notice>

      {error && (
        <Notice warning key={error}>
          {error}
        </Notice>
      )}

      <Tabs
        tabs={[...PANEL_TABS]}
        active={panelTab === 'apis' ? 'APIs' : 'Custom domains'}
        onChange={(tab) => {
          setPanelTab(tab === 'Custom domains' ? 'domains' : 'apis');
          setInvokeResult(null);
        }}
      />

      {panelTab === 'apis' && (
        <>
          <Panel title="APIs" actions={<span className="count">{apis.length}</span>}>
            {apis.length ? (
              <DataTable>
                <DataTableHead>
                  <tr>
                    <th>Name</th>
                    <th>ID</th>
                    <th>Description</th>
                    <th>Stages</th>
                  </tr>
                </DataTableHead>
                <DataTableBody>
                  {apis.map((api) => (
                    <ClickableRow
                      key={api.id}
                      selected={selectedId === api.id}
                      onSelect={() => {
                        setSelectedId(api.id);
                        setInvokeResult(null);
                      }}
                    >
                      <td>
                        <code>{api.name}</code>
                      </td>
                      <td className="font-mono text-xs break-all">{api.id}</td>
                      <td className="text-xs">
                        {selectedId === api.id && detail ? detail.description || '—' : '—'}
                      </td>
                      <td>
                        <code>
                          {selectedId === api.id && stage?.stageName
                            ? stage.stageName
                            : selectedId === api.id && stageName.trim()
                              ? stageName
                              : '—'}
                        </code>
                      </td>
                    </ClickableRow>
                  ))}
                </DataTableBody>
              </DataTable>
            ) : (
              <EmptyState
                resource="APIs"
                action="Create an API or seed demo-api on the Dashboard."
              />
            )}
          </Panel>

          {detail && (
            <Panel
              title={detail.name}
              actions={
                <div className="inline-actions">
                  <ActionButton
                    action="deploy"
                    disabled={loading}
                    onClick={() => {
                      setApiSubTab('Stages');
                      void handleCreateDeployment();
                    }}
                  >
                    Deploy API
                  </ActionButton>
                  <ActionButton
                    action="delete"
                    iconOnly
                    title="Delete API"
                    aria-label="Delete API"
                    disabled={loading}
                    onClick={() => setDeleteDialog(true)}
                  />
                </div>
              }
            >
              <Tabs
                tabs={[...API_SUB_TABS]}
                active={apiSubTab}
                onChange={(tab) => setApiSubTab(tab as ApiSubTab)}
              />

              {apiSubTab === 'Resources' && (
                <div className="split-view">
                  <div>
                    <div className="inline-actions mb-3">
                      <ActionButton
                        action="create"
                        disabled={loading}
                        onClick={() => setAddRouteOpen(true)}
                      >
                        Create resource
                      </ActionButton>
                    </div>
                    {resourceRows.length === 0 ? (
                      <EmptyState resource="resources" action="This API has no resources yet." />
                    ) : (
                      <div className="resource-list">
                        {resourceRows.map((res) => (
                          <button
                            key={res.id}
                            type="button"
                            className={
                              selectedResourcePath === res.path ? 'resource-row selected' : 'resource-row'
                            }
                            style={{
                              paddingLeft: `${(res.path.split('/').length - (res.path === '/' ? 1 : 0)) * 12}px`,
                            }}
                            onClick={() => setSelectedResourcePath(res.path)}
                          >
                            <div>
                              <code>{res.path}</code>
                            </div>
                          </button>
                        ))}
                      </div>
                    )}
                  </div>
                  <div>
                    <div className="inline-actions mb-3">
                      <strong>
                        <code>{selectedResourcePath}</code>
                      </strong>
                      <ActionButton
                        action="create"
                        disabled={loading}
                        onClick={() => {
                          const parent = resourceRows.find((r) => r.path === selectedResourcePath);
                          if (parent) setRouteParentId(parent.id);
                          setAddRouteOpen(true);
                        }}
                      >
                        Create method
                      </ActionButton>
                    </div>
                    <EmptyState
                      resource="methods"
                      action="Create a method with a Lambda proxy integration (Add route)."
                    />
                  </div>
                </div>
              )}

              {apiSubTab === 'Stages' && (
                <>
                  <div className="action-panel">
                    <h3 className="text-sm font-medium">Deploy (lite)</h3>
                    <p className="text-xs text-muted-foreground">
                      CreateDeployment snapshots methods; CreateStage binds a deployment to a stage name (new stages
                      only).
                    </p>
                    <Field label="Deployment description">
                      <Input
                        value={deployDescription}
                        onChange={(e) => setDeployDescription(e.target.value)}
                      />
                    </Field>
                    <div className="inline-actions">
                      <ActionButton
                        action="deploy"
                        disabled={loading}
                        onClick={() => void handleCreateDeployment()}
                      >
                        Create deployment
                      </ActionButton>
                      <ActionButton
                        action="create"
                        disabled={loading || !lastDeploymentId}
                        onClick={() => setCreateStageOpen(true)}
                      >
                        Create stage from deployment
                      </ActionButton>
                    </div>
                    {lastDeploymentId && (
                      <DetailField label="Last deployment">
                        <code>{lastDeploymentId}</code>
                      </DetailField>
                    )}
                  </div>
                  <div className="action-panel">
                    <h3 className="text-sm font-medium">Stage invoke URL</h3>
                    <div className="form-row flex flex-wrap items-end gap-3">
                      <Field label="Stage name">
                        <Input
                          id="stage-name"
                          value={stageName}
                          onChange={(e) => setStageName(e.target.value)}
                        />
                      </Field>
                      <ActionButton
                        action="load"
                        disabled={loading || !stageName.trim()}
                        onClick={() => void loadStage(selectedId, stageName)}
                      >
                        Load stage
                      </ActionButton>
                    </div>
                    {stage && (
                      <div className="detail-grid">
                        <DetailField label="Deployment">{detailCode(stage.deploymentId)}</DetailField>
                        {invokeBaseUrl && <CopyField label="Invoke URL" value={`${invokeBaseUrl}/`} />}
                      </div>
                    )}
                  </div>
                </>
              )}

              {apiSubTab === 'Test' && (
                <div className="action-panel">
                  <h3>Test method</h3>
                  <Tabs
                    tabs={['Stage URL', 'Direct path']}
                    active={invokeMode === 'stage' ? 'Stage URL' : 'Direct path'}
                    onChange={(tab) => setInvokeMode(tab === 'Direct path' ? 'direct' : 'stage')}
                  />
                  <p className="text-xs text-muted-foreground">
                    {invokeMode === 'stage'
                      ? 'Invoke via REST API stage (_user_request_). Load a stage on the Stages tab first.'
                      : 'Invoke a path on the current host (custom domain / base path mapping).'}
                  </p>
                  <div className="form-row flex flex-wrap gap-3">
                    <Field label="Method">
                      <ConsoleSelect
                        id="invoke-method"
                        value={invokeMethod}
                        aria-label="HTTP method"
                        onChange={(e) => setInvokeMethod(e.target.value as 'GET' | 'POST')}
                      >
                        <option value="GET">GET</option>
                        <option value="POST">POST</option>
                      </ConsoleSelect>
                    </Field>
                    <Field label="Path">
                      <Input id="invoke-path" value={invokePath} onChange={(e) => setInvokePath(e.target.value)} />
                    </Field>
                  </div>
                  <Field label="Headers" hint="One per line: name=value">
                    <Textarea
                      id="invoke-headers"
                      rows={3}
                      spellCheck={false}
                      value={invokeHeaders}
                      placeholder={'Authorization=Bearer …\nX-Custom-Header=value'}
                      onChange={(e) => setInvokeHeaders(e.target.value)}
                    />
                  </Field>
                  {invokeMethod === 'POST' && (
                    <Field label="Request body">
                      <Textarea
                        id="invoke-body"
                        rows={4}
                        spellCheck={false}
                        value={invokeBody}
                        onChange={(e) => setInvokeBody(e.target.value)}
                      />
                    </Field>
                  )}
                  <ActionButton
                    action="run"
                    disabled={loading || (invokeMode === 'stage' && (!selectedId || !stageName.trim()))}
                    onClick={() => void handleInvoke()}
                  >
                    Test
                  </ActionButton>
                  {invokeResult && (
                    <div className="form-stack mt-3">
                      <StatusBadge tone={invokeResult.status >= 400 ? 'warn' : 'ok'}>
                        Status {invokeResult.status} · {invokeResult.statusText}
                      </StatusBadge>
                      <CodeBlock value={invokeResult.bodyText} />
                    </div>
                  )}
                </div>
              )}
            </Panel>
          )}
        </>
      )}

      {panelTab === 'domains' && (
        <>
          <Panel
            title="Custom domain names"
            actions={domains.length ? <span className="count">{domains.length}</span> : undefined}
          >
            {domains.length ? (
              <DataTable className="mt-1">
                <DataTableHead>
                  <tr>
                    <th>Domain</th>
                    <th>Endpoint</th>
                    <th>Status</th>
                  </tr>
                </DataTableHead>
                <DataTableBody>
                  {domains.map((domain) => (
                    <ClickableRow
                      key={domain.domainName}
                      selected={selectedDomain === domain.domainName}
                      onSelect={() => setSelectedDomain(domain.domainName)}
                    >
                      <td className="font-mono text-xs break-all">{domain.domainName}</td>
                      <td className="text-xs">{domain.endpointType ?? '—'}</td>
                      <td className="text-xs">{domain.domainNameStatus ?? '—'}</td>
                    </ClickableRow>
                  ))}
                </DataTableBody>
              </DataTable>
            ) : (
              <EmptyState
                resource="custom domains"
                action="Deploy with serverless-domain-manager or create one with aws apigateway create-domain-name."
              />
            )}
          </Panel>

          {domainDetail && (
            <div className="panel-stack" style={{ marginTop: 16 }}>
              <Panel title={domainDetail.domainName}>
                <div className="detail-grid">
                  <CopyField label="Domain name" value={domainDetail.domainName} />
                  <DetailField label="Status">
                    {domainDetail.domainNameStatus ? (
                      <StatusBadge tone="neutral">{domainDetail.domainNameStatus}</StatusBadge>
                    ) : (
                      <code>—</code>
                    )}
                  </DetailField>
                  <DetailField label="Endpoint type">{detailCode(domainDetail.endpointType)}</DetailField>
                  {domainDetail.certificateArn ? (
                    <CopyField label="Certificate ARN" value={domainDetail.certificateArn} />
                  ) : (
                    <DetailField label="Certificate ARN">{detailCode(domainDetail.certificateArn)}</DetailField>
                  )}
                  <DetailField label="Security policy">{detailCode(domainDetail.securityPolicy)}</DetailField>
                  <DetailField label="Regional domain">{detailCode(domainDetail.regionalDomainName)}</DetailField>
                  <DetailField label="Distribution domain">
                    {detailCode(domainDetail.distributionDomainName)}
                  </DetailField>
                </div>

                <div className="section-heading">
                  <h2>Base path mappings (REST / V1)</h2>
                </div>
                {basePathMappings.length === 0 ? (
                  <EmptyState resource="V1 base path mappings" action="This domain has no V1 base path mappings." />
                ) : (
                  <div className="table-scroll">
                    <table>
                      <thead>
                        <tr>
                          <th>Base path</th>
                          <th>REST API</th>
                          <th>Stage</th>
                          <th>Actions</th>
                        </tr>
                      </thead>
                      <tbody>
                        {basePathMappings.map((mapping) => (
                          <tr key={`${mapping.basePath}-${mapping.restApiId}`}>
                            <td>
                              <code>{mapping.basePath || '(none)'}</code>
                            </td>
                            <td>
                              <Button
                                variant="link"
                                size="sm"
                                onClick={() => openRestApiFromMapping(mapping.restApiId, mapping.stage)}
                              >
                                {mapping.restApiId}
                              </Button>
                            </td>
                            <td>
                              <code>{mapping.stage}</code>
                            </td>
                            <td>
                              <div className="form-row">
                                <ActionButton
                                  action="copy"
                                  iconOnly
                                  title="Copy URL"
                                  aria-label="Copy URL"
                                  onClick={() => void handleCopyInvokeUrl(domainDetail.domainName, mapping.basePath)}
                                />
                                <ActionButton
                                  action="run"
                                  iconOnly
                                  title="Direct invoke"
                                  aria-label="Direct invoke"
                                  onClick={() => useMappingInDirectInvoke(mapping.basePath)}
                                />
                              </div>
                            </td>
                          </tr>
                        ))}
                      </tbody>
                    </table>
                  </div>
                )}

                <div className="section-heading">
                  <h2>API mappings (V2)</h2>
                </div>
                {apiMappings.length === 0 ? (
                  <EmptyState resource="V2 API mappings" action="This domain has no V2 API mappings." />
                ) : (
                  <div className="table-scroll">
                    <table>
                      <thead>
                        <tr>
                          <th>Mapping key</th>
                          <th>API id</th>
                          <th>Stage</th>
                          <th>Actions</th>
                        </tr>
                      </thead>
                      <tbody>
                        {apiMappings.map((mapping) => (
                          <tr key={mapping.apiMappingId}>
                            <td>
                              <code>{mapping.apiMappingKey || '(none)'}</code>
                            </td>
                            <td>
                              <Button
                                variant="link"
                                size="sm"
                                onClick={() => openRestApiFromMapping(mapping.apiId, mapping.stage)}
                              >
                                {mapping.apiId}
                              </Button>
                            </td>
                            <td>
                              <code>{mapping.stage}</code>
                            </td>
                            <td>
                              <div className="form-row">
                                <ActionButton
                                  action="copy"
                                  iconOnly
                                  title="Copy URL"
                                  aria-label="Copy URL"
                                  onClick={() =>
                                    void handleCopyInvokeUrl(domainDetail.domainName, mapping.apiMappingKey)
                                  }
                                />
                                <ActionButton
                                  action="run"
                                  iconOnly
                                  title="Direct invoke"
                                  aria-label="Direct invoke"
                                  onClick={() => useMappingInDirectInvoke(mapping.apiMappingKey)}
                                />
                              </div>
                            </td>
                          </tr>
                        ))}
                      </tbody>
                    </table>
                  </div>
                )}

                <p className="text-xs text-muted-foreground">
                  Local invoke uses Host routing on port 4566 — map the domain in your hosts file (e.g.{' '}
                  <code>api.demo.simulith.local</code>) or curl with <code>Host:</code> header.
                </p>
              </Panel>
            </div>
          )}
        </>
      )}

      <FormDialog
        open={createApiOpen}
        onOpenChange={setCreateApiOpen}
        title="Create REST API"
        description="CreateRestApi — name and optional description. A root resource is created automatically."
        submitLabel="Create API"
        busy={loading}
        onSubmit={() => handleCreateApi()}
      >
        <FormSection title="REST API">
          <Field fullWidth label="API name">
            <Input
              value={createApiName}
              onChange={(e) => setCreateApiName(e.target.value)}
              placeholder="my-api"
            />
          </Field>
          <Field fullWidth label="Description">
            <Input
              value={createApiDescription}
              onChange={(e) => setCreateApiDescription(e.target.value)}
              placeholder="Local REST API"
            />
          </Field>
        </FormSection>
      </FormDialog>

      <FormDialog
        open={addRouteOpen}
        onOpenChange={setAddRouteOpen}
        title={`Create method on ${resourceRows.find((r) => r.id === routeParentId)?.path ?? selectedResourcePath}`}
        description="CreateResource (when needed) + PutMethod + AWS_PROXY Lambda integration."
        submitLabel="Create"
        busy={loading}
        onSubmit={() => handleAddRoute()}
      >
        <FormSection title="Resource">
          <Field fullWidth label="Parent resource">
            <ConsoleSelect
              value={routeParentId}
              aria-label="Parent resource"
              onChange={(e) => setRouteParentId(e.target.value)}
            >
              {resourceRows.map((res) => (
                <option key={res.id} value={res.id}>
                  {res.path} ({res.id})
                </option>
              ))}
            </ConsoleSelect>
          </Field>
          <Field fullWidth label="Resource name" hint="Use {id} for a path parameter">
            <Input
              value={routePathPart}
              onChange={(e) => setRoutePathPart(e.target.value)}
              placeholder="hello"
            />
          </Field>
        </FormSection>
        <FormSection title="Method">
          <Field label="Method type">
            <ConsoleSelect
              value={routeMethod}
              aria-label="HTTP method"
              onChange={(e) => setRouteMethod(e.target.value)}
            >
              {['GET', 'POST', 'PUT', 'DELETE', 'PATCH', 'ANY'].map((m) => (
                <option key={m} value={m}>
                  {m}
                </option>
              ))}
            </ConsoleSelect>
          </Field>
          <Field label="Integration type">
            <ConsoleSelect value="Lambda" aria-label="Integration type" disabled>
              <option value="Lambda">Lambda</option>
            </ConsoleSelect>
          </Field>
          <Field label="Lambda function">
            <ConsoleSelect
              value={routeLambda}
              aria-label="Lambda function"
              onChange={(e) => setRouteLambda(e.target.value)}
            >
              {lambdaOptions.length === 0 ? (
                <option value="">No functions — seed or create Lambda first</option>
              ) : (
                lambdaOptions.map((fn) => (
                  <option key={fn.name} value={fn.name}>
                    {fn.name}
                  </option>
                ))
              )}
            </ConsoleSelect>
          </Field>
        </FormSection>
      </FormDialog>

      <FormDialog
        open={createStageOpen}
        onOpenChange={setCreateStageOpen}
        title="Create stage"
        description={`Bind deployment ${lastDeploymentId || '…'} to a new stage name.`}
        submitLabel="Create stage"
        busy={loading}
        onSubmit={() => handleCreateStageFromDeployment()}
      >
        <FormSection title="Deployment">
          <Field fullWidth label="Stage name">
            <Input
              value={newStageName}
              onChange={(e) => setNewStageName(e.target.value)}
              placeholder="v2"
            />
          </Field>
        </FormSection>
      </FormDialog>

      <ConfirmDialog
        open={deleteDialog}
        onOpenChange={setDeleteDialog}
        title="Delete REST API"
        consequence={`Delete "${detail?.name ?? selectedId}" and all resources, deployments, and stages?`}
        confirmLabel="Delete"
        tone="bad"
        busy={loading}
        onConfirm={() => void handleDelete()}
      />
    </>
  );
}
