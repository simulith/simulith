import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { toast } from 'sonner';
import { Input } from '@/components/ui/input';
import {
  ActionButton,
  ClickableRow,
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
  SearchInput,
  StatusBadge,
} from '@/components/console-ui';
import {
  deleteParameter,
  deleteParameters,
  describeParametersWithValues,
  listParametersByPath,
  putParameter,
  type DescribeNameFilterOption,
  type SSMParameter,
  type SSMParameterType,
} from '../services/ssm';

const DEFAULT_PATH = '/app/demo';

function parameterUnderPath(name: string, prefix: string): boolean {
  const p = prefix.trim() || '/';
  if (name === p) return true;
  const base = p.endsWith('/') ? p : `${p}/`;
  return name.startsWith(base);
}

function isSecureString(type?: string): boolean {
  return type === 'SecureString';
}

function normalizeParameterType(type?: string): SSMParameterType {
  if (type === 'SecureString') return 'SecureString';
  if (type === 'StringList') return 'StringList';
  return 'String';
}

function parameterTypeLabel(type?: string): string {
  if (isSecureString(type)) return 'SecureString (mock)';
  if (type === 'StringList') return 'StringList';
  return type ?? 'String';
}

export default function SSMPage() {
  const [path, setPath] = useState(DEFAULT_PATH);
  const [params, setParams] = useState<SSMParameter[]>([]);
  const [filter, setFilter] = useState('');
  const [selectedName, setSelectedName] = useState('');
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const [formName, setFormName] = useState('');
  const [formValue, setFormValue] = useState('');
  const [formType, setFormType] = useState<SSMParameterType>('String');
  const [paramDialogOpen, setParamDialogOpen] = useState(false);
  const [editingParam, setEditingParam] = useState<SSMParameter | null>(null);
  const [deleteDialog, setDeleteDialog] = useState(false);
  const [deleteTarget, setDeleteTarget] = useState<string | null>(null);
  const [selectedNames, setSelectedNames] = useState<Set<string>>(() => new Set());
  const [batchDeleteOpen, setBatchDeleteOpen] = useState(false);
  const [describeOption, setDescribeOption] = useState<DescribeNameFilterOption>('BeginsWith');
  const [describeValue, setDescribeValue] = useState('');
  const [loadedViaDescribe, setLoadedViaDescribe] = useState(false);
  const describeOptionRef = useRef<HTMLSelectElement>(null);
  const describeValueRef = useRef<HTMLInputElement>(null);
  const listOpRef = useRef(0);

  const filtered = useMemo(() => {
    const q = filter.trim().toLowerCase();
    if (!q) return params;
    return params.filter((p) => p.name.toLowerCase().includes(q));
  }, [params, filter]);

  const selected = params.find((p) => p.name === selectedName) ?? null;

  const applyParamList = useCallback((list: SSMParameter[]) => {
    setParams(list);
    setSelectedName((current) => {
      if (list.length === 0) return '';
      if (list.some((p) => p.name === current)) return current;
      return list[0]!.name;
    });
  }, []);

  const loadParams = useCallback(async (prefix: string) => {
    const op = ++listOpRef.current;
    setError(null);
    setLoading(true);
    setLoadedViaDescribe(false);
    try {
      const list = await listParametersByPath(prefix, true);
      if (op !== listOpRef.current) return;
      applyParamList(list);
    } catch (err) {
      if (op !== listOpRef.current) return;
      setError(err instanceof Error ? err.message : 'Failed to list parameters');
      setParams([]);
      setSelectedName('');
    } finally {
      if (op === listOpRef.current) setLoading(false);
    }
  }, [applyParamList]);

  const loadDescribe = useCallback(
    async (optionOverride?: DescribeNameFilterOption, valueOverride?: string) => {
      const op = ++listOpRef.current;
      const option =
        optionOverride ??
        ((describeOptionRef.current?.value as DescribeNameFilterOption | undefined) ?? describeOption);
      const value = valueOverride ?? describeValueRef.current?.value ?? describeValue;
      setError(null);
      setLoading(true);
      try {
        const list = await describeParametersWithValues(option, value);
        if (op !== listOpRef.current) return;
        setLoadedViaDescribe(true);
        applyParamList(list);
      } catch (err) {
        if (op !== listOpRef.current) return;
        setError(err instanceof Error ? err.message : 'DescribeParameters failed');
        setParams([]);
        setSelectedName('');
      } finally {
        if (op === listOpRef.current) setLoading(false);
      }
    },
    [applyParamList, describeOption, describeValue],
  );

  useEffect(() => {
    void loadParams(path);
    // eslint-disable-next-line react-hooks/exhaustive-deps -- reload list only when path prefix changes
  }, [path]);

  useEffect(() => {
    setSelectedNames(new Set());
  }, [path]);

  async function handlePut(name: string, value: string, type: SSMParameterType): Promise<boolean> {
    const trimmedName = name.trim();
    if (!trimmedName.startsWith('/')) {
      setError('Parameter name must start with /');
      return false;
    }
    setLoading(true);
    setError(null);
    try {
      await putParameter(trimmedName, value, type);
      toast.success(editingParam ? 'Parameter updated' : `Parameter ${trimmedName} saved (${type})`);
      setFormName('');
      setFormValue('');
      setFormType('String');
      setEditingParam(null);
      setSelectedName(trimmedName);
      if (!loadedViaDescribe && parameterUnderPath(trimmedName, path)) {
        await loadParams(path);
      }
      return true;
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to put parameter');
      return false;
    } finally {
      setLoading(false);
    }
  }

  async function handleDelete() {
    const name = deleteTarget ?? selected?.name;
    if (!name) return;
    setLoading(true);
    setError(null);
    try {
      await deleteParameter(name);
      toast.success('Parameter deleted');
      if (selectedName === name) setSelectedName('');
      await loadParams(path);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to delete parameter');
    } finally {
      setLoading(false);
      setDeleteDialog(false);
      setDeleteTarget(null);
    }
  }

  function toggleNameSelected(name: string, checked: boolean) {
    setSelectedNames((prev) => {
      const next = new Set(prev);
      if (checked) next.add(name);
      else next.delete(name);
      return next;
    });
  }

  const allFilteredSelected =
    filtered.length > 0 && filtered.every((p) => selectedNames.has(p.name));

  async function handleDeleteSelected() {
    if (selectedNames.size === 0) return;
    setLoading(true);
    setError(null);
    try {
      const names = [...selectedNames];
      const deleted = await deleteParameters(names);
      toast.success(`Deleted ${deleted} parameter${deleted === 1 ? '' : 's'}`);
      setSelectedNames(new Set());
      await loadParams(path);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to delete parameters');
    } finally {
      setLoading(false);
      setBatchDeleteOpen(false);
    }
  }

  function openPutDialog(param?: SSMParameter) {
    if (param) {
      setEditingParam(param);
      setFormName(param.name);
      setFormValue(param.value);
      setFormType(normalizeParameterType(param.type));
    } else {
      setEditingParam(null);
      setFormName('');
      setFormValue('');
      setFormType('String');
    }
    setParamDialogOpen(true);
  }

  function closePutDialog() {
    setParamDialogOpen(false);
    setEditingParam(null);
    setFormName('');
    setFormValue('');
    setFormType('String');
  }

  return (
    <>
      <PageHeader
        title="SSM"
        description="Manage local Parameter Store values."
        actions={
          <div className="flex flex-wrap items-center gap-2">
            <ActionButton action="create" disabled={loading} onClick={() => openPutDialog()}>
              Put parameter
            </ActionButton>
            <ActionButton action="refresh" disabled={loading} onClick={() => void loadParams(path)}>
              Refresh
            </ActionButton>
          </div>
        }
      />

      <Notice warning>
        SecureString is labeled for compatibility but stored locally without encryption (not AWS KMS).
        StringList values are comma-separated (same as AWS CLI/SDK). Use **Describe filter** for Name
        Equals/BeginsWith (DescribeParameters), or **Load path** for GetParametersByPath.
      </Notice>

      {error && (
        <Notice warning dismissible>
          {error}
        </Notice>
      )}

      <Panel
        title="Parameters"
        actions={
          <div className="inline-actions">
            <span className="count">{filtered.length}</span>
            {filtered.length > 0 ? (
              <>
                <label className="flex items-center gap-2 text-xs text-muted-foreground">
                  <input
                    type="checkbox"
                    aria-label="Select all filtered parameters"
                    checked={allFilteredSelected}
                    onChange={(e) => {
                      if (e.target.checked) {
                        setSelectedNames(new Set(filtered.map((p) => p.name)));
                      } else {
                        setSelectedNames(new Set());
                      }
                    }}
                  />
                  Select all
                </label>
                {selectedNames.size > 0 && (
                  <ActionButton
                    action="delete"
                    disabled={loading}
                    onClick={() => setBatchDeleteOpen(true)}
                  >
                    Delete selected ({selectedNames.size})
                  </ActionButton>
                )}
              </>
            ) : null}
          </div>
        }
      >
        <Field label="Path prefix">
          <div className="form-row flex-wrap">
            <Input
              value={path}
              onChange={(e) => setPath(e.target.value)}
              placeholder="/app/demo"
              className="font-mono max-w-md"
            />
            <ActionButton action="load" disabled={loading} onClick={() => void loadParams(path)}>
              Load path
            </ActionButton>
          </div>
        </Field>
        <Field label="Describe filter (Name)">
          <div className="form-row flex-wrap items-end">
            <ConsoleSelect
              ref={describeOptionRef}
              value={describeOption}
              aria-label="Name filter option"
              onChange={(e) => setDescribeOption(e.target.value as DescribeNameFilterOption)}
            >
              <option value="BeginsWith">Begins with</option>
              <option value="Equals">Equals</option>
            </ConsoleSelect>
            <Input
              ref={describeValueRef}
              value={describeValue}
              onChange={(e) => setDescribeValue(e.target.value)}
              placeholder="/app/demo/"
              className="font-mono max-w-md"
              aria-label="Name filter value"
            />
            <ActionButton action="run" disabled={loading} onClick={() => void loadDescribe()}>
              Run describe
            </ActionButton>
          </div>
        </Field>
        {loadedViaDescribe ? (
          <p className="text-xs text-muted-foreground mb-2">Loaded via DescribeParameters (server filter).</p>
        ) : null}
        <SearchInput value={filter} onChange={setFilter} placeholder="Filter parameters…" />
        {filtered.length ? (
          <>
            <DataTable>
              <DataTableHead>
                <tr>
                  <th aria-label="Select" />
                  <th>Name</th>
                  <th>Type</th>
                  <th>Value</th>
                  <th />
                </tr>
              </DataTableHead>
              <DataTableBody>
                {filtered.map((p) => {
                  const typeLabel = parameterTypeLabel(p.type);
                  return (
                    <ClickableRow
                      key={p.name}
                      selected={p.name === selectedName}
                      onSelect={() => setSelectedName(p.name)}
                    >
                      <td onClick={(e) => e.stopPropagation()}>
                        <input
                          type="checkbox"
                          aria-label={`Select ${p.name}`}
                          checked={selectedNames.has(p.name)}
                          onChange={(e) => toggleNameSelected(p.name, e.target.checked)}
                        />
                      </td>
                      <td>
                        <code className="cell-value">{p.name}</code>
                      </td>
                      <td>
                        <StatusBadge tone={isSecureString(p.type) ? 'warn' : 'neutral'}>
                          {typeLabel}
                        </StatusBadge>
                      </td>
                      <td>
                        <code className="cell-value">{p.value}</code>
                      </td>
                      <td style={{ whiteSpace: 'nowrap' }} onClick={(e) => e.stopPropagation()}>
                        <div className="form-row">
                          <ActionButton
                            action="edit"
                            iconOnly
                            disabled={loading}
                            title="Edit parameter"
                            aria-label="Edit parameter"
                            onClick={() => {
                              setSelectedName(p.name);
                              openPutDialog(p);
                            }}
                          />
                          <ActionButton
                            action="delete"
                            iconOnly
                            disabled={loading}
                            title="Delete parameter"
                            aria-label="Delete parameter"
                            onClick={() => {
                              setSelectedName(p.name);
                              setDeleteTarget(p.name);
                              setDeleteDialog(true);
                            }}
                          />
                        </div>
                      </td>
                    </ClickableRow>
                  );
                })}
              </DataTableBody>
            </DataTable>
            <div className="pagination">
              <ActionButton action="previous" disabled>
                Previous
              </ActionButton>
              <span>Page 1</span>
              <ActionButton action="next" disabled>
                Next
              </ActionButton>
            </div>
          </>
        ) : (
          <EmptyState resource="parameters" action="Change the prefix or put a parameter." />
        )}
      </Panel>

      {selected && (
        <div className="panel-stack" style={{ marginTop: 16 }}>
          <Panel
            title={selected.name}
            actions={
              <div className="inline-actions">
                <ActionButton
                  action="edit"
                  disabled={loading}
                  onClick={() => openPutDialog(selected)}
                >
                  Edit
                </ActionButton>
                <ActionButton
                  action="delete"
                  iconOnly
                  title="Delete parameter"
                  aria-label="Delete parameter"
                  disabled={loading}
                  onClick={() => {
                    setDeleteTarget(selected.name);
                    setDeleteDialog(true);
                  }}
                />
              </div>
            }
          >
            <div className="detail-grid">
              <CopyField label="Name" value={selected.name} />
              <DetailField label="Type">{parameterTypeLabel(selected.type)}</DetailField>
              <DetailField label="Value">
                <pre className="overflow-x-auto rounded-md bg-muted/30 p-3 text-xs whitespace-pre-wrap break-all font-mono">
                  {selected.value}
                </pre>
              </DetailField>
            </div>
          </Panel>
        </div>
      )}

      <FormDialog
        open={paramDialogOpen}
        onOpenChange={(open) => {
          if (!open) closePutDialog();
          else setParamDialogOpen(true);
        }}
        title={editingParam ? 'Edit parameter' : 'Put parameter'}
        submitLabel={editingParam ? 'Save changes' : 'Put parameter'}
        busy={loading}
        onSubmit={async () => {
          const name = editingParam ? editingParam.name : formName;
          const type = formType;
          if (!formValue.trim()) {
            setError('Value is required');
            return false;
          }
          const ok = await handlePut(name, formValue, type);
          if (ok) closePutDialog();
          return ok;
        }}
      >
        <FormSection title="Parameter">
          <Field fullWidth label="Name">
            <Input
              value={formName}
              readOnly={Boolean(editingParam)}
              onChange={(e) => setFormName(e.target.value)}
              placeholder="/SIMULITH/DEV/NAME"
              className="font-mono"
            />
          </Field>
          <Field fullWidth label="Value">
            <Input
              value={formValue}
              onChange={(e) => setFormValue(e.target.value)}
              placeholder={formType === 'StringList' ? 'a,b,c' : undefined}
              className="font-mono"
            />
          </Field>
          <Field label="Type">
            <ConsoleSelect
              value={formType}
              aria-label="Parameter type"
              onChange={(e) => setFormType(e.target.value as SSMParameterType)}
            >
              <option value="String">String</option>
              <option value="StringList">StringList</option>
              <option value="SecureString">SecureString</option>
            </ConsoleSelect>
          </Field>
        </FormSection>
        {formType === 'StringList' && (
          <Notice dismissible={false}>Comma-separated list (stored as a single value, per AWS Parameter Store).</Notice>
        )}
        {formType === 'SecureString' && (
          <Notice warning dismissible={false}>
            SecureString is stored locally without KMS encryption.
          </Notice>
        )}
      </FormDialog>

      <ConfirmDialog
        open={deleteDialog}
        title="Delete parameter?"
        consequence="The selected local parameter will be removed."
        confirmLabel="Delete"
        tone="bad"
        busy={loading}
        onConfirm={() => void handleDelete()}
        onOpenChange={(open) => {
          setDeleteDialog(open);
          if (!open) setDeleteTarget(null);
        }}
      />

      <ConfirmDialog
        open={batchDeleteOpen}
        onOpenChange={setBatchDeleteOpen}
        title="Delete selected parameters?"
        consequence={`Remove ${selectedNames.size} parameter(s) via DeleteParameters?`}
        confirmLabel="Delete parameters"
        tone="bad"
        busy={loading}
        onConfirm={() => void handleDeleteSelected()}
      />
    </>
  );
}
