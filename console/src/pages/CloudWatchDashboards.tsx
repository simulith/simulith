import { useCallback, useEffect, useMemo, useState } from 'react';
import { toast } from 'sonner';
import { Input } from '@/components/ui/input';
import { Textarea } from '@/components/ui/textarea';
import {
  ActionButton,
  ClickableRow,
  CodeBlock,
  ConfirmDialog,
  DataTable,
  DataTableBody,
  DataTableHead,
  DetailField,
  EmptyState,
  Field,
  FormDialog,
  FormSection,
  Notice,
  Panel,
  SearchInput,
} from '@/components/console-ui';
import {
  deleteDashboard,
  getDashboard,
  listAllDashboards,
  putDashboard,
  type DashboardDetail,
  type DashboardSummary,
} from '../services/cloudwatchdashboards';

const DEFAULT_DASHBOARD_BODY = '{\n  "widgets": []\n}';

function formatTimestamp(value?: Date): string {
  if (!value) return '—';
  return value.toISOString();
}

function prettyDashboardBody(raw: string): string {
  const trimmed = raw.trim();
  if (!trimmed) return trimmed;
  try {
    return JSON.stringify(JSON.parse(trimmed), null, 2);
  } catch {
    return raw;
  }
}

function validateDashboardBody(raw: string): string | null {
  const trimmed = raw.trim();
  if (!trimmed) return 'Dashboard body is required.';
  try {
    JSON.parse(trimmed);
  } catch {
    return 'Dashboard body must be valid JSON.';
  }
  return null;
}

export default function CloudWatchDashboardsPanel() {
  const [dashboards, setDashboards] = useState<DashboardSummary[]>([]);
  const [filter, setFilter] = useState('');
  const [selectedName, setSelectedName] = useState('');
  const [detail, setDetail] = useState<DashboardDetail | null>(null);
  const [loading, setLoading] = useState(false);
  const [detailLoading, setDetailLoading] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [detailError, setDetailError] = useState<string | null>(null);

  const [createOpen, setCreateOpen] = useState(false);
  const [createName, setCreateName] = useState('');
  const [createBody, setCreateBody] = useState(DEFAULT_DASHBOARD_BODY);

  const [editOpen, setEditOpen] = useState(false);
  const [editBody, setEditBody] = useState('');

  const [deleteOpen, setDeleteOpen] = useState(false);

  const filtered = useMemo(() => {
    const q = filter.trim().toLowerCase();
    if (!q) return dashboards;
    return dashboards.filter((d) => d.dashboardName.toLowerCase().includes(q));
  }, [dashboards, filter]);

  const loadDashboards = useCallback(async () => {
    setError(null);
    setLoading(true);
    try {
      const listed = await listAllDashboards();
      setDashboards(listed);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to list dashboards');
      setDashboards([]);
    } finally {
      setLoading(false);
    }
  }, []);

  const reloadDetail = useCallback(async (name: string) => {
    setDetailLoading(true);
    setDetailError(null);
    try {
      const loaded = await getDashboard(name);
      setDetail(loaded);
    } catch (err) {
      setDetail(null);
      setDetailError(err instanceof Error ? err.message : 'Failed to load dashboard');
    } finally {
      setDetailLoading(false);
    }
  }, []);

  useEffect(() => {
    void loadDashboards();
  }, [loadDashboards]);

  useEffect(() => {
    if (dashboards.length === 0) {
      setSelectedName('');
      return;
    }
    setSelectedName((prev) =>
      dashboards.some((d) => d.dashboardName === prev) ? prev : dashboards[0]!.dashboardName,
    );
  }, [dashboards]);

  useEffect(() => {
    if (!selectedName) {
      setDetail(null);
      setDetailError(null);
      return;
    }
    let cancelled = false;
    setDetailLoading(true);
    setDetailError(null);
    void getDashboard(selectedName)
      .then((loaded) => {
        if (!cancelled) setDetail(loaded);
      })
      .catch((err) => {
        if (!cancelled) {
          setDetail(null);
          setDetailError(err instanceof Error ? err.message : 'Failed to load dashboard');
        }
      })
      .finally(() => {
        if (!cancelled) setDetailLoading(false);
      });
    return () => {
      cancelled = true;
    };
  }, [selectedName]);

  async function handleCreate(): Promise<boolean> {
    const name = createName.trim();
    if (!name) {
      setError('Dashboard name is required.');
      return false;
    }
    const bodyError = validateDashboardBody(createBody);
    if (bodyError) {
      setError(bodyError);
      return false;
    }
    setError(null);
    setBusy(true);
    try {
      const normalized = JSON.stringify(JSON.parse(createBody.trim()));
      await putDashboard(name, normalized);
      toast.success(`Dashboard ${name} created`);
      await loadDashboards();
      setSelectedName(name);
      return true;
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to create dashboard');
      return false;
    } finally {
      setBusy(false);
    }
  }

  async function handleEdit(): Promise<boolean> {
    if (!selectedName) return false;
    const bodyError = validateDashboardBody(editBody);
    if (bodyError) {
      setDetailError(bodyError);
      return false;
    }
    setDetailError(null);
    setBusy(true);
    try {
      const normalized = JSON.stringify(JSON.parse(editBody.trim()));
      await putDashboard(selectedName, normalized);
      toast.success('Dashboard updated');
      await loadDashboards();
      await reloadDetail(selectedName);
      return true;
    } catch (err) {
      setDetailError(err instanceof Error ? err.message : 'Failed to update dashboard');
      return false;
    } finally {
      setBusy(false);
    }
  }

  async function handleDelete(): Promise<void> {
    if (!selectedName) return;
    setBusy(true);
    setDetailError(null);
    try {
      await deleteDashboard(selectedName);
      toast.success(`Dashboard ${selectedName} deleted`);
      setDeleteOpen(false);
      await loadDashboards();
    } catch (err) {
      setDetailError(err instanceof Error ? err.message : 'Failed to delete dashboard');
    } finally {
      setBusy(false);
    }
  }

  return (
    <>
      <Notice dismissible>
        Dashboard definitions via ListDashboards, GetDashboard, PutDashboard, and DeleteDashboards. Body
        is stored as JSON; widgets are not rendered in Simulith Console.
      </Notice>

      {error && (
        <Notice warning dismissible>
          {error}
        </Notice>
      )}

      <Panel
        title="Dashboards"
        actions={
          <div className="inline-actions">
            <ActionButton action="refresh" disabled={loading} onClick={() => void loadDashboards()}>
              Refresh
            </ActionButton>
            <ActionButton
              action="create"
              disabled={busy}
              onClick={() => {
                setCreateName('');
                setCreateBody(DEFAULT_DASHBOARD_BODY);
                setCreateOpen(true);
              }}
            >
              Create dashboard
            </ActionButton>
          </div>
        }
      >
        <SearchInput value={filter} onChange={setFilter} placeholder="Filter dashboards…" />
        {filtered.length ? (
          <DataTable>
            <DataTableHead>
              <tr>
                <th>Name</th>
                <th>Last modified</th>
                <th>Size</th>
              </tr>
            </DataTableHead>
            <DataTableBody>
              {filtered.map((d) => (
                <ClickableRow
                  key={d.dashboardName}
                  selected={d.dashboardName === selectedName}
                  onSelect={() => setSelectedName(d.dashboardName)}
                >
                  <td>
                    <code>{d.dashboardName}</code>
                  </td>
                  <td>
                    <code>{formatTimestamp(d.lastModified)}</code>
                  </td>
                  <td>{d.size}</td>
                </ClickableRow>
              ))}
            </DataTableBody>
          </DataTable>
        ) : (
          <EmptyState resource="dashboards" action="Create a dashboard or use CLI/Terraform." />
        )}
      </Panel>

      {selectedName && (
        <div className="panel-stack" style={{ marginTop: 16 }}>
          <Panel
            title={selectedName}
            actions={
              <div className="inline-actions">
                <ActionButton
                  action="edit"
                  disabled={detailLoading || busy || !detail}
                  onClick={() => {
                    setEditBody(detail ? prettyDashboardBody(detail.dashboardBody) : DEFAULT_DASHBOARD_BODY);
                    setEditOpen(true);
                  }}
                >
                  Edit JSON
                </ActionButton>
                <ActionButton
                  action="delete"
                  disabled={busy}
                  onClick={() => setDeleteOpen(true)}
                >
                  Delete
                </ActionButton>
              </div>
            }
          >
            {detailError && (
              <Notice warning dismissible>
                {detailError}
              </Notice>
            )}
            {detailLoading ? (
              <p className="text-sm text-muted-foreground">Loading dashboard…</p>
            ) : detail ? (
              <>
                <div className="detail-grid mb-3">
                  <DetailField label="ARN">
                    <code>{detail.dashboardArn}</code>
                  </DetailField>
                  <DetailField label="Last modified">{formatTimestamp(detail.lastModified)}</DetailField>
                  <DetailField label="Size">{detail.size}</DetailField>
                </div>
                <CodeBlock value={prettyDashboardBody(detail.dashboardBody)} />
              </>
            ) : (
              <EmptyState resource="dashboard body" action="Select a dashboard." />
            )}
          </Panel>
        </div>
      )}

      <FormDialog
        open={createOpen}
        onOpenChange={setCreateOpen}
        title="Create dashboard"
        description="Dashboard body is opaque JSON (widgets are not rendered locally)."
        submitLabel="Create"
        busy={busy}
        onSubmit={() => handleCreate()}
      >
        <FormSection title="Dashboard">
          <Field fullWidth label="Dashboard name">
            <Input
              value={createName}
              onChange={(e) => setCreateName(e.target.value)}
              className="font-mono"
              placeholder="demo-dashboard"
            />
          </Field>
          <Field fullWidth label="Body (JSON)">
            <Textarea
              rows={8}
              className="font-mono text-sm"
              spellCheck={false}
              value={createBody}
              onChange={(e) => setCreateBody(e.target.value)}
            />
          </Field>
        </FormSection>
      </FormDialog>

      <FormDialog
        open={editOpen}
        onOpenChange={setEditOpen}
        title={`Edit ${selectedName}`}
        description="Updates the stored DashboardBody via PutDashboard."
        submitLabel="Save"
        busy={busy}
        onSubmit={() => handleEdit()}
      >
        <FormSection title="Dashboard body">
          <Field fullWidth label="Body (JSON)">
            <Textarea
              rows={12}
              className="font-mono text-sm"
              spellCheck={false}
              value={editBody}
              onChange={(e) => setEditBody(e.target.value)}
            />
          </Field>
        </FormSection>
      </FormDialog>

      <ConfirmDialog
        open={deleteOpen}
        onOpenChange={setDeleteOpen}
        title="Delete dashboard?"
        consequence={`Permanently delete ${selectedName}? This cannot be undone.`}
        confirmLabel="Delete"
        tone="bad"
        busy={busy}
        onConfirm={() => void handleDelete()}
      />
    </>
  );
}
