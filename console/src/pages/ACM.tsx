import { useCallback, useEffect, useMemo, useState } from 'react';
import { toast } from 'sonner';
import { Input } from '@/components/ui/input';
import {
  ActionButton,
  ClickableRow,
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
} from '@/components/console-ui';
import {
  deleteCertificate,
  describeCertificate,
  listCertificates,
  listTagsForCertificate,
  requestCertificate,
  type CertificateDetail,
  type CertificateSummary,
  type CertificateTag,
} from '../services/acm';

function formatTimestamp(date?: Date): string {
  if (!date) return '—';
  return date.toISOString();
}

function statusTone(status?: string): 'ok' | 'warn' | 'neutral' | 'bad' {
  const s = (status ?? '').toUpperCase();
  if (s === 'ISSUED') return 'ok';
  if (s.includes('PENDING') || s.includes('VALIDATION')) return 'warn';
  if (s.includes('FAILED') || s.includes('REVOKED') || s.includes('EXPIRED')) return 'bad';
  return 'neutral';
}

export default function ACMPage() {
  const [certificates, setCertificates] = useState<CertificateSummary[]>([]);
  const [filter, setFilter] = useState('');
  const [selectedArn, setSelectedArn] = useState('');
  const [detail, setDetail] = useState<CertificateDetail | null>(null);
  const [tags, setTags] = useState<CertificateTag[]>([]);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [formErr, setFormErr] = useState('');

  const [createOpen, setCreateOpen] = useState(false);
  const [newDomain, setNewDomain] = useState('demo.example.com');
  const [newSans, setNewSans] = useState('');
  const [validationMethod, setValidationMethod] = useState('DNS');

  const [deleteOpen, setDeleteOpen] = useState(false);

  const filtered = useMemo(() => {
    const q = filter.trim().toLowerCase();
    if (!q) return certificates;
    return certificates.filter(
      (c) =>
        c.domainName.toLowerCase().includes(q) ||
        c.certificateArn.toLowerCase().includes(q),
    );
  }, [certificates, filter]);

  const selected = certificates.find((c) => c.certificateArn === selectedArn) ?? null;

  const loadCertificates = useCallback(async () => {
    setError(null);
    setLoading(true);
    try {
      const list = await listCertificates();
      setCertificates(list);
      if (list.length > 0 && !list.some((c) => c.certificateArn === selectedArn)) {
        setSelectedArn(list[0]!.certificateArn);
      }
      if (list.length === 0) {
        setSelectedArn('');
        setDetail(null);
        setTags([]);
      }
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to list certificates');
      setCertificates([]);
      setSelectedArn('');
      setDetail(null);
    } finally {
      setLoading(false);
    }
  }, [selectedArn]);

  useEffect(() => {
    void loadCertificates();
  }, [loadCertificates]);

  useEffect(() => {
    if (!selectedArn) {
      setDetail(null);
      setTags([]);
      return;
    }
    let cancelled = false;
    void (async () => {
      setLoading(true);
      setError(null);
      try {
        const [d, t] = await Promise.all([
          describeCertificate(selectedArn),
          listTagsForCertificate(selectedArn),
        ]);
        if (!cancelled) {
          setDetail(d);
          setTags(t);
        }
      } catch (err) {
        if (!cancelled) {
          setDetail(null);
          setTags([]);
          setError(err instanceof Error ? err.message : 'Failed to describe certificate');
        }
      } finally {
        if (!cancelled) setLoading(false);
      }
    })();
    return () => {
      cancelled = true;
    };
  }, [selectedArn]);

  async function handleDeleteCertificate() {
    if (!selectedArn) return;
    setLoading(true);
    setError(null);
    try {
      await deleteCertificate(selectedArn);
      toast.success('Certificate deleted');
      setDeleteOpen(false);
      setDetail(null);
      setTags([]);
      setSelectedArn('');
      await loadCertificates();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to delete certificate');
    } finally {
      setLoading(false);
    }
  }

  async function handleRequest(): Promise<boolean> {
    setFormErr('');
    const domain = newDomain.trim();
    if (!domain) {
      setFormErr('Domain name is required.');
      return false;
    }
    const sans = newSans
      .split(/[,\s]+/)
      .map((s) => s.trim())
      .filter(Boolean);
    setLoading(true);
    setError(null);
    try {
      const cert = await requestCertificate(domain, sans);
      toast.success(`Requested certificate for ${cert.domainName}`);
      setSelectedArn(cert.certificateArn);
      setNewDomain('');
      setNewSans('');
      await loadCertificates();
      return true;
    } catch (err) {
      setFormErr(err instanceof Error ? err.message : 'Failed to request certificate');
      return false;
    } finally {
      setLoading(false);
    }
  }

  return (
    <>
      <PageHeader
        title="ACM"
        description="Manage local certificate metadata and DNS validation records."
        actions={
          <div className="inline-actions">
            <ActionButton action="create" disabled={loading} onClick={() => setCreateOpen(true)}>
              Request certificate
            </ActionButton>
            <ActionButton action="refresh" disabled={loading} onClick={() => void loadCertificates()}>
              Refresh
            </ActionButton>
          </div>
        }
      />

      <Notice warning>
        Local certificate validation stub; this is not a real certificate authority. Simulith may auto-issue on
        describe/list — pair with Route 53 or <code>examples/terraform/acm/cert-min</code>.
      </Notice>

      {error && (
        <Notice warning dismissible>
          {error}
        </Notice>
      )}

      <div className="split-view">
        <Panel title="ACM resources" actions={<span className="count">{filtered.length}</span>}>
          <SearchInput value={filter} onChange={setFilter} placeholder="Filter certificates…" />
          {filtered.length ? (
            <div className="table-scroll mt-2.5">
              <DataTable>
                <DataTableHead>
                  <tr>
                    <th>Domain</th>
                    <th>Status</th>
                  </tr>
                </DataTableHead>
                <DataTableBody>
                  {filtered.map((c) => (
                    <ClickableRow
                      key={c.certificateArn}
                      selected={c.certificateArn === selectedArn}
                      onSelect={() => setSelectedArn(c.certificateArn)}
                    >
                      <td>
                        <strong>{c.domainName}</strong>
                        <div>
                          <code className="text-xs">{c.certificateArn}</code>
                        </div>
                      </td>
                      <td>
                        <StatusBadge tone={statusTone(c.status)}>{c.status ?? '—'}</StatusBadge>
                      </td>
                    </ClickableRow>
                  ))}
                </DataTableBody>
              </DataTable>
            </div>
          ) : (
            <EmptyState resource="certificates" action='Use "Request certificate" to add one.' />
          )}
        </Panel>

        <Panel
          title="Details"
          actions={
            selected ? (
              <div className="inline-actions">
                <CopyButton value={selected.domainName} label="Copy name" />
                <ActionButton
                  action="delete"
                  iconOnly
                  title="Delete"
                  aria-label="Delete certificate"
                  disabled={loading}
                  onClick={() => setDeleteOpen(true)}
                />
              </div>
            ) : null
          }
        >
          {selected && detail ? (
            <div className="detail-grid">
              <CopyField label="Domain name" value={detail.domainName} />
              <DetailField label="Status">
                <StatusBadge tone={statusTone(detail.status)}>{detail.status ?? '—'}</StatusBadge>
              </DetailField>
              <CopyField label="Certificate ARN" value={detail.certificateArn} />
              <DetailField label="Type">{detail.type ?? '—'}</DetailField>
              <DetailField label="Validation method">{detail.validationMethod ?? '—'}</DetailField>
              <DetailField label="Created">{formatTimestamp(detail.createdAt)}</DetailField>
              <DetailField label="Issued">{formatTimestamp(detail.issuedAt)}</DetailField>
              {detail.subjectAlternativeNames && detail.subjectAlternativeNames.length > 0 && (
                <DetailField label="Subject alternative names">
                  {detail.subjectAlternativeNames.join(', ')}
                </DetailField>
              )}

              {detail.domainValidationOptions && detail.domainValidationOptions.length > 0 && (
                <Panel title="Domain validation options" className="action-panel">
                  <div className="table-scroll">
                    <DataTable>
                      <DataTableHead>
                        <tr>
                          <th>Domain</th>
                          <th>Status</th>
                          <th>Record name</th>
                          <th>Value</th>
                        </tr>
                      </DataTableHead>
                      <DataTableBody>
                        {detail.domainValidationOptions.map((opt) => (
                          <tr key={opt.domainName ?? opt.resourceRecordName}>
                            <td>{opt.domainName ?? '—'}</td>
                            <td>
                              <StatusBadge tone={statusTone(opt.validationStatus)}>
                                {opt.validationStatus ?? '—'}
                              </StatusBadge>
                            </td>
                            <td>
                              <code className="cell-value">{opt.resourceRecordName ?? '—'}</code>
                            </td>
                            <td>
                              <code className="cell-value">{opt.resourceRecordValue ?? '—'}</code>
                            </td>
                          </tr>
                        ))}
                      </DataTableBody>
                    </DataTable>
                  </div>
                </Panel>
              )}

              <Panel title="Tags" className="action-panel">
                {tags.length > 0 ? (
                  <div className="table-scroll">
                    <DataTable>
                      <DataTableHead>
                        <tr>
                          <th>Key</th>
                          <th>Value</th>
                        </tr>
                      </DataTableHead>
                      <DataTableBody>
                        {tags.map((tag) => (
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
                  </div>
                ) : (
                  <p className="text-sm text-muted-foreground">No tags on this certificate.</p>
                )}
              </Panel>
            </div>
          ) : selected && loading ? (
            <p className="text-sm text-muted-foreground">Loading certificate details…</p>
          ) : (
            <EmptyState resource="selection" action="Select a certificate to inspect it." />
          )}
        </Panel>
      </div>

      <FormDialog
        open={createOpen}
        onOpenChange={(open) => {
          setCreateOpen(open);
          if (!open) setFormErr('');
        }}
        title="Request certificate"
        submitLabel="Request certificate"
        busy={loading}
        onSubmit={() => handleRequest()}
      >
        <FormSection title="Certificate">
          <Field label="Domain">
            <Input
              value={newDomain}
              onChange={(e) => setNewDomain(e.target.value)}
              placeholder="demo.example.com"
              className="font-mono"
            />
          </Field>
          <Field label="Subject alternative names (optional)">
            <Input
              value={newSans}
              onChange={(e) => setNewSans(e.target.value)}
              placeholder="api.example.com, www.example.com"
              className="font-mono"
            />
          </Field>
          <Field label="Validation method">
            <ConsoleSelect value={validationMethod} onChange={(e) => setValidationMethod(e.target.value)}>
              <option value="DNS">DNS</option>
              <option value="EMAIL" disabled>
                EMAIL (not supported locally)
              </option>
            </ConsoleSelect>
          </Field>
        </FormSection>
        {formErr ? <div className="inline-error">{formErr}</div> : null}
      </FormDialog>

      <ConfirmDialog
        open={deleteOpen}
        onOpenChange={setDeleteOpen}
        title={`Delete ${selected?.domainName ?? 'certificate'}?`}
        consequence="The certificate is removed from the local runtime and cannot be recovered."
        confirmLabel="Delete"
        tone="bad"
        busy={loading}
        onConfirm={() => void handleDeleteCertificate()}
      />
    </>
  );
}
