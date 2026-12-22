import { useCallback, useEffect, useMemo, useState } from 'react';
import { toast } from 'sonner';
import { Input } from '@/components/ui/input';
import { Textarea } from '@/components/ui/textarea';
import {
  ActionButton,
  ClickableRow,
  CodeBlock,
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
} from '@/components/console-ui';
import { listAliases } from '../services/kms';
import { listFunctions } from '../services/lambda';
import {
  addDaysFromNow,
  getDeletionDate,
  getRotationMeta,
  setDeletionDate,
  setRotationMeta,
  type SecretRotationMeta,
} from '../services/secrets-manager-local';
import {
  createSecret,
  deleteSecret,
  describeSecret,
  getSecretValue,
  listSecrets,
  putSecretValue,
  type SecretDetail,
  type SecretSummary,
  type SecretValue,
} from '../services/secretsmanager';

type DialogMode = '' | 'create' | 'edit' | 'delete' | 'rotation';

const DEFAULT_JSON = '{\n  "username": "admin",\n  "password": ""\n}';

function isJsonObject(v: string): boolean {
  try {
    const parsed = JSON.parse(v);
    return typeof parsed === 'object' && parsed !== null && !Array.isArray(parsed);
  } catch {
    return false;
  }
}

function formatCreated(d?: Date): string {
  if (!d) return '—';
  return d.toISOString().slice(0, 19).replace('T', ' ');
}

export default function SecretsManagerPage() {
  const [secrets, setSecrets] = useState<SecretSummary[]>([]);
  const [filter, setFilter] = useState('');
  const [selectedName, setSelectedName] = useState('');
  const [detail, setDetail] = useState<SecretDetail | null>(null);
  const [revealed, setRevealed] = useState<SecretValue | null>(null);
  const [showValue, setShowValue] = useState(false);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [formErr, setFormErr] = useState('');
  const [dlg, setDlg] = useState<DialogMode>('');
  const [localTick, setLocalTick] = useState(0);

  const [kmsKeys, setKmsKeys] = useState<string[]>([]);
  const [lambdaNames, setLambdaNames] = useState<string[]>([]);

  const [formType, setFormType] = useState('Key/value (JSON)');
  const [formName, setFormName] = useState('');
  const [formValue, setFormValue] = useState(DEFAULT_JSON);
  const [formDescription, setFormDescription] = useState('');
  const [formKms, setFormKms] = useState('');
  const [formDeleteDays, setFormDeleteDays] = useState('30');
  const [formRotationEnabled, setFormRotationEnabled] = useState('Disabled');
  const [formRotationDays, setFormRotationDays] = useState('30');
  const [formRotationLambda, setFormRotationLambda] = useState('');

  const bumpLocal = () => setLocalTick((n) => n + 1);

  const filtered = useMemo(() => {
    const q = filter.trim().toLowerCase();
    if (!q) return secrets;
    return secrets.filter((s) => s.name.toLowerCase().includes(q));
  }, [secrets, filter]);

  const selected = secrets.find((s) => s.name === selectedName) ?? null;
  const deletionDate = selectedName ? getDeletionDate(selectedName) : null;
  const rotation = selectedName ? getRotationMeta(selectedName) : null;

  const loadSecrets = useCallback(async () => {
    setError(null);
    setLoading(true);
    try {
      const list = await listSecrets();
      setSecrets(list);
      if (list.length > 0 && !list.some((s) => s.name === selectedName)) {
        setSelectedName(list[0]!.name);
      }
      if (list.length === 0) {
        setSelectedName('');
        setDetail(null);
        setRevealed(null);
      }
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to list secrets');
      setSecrets([]);
    } finally {
      setLoading(false);
    }
  }, [selectedName]);

  useEffect(() => {
    void loadSecrets();
  }, [loadSecrets]);

  useEffect(() => {
    void (async () => {
      try {
        const [aliases, fns] = await Promise.all([listAliases(), listFunctions()]);
        setKmsKeys(aliases.map((a) => a.aliasName));
        setLambdaNames(fns.map((f) => f.name));
      } catch {
        setKmsKeys([]);
        setLambdaNames([]);
      }
    })();
  }, []);

  useEffect(() => {
    setRevealed(null);
    setShowValue(false);
    setDetail(null);
    if (!selectedName) return;
    void (async () => {
      try {
        const d = await describeSecret(selectedName);
        setDetail(d);
      } catch {
        setDetail(null);
      }
    })();
  }, [selectedName, localTick]);

  function resetCreateForm() {
    setFormType('Key/value (JSON)');
    setFormName('');
    setFormValue(DEFAULT_JSON);
    setFormDescription('');
    setFormKms('');
    setFormErr('');
  }

  function openCreate() {
    resetCreateForm();
    setDlg('create');
  }

  async function handleReveal() {
    if (!selectedName || deletionDate) return;
    setLoading(true);
    setError(null);
    try {
      const value = await getSecretValue(selectedName);
      setRevealed(value);
      setShowValue(true);
      toast.success('Secret value loaded');
    } catch (err) {
      setRevealed(null);
      setError(err instanceof Error ? err.message : 'Failed to get secret value');
    } finally {
      setLoading(false);
    }
  }

  async function handleRotateNow() {
    if (!selected || !rotation || deletionDate) return;
    setLoading(true);
    setError(null);
    try {
      let payload = revealed?.secretString;
      if (!payload) {
        const v = await getSecretValue(selected.name);
        payload = v.secretString;
        setRevealed(v);
      }
      await putSecretValue(selected.name, payload);
      setRotationMeta(selected.name, {
        ...rotation,
        next: addDaysFromNow(rotation.days),
      });
      bumpLocal();
      const d = await describeSecret(selected.name);
      setDetail(d);
      toast.success('Secret rotated; new version is AWSCURRENT');
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to rotate secret');
    } finally {
      setLoading(false);
    }
  }

  async function handleDeleteNowImmediate() {
    if (!selectedName) return;
    setLoading(true);
    setError(null);
    try {
      await deleteSecret(selectedName);
      setDeletionDate(selectedName, null);
      setRotationMeta(selectedName, null);
      bumpLocal();
      toast.success('Secret deleted immediately');
      setRevealed(null);
      setSelectedName('');
      await loadSecrets();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to delete secret');
    } finally {
      setLoading(false);
    }
  }

  async function handleDialogSubmit(): Promise<boolean> {
    setFormErr('');
    if (dlg === 'create') {
      const name = formName.trim();
      if (!/^[\w/+=.@-]{1,512}$/.test(name)) {
        setFormErr('Name may contain letters, numbers, and /_+=.@-');
        return false;
      }
      if (secrets.some((s) => s.name === name)) {
        setFormErr(`A secret named ${name} already exists.`);
        return false;
      }
      if (!formValue.trim()) {
        setFormErr('Secret value is required.');
        return false;
      }
      if (formType === 'Key/value (JSON)' && !isJsonObject(formValue)) {
        setFormErr('Key/value secrets must be a JSON object.');
        return false;
      }
      setLoading(true);
      setError(null);
      try {
        await createSecret(name, formValue, formDescription, formKms || undefined);
        toast.success(`Secret ${name} stored`);
        setSelectedName(name);
        await loadSecrets();
        return true;
      } catch (err) {
        setFormErr(err instanceof Error ? err.message : 'Failed to create secret');
        return false;
      } finally {
        setLoading(false);
      }
    }

    if (dlg === 'edit' && selected) {
      if (!formValue.trim()) {
        setFormErr('Secret value is required.');
        return false;
      }
      setLoading(true);
      setError(null);
      try {
        await putSecretValue(selected.name, formValue);
        if (formDescription !== (selected.description ?? '')) {
          toast.info('Description changes require runtime support; value saved as a new version.');
        } else {
          toast.success('Secret value saved as a new version');
        }
        setShowValue(false);
        setRevealed(null);
        bumpLocal();
        await loadSecrets();
        const d = await describeSecret(selected.name);
        setDetail(d);
        return true;
      } catch (err) {
        setFormErr(err instanceof Error ? err.message : 'Failed to update secret');
        return false;
      } finally {
        setLoading(false);
      }
    }

    if (dlg === 'delete' && selected) {
      const d = Number(formDeleteDays);
      if (d < 7 || d > 30) {
        setFormErr('Waiting period must be 7–30 days.');
        return false;
      }
      setDeletionDate(selected.name, addDaysFromNow(d));
      bumpLocal();
      setShowValue(false);
      toast.success(`Deletion scheduled for ${addDaysFromNow(d)}`);
      return true;
    }

    if (dlg === 'rotation' && selected) {
      if (formRotationEnabled === 'Enabled') {
        const days = Number(formRotationDays);
        if (!(days >= 1 && days <= 365)) {
          setFormErr('Rotation interval must be 1–365 days.');
          return false;
        }
        const meta: SecretRotationMeta = {
          days,
          lambda: formRotationLambda,
          next: addDaysFromNow(days),
        };
        setRotationMeta(selected.name, meta);
      } else {
        setRotationMeta(selected.name, null);
      }
      bumpLocal();
      toast.success('Rotation configuration saved');
      return true;
    }

    return false;
  }

  const dialogTitle =
    dlg === 'create'
      ? 'Store a new secret'
      : dlg === 'edit'
        ? 'Edit secret value'
        : dlg === 'delete'
          ? `Schedule deletion of ${selected?.name ?? ''}`
          : dlg === 'rotation'
            ? 'Edit rotation'
            : '';

  const dialogSubmit =
    dlg === 'delete'
      ? 'Schedule deletion'
      : dlg === 'create'
        ? 'Store'
        : dlg === 'rotation' || dlg === 'edit'
          ? 'Save'
          : 'Save';

  return (
    <>
      <PageHeader
        title="Secrets Manager"
        description="Store, retrieve, version, rotate, and delete secrets."
        actions={
          <div className="flex flex-wrap items-center gap-2">
            <ActionButton action="create" disabled={loading} onClick={openCreate}>
              Store a new secret
            </ActionButton>
            <ActionButton action="refresh" disabled={loading} onClick={() => void loadSecrets()}>
              Refresh
            </ActionButton>
          </div>
        }
      />

      <Notice warning>
        Local mock storage: values are kept in plain text in this session, not encrypted with AWS KMS.
        Never use production secrets.
      </Notice>

      {error && (
        <Notice warning dismissible>
          {error}
        </Notice>
      )}

      <Panel
        title="Secrets"
        actions={<span className="count">{filtered.length}</span>}
      >
        <SearchInput value={filter} onChange={setFilter} placeholder="Filter secrets…" />
        {filtered.length ? (
          <div className="table-scroll mt-2.5">
            <DataTable>
              <DataTableHead>
                <tr>
                  <th>Secret name</th>
                  <th>Description</th>
                  <th>Status</th>
                  <th>Rotation</th>
                </tr>
              </DataTableHead>
              <DataTableBody>
                {filtered.map((r) => {
                  const del = getDeletionDate(r.name);
                  const rot = getRotationMeta(r.name);
                  return (
                    <ClickableRow
                      key={r.arn}
                      selected={selectedName === r.name}
                      onSelect={() => {
                        setSelectedName(r.name);
                        setShowValue(false);
                      }}
                    >
                      <td>
                        <code>{r.name}</code>
                      </td>
                      <td>{r.description || '—'}</td>
                      <td>
                        {del ? (
                          <StatusBadge tone="bad">Deletion {del}</StatusBadge>
                        ) : (
                          <StatusBadge tone="ok">Active</StatusBadge>
                        )}
                      </td>
                      <td>{rot ? `Every ${rot.days} days` : 'Disabled'}</td>
                    </ClickableRow>
                  );
                })}
              </DataTableBody>
            </DataTable>
          </div>
        ) : (
          <EmptyState resource="secrets" action="Use Store a new secret to add one." />
        )}
      </Panel>

      {selected && (
        <Panel
          title={selected.name}
          actions={
            <div className="inline-actions">
              {deletionDate ? (
                <ActionButton
                  action="restore"
                  disabled={loading}
                  onClick={() => {
                    setDeletionDate(selected.name, null);
                    bumpLocal();
                    toast.success('Deletion cancelled');
                  }}
                >
                  Cancel deletion
                </ActionButton>
              ) : (
                <>
                  <ActionButton
                    action="rotate"
                    disabled={loading || !rotation}
                    title={rotation ? undefined : 'Enable rotation first'}
                    onClick={() => void handleRotateNow()}
                  >
                    Rotate now
                  </ActionButton>
                  <ActionButton
                    action="edit"
                    disabled={loading}
                    onClick={() => {
                      setFormRotationEnabled(rotation ? 'Enabled' : 'Disabled');
                      setFormRotationDays(String(rotation?.days ?? 30));
                      setFormRotationLambda(rotation?.lambda ?? lambdaNames[0] ?? '');
                      setFormErr('');
                      setDlg('rotation');
                    }}
                  >
                    Edit rotation
                  </ActionButton>
                  <ActionButton
                    action="delete"
                    iconOnly
                    title="Delete secret"
                    aria-label="Delete secret"
                    disabled={loading}
                    onClick={() => {
                      setFormDeleteDays('30');
                      setFormErr('');
                      setDlg('delete');
                    }}
                  />
                </>
              )}
            </div>
          }
        >
          {deletionDate && (
            <Notice warning>
              This secret is scheduled for deletion on {deletionDate} and cannot be retrieved until you
              cancel the deletion.
            </Notice>
          )}

          <div className="detail-grid">
            <CopyField label="Secret ARN" value={selected.arn} />
            <DetailField label="Encryption key">
              <code>{detail?.kmsKeyId || 'aws/secretsmanager'}</code>
            </DetailField>
            <DetailField label="Description">
              <p>{selected.description || '—'}</p>
            </DetailField>
          </div>

          <div className="action-panel">
            <h3>Secret value</h3>
            {showValue && revealed && !deletionDate ? (
              <>
                <CodeBlock value={revealed.secretString || '(empty)'} />
                <div className="inline-actions">
                  <CopyButton value={revealed.secretString || ''} label="Copy value" />
                  <ActionButton action="hide" onClick={() => setShowValue(false)}>
                    Hide
                  </ActionButton>
                  <ActionButton
                    action="edit"
                    disabled={loading}
                    onClick={() => {
                      setFormValue(revealed.secretString || '');
                      setFormDescription(selected.description ?? '');
                      setFormErr('');
                      setDlg('edit');
                    }}
                  >
                    Edit
                  </ActionButton>
                </div>
              </>
            ) : (
              <ActionButton
                action="reveal"
                disabled={loading || !!deletionDate}
                onClick={() => void handleReveal()}
              >
                Retrieve secret value
              </ActionButton>
            )}
          </div>

          <Panel title="Versions">
            <div className="table-scroll">
              <DataTable>
                <DataTableHead>
                  <tr>
                    <th>Version ID</th>
                    <th>Staging label</th>
                    <th>Created</th>
                  </tr>
                </DataTableHead>
                <DataTableBody>
                  <tr>
                    <td>
                      <code>{(revealed?.versionId ?? detail?.versionId ?? '—').slice(0, 18)}</code>
                    </td>
                    <td>
                      <StatusBadge tone="ok">AWSCURRENT</StatusBadge>
                    </td>
                    <td>{formatCreated(detail?.lastChangedDate ?? detail?.createdDate)}</td>
                  </tr>
                </DataTableBody>
              </DataTable>
            </div>
          </Panel>

          {rotation && (
            <div className="detail-grid">
              <DetailField label="Rotation schedule">
                <code>Every {rotation.days} days</code>
              </DetailField>
              <DetailField label="Rotation function">
                <code>{rotation.lambda || '—'}</code>
              </DetailField>
              <DetailField label="Next rotation">
                <code>{rotation.next}</code>
              </DetailField>
            </div>
          )}
        </Panel>
      )}

      {selected && deletionDate && (
        <div className="inline-actions">
          <ActionButton action="delete" disabled={loading} onClick={() => void handleDeleteNowImmediate()}>
            Delete now (skip waiting period)
          </ActionButton>
        </div>
      )}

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
          <FormSection title="Secret">
            <Field label="Secret type">
              <ConsoleSelect
                value={formType}
                onChange={(e) => {
                  const next = e.target.value;
                  setFormType(next);
                  if (next === 'Plaintext') setFormValue('');
                }}
              >
                <option value="Key/value (JSON)">Key/value (JSON)</option>
                <option value="Plaintext">Plaintext</option>
              </ConsoleSelect>
            </Field>
            <Field fullWidth label="Secret name">
              <Input
                value={formName}
                onChange={(e) => setFormName(e.target.value)}
                placeholder="prod/app/db"
                className="font-mono"
              />
            </Field>
          </FormSection>
        )}

        {(dlg === 'create' || dlg === 'edit') && (
          <FormSection title="Value">
            <Field fullWidth label="Secret value">
              <Textarea
                rows={5}
                className="font-mono text-sm"
                value={formValue}
                onChange={(e) => setFormValue(e.target.value)}
              />
            </Field>
            {dlg === 'create' && (
              <Field fullWidth label="Description">
                <Input value={formDescription} onChange={(e) => setFormDescription(e.target.value)} />
              </Field>
            )}
          </FormSection>
        )}

        {dlg === 'create' && (
          <FormSection title="Encryption">
            <Field label="Encryption key">
              <ConsoleSelect value={formKms} onChange={(e) => setFormKms(e.target.value)}>
                <option value="">aws/secretsmanager (default)</option>
                {kmsKeys.map((k) => (
                  <option key={k} value={k}>
                    {k}
                  </option>
                ))}
              </ConsoleSelect>
            </Field>
          </FormSection>
        )}

        {dlg === 'delete' && (
          <FormSection title="Deletion">
            <p className="text-sm text-muted-foreground">
              The secret stays recoverable during the waiting period in this console view, then use Delete
              now or cancel. The local runtime removes secrets immediately when you skip the waiting period.
            </p>
            <Field label="Waiting period (7–30 days)">
              <Input
                type="number"
                value={formDeleteDays}
                onChange={(e) => setFormDeleteDays(e.target.value)}
              />
            </Field>
          </FormSection>
        )}

        {dlg === 'rotation' && (
          <FormSection title="Rotation">
            <Field label="Automatic rotation">
              <ConsoleSelect
                value={formRotationEnabled}
                onChange={(e) => setFormRotationEnabled(e.target.value)}
              >
                <option value="Disabled">Disabled</option>
                <option value="Enabled">Enabled</option>
              </ConsoleSelect>
            </Field>
            {formRotationEnabled === 'Enabled' && (
              <>
                <Field label="Rotation interval (days)">
                  <Input
                    type="number"
                    value={formRotationDays}
                    onChange={(e) => setFormRotationDays(e.target.value)}
                  />
                </Field>
                <Field label="Rotation function">
                  <ConsoleSelect
                    value={formRotationLambda}
                    onChange={(e) => setFormRotationLambda(e.target.value)}
                  >
                    <option value="">Select a function</option>
                    {lambdaNames.map((name) => (
                      <option key={name} value={name}>
                        {name}
                      </option>
                    ))}
                  </ConsoleSelect>
                </Field>
              </>
            )}
          </FormSection>
        )}

        {formErr ? <div className="inline-error">{formErr}</div> : null}
      </FormDialog>
    </>
  );
}
