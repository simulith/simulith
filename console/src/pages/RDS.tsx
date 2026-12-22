import { useCallback, useEffect, useMemo, useState } from 'react';
import { toast } from 'sonner';
import { Input } from '@/components/ui/input';
import {
  ActionButton,
  ClickableRow,
  CodeBlock,
  ConfirmDialog,
  ConsoleSelect,
  CopyButton,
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
  createDbInstance,
  createDbProxy,
  deleteDbInstance,
  deleteDbProxy,
  formatEndpoint,
  getDbProxyTargetGroup,
  isValidDbIdentifier,
  listDbInstances,
  listDbProxies,
  listDbProxyTargets,
  listDbSubnetGroupNames,
  modifyDbInstance,
  registerDbProxyTarget,
  type DbInstanceSummary,
  type DbProxySummary,
  type DbProxyTargetGroupSummary,
  type DbProxyTargetSummary,
} from '../services/rds';
import { listSubnets, listVpcs } from '../services/vpc';

type MainTab = 'Databases' | 'Proxies';
type DialogMode = '' | 'create' | 'modify' | 'proxy';

const INSTANCE_CLASSES = ['db.t3.micro', 'db.t3.small', 'db.t3.medium', 'db.m5.large'];

function statusTone(status?: string): 'ok' | 'warn' | 'bad' | 'neutral' {
  const s = (status ?? '').toLowerCase();
  if (s === 'available') return 'ok';
  if (s === 'stopped') return 'neutral';
  if (s.includes('delet') || s.includes('fail')) return 'bad';
  return 'warn';
}

export default function RDSPage() {
  const [mainTab, setMainTab] = useState<MainTab>('Databases');
  const [instances, setInstances] = useState<DbInstanceSummary[]>([]);
  const [proxies, setProxies] = useState<DbProxySummary[]>([]);
  const [subnetGroups, setSubnetGroups] = useState<string[]>([]);
  const [filter, setFilter] = useState('');
  const [selectedId, setSelectedId] = useState('');
  const [selectedProxy, setSelectedProxy] = useState('');
  const [proxyTargets, setProxyTargets] = useState<DbProxyTargetSummary[]>([]);
  const [proxyTargetGroup, setProxyTargetGroup] = useState<DbProxyTargetGroupSummary | null>(null);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [formErr, setFormErr] = useState('');
  const [dlg, setDlg] = useState<DialogMode>('');
  const [deleteOpen, setDeleteOpen] = useState(false);

  const [formName, setFormName] = useState('');
  const [formEngine, setFormEngine] = useState('postgres');
  const [formClass, setFormClass] = useState('db.t3.micro');
  const [formStorage, setFormStorage] = useState('20');
  const [formUser, setFormUser] = useState('postgres');
  const [formPassword, setFormPassword] = useState('');
  const [formSubnetGroup, setFormSubnetGroup] = useState('');
  const [formTarget, setFormTarget] = useState('');
  const [formRoleArn, setFormRoleArn] = useState('');
  const [formSubnetIds, setFormSubnetIds] = useState('');
  const [formSecretArn, setFormSecretArn] = useState('');

  const rows = mainTab === 'Databases' ? instances : proxies;
  const selectedInstance = instances.find((i) => i.id === selectedId) ?? null;
  const selectedProxyDetail = proxies.find((p) => p.name === selectedProxy) ?? null;

  const filteredRows = useMemo(() => {
    const q = filter.trim().toLowerCase();
    if (!q) return rows;
    if (mainTab === 'Databases') {
      return instances.filter((i) => i.id.toLowerCase().includes(q));
    }
    return proxies.filter((p) => p.name.toLowerCase().includes(q));
  }, [rows, filter, mainTab, instances, proxies]);

  const loadInstances = useCallback(async () => {
    setError(null);
    setLoading(true);
    try {
      const listed = await listDbInstances();
      setInstances(listed);
      if (listed.length > 0 && !listed.some((i) => i.id === selectedId)) {
        setSelectedId(listed[0]!.id);
      }
      if (listed.length === 0) setSelectedId('');
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to list DB instances');
      setInstances([]);
      setSelectedId('');
    } finally {
      setLoading(false);
    }
  }, [selectedId]);

  const loadProxies = useCallback(async () => {
    setError(null);
    setLoading(true);
    try {
      const listed = await listDbProxies();
      setProxies(listed);
      if (listed.length > 0 && !listed.some((p) => p.name === selectedProxy)) {
        setSelectedProxy(listed[0]!.name);
      }
      if (listed.length === 0) {
        setSelectedProxy('');
        setProxyTargets([]);
        setProxyTargetGroup(null);
      }
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to list DB proxies');
      setProxies([]);
      setSelectedProxy('');
    } finally {
      setLoading(false);
    }
  }, [selectedProxy]);

  const loadProxyDetail = useCallback(async (proxyName: string) => {
    if (!proxyName) {
      setProxyTargets([]);
      setProxyTargetGroup(null);
      return;
    }
    try {
      const [targets, group] = await Promise.all([
        listDbProxyTargets(proxyName),
        getDbProxyTargetGroup(proxyName),
      ]);
      setProxyTargets(targets);
      setProxyTargetGroup(group);
    } catch (err) {
      setProxyTargets([]);
      setProxyTargetGroup(null);
      setError(err instanceof Error ? err.message : 'Failed to load proxy detail');
    }
  }, []);

  const loadSubnetGroups = useCallback(async () => {
    try {
      setSubnetGroups(await listDbSubnetGroupNames());
    } catch {
      setSubnetGroups(['default']);
    }
  }, []);

  useEffect(() => {
    void loadSubnetGroups();
  }, [loadSubnetGroups]);

  useEffect(() => {
    if (mainTab === 'Databases') void loadInstances();
    else void loadProxies();
  }, [mainTab, loadInstances, loadProxies]);

  useEffect(() => {
    if (mainTab === 'Proxies' && selectedProxy) void loadProxyDetail(selectedProxy);
  }, [mainTab, selectedProxy, loadProxyDetail]);

  async function prefetchSubnetIdsForProxy() {
    try {
      const vpcs = await listVpcs();
      const vpcId = vpcs[0]?.id;
      if (!vpcId) return;
      const subnets = await listSubnets(vpcId);
      setFormSubnetIds(subnets.slice(0, 2).map((s) => s.id).join(', '));
    } catch {
      setFormSubnetIds('');
    }
  }

  function openCreateDialog() {
    setFormErr('');
    if (mainTab === 'Databases') {
      setFormName('');
      setFormEngine('postgres');
      setFormClass('db.t3.micro');
      setFormStorage('20');
      setFormUser('postgres');
      setFormPassword('');
      setFormSubnetGroup(subnetGroups[0] ?? '');
      setDlg('create');
    } else {
      setFormName('');
      setFormTarget(instances[0]?.id ?? '');
      setFormRoleArn('arn:aws:iam::000000000000:role/demo-rds-proxy-role');
      setFormSecretArn('');
      void prefetchSubnetIdsForProxy();
      setDlg('proxy');
    }
  }

  async function handleDialogSubmit(): Promise<boolean> {
    setFormErr('');

    if (dlg === 'modify' && selectedInstance) {
      const storage = Number(formStorage);
      if (storage < (selectedInstance.allocatedStorage ?? 20)) {
        setFormErr('Allocated storage cannot be decreased.');
        return false;
      }
      setLoading(true);
      try {
        await modifyDbInstance(selectedInstance.id, formClass, storage);
        toast.success(`${selectedInstance.id} modified`);
        await loadInstances();
        return true;
      } catch (err) {
        setFormErr(err instanceof Error ? err.message : 'ModifyDBInstance failed');
        return false;
      } finally {
        setLoading(false);
      }
    }

    if (!isValidDbIdentifier(formName.trim())) {
      setFormErr(
        'Identifier: lowercase letters, numbers, hyphens; start with a letter; no trailing or double hyphens.',
      );
      return false;
    }
    const name = formName.trim();
    const allNames = [...instances.map((i) => i.id), ...proxies.map((p) => p.name)];
    if (dlg !== 'modify' && allNames.includes(name)) {
      setFormErr(`${name} already exists.`);
      return false;
    }

    if (dlg === 'create') {
      if (formEngine !== 'postgres') {
        setFormErr('Only postgres is supported by the local runtime.');
        return false;
      }
      const storage = Number(formStorage);
      if (!(storage >= 20 && storage <= 65536)) {
        setFormErr('Storage must be between 20 and 65536 GiB.');
        return false;
      }
      if (!formPassword.trim()) {
        setFormErr('Master password is required for the Postgres sidecar.');
        return false;
      }
      setLoading(true);
      try {
        const id = await createDbInstance({
          identifier: name,
          engine: formEngine,
          instanceClass: formClass,
          allocatedStorage: storage,
          masterUsername: formUser.trim() || 'postgres',
          masterPassword: formPassword,
          dbSubnetGroupName: formSubnetGroup || undefined,
        });
        toast.success(`Database ${id} created`);
        setSelectedId(id);
        setMainTab('Databases');
        await loadInstances();
        return true;
      } catch (err) {
        setFormErr(err instanceof Error ? err.message : 'CreateDBInstance failed');
        return false;
      } finally {
        setLoading(false);
      }
    }

    if (dlg === 'proxy') {
      if (!formTarget) {
        setFormErr('Select a target database.');
        return false;
      }
      const subnetIds = formSubnetIds
        .split(',')
        .map((s) => s.trim())
        .filter(Boolean);
      if (subnetIds.length === 0) {
        setFormErr('Enter at least one VPC subnet ID (comma-separated).');
        return false;
      }
      if (!formRoleArn.trim()) {
        setFormErr('Role ARN is required.');
        return false;
      }
      setLoading(true);
      try {
        await createDbProxy({
          name,
          roleArn: formRoleArn,
          vpcSubnetIds: subnetIds,
          secretArn: formSecretArn || undefined,
        });
        await registerDbProxyTarget(name, formTarget);
        toast.success(`Proxy ${name} created`);
        setSelectedProxy(name);
        setMainTab('Proxies');
        await loadProxies();
        await loadProxyDetail(name);
        return true;
      } catch (err) {
        setFormErr(err instanceof Error ? err.message : 'CreateDBProxy failed');
        return false;
      } finally {
        setLoading(false);
      }
    }

    return false;
  }

  async function handleDelete() {
    setLoading(true);
    setError(null);
    try {
      if (mainTab === 'Databases' && selectedInstance) {
        await deleteDbInstance(selectedInstance.id);
        toast.success(`${selectedInstance.id} deleted`);
        setSelectedId('');
        await loadInstances();
      } else if (mainTab === 'Proxies' && selectedProxyDetail) {
        await deleteDbProxy(selectedProxyDetail.name);
        toast.success(`${selectedProxyDetail.name} deleted`);
        setSelectedProxy('');
        await loadProxies();
      }
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Delete failed');
    } finally {
      setLoading(false);
      setDeleteOpen(false);
    }
  }

  const dialogTitle =
    dlg === 'create'
      ? 'Create database'
      : dlg === 'modify'
        ? `Modify ${selectedInstance?.id ?? ''}`
        : dlg === 'proxy'
          ? 'Create proxy'
          : '';

  const dialogSubmit = dlg === 'modify' ? 'Apply immediately' : 'Create';

  const selectionEmpty =
    mainTab === 'Databases' ? !selectedInstance : !selectedProxyDetail;

  return (
    <>
      <PageHeader
        title="RDS"
        description="Create, modify, and operate database instances and proxies."
        actions={
          <div className="inline-actions">
            <ActionButton action="create" disabled={loading} onClick={openCreateDialog}>
              {mainTab === 'Databases' ? 'Create database' : 'Create proxy'}
            </ActionButton>
            <ActionButton
              action="refresh"
              disabled={loading}
              onClick={() => void (mainTab === 'Databases' ? loadInstances() : loadProxies())}
            >
              Refresh
            </ActionButton>
          </div>
        }
      />

      <Notice warning>
        Postgres runs in a local Docker sidecar when created from the console. Proxies require subnet IDs and an IAM
        role ARN — see <code>examples/terraform/rds/proxy-min</code>.
      </Notice>

      {error && (
        <Notice warning dismissible>
          {error}
        </Notice>
      )}

      <Tabs
        tabs={['Databases', 'Proxies']}
        active={mainTab}
        onChange={(t) => {
          setMainTab(t as MainTab);
          setFilter('');
          if (t === 'Databases') setSelectedId('');
          else setSelectedProxy('');
        }}
      />

      <div className="split-view">
        <Panel title={mainTab} actions={<span className="count">{filteredRows.length}</span>}>
          <SearchInput value={filter} onChange={setFilter} placeholder={`Filter ${mainTab.toLowerCase()}…`} />
          {filteredRows.length ? (
            <div className="table-scroll mt-2.5">
              <DataTable>
                <DataTableHead>
                  <tr>
                    <th>Identifier</th>
                    <th>Status</th>
                    <th>{mainTab === 'Databases' ? 'Engine' : 'Target'}</th>
                  </tr>
                </DataTableHead>
                <DataTableBody>
                  {mainTab === 'Databases'
                    ? filteredRows.map((inst) => {
                        const i = inst as DbInstanceSummary;
                        return (
                          <ClickableRow
                            key={i.id}
                            selected={i.id === selectedId}
                            onSelect={() => setSelectedId(i.id)}
                          >
                            <td>
                              <code>{i.id}</code>
                            </td>
                            <td>
                              <StatusBadge tone={statusTone(i.status)}>{i.status ?? '—'}</StatusBadge>
                            </td>
                            <td>{i.engine ?? '—'}</td>
                          </ClickableRow>
                        );
                      })
                    : filteredRows.map((p) => {
                        const proxy = p as DbProxySummary;
                        const target =
                          proxy.name === selectedProxy && proxyTargets[0]?.dbInstanceIdentifier
                            ? proxyTargets[0].dbInstanceIdentifier
                            : '—';
                        return (
                          <ClickableRow
                            key={proxy.name}
                            selected={proxy.name === selectedProxy}
                            onSelect={() => setSelectedProxy(proxy.name)}
                          >
                            <td>
                              <code>{proxy.name}</code>
                            </td>
                            <td>
                              <StatusBadge tone={statusTone(proxy.status)}>{proxy.status ?? '—'}</StatusBadge>
                            </td>
                            <td>{target}</td>
                          </ClickableRow>
                        );
                      })}
                </DataTableBody>
              </DataTable>
            </div>
          ) : (
            <EmptyState
              resource={mainTab.toLowerCase()}
              action={`Use ${mainTab === 'Databases' ? 'Create database' : 'Create proxy'} to add one.`}
            />
          )}
        </Panel>

        <Panel
          title="Details"
          actions={
            !selectionEmpty && (
              <div className="inline-actions">
                {mainTab === 'Databases' && selectedInstance && (
                  <>
                    <ActionButton
                      action="edit"
                      disabled={loading}
                      onClick={() => {
                        setFormClass(selectedInstance.instanceClass ?? 'db.t3.micro');
                        setFormStorage(String(selectedInstance.allocatedStorage ?? 20));
                        setFormErr('');
                        setDlg('modify');
                      }}
                    >
                      Modify
                    </ActionButton>
                    <ActionButton
                      action="start"
                      disabled
                      title="StartDBInstance is not supported in the local runtime"
                    >
                      Start
                    </ActionButton>
                    <ActionButton
                      action="stop"
                      disabled
                      title="StopDBInstance is not supported in the local runtime"
                    >
                      Stop
                    </ActionButton>
                    <ActionButton
                      action="reboot"
                      disabled
                      title="RebootDBInstance is not supported in the local runtime"
                    >
                      Reboot
                    </ActionButton>
                  </>
                )}
                <ActionButton
                  action="delete"
                  iconOnly
                  title="Delete"
                  aria-label="Delete"
                  disabled={loading}
                  onClick={() => setDeleteOpen(true)}
                />
              </div>
            )
          }
        >
          {mainTab === 'Databases' && selectedInstance ? (
            <div className="detail-grid">
              <DetailField label="Engine">
                <code>{selectedInstance.engine ?? '—'}</code>
              </DetailField>
              <DetailField label="Class">
                <code>{selectedInstance.instanceClass ?? '—'}</code>
              </DetailField>
              <DetailField label="Storage">
                <code>{selectedInstance.allocatedStorage ?? 20} GiB</code>
              </DetailField>
              <DetailField label="Subnet group">
                <code>{selectedInstance.subnetGroupName ?? '—'}</code>
              </DetailField>
              <DetailField label="Endpoint (sidecar)">
                <div className="copy-value">
                  <code>{formatEndpoint(selectedInstance)}</code>
                  {formatEndpoint(selectedInstance) !== '—' && (
                    <CopyButton value={formatEndpoint(selectedInstance)} />
                  )}
                </div>
              </DetailField>
              <DetailField label="Master user">
                <code>{selectedInstance.masterUsername ?? '—'}</code>
              </DetailField>
            </div>
          ) : mainTab === 'Proxies' && selectedProxyDetail ? (
            <div className="detail-grid">
              <DetailField label="Registered target">
                <code>{proxyTargets[0]?.dbInstanceIdentifier ?? '—'}</code>
              </DetailField>
              <DetailField label="Connection pool">
                <CodeBlock
                  value={
                    proxyTargetGroup?.connectionPool ?? {
                      maxConnectionsPercent: 100,
                      maxIdleConnectionsPercent: 50,
                      connectionBorrowTimeout: 120,
                    }
                  }
                />
              </DetailField>
              <DetailField label="Proxy endpoint">
                <code>{selectedProxyDetail.endpoint ?? '—'}</code>
              </DetailField>
              <DetailField label="Role ARN">
                <code className="cell-value">{selectedProxyDetail.roleArn ?? '—'}</code>
              </DetailField>
            </div>
          ) : (
            <EmptyState resource="selection" action="Select a row to inspect it." />
          )}
        </Panel>
      </div>

      <FormDialog
        open={!!dlg}
        onOpenChange={(open) => {
          if (!open) {
            setDlg('');
            setFormErr('');
          }
        }}
        title={dialogTitle}
        submitLabel={dialogSubmit}
        busy={loading}
        onSubmit={() => handleDialogSubmit()}
      >
        {dlg === 'create' && (
          <FormSection title="Engine options">
            <Field label="Engine">
              <ConsoleSelect
                value={formEngine}
                onChange={(e) => {
                  setFormEngine(e.target.value);
                  setFormUser(e.target.value === 'postgres' ? 'postgres' : 'admin');
                }}
              >
                <option value="postgres">postgres</option>
                <option value="mysql" disabled>
                  mysql (runtime: postgres only)
                </option>
                <option value="mariadb" disabled>
                  mariadb (runtime: postgres only)
                </option>
              </ConsoleSelect>
            </Field>
          </FormSection>
        )}

        {(dlg === 'create' || dlg === 'proxy') && (
          <FormSection title={dlg === 'proxy' ? 'Proxy settings' : 'Settings'}>
            <Field fullWidth label={dlg === 'proxy' ? 'Proxy identifier' : 'DB instance identifier'}>
              <Input
                value={formName}
                onChange={(e) => setFormName(e.target.value)}
                placeholder="my-database"
                className="font-mono"
              />
            </Field>
            {dlg === 'create' && (
              <>
                <Field label="Master username">
                  <Input value={formUser} onChange={(e) => setFormUser(e.target.value)} />
                </Field>
                <Field label="Master password">
                  <Input
                    type="password"
                    value={formPassword}
                    onChange={(e) => setFormPassword(e.target.value)}
                  />
                </Field>
              </>
            )}
          </FormSection>
        )}

        {(dlg === 'create' || dlg === 'modify') && (
          <FormSection title="Instance configuration and storage">
            <Field label="Instance class">
              <ConsoleSelect value={formClass} onChange={(e) => setFormClass(e.target.value)}>
                {INSTANCE_CLASSES.map((c) => (
                  <option key={c} value={c}>
                    {c}
                  </option>
                ))}
              </ConsoleSelect>
            </Field>
            <Field label="Allocated storage (GiB)">
              <Input type="number" value={formStorage} onChange={(e) => setFormStorage(e.target.value)} />
            </Field>
          </FormSection>
        )}

        {dlg === 'create' && (
          <FormSection title="Connectivity">
            <Field label="Subnet group">
              <ConsoleSelect value={formSubnetGroup} onChange={(e) => setFormSubnetGroup(e.target.value)}>
                <option value="">None</option>
                {subnetGroups.map((g) => (
                  <option key={g} value={g}>
                    {g}
                  </option>
                ))}
              </ConsoleSelect>
            </Field>
          </FormSection>
        )}

        {dlg === 'proxy' && (
          <FormSection title="Connectivity">
            <Field label="Target database">
              <ConsoleSelect value={formTarget} onChange={(e) => setFormTarget(e.target.value)}>
                <option value="">Select instance</option>
                {instances.map((i) => (
                  <option key={i.id} value={i.id}>
                    {i.id}
                  </option>
                ))}
              </ConsoleSelect>
            </Field>
            <Field fullWidth label="Role ARN">
              <Input
                value={formRoleArn}
                onChange={(e) => setFormRoleArn(e.target.value)}
                className="font-mono text-xs"
              />
            </Field>
            <Field fullWidth label="VPC subnet IDs (comma-separated)">
              <Input
                value={formSubnetIds}
                onChange={(e) => setFormSubnetIds(e.target.value)}
                className="font-mono text-xs"
              />
            </Field>
            <Field fullWidth label="Secrets Manager ARN (optional)">
              <Input
                value={formSecretArn}
                onChange={(e) => setFormSecretArn(e.target.value)}
                className="font-mono text-xs"
              />
            </Field>
          </FormSection>
        )}

        {formErr ? <div className="inline-error">{formErr}</div> : null}
      </FormDialog>

      <ConfirmDialog
        open={deleteOpen}
        onOpenChange={setDeleteOpen}
        title={`Delete ${mainTab === 'Databases' ? selectedInstance?.id : selectedProxyDetail?.name ?? ''}?`}
        consequence="The database or proxy and its local data are removed and cannot be recovered."
        confirmLabel="Delete"
        tone="bad"
        busy={loading}
        onConfirm={() => void handleDelete()}
      />
    </>
  );
}
