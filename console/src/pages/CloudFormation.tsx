import { useCallback, useEffect, useMemo, useState } from 'react';
import { toast } from 'sonner';
import { Input } from '@/components/ui/input';
import { Textarea } from '@/components/ui/textarea';
import {
  ActionButton,
  ClickableRow,
  CodeBlock,
  ConfirmDialog,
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
  createStack,
  deleteStack,
  describeStack,
  describeStackEvents,
  getStackTemplate,
  listStackResources,
  listStacks,
  updateStack,
  type StackDetail,
  type StackEvent,
  type StackResource,
  type StackSummary,
} from '../services/cloudformation';
import { formatDateTime } from '../utils/format';

const SAMPLE_TEMPLATE = JSON.stringify(
  {
    Parameters: { Stage: { Type: 'String', Default: 'local' } },
    Resources: { MyQueue: { Type: 'AWS::SQS::Queue' } },
  },
  null,
  2,
);

const DEFAULT_PARAMS = '{\n  "Stage": "local"\n}';

type StackTab = 'Stack info' | 'Resources' | 'Events' | 'Parameters' | 'Template';
type DialogMode = '' | 'create' | 'update';

function statusTone(status?: string): 'ok' | 'bad' | 'warn' | 'neutral' {
  if (!status) return 'neutral';
  if (status.includes('COMPLETE')) return 'ok';
  if (status.includes('FAILED') || status.includes('ROLLBACK')) return 'bad';
  if (status.includes('PROGRESS') || status.includes('PENDING')) return 'warn';
  return 'neutral';
}

function parseParametersJson(raw: string): Record<string, string> | null {
  const trimmed = raw.trim();
  if (!trimmed) return {};
  try {
    const parsed = JSON.parse(trimmed) as unknown;
    if (parsed == null || typeof parsed !== 'object' || Array.isArray(parsed)) return null;
    const out: Record<string, string> = {};
    for (const [key, value] of Object.entries(parsed)) {
      out[key] = value == null ? '' : String(value);
    }
    return out;
  } catch {
    return null;
  }
}

function templateForDisplay(body: string): unknown {
  const trimmed = body.trim();
  if (!trimmed) return '(empty)';
  try {
    return JSON.parse(trimmed);
  } catch {
    return trimmed;
  }
}

export default function CloudFormationPage() {
  const [stacks, setStacks] = useState<StackSummary[]>([]);
  const [filter, setFilter] = useState('');
  const [selectedName, setSelectedName] = useState('');
  const [detail, setDetail] = useState<StackDetail | null>(null);
  const [resources, setResources] = useState<StackResource[]>([]);
  const [events, setEvents] = useState<StackEvent[]>([]);
  const [template, setTemplate] = useState<string | null>(null);
  const [tab, setTab] = useState<StackTab>('Stack info');
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [formError, setFormError] = useState('');

  const [dialog, setDialog] = useState<DialogMode>('');
  const [formStackName, setFormStackName] = useState('');
  const [formTemplate, setFormTemplate] = useState(SAMPLE_TEMPLATE);
  const [formParams, setFormParams] = useState(DEFAULT_PARAMS);
  const [deleteOpen, setDeleteOpen] = useState(false);

  const filteredStacks = useMemo(() => {
    const q = filter.trim().toLowerCase();
    if (!q) return stacks;
    return stacks.filter((s) => s.name.toLowerCase().includes(q));
  }, [stacks, filter]);

  const loadStacks = useCallback(async () => {
    setError(null);
    setLoading(true);
    try {
      const list = await listStacks();
      setStacks(list);
      if (list.length > 0 && !list.some((s) => s.name === selectedName)) {
        setSelectedName(list[0]!.name);
      }
      if (list.length === 0) {
        setSelectedName('');
        setDetail(null);
        setResources([]);
        setEvents([]);
        setTemplate(null);
      }
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to list stacks');
      setStacks([]);
      setSelectedName('');
    } finally {
      setLoading(false);
    }
  }, [selectedName]);

  const reloadStackDetail = useCallback(async (name: string) => {
    if (!name) return;
    setLoading(true);
    setError(null);
    setTemplate(null);
    try {
      const [stackDetail, stackResources, stackEvents] = await Promise.all([
        describeStack(name),
        listStackResources(name),
        describeStackEvents(name),
      ]);
      setDetail(stackDetail);
      setResources(stackResources);
      setEvents(stackEvents);
    } catch (err) {
      setDetail(null);
      setResources([]);
      setEvents([]);
      setError(err instanceof Error ? err.message : 'Failed to load stack detail');
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void loadStacks();
  }, [loadStacks]);

  useEffect(() => {
    if (!selectedName) {
      setDetail(null);
      setResources([]);
      setEvents([]);
      setTemplate(null);
      return;
    }
    void reloadStackDetail(selectedName);
  }, [selectedName, reloadStackDetail]);

  useEffect(() => {
    if (tab !== 'Template' || !selectedName) return;
    if (template !== null) return;
    let cancelled = false;
    (async () => {
      setLoading(true);
      setError(null);
      try {
        const body = await getStackTemplate(selectedName);
        if (!cancelled) setTemplate(body);
      } catch (err) {
        if (!cancelled) {
          setTemplate('');
          setError(err instanceof Error ? err.message : 'Failed to load template');
        }
      } finally {
        if (!cancelled) setLoading(false);
      }
    })();
    return () => {
      cancelled = true;
    };
  }, [tab, selectedName, template]);

  useEffect(() => {
    setTemplate(null);
  }, [selectedName]);

  function openCreateDialog() {
    setFormError('');
    setFormStackName('');
    setFormTemplate(SAMPLE_TEMPLATE);
    setFormParams(DEFAULT_PARAMS);
    setDialog('create');
  }

  function openUpdateDialog() {
    if (!detail) return;
    setFormError('');
    setFormStackName(detail.name);
    void (async () => {
      setLoading(true);
      try {
        const body = await getStackTemplate(detail.name);
        setFormTemplate(body || SAMPLE_TEMPLATE);
        setFormParams(
          JSON.stringify(
            Object.fromEntries(detail.parameters.map((p) => [p.key, p.value ?? ''])),
            null,
            2,
          ),
        );
        setDialog('update');
      } catch (err) {
        setError(err instanceof Error ? err.message : 'Failed to load template for update');
      } finally {
        setLoading(false);
      }
    })();
  }

  async function handleDialogSubmit(): Promise<boolean> {
    setFormError('');
    const name = formStackName.trim();
    if (dialog === 'create') {
      if (!/^[A-Za-z][A-Za-z0-9-]{0,127}$/.test(name)) {
        setFormError('Stack name must start with a letter and contain only letters, numbers, and hyphens.');
        return false;
      }
      if (stacks.some((s) => s.name === name)) {
        setFormError(`Stack ${name} already exists.`);
        return false;
      }
    }
    let tpl: unknown;
    try {
      tpl = JSON.parse(formTemplate);
    } catch {
      setFormError('Template is not valid JSON.');
      return false;
    }
    if (
      !tpl ||
      typeof tpl !== 'object' ||
      !('Resources' in tpl) ||
      typeof (tpl as { Resources?: unknown }).Resources !== 'object' ||
      !Object.keys((tpl as { Resources: Record<string, unknown> }).Resources).length
    ) {
      setFormError('Template must contain at least one resource under "Resources".');
      return false;
    }
    const params = parseParametersJson(formParams);
    if (params === null) {
      setFormError('Parameters are not valid JSON.');
      return false;
    }

    setLoading(true);
    setError(null);
    try {
      if (dialog === 'create') {
        await createStack({ stackName: name, templateBody: formTemplate, parameters: params });
        toast.success(`Stack ${name} created`);
        setSelectedName(name);
      } else if (dialog === 'update' && detail) {
        await updateStack({
          stackName: detail.name,
          templateBody: formTemplate,
          parameters: params,
        });
        toast.success(`Stack ${detail.name} updated`);
        setSelectedName(detail.name);
      }
      setTab('Events');
      await loadStacks();
      if (dialog === 'create') {
        await reloadStackDetail(name);
      } else if (detail) {
        await reloadStackDetail(detail.name);
      }
      return true;
    } catch (err) {
      setFormError(err instanceof Error ? err.message : 'Stack operation failed');
      return false;
    } finally {
      setLoading(false);
    }
  }

  async function handleDeleteStack() {
    if (!selectedName) return;
    setLoading(true);
    setError(null);
    try {
      await deleteStack(selectedName);
      toast.success('Stack deleted');
      setSelectedName('');
      await loadStacks();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to delete stack');
    } finally {
      setLoading(false);
      setDeleteOpen(false);
    }
  }

  const stackTabs: StackTab[] = ['Stack info', 'Resources', 'Events', 'Parameters', 'Template'];

  return (
    <>
      <PageHeader
        title="CloudFormation"
        description="Create, update, and delete stacks from JSON templates."
        actions={
          <div className="flex flex-wrap items-center gap-2">
            <ActionButton action="create" disabled={loading} onClick={openCreateDialog}>
              Create stack
            </ActionButton>
            <ActionButton
              action="refresh"
              disabled={loading}
              onClick={() => {
                setTemplate(null);
                void loadStacks();
                if (selectedName) void reloadStackDetail(selectedName);
              }}
            >
              Refresh
            </ActionButton>
          </div>
        }
      />

      <Notice>
        Supported resource types in templates are provisioned in Simulith; others may be recorded as stack
        metadata only. Deploy also via Serverless, Terraform, or the AWS CLI against the local endpoint.
      </Notice>

      {error && (
        <Notice warning dismissible>
          {error}
        </Notice>
      )}

      <div className="split-view">
        <Panel
          title="Stacks"
          actions={
            <div className="flex flex-wrap items-center gap-2">
              <SearchInput value={filter} onChange={setFilter} placeholder="Filter stacks" />
              <span className="count">{filteredStacks.length}</span>
            </div>
          }
        >
          {filteredStacks.length ? (
            <DataTable>
              <DataTableHead>
                <tr>
                  <th>Stack name</th>
                  <th>Status</th>
                  <th>Created</th>
                </tr>
              </DataTableHead>
              <DataTableBody>
                {filteredStacks.map((s) => (
                  <ClickableRow
                    key={s.name}
                    selected={s.name === selectedName}
                    onSelect={() => {
                      setTab('Stack info');
                      setSelectedName(s.name);
                    }}
                  >
                    <td>
                      <code>{s.name}</code>
                    </td>
                    <td>
                      {s.status ? (
                        <StatusBadge tone={statusTone(s.status)}>{s.status}</StatusBadge>
                      ) : (
                        '—'
                      )}
                    </td>
                    <td>{s.creationTime ? formatDateTime(s.creationTime) : '—'}</td>
                  </ClickableRow>
                ))}
              </DataTableBody>
            </DataTable>
          ) : (
            <EmptyState resource="stacks" action="Use Create stack with a JSON template." />
          )}
        </Panel>

        <Panel
          title={detail?.name ?? 'Stack'}
          actions={
            detail ? (
              <div className="inline-actions">
                <ActionButton action="edit" disabled={loading} onClick={openUpdateDialog}>
                  Update
                </ActionButton>
                <ActionButton
                  action="delete"
                  iconOnly
                  title="Delete stack"
                  aria-label="Delete stack"
                  disabled={loading}
                  onClick={() => setDeleteOpen(true)}
                />
              </div>
            ) : undefined
          }
        >
          {detail && selectedName ? (
            <>
              <Tabs tabs={stackTabs} active={tab} onChange={(t) => setTab(t as StackTab)} />

              {tab === 'Stack info' && (
                <div className="detail-grid">
                  <DetailField label="Status">
                    <StatusBadge tone={statusTone(detail.status)}>{detail.status ?? '—'}</StatusBadge>
                  </DetailField>
                  {detail.stackId ? (
                    <CopyField label="Stack ID" value={detail.stackId} />
                  ) : (
                    <DetailField label="Stack ID">—</DetailField>
                  )}
                  <DetailField label="Created">
                    {detail.creationTime ? formatDateTime(detail.creationTime) : '—'}
                  </DetailField>
                  <DetailField label="Last updated">
                    {detail.lastUpdatedTime ? formatDateTime(detail.lastUpdatedTime) : '—'}
                  </DetailField>
                  {detail.description ? (
                    <DetailField label="Description">{detail.description}</DetailField>
                  ) : null}
                  {detail.statusReason ? (
                    <DetailField label="Status reason">{detail.statusReason}</DetailField>
                  ) : null}
                </div>
              )}

              {tab === 'Resources' && (
                resources.length ? (
                  <DataTable>
                    <DataTableHead>
                      <tr>
                        <th>Logical ID</th>
                        <th>Type</th>
                        <th>Status</th>
                      </tr>
                    </DataTableHead>
                    <DataTableBody>
                      {resources.map((r) => (
                        <tr key={r.logicalId}>
                          <td>
                            <code>{r.logicalId}</code>
                          </td>
                          <td>{r.resourceType ?? '—'}</td>
                          <td>
                            <StatusBadge tone={statusTone(r.status)}>{r.status ?? '—'}</StatusBadge>
                          </td>
                        </tr>
                      ))}
                    </DataTableBody>
                  </DataTable>
                ) : (
                  <EmptyState resource="resources" action="No resources recorded for this stack." />
                )
              )}

              {tab === 'Events' && (
                events.length ? (
                  <DataTable>
                    <DataTableHead>
                      <tr>
                        <th>Time</th>
                        <th>Logical ID</th>
                        <th>Status</th>
                      </tr>
                    </DataTableHead>
                    <DataTableBody>
                      {events.map((e, idx) => (
                        <tr key={`${e.timestamp?.toISOString() ?? idx}-${e.logicalId ?? idx}`}>
                          <td>{e.timestamp ? formatDateTime(e.timestamp) : '—'}</td>
                          <td>{e.logicalId ?? '—'}</td>
                          <td>
                            <StatusBadge tone={statusTone(e.status)}>{e.status ?? '—'}</StatusBadge>
                          </td>
                        </tr>
                      ))}
                    </DataTableBody>
                  </DataTable>
                ) : (
                  <EmptyState resource="events" action="No events for this stack." />
                )
              )}

              {tab === 'Parameters' && (
                detail.parameters.length ? (
                  <DataTable>
                    <DataTableHead>
                      <tr>
                        <th>Key</th>
                        <th>Value</th>
                      </tr>
                    </DataTableHead>
                    <DataTableBody>
                      {detail.parameters.map((p) => (
                        <tr key={p.key}>
                          <td>
                            <code>{p.key}</code>
                          </td>
                          <td>{p.value ?? '—'}</td>
                        </tr>
                      ))}
                    </DataTableBody>
                  </DataTable>
                ) : (
                  <EmptyState resource="parameters" action="This stack has no parameters." />
                )
              )}

              {tab === 'Template' && (
                template === null ? (
                  <p className="text-sm text-muted-foreground">Loading template…</p>
                ) : (
                  <CodeBlock value={templateForDisplay(template)} />
                )
              )}
            </>
          ) : (
            <EmptyState resource="stack selection" action="Select a stack to inspect it." />
          )}
        </Panel>
      </div>

      <FormDialog
        open={Boolean(dialog)}
        onOpenChange={(open) => {
          if (!open) setDialog('');
        }}
        title={dialog === 'create' ? 'Create stack' : `Update ${detail?.name ?? 'stack'}`}
        submitLabel={dialog === 'create' ? 'Create stack' : 'Update stack'}
        busy={loading}
        onSubmit={() => handleDialogSubmit()}
      >
        {dialog === 'create' && (
          <FormSection title="Stack">
            <Field fullWidth label="Stack name">
              <Input
                value={formStackName}
                onChange={(e) => setFormStackName(e.target.value)}
                placeholder="my-stack"
              />
            </Field>
          </FormSection>
        )}
        <FormSection title="Template">
          <Field fullWidth label="Template (JSON)">
            <Textarea
              rows={9}
              className="font-mono text-sm"
              value={formTemplate}
              onChange={(e) => setFormTemplate(e.target.value)}
            />
          </Field>
          <Field fullWidth label="Parameters (JSON)">
            <Textarea
              rows={3}
              className="font-mono text-sm"
              value={formParams}
              onChange={(e) => setFormParams(e.target.value)}
            />
          </Field>
        </FormSection>
        {formError && (
          <Notice warning dismissible>
            {formError}
          </Notice>
        )}
      </FormDialog>

      <ConfirmDialog
        open={deleteOpen}
        onOpenChange={setDeleteOpen}
        title={`Delete stack ${detail?.name ?? ''}?`}
        consequence="The stack and its recorded resources are removed from local state."
        confirmLabel="Delete"
        tone="bad"
        busy={loading}
        onConfirm={() => void handleDeleteStack()}
      />
    </>
  );
}
