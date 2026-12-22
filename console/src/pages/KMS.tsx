import { useCallback, useEffect, useMemo, useState } from 'react';
import { toast } from 'sonner';
import { Input } from '@/components/ui/input';
import { Textarea } from '@/components/ui/textarea';
import {
  ActionButton,
  ClickableRow,
  CodeBlock,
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
  createAlias,
  createKey,
  decryptCiphertext,
  deleteAlias,
  describeKey,
  disableKeyRotation,
  enableKeyRotation,
  encryptPlaintext,
  getKeyRotationEnabled,
  listAliases,
  scheduleKeyDeletion,
  type KmsKeyDetail,
} from '../services/kms';

type DialogMode = '' | 'create' | 'delete' | 'alias';

type KeyRow = {
  keyId: string;
  aliases: string[];
};

function statusTone(state?: string): 'ok' | 'warn' | 'bad' | 'neutral' {
  if (state === 'Enabled') return 'ok';
  if (state === 'Disabled') return 'warn';
  if (state === 'PendingDeletion' || state === 'PendingReplicaDeletion') return 'bad';
  return 'neutral';
}

function normalizeAliasInput(raw: string): string {
  const trimmed = raw.trim();
  if (!trimmed) return '';
  return trimmed.startsWith('alias/') ? trimmed : `alias/${trimmed}`;
}

export default function KMSPage() {
  const [aliases, setAliases] = useState<Awaited<ReturnType<typeof listAliases>>>([]);
  const [filter, setFilter] = useState('');
  const [selectedKeyId, setSelectedKeyId] = useState('');
  const [detail, setDetail] = useState<KmsKeyDetail | null>(null);
  const [rotationEnabled, setRotationEnabled] = useState(false);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [formErr, setFormErr] = useState('');
  const [dlg, setDlg] = useState<DialogMode>('');

  const [formDescription, setFormDescription] = useState('');
  const [formAlias, setFormAlias] = useState('');
  const [formUsage, setFormUsage] = useState('ENCRYPT_DECRYPT');
  const [formSpec, setFormSpec] = useState('SYMMETRIC_DEFAULT');
  const [formDeleteDays, setFormDeleteDays] = useState('30');

  const [plaintext, setPlaintext] = useState('hello from Simulith');
  const [ciphertext, setCiphertext] = useState('');
  const [decrypted, setDecrypted] = useState('');

  const keyRows = useMemo(() => {
    const byKey = new Map<string, KeyRow>();
    for (const a of aliases) {
      const row = byKey.get(a.targetKeyId);
      if (row) row.aliases.push(a.aliasName);
      else byKey.set(a.targetKeyId, { keyId: a.targetKeyId, aliases: [a.aliasName] });
    }
    return [...byKey.values()].sort((a, b) => {
      const la = a.aliases[0] ?? a.keyId;
      const lb = b.aliases[0] ?? b.keyId;
      return la.localeCompare(lb);
    });
  }, [aliases]);

  const filteredRows = useMemo(() => {
    const q = filter.trim().toLowerCase();
    if (!q) return keyRows;
    return keyRows.filter(
      (r) =>
        r.keyId.toLowerCase().includes(q) ||
        r.aliases.some((a) => a.toLowerCase().includes(q)),
    );
  }, [keyRows, filter]);

  const selectedRow = keyRows.find((r) => r.keyId === selectedKeyId) ?? null;
  const panelTitle = selectedRow?.aliases[0] ?? selectedKeyId;

  const usable = detail?.keyState === 'Enabled' && detail.keyUsage === 'ENCRYPT_DECRYPT';

  const loadAliases = useCallback(async () => {
    setError(null);
    setLoading(true);
    try {
      const list = await listAliases();
      setAliases(list);
      if (list.length > 0) {
        const ids = new Set(list.map((a) => a.targetKeyId));
        if (!selectedKeyId || !ids.has(selectedKeyId)) {
          setSelectedKeyId(list[0]!.targetKeyId);
        }
      } else {
        setSelectedKeyId('');
        setDetail(null);
      }
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to list aliases');
      setAliases([]);
    } finally {
      setLoading(false);
    }
  }, [selectedKeyId]);

  useEffect(() => {
    void loadAliases();
  }, [loadAliases]);

  useEffect(() => {
    if (!selectedKeyId) {
      setDetail(null);
      setRotationEnabled(false);
      return;
    }
    let cancelled = false;
    (async () => {
      setLoading(true);
      setError(null);
      try {
        const d = await describeKey(selectedKeyId);
        let rotation = false;
        try {
          rotation = await getKeyRotationEnabled(selectedKeyId);
        } catch {
          rotation = false;
        }
        if (!cancelled) {
          setDetail(d);
          setRotationEnabled(rotation);
        }
      } catch (err) {
        if (!cancelled) {
          setDetail(null);
          setError(err instanceof Error ? err.message : 'Failed to describe key');
        }
      } finally {
        if (!cancelled) setLoading(false);
      }
    })();
    return () => {
      cancelled = true;
    };
  }, [selectedKeyId]);

  useEffect(() => {
    setCiphertext('');
    setDecrypted('');
  }, [selectedKeyId]);

  async function handleDialogSubmit(): Promise<boolean> {
    setFormErr('');
    const alias = normalizeAliasInput(formAlias);

    if (dlg === 'create') {
      if (alias && (!/^alias\/[\w/-]+$/.test(alias) || alias.startsWith('alias/aws/'))) {
        setFormErr('Alias: letters, numbers, / _ -; cannot start with aws/.');
        return false;
      }
      if (alias && aliases.some((a) => a.aliasName === alias)) {
        setFormErr(`${alias} already exists.`);
        return false;
      }
      setLoading(true);
      try {
        const key = await createKey(formDescription, {
          keyUsage: formUsage as 'ENCRYPT_DECRYPT' | 'GENERATE_VERIFY_MAC',
          keySpec: formSpec as 'SYMMETRIC_DEFAULT' | 'RSA_2048' | 'ECC_NIST_P256',
        });
        if (alias) await createAlias(alias, key.keyId);
        toast.success('Key created');
        setSelectedKeyId(key.keyId);
        await loadAliases();
        return true;
      } catch (err) {
        setFormErr(err instanceof Error ? err.message : 'Failed to create key');
        return false;
      } finally {
        setLoading(false);
      }
    }

    if (dlg === 'alias' && selectedKeyId) {
      if (!alias) {
        setFormErr('Enter an alias.');
        return false;
      }
      if (!/^alias\/[\w/-]+$/.test(alias) || alias.startsWith('alias/aws/')) {
        setFormErr('Alias: letters, numbers, / _ -; cannot start with aws/.');
        return false;
      }
      if (aliases.some((a) => a.aliasName === alias)) {
        setFormErr(`${alias} already exists.`);
        return false;
      }
      setLoading(true);
      try {
        await createAlias(alias, selectedKeyId);
        toast.success(`${alias} added`);
        await loadAliases();
        return true;
      } catch (err) {
        setFormErr(err instanceof Error ? err.message : 'Failed to create alias');
        return false;
      } finally {
        setLoading(false);
      }
    }

    if (dlg === 'delete' && detail?.keyId) {
      const days = Number(formDeleteDays);
      if (days < 7 || days > 30) {
        setFormErr('Waiting period must be 7–30 days.');
        return false;
      }
      setLoading(true);
      try {
        await scheduleKeyDeletion(detail.keyId, days);
        toast.success(`Key deletion scheduled (${days} day waiting period)`);
        const d = await describeKey(detail.keyId);
        setDetail(d);
        await loadAliases();
        return true;
      } catch (err) {
        setFormErr(err instanceof Error ? err.message : 'Failed to schedule deletion');
        return false;
      } finally {
        setLoading(false);
      }
    }

    return false;
  }

  async function handleEncrypt() {
    if (!selectedKeyId || !usable) return;
    setLoading(true);
    setError(null);
    setDecrypted('');
    try {
      const blob = await encryptPlaintext(selectedKeyId, plaintext);
      setCiphertext(blob);
      toast.success('Encrypted locally');
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to encrypt');
    } finally {
      setLoading(false);
    }
  }

  async function handleDecrypt() {
    if (!ciphertext.trim()) {
      setError('Ciphertext (base64) is required');
      return;
    }
    setLoading(true);
    setError(null);
    try {
      const text = await decryptCiphertext(ciphertext.trim());
      setDecrypted(text);
      toast.success('Decrypted locally');
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to decrypt');
    } finally {
      setLoading(false);
    }
  }

  async function toggleRotation() {
    if (!selectedKeyId || detail?.keyState !== 'Enabled') return;
    setLoading(true);
    setError(null);
    try {
      if (rotationEnabled) {
        await disableKeyRotation(selectedKeyId);
        toast.success('Rotation disabled');
      } else {
        await enableKeyRotation(selectedKeyId);
        toast.success('Rotation enabled');
      }
      setRotationEnabled(!rotationEnabled);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to update rotation');
    } finally {
      setLoading(false);
    }
  }

  const pendingDeletion =
    detail?.keyState === 'PendingDeletion' || detail?.keyState === 'PendingReplicaDeletion';

  const dialogTitle =
    dlg === 'create'
      ? 'Create key'
      : dlg === 'delete'
        ? 'Schedule key deletion'
        : dlg === 'alias'
          ? 'Add alias'
          : '';

  const dialogSubmit =
    dlg === 'delete' ? 'Schedule deletion' : dlg === 'create' ? 'Create key' : 'Save';

  return (
    <>
      <PageHeader
        title="KMS"
        description="Create customer managed keys, manage aliases, rotation, and state, and test encryption."
        actions={
          <div className="inline-actions">
            <ActionButton
              action="create"
              disabled={loading}
              onClick={() => {
                setFormDescription('');
                setFormAlias('');
                setFormUsage('ENCRYPT_DECRYPT');
                setFormSpec('SYMMETRIC_DEFAULT');
                setFormErr('');
                setDlg('create');
              }}
            >
              Create key
            </ActionButton>
            <ActionButton action="refresh" disabled={loading} onClick={() => void loadAliases()}>
              Refresh
            </ActionButton>
          </div>
        }
      />

      <Notice warning>
        Encryption is a local mock envelope round-trip, not AWS ciphertext.
      </Notice>

      {error && (
        <Notice warning dismissible>
          {error}
        </Notice>
      )}

      <Panel title="Customer managed keys" actions={<span className="count">{filteredRows.length}</span>}>
        <SearchInput value={filter} onChange={setFilter} placeholder="Filter keys or aliases…" />
        {filteredRows.length ? (
          <div className="table-scroll mt-2.5">
            <DataTable>
              <DataTableHead>
                <tr>
                  <th>Aliases</th>
                  <th>Key ID</th>
                  <th>Status</th>
                  <th>Key spec</th>
                  <th>Key usage</th>
                </tr>
              </DataTableHead>
              <DataTableBody>
                {filteredRows.map((r) => {
                  const selected = r.keyId === selectedKeyId;
                  return (
                    <ClickableRow key={r.keyId} selected={selected} onSelect={() => setSelectedKeyId(r.keyId)}>
                      <td>
                        <code>{r.aliases.join(', ')}</code>
                      </td>
                      <td>
                        <code>{r.keyId}</code>
                      </td>
                      <td>
                        {selected && detail?.keyState ? (
                          <StatusBadge tone={statusTone(detail.keyState)}>{detail.keyState}</StatusBadge>
                        ) : (
                          '—'
                        )}
                      </td>
                      <td>{selected ? detail?.keySpec ?? '—' : '—'}</td>
                      <td>{selected ? detail?.keyUsage ?? '—' : '—'}</td>
                    </ClickableRow>
                  );
                })}
              </DataTableBody>
            </DataTable>
          </div>
        ) : (
          <EmptyState resource="keys" action="Use Create key to add a customer managed key." />
        )}
      </Panel>

      {selectedRow && detail && (
        <Panel
          title={panelTitle}
          actions={
            <div className="inline-actions">
              {pendingDeletion ? (
                <ActionButton action="restore" disabled title="CancelKeyDeletion is not supported in the local runtime">
                  Cancel key deletion
                </ActionButton>
              ) : (
                <>
                  <ActionButton
                    action="toggle"
                    disabled
                    title="EnableKey and DisableKey are not supported in the local runtime"
                  >
                    {detail.keyState === 'Enabled' ? 'Disable' : 'Enable'}
                  </ActionButton>
                  <ActionButton
                    action="create"
                    disabled={loading}
                    onClick={() => {
                      setFormAlias('');
                      setFormErr('');
                      setDlg('alias');
                    }}
                  >
                    Add alias
                  </ActionButton>
                  <ActionButton
                    action="delete"
                    iconOnly
                    title="Schedule key deletion"
                    aria-label="Schedule key deletion"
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
          {pendingDeletion && (
            <Notice warning>
              This key is scheduled for deletion and cannot be used for encrypt or decrypt until deletion is
              cancelled (not available in the local runtime).
            </Notice>
          )}

          <div className="detail-grid">
            <CopyField label="ARN" value={detail.arn} />
            <DetailField label="Description">
              <p>{detail.description || '—'}</p>
            </DetailField>
            <DetailField label="Key ID">
              <code>{detail.keyId}</code>
            </DetailField>
            <DetailField label="Automatic key rotation">
              <div className="inline-actions">
                <StatusBadge tone={rotationEnabled ? 'ok' : 'neutral'}>
                  {rotationEnabled ? 'Enabled · yearly' : 'Disabled'}
                </StatusBadge>
                <ActionButton
                  action="toggle"
                  disabled={loading || detail.keyState !== 'Enabled'}
                  onClick={() => void toggleRotation()}
                >
                  {rotationEnabled ? 'Disable' : 'Enable'}
                </ActionButton>
              </div>
            </DetailField>
            <DetailField label="Aliases">
              {selectedRow.aliases.map((a) => (
                <div className="inline-actions" key={a}>
                  <code>{a}</code>
                  {selectedRow.aliases.length > 1 && (
                    <ActionButton
                      action="delete"
                      disabled={loading}
                      onClick={() => {
                        void (async () => {
                          setLoading(true);
                          try {
                            await deleteAlias(a);
                            toast.success('Alias deleted');
                            await loadAliases();
                          } catch (err) {
                            setError(err instanceof Error ? err.message : 'DeleteAlias failed');
                          } finally {
                            setLoading(false);
                          }
                        })();
                      }}
                    >
                      Delete
                    </ActionButton>
                  )}
                </div>
              ))}
            </DetailField>
          </div>
        </Panel>
      )}

      <Panel title="Encrypt and decrypt">
        {!usable && (
          <Notice warning>
            The selected key is not enabled for ENCRYPT_DECRYPT, so it cannot encrypt or decrypt.
          </Notice>
        )}
        <div className="detail-columns">
          <div className="form-stack">
            <Field label="Plaintext">
              <Textarea value={plaintext} onChange={(e) => setPlaintext(e.target.value)} rows={4} />
            </Field>
            <ActionButton action="encrypt" disabled={!usable || loading} onClick={() => void handleEncrypt()}>
              Encrypt
            </ActionButton>
          </div>
          <div className="form-stack">
            <Field label="Ciphertext">
              <Textarea
                value={ciphertext}
                onChange={(e) => setCiphertext(e.target.value)}
                rows={4}
                className="font-mono text-xs"
              />
            </Field>
            <ActionButton
              action="decrypt"
              disabled={!detail || pendingDeletion || loading}
              onClick={() => void handleDecrypt()}
            >
              Decrypt
            </ActionButton>
            {decrypted && <CodeBlock value={decrypted} />}
          </div>
        </div>
      </Panel>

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
          <FormSection title="Key">
            <Field label="Key usage">
              <ConsoleSelect value={formUsage} onChange={(e) => setFormUsage(e.target.value)}>
                <option value="ENCRYPT_DECRYPT">ENCRYPT_DECRYPT</option>
                <option value="GENERATE_VERIFY_MAC">GENERATE_VERIFY_MAC</option>
              </ConsoleSelect>
            </Field>
            {formUsage === 'ENCRYPT_DECRYPT' && (
              <Field label="Key spec">
                <ConsoleSelect value={formSpec} onChange={(e) => setFormSpec(e.target.value)}>
                  <option value="SYMMETRIC_DEFAULT">SYMMETRIC_DEFAULT</option>
                  <option value="RSA_2048">RSA_2048</option>
                  <option value="ECC_NIST_P256">ECC_NIST_P256</option>
                </ConsoleSelect>
              </Field>
            )}
            <Field label="Alias">
              <Input value={formAlias} onChange={(e) => setFormAlias(e.target.value)} placeholder="my-key" />
            </Field>
            <Field fullWidth label="Description">
              <Input value={formDescription} onChange={(e) => setFormDescription(e.target.value)} />
            </Field>
          </FormSection>
        )}

        {dlg === 'alias' && (
          <FormSection title="Alias">
            <Field label="Alias">
              <Input value={formAlias} onChange={(e) => setFormAlias(e.target.value)} placeholder="my-key" />
            </Field>
          </FormSection>
        )}

        {dlg === 'delete' && (
          <FormSection title="Deletion">
            <p className="text-sm text-muted-foreground">
              Data encrypted under this key becomes unrecoverable after deletion.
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

        {formErr ? <div className="inline-error">{formErr}</div> : null}
      </FormDialog>
    </>
  );
}
