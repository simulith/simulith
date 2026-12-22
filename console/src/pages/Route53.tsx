import { useCallback, useEffect, useMemo, useState } from 'react';
import { toast } from 'sonner';
import { Input } from '@/components/ui/input';
import {
  ActionButton,
  ClickableRow,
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
} from '@/components/console-ui';
import {
  changeARecord,
  changeCnameRecord,
  createHostedZone,
  deleteResourceRecordSet,
  listHostedZones,
  listResourceRecordSets,
  type HostedZoneSummary,
  type ResourceRecordSetSummary,
} from '../services/route53';

type RecordDialogMode = '' | 'A' | 'CNAME';

export default function Route53Page() {
  const [zones, setZones] = useState<HostedZoneSummary[]>([]);
  const [filter, setFilter] = useState('');
  const [selectedZoneId, setSelectedZoneId] = useState('');
  const [records, setRecords] = useState<ResourceRecordSetSummary[]>([]);
  const [recordFilter, setRecordFilter] = useState('');
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [zoneFormErr, setZoneFormErr] = useState('');
  const [recordFormErr, setRecordFormErr] = useState('');

  const [zoneOpen, setZoneOpen] = useState(false);
  const [newZoneName, setNewZoneName] = useState('example.local.');
  const [newZoneComment, setNewZoneComment] = useState('');

  const [recordDlg, setRecordDlg] = useState<RecordDialogMode>('');
  const [recordName, setRecordName] = useState('');
  const [recordValue, setRecordValue] = useState('127.0.0.1');
  const [recordTtl, setRecordTtl] = useState('300');

  const [deleteTarget, setDeleteTarget] = useState<ResourceRecordSetSummary | null>(null);

  const filteredZones = useMemo(() => {
    const q = filter.trim().toLowerCase();
    if (!q) return zones;
    return zones.filter(
      (z) => z.name.toLowerCase().includes(q) || z.zoneId.toLowerCase().includes(q),
    );
  }, [zones, filter]);

  const filteredRecords = useMemo(() => {
    const q = recordFilter.trim().toLowerCase();
    if (!q) return records;
    return records.filter(
      (r) =>
        r.name.toLowerCase().includes(q) ||
        r.type.toLowerCase().includes(q) ||
        r.values.some((v) => v.toLowerCase().includes(q)),
    );
  }, [records, recordFilter]);

  const selected = zones.find((z) => z.id === selectedZoneId) ?? null;

  const loadZones = useCallback(async () => {
    setError(null);
    setLoading(true);
    try {
      const list = await listHostedZones();
      setZones(list);
      if (list.length > 0 && !list.some((z) => z.id === selectedZoneId)) {
        setSelectedZoneId(list[0]!.id);
      }
      if (list.length === 0) setSelectedZoneId('');
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to list hosted zones');
      setZones([]);
      setSelectedZoneId('');
    } finally {
      setLoading(false);
    }
  }, [selectedZoneId]);

  const loadRecords = useCallback(async (zoneId: string) => {
    if (!zoneId) {
      setRecords([]);
      return;
    }
    setError(null);
    setLoading(true);
    try {
      setRecords(await listResourceRecordSets(zoneId));
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to list resource record sets');
      setRecords([]);
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void loadZones();
  }, [loadZones]);

  useEffect(() => {
    if (selectedZoneId) void loadRecords(selectedZoneId);
    else setRecords([]);
  }, [selectedZoneId, loadRecords]);

  useEffect(() => {
    if (selected?.name) {
      setRecordName((prev) => {
        if (prev.trim()) return prev;
        return `www.${selected.name.replace(/\.$/, '')}.`;
      });
    }
  }, [selected?.name]);

  function openRecordDialog(kind: RecordDialogMode) {
    setRecordFormErr('');
    setRecordDlg(kind);
    if (kind === 'A') {
      setRecordValue((prev) => (prev.trim() ? prev : '127.0.0.1'));
    } else {
      setRecordValue((prev) =>
        prev.trim() && !prev.includes('127.0.0.1') ? prev : `target.${selected?.name?.replace(/\.$/, '') ?? 'example.local'}.`,
      );
    }
    setRecordTtl('300');
  }

  async function handleCreateZone(): Promise<boolean> {
    setZoneFormErr('');
    const name = newZoneName.trim();
    if (!name) {
      setZoneFormErr('Zone name is required.');
      return false;
    }
    setLoading(true);
    setError(null);
    try {
      const zone = await createHostedZone(name, newZoneComment || undefined);
      toast.success('Hosted zone created');
      setSelectedZoneId(zone.id);
      setNewZoneName('');
      setNewZoneComment('');
      await loadZones();
      await loadRecords(zone.id);
      return true;
    } catch (err) {
      setZoneFormErr(err instanceof Error ? err.message : 'Failed to create hosted zone');
      return false;
    } finally {
      setLoading(false);
    }
  }

  async function handleUpsertRecord(): Promise<boolean> {
    setRecordFormErr('');
    if (!selected) {
      setRecordFormErr('Select a hosted zone first.');
      return false;
    }
    const ttl = Number.parseInt(recordTtl, 10);
    if (!Number.isFinite(ttl) || ttl <= 0) {
      setRecordFormErr('TTL must be a positive number.');
      return false;
    }
    if (!recordName.trim() || !recordValue.trim()) {
      setRecordFormErr('Record name and value are required.');
      return false;
    }
    setLoading(true);
    setError(null);
    try {
      if (recordDlg === 'A') {
        await changeARecord(selected.id, recordName, recordValue, ttl);
      } else {
        await changeCnameRecord(selected.id, recordName, recordValue, ttl);
      }
      toast.success(`${recordDlg} record upserted`);
      await loadRecords(selected.id);
      await loadZones();
      return true;
    } catch (err) {
      setRecordFormErr(err instanceof Error ? err.message : 'Failed to change resource record sets');
      return false;
    } finally {
      setLoading(false);
    }
  }

  async function handleDeleteRecord() {
    if (!selected || !deleteTarget) return;
    setLoading(true);
    setError(null);
    try {
      await deleteResourceRecordSet(selected.id, deleteTarget);
      toast.success(`Deleted ${deleteTarget.type} record ${deleteTarget.name}`);
      setDeleteTarget(null);
      await loadRecords(selected.id);
      await loadZones();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to delete resource record set');
    } finally {
      setLoading(false);
    }
  }

  const recordCountForZone = (zone: HostedZoneSummary) =>
    zone.id === selectedZoneId ? records.length : zone.recordSetCount;

  return (
    <>
      <PageHeader
        title="Route 53"
        description="Manage local hosted-zone metadata and records."
        actions={
          <div className="inline-actions">
            <ActionButton action="create" disabled={loading} onClick={() => setZoneOpen(true)}>
              Create zone
            </ActionButton>
            <ActionButton action="refresh" disabled={loading} onClick={() => void loadZones()}>
              Refresh
            </ActionButton>
          </div>
        }
      />

      <Notice warning>Local DNS metadata stub; this is not a resolver.</Notice>

      {error && (
        <Notice warning dismissible>
          {error}
        </Notice>
      )}

      <div className="split-view">
        <Panel title="Hosted zones" actions={<span className="count">{filteredZones.length}</span>}>
          <SearchInput value={filter} onChange={setFilter} placeholder="Filter zones…" />
          {filteredZones.length ? (
            <div className="table-scroll mt-2.5">
              <DataTable>
                <DataTableHead>
                  <tr>
                    <th>Name</th>
                    <th>Zone ID</th>
                    <th>Records</th>
                  </tr>
                </DataTableHead>
                <DataTableBody>
                  {filteredZones.map((zone) => (
                    <ClickableRow
                      key={zone.id}
                      selected={zone.id === selectedZoneId}
                      onSelect={() => setSelectedZoneId(zone.id)}
                    >
                      <td>
                        <strong>{zone.name}</strong>
                      </td>
                      <td>
                        <code>{zone.zoneId}</code>
                      </td>
                      <td>{recordCountForZone(zone) ?? '—'}</td>
                    </ClickableRow>
                  ))}
                </DataTableBody>
              </DataTable>
            </div>
          ) : (
            <EmptyState resource="hosted zones" action="Create a local hosted zone." />
          )}
        </Panel>

        <Panel
          title="Records"
          actions={
            selected ? (
              <div className="inline-actions">
                <ActionButton action="create" disabled={loading} onClick={() => openRecordDialog('A')}>
                  UPSERT A record
                </ActionButton>
                <ActionButton
                  action="edit"
                  disabled={loading}
                  onClick={() => openRecordDialog('CNAME')}
                >
                  UPSERT CNAME
                </ActionButton>
              </div>
            ) : null
          }
        >
          {!selected ? (
            <EmptyState resource="records" action="Select a hosted zone to view or UPSERT records." />
          ) : (
            <>
              <div className="detail-grid mb-3">
                <CopyField label="Hosted zone ID" value={selected.id} />
                <DetailField label="Comment">{selected.comment ?? '—'}</DetailField>
              </div>
              <SearchInput value={recordFilter} onChange={setRecordFilter} placeholder="Filter records…" />
              {filteredRecords.length ? (
                <div className="table-scroll mt-2.5">
                  <DataTable>
                    <DataTableHead>
                      <tr>
                        <th>Name</th>
                        <th>Type</th>
                        <th>Value</th>
                        <th>TTL</th>
                        <th aria-label="Actions" />
                      </tr>
                    </DataTableHead>
                    <DataTableBody>
                      {filteredRecords.map((record) => (
                        <tr key={`${record.name}-${record.type}`}>
                          <td>{record.name}</td>
                          <td>{record.type}</td>
                          <td>
                            <code>{record.values.join(', ')}</code>
                          </td>
                          <td>{record.ttl}</td>
                          <td>
                            {record.deletable ? (
                              <ActionButton
                                action="delete"
                                iconOnly
                                title="Delete record"
                                aria-label="Delete record"
                                disabled={loading}
                                onClick={() => setDeleteTarget(record)}
                              />
                            ) : null}
                          </td>
                        </tr>
                      ))}
                    </DataTableBody>
                  </DataTable>
                </div>
              ) : (
                <EmptyState resource="records" action="UPSERT an A record in this zone." />
              )}
            </>
          )}
        </Panel>
      </div>

      <FormDialog
        open={zoneOpen}
        onOpenChange={(open) => {
          setZoneOpen(open);
          if (!open) setZoneFormErr('');
        }}
        title="Create hosted zone"
        submitLabel="Create zone"
        busy={loading}
        onSubmit={() => handleCreateZone()}
      >
        <FormSection title="Zone">
          <Field fullWidth label="Zone name">
            <Input
              value={newZoneName}
              onChange={(e) => setNewZoneName(e.target.value)}
              placeholder="example.local"
              className="font-mono"
            />
          </Field>
          <Field fullWidth label="Comment (optional)">
            <Input value={newZoneComment} onChange={(e) => setNewZoneComment(e.target.value)} />
          </Field>
        </FormSection>
        {zoneFormErr ? <div className="inline-error">{zoneFormErr}</div> : null}
      </FormDialog>

      <FormDialog
        open={!!recordDlg}
        onOpenChange={(open) => {
          if (!open) {
            setRecordDlg('');
            setRecordFormErr('');
          }
        }}
        title={recordDlg === 'CNAME' ? 'UPSERT CNAME record' : 'UPSERT A record'}
        submitLabel="UPSERT"
        busy={loading}
        onSubmit={() => handleUpsertRecord()}
      >
        <FormSection title="Record">
          <Field fullWidth label="Record name">
            <Input value={recordName} onChange={(e) => setRecordName(e.target.value)} className="font-mono" />
          </Field>
          <Field fullWidth label={recordDlg === 'CNAME' ? 'CNAME target' : 'IPv4 value'}>
            <Input
              value={recordValue}
              onChange={(e) => setRecordValue(e.target.value)}
              placeholder={recordDlg === 'CNAME' ? 'target.example.local.' : '127.0.0.1'}
              className="font-mono"
            />
          </Field>
          <Field label="TTL">
            <Input value={recordTtl} onChange={(e) => setRecordTtl(e.target.value)} className="font-mono" />
          </Field>
        </FormSection>
        {recordFormErr ? <div className="inline-error">{recordFormErr}</div> : null}
      </FormDialog>

      <ConfirmDialog
        open={deleteTarget !== null}
        onOpenChange={(open) => {
          if (!open) setDeleteTarget(null);
        }}
        title="Delete record set"
        consequence={
          deleteTarget
            ? `Delete ${deleteTarget.type} record ${deleteTarget.name}? This cannot be undone.`
            : ''
        }
        confirmLabel="Delete record"
        tone="bad"
        busy={loading}
        onConfirm={() => void handleDeleteRecord()}
      />
    </>
  );
}
