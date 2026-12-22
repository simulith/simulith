import { useCallback, useEffect, useMemo, useState } from 'react';
import { toast } from 'sonner';
import { Input } from '@/components/ui/input';
import {
  ActionButton,
  ClickableRow,
  ConfirmDialog,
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
  createDistribution,
  createOriginAccessControl,
  deleteDistribution,
  getDistribution,
  getOriginAccessControl,
  listDistributions,
  type DistributionDetail,
  type DistributionSummary,
  type OriginAccessControlSummary,
} from '../services/cloudfront';

function formatTimestamp(date?: Date): string {
  if (!date) return '—';
  return date.toISOString();
}

function statusTone(status?: string): 'ok' | 'warn' | 'neutral' | 'bad' {
  const s = (status ?? '').toUpperCase();
  if (s === 'DEPLOYED') return 'ok';
  if (s.includes('PROGRESS') || s.includes('PENDING')) return 'warn';
  if (s.includes('FAILED')) return 'bad';
  return 'neutral';
}

export default function CloudFrontPage() {
  const [distributions, setDistributions] = useState<DistributionSummary[]>([]);
  const [filter, setFilter] = useState('');
  const [selectedId, setSelectedId] = useState('');
  const [detail, setDetail] = useState<DistributionDetail | null>(null);
  const [oacDetail, setOacDetail] = useState<OriginAccessControlSummary | null>(null);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [oacFormErr, setOacFormErr] = useState('');
  const [distFormErr, setDistFormErr] = useState('');

  const [oacOpen, setOacOpen] = useState(false);
  const [newOacName, setNewOacName] = useState('console-demo-oac');
  const [newOacDescription, setNewOacDescription] = useState('Console demo OAC');
  const [distOpen, setDistOpen] = useState(false);
  const [createOacId, setCreateOacId] = useState('');
  const [originDomain, setOriginDomain] = useState('demo-bucket.s3.local');
  const [distComment, setDistComment] = useState('Local distribution');
  const [deleteOpen, setDeleteOpen] = useState(false);

  const filtered = useMemo(() => {
    const q = filter.trim().toLowerCase();
    if (!q) return distributions;
    return distributions.filter(
      (d) =>
        d.id.toLowerCase().includes(q) ||
        (d.domainName ?? '').toLowerCase().includes(q) ||
        (d.comment ?? '').toLowerCase().includes(q),
    );
  }, [distributions, filter]);

  const selected = distributions.find((d) => d.id === selectedId) ?? null;

  const loadDistributions = useCallback(async () => {
    setError(null);
    setLoading(true);
    try {
      const list = await listDistributions();
      setDistributions(list);
      if (list.length > 0 && !list.some((d) => d.id === selectedId)) {
        setSelectedId(list[0]!.id);
      }
      if (list.length === 0) {
        setSelectedId('');
        setDetail(null);
        setOacDetail(null);
      }
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to list distributions');
      setDistributions([]);
      setSelectedId('');
      setDetail(null);
      setOacDetail(null);
    } finally {
      setLoading(false);
    }
  }, [selectedId]);

  useEffect(() => {
    void loadDistributions();
  }, [loadDistributions]);

  useEffect(() => {
    if (!selectedId) {
      setDetail(null);
      setOacDetail(null);
      return;
    }
    let cancelled = false;
    void (async () => {
      setLoading(true);
      setError(null);
      try {
        const d = await getDistribution(selectedId);
        if (cancelled) return;
        setDetail(d);
        const oacId = d.origins[0]?.originAccessControlId;
        if (oacId) {
          setOacDetail(await getOriginAccessControl(oacId));
        } else {
          setOacDetail(null);
        }
      } catch (err) {
        if (!cancelled) {
          setDetail(null);
          setOacDetail(null);
          setError(err instanceof Error ? err.message : 'Failed to get distribution');
        }
      } finally {
        if (!cancelled) setLoading(false);
      }
    })();
    return () => {
      cancelled = true;
    };
  }, [selectedId]);

  async function handleCreateOac(): Promise<boolean> {
    setOacFormErr('');
    const name = newOacName.trim();
    if (!name) {
      setOacFormErr('OAC name is required.');
      return false;
    }
    setLoading(true);
    setError(null);
    try {
      const oac = await createOriginAccessControl(name, newOacDescription);
      toast.success(`Created OAC ${oac.name ?? oac.id}`);
      setCreateOacId(oac.id);
      setNewOacName('');
      setNewOacDescription('');
      return true;
    } catch (err) {
      setOacFormErr(err instanceof Error ? err.message : 'Failed to create Origin Access Control');
      return false;
    } finally {
      setLoading(false);
    }
  }

  async function handleDeleteDistribution() {
    if (!selectedId) return;
    setLoading(true);
    setError(null);
    try {
      let etag = detail?.etag;
      if (!etag || detail?.id !== selectedId) {
        const d = await getDistribution(selectedId);
        etag = d.etag;
      }
      if (!etag) {
        throw new Error('Distribution ETag missing — cannot delete');
      }
      await deleteDistribution(selectedId, etag);
      toast.success('Distribution deleted');
      setDeleteOpen(false);
      setDetail(null);
      setOacDetail(null);
      setSelectedId('');
      await loadDistributions();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to delete distribution');
    } finally {
      setLoading(false);
    }
  }

  async function handleCreateDistribution(): Promise<boolean> {
    setDistFormErr('');
    const origin = originDomain.trim();
    if (!origin) {
      setDistFormErr('Origin domain is required.');
      return false;
    }
    setLoading(true);
    setError(null);
    try {
      let oacId = createOacId.trim();
      if (!oacId) {
        const oac = await createOriginAccessControl(
          `oac-${Date.now()}`,
          distComment.trim() || 'Auto-created OAC for distribution',
        );
        oacId = oac.id;
        setCreateOacId(oacId);
      }
      const dist = await createDistribution({
        oacId,
        originDomain: origin,
        comment: distComment.trim() || 'Local distribution',
      });
      toast.success(`Created distribution ${dist.domainName ?? dist.id}`);
      setSelectedId(dist.id);
      setDistComment('Local distribution');
      setOriginDomain('demo-bucket.s3.local');
      await loadDistributions();
      return true;
    } catch (err) {
      setDistFormErr(err instanceof Error ? err.message : 'Failed to create distribution');
      return false;
    } finally {
      setLoading(false);
    }
  }

  const displayName = (d: DistributionSummary) => d.comment?.trim() || d.domainName || d.id;

  return (
    <>
      <PageHeader
        title="CloudFront"
        description="Manage local distribution and origin metadata."
        actions={
          <div className="inline-actions">
            <ActionButton action="create" disabled={loading} onClick={() => setDistOpen(true)}>
              Create distribution
            </ActionButton>
            <ActionButton action="create" disabled={loading} onClick={() => setOacOpen(true)}>
              Create OAC
            </ActionButton>
            <ActionButton action="refresh" disabled={loading} onClick={() => void loadDistributions()}>
              Refresh
            </ActionButton>
          </div>
        }
      />

      <Notice warning>
        Local distribution metadata stub; this is not a content delivery network. Status is Deployed
        immediately on create.
      </Notice>

      {error && (
        <Notice warning dismissible>
          {error}
        </Notice>
      )}

      <div className="split-view">
        <Panel title="CloudFront resources" actions={<span className="count">{filtered.length}</span>}>
          <SearchInput value={filter} onChange={setFilter} placeholder="Filter distributions…" />
          {filtered.length ? (
            <div className="table-scroll mt-2.5">
              <DataTable>
                <DataTableHead>
                  <tr>
                    <th>Distribution</th>
                    <th>Status</th>
                  </tr>
                </DataTableHead>
                <DataTableBody>
                  {filtered.map((dist) => (
                    <ClickableRow
                      key={dist.id}
                      selected={dist.id === selectedId}
                      onSelect={() => setSelectedId(dist.id)}
                    >
                      <td>
                        <strong>{displayName(dist)}</strong>
                        <div>
                          <code className="text-xs">{dist.domainName ?? dist.id}</code>
                        </div>
                      </td>
                      <td>
                        <StatusBadge tone={statusTone(dist.status)}>
                          {dist.status ?? 'Deployed'}
                        </StatusBadge>
                      </td>
                    </ClickableRow>
                  ))}
                </DataTableBody>
              </DataTable>
            </div>
          ) : (
            <EmptyState
              resource="distributions"
              action={
                distributions.length === 0
                  ? 'Use "Create distribution" to add one.'
                  : 'No distributions match the filter.'
              }
            />
          )}
        </Panel>

        <Panel
          title="Details"
          actions={
            selected ? (
              <div className="inline-actions">
                <CopyButton
                  value={selected.domainName ?? selected.id}
                  label="Copy domain"
                />
                <ActionButton
                  action="delete"
                  iconOnly
                  title="Delete"
                  aria-label="Delete distribution"
                  disabled={loading}
                  onClick={() => setDeleteOpen(true)}
                />
              </div>
            ) : null
          }
        >
          {selected && detail ? (
            <div className="detail-grid">
              <CopyField label="Domain name" value={detail.domainName ?? selected.id} />
              <DetailField label="Status">
                <StatusBadge tone={statusTone(detail.status)}>
                  {detail.status ?? '—'}
                </StatusBadge>
              </DetailField>
              <CopyField label="Distribution id" value={detail.id} />
              {detail.arn ? (
                <CopyField label="ARN" value={detail.arn} />
              ) : (
                <DetailField label="ARN">—</DetailField>
              )}
              <DetailField label="Comment">{detail.comment ?? '—'}</DetailField>
              <DetailField label="Enabled">{detail.enabled ? 'true' : 'false'}</DetailField>
              <DetailField label="ETag">{detail.etag ?? '—'}</DetailField>
              <DetailField label="Last modified">{formatTimestamp(detail.lastModifiedTime)}</DetailField>
              <DetailField label="Default root object">{detail.defaultRootObject ?? '—'}</DetailField>
              <DetailField label="Target origin id">{detail.targetOriginId ?? '—'}</DetailField>

              {detail.origins.length > 0 ? (
                <Panel title="Origins" className="action-panel">
                  <div className="table-scroll">
                    <DataTable>
                      <DataTableHead>
                        <tr>
                          <th>Id</th>
                          <th>Domain</th>
                          <th>OAC id</th>
                        </tr>
                      </DataTableHead>
                      <DataTableBody>
                        {detail.origins.map((origin) => (
                          <tr key={origin.id ?? origin.domainName}>
                            <td>
                              <code>{origin.id ?? '—'}</code>
                            </td>
                            <td>
                              <code className="cell-value">{origin.domainName ?? '—'}</code>
                            </td>
                            <td>
                              <code className="cell-value">{origin.originAccessControlId ?? '—'}</code>
                            </td>
                          </tr>
                        ))}
                      </DataTableBody>
                    </DataTable>
                  </div>
                </Panel>
              ) : null}

              {oacDetail ? (
                <Panel title="Origin access control" className="action-panel">
                  <div className="detail-grid">
                    <CopyField label="OAC id" value={oacDetail.id} />
                    <DetailField label="Name">{oacDetail.name ?? '—'}</DetailField>
                    <DetailField label="Description">{oacDetail.description ?? '—'}</DetailField>
                    <DetailField label="Origin type">{oacDetail.originType ?? '—'}</DetailField>
                    <DetailField label="Signing behavior">{oacDetail.signingBehavior ?? '—'}</DetailField>
                    <DetailField label="Signing protocol">{oacDetail.signingProtocol ?? '—'}</DetailField>
                  </div>
                </Panel>
              ) : null}
            </div>
          ) : selected && loading ? (
            <p className="text-sm text-muted-foreground">Loading distribution details…</p>
          ) : (
            <EmptyState resource="selection" action="Select a distribution to inspect it." />
          )}
        </Panel>
      </div>

      <FormDialog
        open={distOpen}
        onOpenChange={(open) => {
          setDistOpen(open);
          if (!open) setDistFormErr('');
        }}
        title="Create distribution"
        submitLabel="Create distribution"
        busy={loading}
        onSubmit={() => handleCreateDistribution()}
      >
        <FormSection title="Distribution">
          <Field label="Comment">
            <Input
              value={distComment}
              onChange={(e) => setDistComment(e.target.value)}
              placeholder="Local distribution"
            />
          </Field>
          <Field label="Origin domain">
            <Input
              value={originDomain}
              onChange={(e) => setOriginDomain(e.target.value)}
              placeholder="demo-bucket.s3.local"
              className="font-mono"
            />
          </Field>
        </FormSection>
        <FormSection title="Origin access (optional)">
          <Field label="Origin Access Control id">
            <Input
              value={createOacId}
              onChange={(e) => setCreateOacId(e.target.value)}
              placeholder="Leave blank to create an OAC automatically"
              className="font-mono"
            />
          </Field>
        </FormSection>
        {distFormErr ? <div className="inline-error">{distFormErr}</div> : null}
      </FormDialog>

      <FormDialog
        open={oacOpen}
        onOpenChange={(open) => {
          setOacOpen(open);
          if (!open) setOacFormErr('');
        }}
        title="Create Origin Access Control"
        submitLabel="Create OAC"
        busy={loading}
        onSubmit={() => handleCreateOac()}
      >
        <FormSection title="Origin access control">
          <Field label="Name">
            <Input value={newOacName} onChange={(e) => setNewOacName(e.target.value)} className="font-mono" />
          </Field>
          <Field label="Description (optional)">
            <Input value={newOacDescription} onChange={(e) => setNewOacDescription(e.target.value)} />
          </Field>
        </FormSection>
        {oacFormErr ? <div className="inline-error">{oacFormErr}</div> : null}
      </FormDialog>

      <ConfirmDialog
        open={deleteOpen}
        onOpenChange={setDeleteOpen}
        title={`Delete ${selected ? displayName(selected) : 'distribution'}?`}
        consequence="The distribution is removed from the local runtime. Origin Access Control resources are not deleted."
        confirmLabel="Delete"
        tone="bad"
        busy={loading}
        onConfirm={() => void handleDeleteDistribution()}
      />
    </>
  );
}
