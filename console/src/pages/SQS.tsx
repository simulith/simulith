import { useCallback, useEffect, useMemo, useState } from 'react';
import { Link } from 'react-router-dom';
import { toast } from 'sonner';
import { Input } from '@/components/ui/input';
import { Textarea } from '@/components/ui/textarea';
import {
  ActionButton,
  Callout,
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
  Tabs,
} from '@/components/console-ui';
import { fetchQueuePeek, type PeekMessage } from '../services/admin';
import { listEventSourceMappings, listFunctions } from '../services/lambda';
import {
  changeMessageVisibility,
  createQueue,
  deleteMessage,
  deleteQueue,
  dlqNameFromArn,
  getQueueAttributes,
  listQueues,
  purgeQueue,
  receiveMessages,
  sendMessage,
  setQueueAttributes,
  sqsQueueArn,
  startDlqRedrive,
  type QueueAttributes,
  type QueueInfo,
  type ReceivedMessage,
} from '../services/sqs';

type InflightMessage = ReceivedMessage & { visibleAgainAt: number };

type QueueForm = {
  name: string;
  queueType: 'Standard' | 'FIFO';
  visibility: string;
  retention: string;
  delay: string;
  dlqName: string;
  maxReceive: string;
};

const defaultForm = (): QueueForm => ({
  name: '',
  queueType: 'Standard',
  visibility: '30',
  retention: '345600',
  delay: '0',
  dlqName: '',
  maxReceive: '3',
});

/** Peek + approximate counts for the selected queue (Send and receive tab). */
const PEEK_AUTO_REFRESH_MS = 10_000;
const PEEK_AUTO_REFRESH_MS_LAMBDA_POLLING = 5_000;

function queueTypeLabel(name: string, attrs?: QueueAttributes): 'Standard' | 'FIFO' {
  if (attrs?.fifo || name.endsWith('.fifo')) return 'FIFO';
  return 'Standard';
}

function validateQueueForm(
  form: QueueForm,
  mode: 'create' | 'edit',
  existingNames: string[],
): string | null {
  let name = form.name.trim();
  if (mode === 'create') {
    if (form.queueType === 'FIFO' && !name.endsWith('.fifo')) {
      name = `${name}.fifo`;
    }
    if (!/^[\w-]{1,80}(\.fifo)?$/.test(name)) {
      return 'Name: up to 80 letters, numbers, hyphens, underscores.';
    }
    if (existingNames.includes(name)) {
      return `Queue ${name} already exists.`;
    }
  }
  const visibility = Number(form.visibility);
  const retention = Number(form.retention);
  const delay = Number(form.delay);
  if (visibility < 0 || visibility > 43200) {
    return 'Visibility timeout must be 0–43200 seconds.';
  }
  if (retention < 60 || retention > 1209600) {
    return 'Message retention must be 60–1209600 seconds.';
  }
  if (delay < 0 || delay > 900) {
    return 'Delivery delay must be 0–900 seconds.';
  }
  if (form.dlqName) {
    const maxReceive = Number(form.maxReceive);
    if (!Number.isFinite(maxReceive) || maxReceive < 1) {
      return 'Maximum receives must be at least 1 when a dead-letter queue is set.';
    }
  }
  return null;
}

export default function SQSPage() {
  const [queues, setQueues] = useState<QueueInfo[]>([]);
  const [attrsByUrl, setAttrsByUrl] = useState<Record<string, QueueAttributes>>({});
  const [filter, setFilter] = useState('');
  const [selectedUrl, setSelectedUrl] = useState('');
  const [tab, setTab] = useState('Send and receive');
  const [peekMessages, setPeekMessages] = useState<PeekMessage[]>([]);
  const [inflight, setInflight] = useState<InflightMessage[]>([]);
  const [tick, setTick] = useState(Date.now());
  const [sendBody, setSendBody] = useState('{"event":"created"}');
  const [sendGroupId, setSendGroupId] = useState('default');
  const [pollMax, setPollMax] = useState('1');
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [formDialog, setFormDialog] = useState<'create' | 'edit' | ''>('');
  const [form, setForm] = useState<QueueForm>(defaultForm());
  const [formErr, setFormErr] = useState('');
  const [purgeDialog, setPurgeDialog] = useState(false);
  const [deleteQueueDialog, setDeleteQueueDialog] = useState(false);
  const [redriveDestArn, setRedriveDestArn] = useState('');
  const [activeEsms, setActiveEsms] = useState<{ functionName: string }[]>([]);

  const selected = queues.find((q) => q.url === selectedUrl);
  const selectedAttrs = selected ? attrsByUrl[selected.url] : undefined;

  useEffect(() => {
    if (!selected) {
      setActiveEsms([]);
      return;
    }
    let cancelled = false;
    const queueName = selected.name;
    const queueArn = selectedAttrs?.queueArn ?? sqsQueueArn(queueName);
    void (async () => {
      try {
        const fns = await listFunctions();
        const groups = await Promise.all(
          fns.map(async (fn) => {
            const mappings = await listEventSourceMappings(fn.name);
            return mappings
              .filter(
                (mapping) =>
                  mapping.enabled &&
                  mapping.sourceType === 'SQS' &&
                  (mapping.eventSourceArn === queueArn ||
                    mapping.eventSourceArn.endsWith(`:${queueName}`)),
              )
              .map(() => ({ functionName: fn.name }));
          }),
        );
        if (!cancelled) setActiveEsms(groups.flat());
      } catch {
        if (!cancelled) setActiveEsms([]);
      }
    })();
    return () => {
      cancelled = true;
    };
  }, [selected, selectedAttrs?.queueArn]);

  const filteredQueues = useMemo(() => {
    const q = filter.trim().toLowerCase();
    if (!q) return queues;
    return queues.filter((item) => item.name.toLowerCase().includes(q));
  }, [queues, filter]);

  const refreshAttributes = useCallback(async (list: QueueInfo[]) => {
    const entries = await Promise.all(
      list.map(async (q) => {
        try {
          const attrs = await getQueueAttributes(q.url);
          return [q.url, attrs] as const;
        } catch {
          return [q.url, parseQueueAttributesFallback(q.name)] as const;
        }
      }),
    );
    setAttrsByUrl(Object.fromEntries(entries));
  }, []);

  function parseQueueAttributesFallback(name: string): QueueAttributes {
    return {
      queueArn: sqsQueueArn(name),
      visibilityTimeout: 30,
      delaySeconds: 0,
      messageRetentionPeriod: 345600,
      maximumMessageSize: 262144,
      approximateMessages: 0,
      approximateNotVisible: 0,
      approximateDelayed: 0,
      fifo: name.endsWith('.fifo'),
    };
  }

  const loadQueues = useCallback(async () => {
    setError(null);
    setLoading(true);
    try {
      const list = await listQueues();
      setQueues(list);
      await refreshAttributes(list);
      if (list.length > 0 && !list.some((item) => item.url === selectedUrl)) {
        setSelectedUrl(list[0].url);
      }
      if (list.length === 0) {
        setSelectedUrl('');
        setPeekMessages([]);
        setInflight([]);
      }
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to list queues');
      setQueues([]);
      setAttrsByUrl({});
    } finally {
      setLoading(false);
    }
  }, [selectedUrl, refreshAttributes]);

  const loadPeek = useCallback(async (queueName: string) => {
    try {
      const peek = await fetchQueuePeek(queueName);
      setPeekMessages(peek.messages ?? []);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to peek messages');
      setPeekMessages([]);
    }
  }, []);

  const reloadSelected = useCallback(async () => {
    if (!selected) return;
    const attrs = await getQueueAttributes(selected.url);
    setAttrsByUrl((prev) => ({ ...prev, [selected.url]: attrs }));
    await loadPeek(selected.name);
  }, [selected, loadPeek]);

  useEffect(() => {
    void loadQueues();
  }, [loadQueues]);

  useEffect(() => {
    if (selected) {
      void loadPeek(selected.name);
      setInflight([]);
      setTab('Send and receive');
    }
  }, [selected?.url, loadPeek, selected]);

  useEffect(() => {
    const t = window.setInterval(() => setTick(Date.now()), 1000);
    return () => window.clearInterval(t);
  }, []);

  useEffect(() => {
    const expired = inflight.filter((m) => m.visibleAgainAt <= tick);
    if (!expired.length) return;
    setInflight((cur) => cur.filter((m) => m.visibleAgainAt > tick));
    if (selected) {
      void reloadSelected();
    }
  }, [tick, inflight, selected, reloadSelected]);

  useEffect(() => {
    if (!selected || tab !== 'Send and receive') return;
    const ms =
      activeEsms.length > 0 ? PEEK_AUTO_REFRESH_MS_LAMBDA_POLLING : PEEK_AUTO_REFRESH_MS;
    const id = window.setInterval(() => {
      if (document.visibilityState !== 'visible' || loading) return;
      void reloadSelected();
    }, ms);
    return () => window.clearInterval(id);
  }, [selected, tab, activeEsms.length, loading, reloadSelected]);

  const dlqSources = useMemo(() => {
    if (!selectedAttrs?.queueArn) return [];
    return queues.filter((q) => {
      const attrs = attrsByUrl[q.url];
      return attrs?.redrivePolicy?.deadLetterTargetArn === selectedAttrs.queueArn;
    });
  }, [queues, attrsByUrl, selectedAttrs?.queueArn]);

  useEffect(() => {
    if (dlqSources.length === 0) {
      setRedriveDestArn('');
      return;
    }
    const firstArn = attrsByUrl[dlqSources[0].url]?.queueArn ?? sqsQueueArn(dlqSources[0].name);
    setRedriveDestArn((cur) => {
      if (cur && dlqSources.some((s) => (attrsByUrl[s.url]?.queueArn ?? sqsQueueArn(s.name)) === cur)) {
        return cur;
      }
      return firstArn;
    });
  }, [dlqSources, attrsByUrl]);

  const queueInflight = inflight;

  async function handleStartDlqRedrive() {
    if (!selected || !selectedAttrs?.queueArn) return;
    setLoading(true);
    try {
      const dest = dlqSources.length > 1 ? redriveDestArn : undefined;
      const handle = await startDlqRedrive(selectedAttrs.queueArn, dest);
      toast.success(
        handle ? `DLQ redrive started (task ${handle.slice(0, 8)}…)` : 'DLQ redrive completed',
      );
      await reloadSelected();
      await refreshAttributes(queues);
    } catch (err) {
      toast.error(err instanceof Error ? err.message : 'DLQ redrive failed');
    } finally {
      setLoading(false);
    }
  }

  async function handleSend() {
    if (!selected || !sendBody.trim()) {
      toast.error('Enter a message body');
      return;
    }
    const isFifo = queueTypeLabel(selected.name, selectedAttrs) === 'FIFO';
    if (isFifo && !sendGroupId.trim()) {
      toast.error('Message group ID is required for FIFO queues');
      return;
    }
    setLoading(true);
    setError(null);
    try {
      const dedupId =
        typeof crypto !== 'undefined' && crypto.randomUUID
          ? crypto.randomUUID()
          : `${Date.now()}-${Math.random()}`;
      await sendMessage(
        selected.url,
        sendBody,
        isFifo
          ? { messageGroupId: sendGroupId.trim(), messageDeduplicationId: dedupId }
          : undefined,
      );
      toast.success('Message sent');
      await reloadSelected();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to send message');
    } finally {
      setLoading(false);
    }
  }

  async function handlePoll() {
    if (!selected || !selectedAttrs) return;
    const max = Math.min(10, Math.max(1, Number.parseInt(pollMax, 10) || 1));
    setLoading(true);
    setError(null);
    try {
      const msgs = await receiveMessages(selected.url, max);
      if (!msgs.length) {
        toast.error('No messages available');
        return;
      }
      const deadline = Date.now() + selectedAttrs.visibilityTimeout * 1000;
      setInflight((cur) => [
        ...cur,
        ...msgs.map((m) => ({ ...m, visibleAgainAt: deadline })),
      ]);
      toast.success(`Received ${msgs.length} message(s)`);
      await reloadSelected();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to receive messages');
    } finally {
      setLoading(false);
    }
  }

  async function handleDeleteInflight(msg: InflightMessage) {
    if (!selected) return;
    setLoading(true);
    try {
      await deleteMessage(selected.url, msg.receiptHandle);
      setInflight((cur) => cur.filter((m) => m.receiptHandle !== msg.receiptHandle));
      toast.success('Message deleted');
      await reloadSelected();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to delete message');
    } finally {
      setLoading(false);
    }
  }

  async function handleReturnInflight(msg: InflightMessage) {
    if (!selected) return;
    setLoading(true);
    try {
      await changeMessageVisibility(selected.url, msg.receiptHandle, 0);
      setInflight((cur) => cur.filter((m) => m.receiptHandle !== msg.receiptHandle));
      toast.success('Returned to queue');
      await reloadSelected();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to return message');
    } finally {
      setLoading(false);
    }
  }

  async function handlePurge() {
    if (!selected) return;
    setLoading(true);
    try {
      await purgeQueue(selected.url);
      toast.success('Queue purged');
      setInflight([]);
      await reloadSelected();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to purge queue');
    } finally {
      setLoading(false);
      setPurgeDialog(false);
    }
  }

  async function handleDeleteQueue() {
    if (!selected) return;
    setLoading(true);
    try {
      await deleteQueue(selected.url);
      toast.success('Queue deleted');
      setDeleteQueueDialog(false);
      setSelectedUrl('');
      await loadQueues();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to delete queue');
    } finally {
      setLoading(false);
    }
  }

  function openEditDialog() {
    if (!selected || !selectedAttrs) return;
    const dlqArn = selectedAttrs.redrivePolicy?.deadLetterTargetArn;
    setForm({
      name: selected.name,
      queueType: queueTypeLabel(selected.name, selectedAttrs),
      visibility: String(selectedAttrs.visibilityTimeout),
      retention: String(selectedAttrs.messageRetentionPeriod),
      delay: String(selectedAttrs.delaySeconds),
      dlqName: dlqArn ? dlqNameFromArn(dlqArn) : '',
      maxReceive: String(selectedAttrs.redrivePolicy?.maxReceiveCount ?? 3),
    });
    setFormErr('');
    setFormDialog('edit');
  }

  async function submitQueueForm(): Promise<boolean> {
    const mode = formDialog === 'create' ? 'create' : 'edit';
    const validation = validateQueueForm(
      form,
      mode,
      queues.map((q) => q.name),
    );
    if (validation) {
      setFormErr(validation);
      return false;
    }
    setLoading(true);
    setFormErr('');
    try {
      let name = form.name.trim();
      if (mode === 'create' && form.queueType === 'FIFO' && !name.endsWith('.fifo')) {
        name = `${name}.fifo`;
      }
      const redrive =
        form.dlqName.trim() !== ''
          ? {
              deadLetterTargetArn: sqsQueueArn(form.dlqName.trim()),
              maxReceiveCount: Number(form.maxReceive) || 3,
            }
          : undefined;
      const numeric = {
        visibilityTimeout: Number(form.visibility),
        messageRetentionPeriod: Number(form.retention),
        delaySeconds: Number(form.delay),
        redrivePolicy: redrive,
        fifo: mode === 'create' && form.queueType === 'FIFO',
      };
      if (mode === 'create') {
        const url = await createQueue(name, numeric);
        toast.success(`Queue ${name} created`);
        setSelectedUrl(url);
        await loadQueues();
      } else if (selected) {
        await setQueueAttributes(selected.url, numeric);
        toast.success('Queue attributes saved');
        await reloadSelected();
        await refreshAttributes(queues);
      }
      return true;
    } catch (err) {
      setFormErr(err instanceof Error ? err.message : 'Failed to save queue');
      return false;
    } finally {
      setLoading(false);
    }
  }

  const dlqDisplay = (q: QueueInfo) => {
    const policy = attrsByUrl[q.url]?.redrivePolicy;
    return policy ? dlqNameFromArn(policy.deadLetterTargetArn) : '—';
  };

  return (
    <>
      <PageHeader
        title="SQS"
        description="Create queues, configure attributes, and send, receive, and delete messages."
        actions={
          <ActionButton
            action="create"
            onClick={() => {
              setForm(defaultForm());
              setFormErr('');
              setFormDialog('create');
            }}
          >
            Create queue
          </ActionButton>
        }
      />

      <Notice dismissible>
        Peek uses the Simulith admin API (non-destructive). Received messages stay hidden until
        deleted, returned, or the visibility timeout expires. Simulith does not auto-move messages to
        a DLQ on max receives yet; use DLQ redrive to move visible messages back to a source queue.
      </Notice>

      {error && (
        <Notice warning dismissible>
          {error}
        </Notice>
      )}

      <Panel title="Queues" actions={<span className="count">{queues.length}</span>}>
        <SearchInput value={filter} onChange={setFilter} placeholder="Filter queues…" />
        {filteredQueues.length ? (
          <div className="table-scroll">
            <DataTable>
              <DataTableHead>
                <tr>
                  <th>Name</th>
                  <th>Type</th>
                  <th>Messages available</th>
                  <th>In flight</th>
                  <th>Dead-letter queue</th>
                </tr>
              </DataTableHead>
              <DataTableBody>
                {filteredQueues.map((q) => {
                  const attrs = attrsByUrl[q.url];
                  const isSel = q.url === selectedUrl;
                  return (
                    <tr
                      key={q.url}
                      className={isSel ? 'clickable-row selected' : 'clickable-row'}
                      onClick={() => setSelectedUrl(q.url)}
                    >
                      <td>
                        <code>{q.name}</code>
                      </td>
                      <td>{queueTypeLabel(q.name, attrs)}</td>
                      <td>{attrs?.approximateMessages ?? '—'}</td>
                      <td>{attrs?.approximateNotVisible ?? '—'}</td>
                      <td>{dlqDisplay(q)}</td>
                    </tr>
                  );
                })}
              </DataTableBody>
            </DataTable>
          </div>
        ) : (
          <EmptyState resource="queues" action="Use Create queue to add one." />
        )}
      </Panel>

      {selected && (
        <Panel
          title={selected.name}
          actions={
            <div className="inline-actions">
              <ActionButton action="edit" disabled={loading} onClick={openEditDialog}>
                Edit
              </ActionButton>
              <ActionButton
                action="purge"
                disabled={loading}
                onClick={() => setPurgeDialog(true)}
              >
                Purge
              </ActionButton>
              <ActionButton
                action="delete"
                iconOnly
                disabled={loading}
                title="Delete queue"
                aria-label="Delete queue"
                onClick={() => setDeleteQueueDialog(true)}
              />
            </div>
          }
        >
          {activeEsms.length > 0 && (
            <Callout>
              Lambda {activeEsms.map((item) => item.functionName).join(', ')} is polling this queue
              and may drain messages before you receive them.{' '}
              <Link
                className="underline"
                to={`/lambda?function=${encodeURIComponent(activeEsms[0]!.functionName)}&tab=Triggers`}
              >
                Lambda triggers
              </Link>
            </Callout>
          )}
          <Tabs
            tabs={['Send and receive', 'Details', 'Dead-letter queue']}
            active={tab}
            onChange={setTab}
          />

          {tab === 'Details' && selectedAttrs && (
            <div className="detail-grid">
              <CopyField label="URL" value={selected.url} />
              <CopyField label="ARN" value={selectedAttrs.queueArn} />
              <DetailField label="Type">
                <code>{queueTypeLabel(selected.name, selectedAttrs)}</code>
              </DetailField>
              <DetailField label="Visibility timeout">
                <code>{selectedAttrs.visibilityTimeout} s</code>
              </DetailField>
              <DetailField label="Message retention">
                <code>{Math.round(selectedAttrs.messageRetentionPeriod / 86400)} days</code>
              </DetailField>
              <DetailField label="Delivery delay">
                <code>{selectedAttrs.delaySeconds} s</code>
              </DetailField>
              <DetailField label="Maximum message size">
                <code>{Math.round(selectedAttrs.maximumMessageSize / 1024)} KB</code>
              </DetailField>
            </div>
          )}

          {tab === 'Dead-letter queue' && (
            <>
              {dlqSources.length > 0 && (
                <div className="action-panel">
                  <h3 className="text-sm font-medium">
                    This queue is the dead-letter queue for{' '}
                    {dlqSources.map((s) => s.name).join(', ')}
                  </h3>
                  <p className="text-sm text-muted-foreground">
                    {selectedAttrs?.approximateMessages ?? 0} message(s) available for redrive.
                  </p>
                  {dlqSources.length > 1 ? (
                    <Field label="Redrive destination">
                      <ConsoleSelect
                        value={redriveDestArn}
                        aria-label="Redrive destination"
                        className="w-full max-w-md"
                        onChange={(e) => setRedriveDestArn(e.target.value)}
                      >
                        {dlqSources.map((s) => {
                          const arn = attrsByUrl[s.url]?.queueArn ?? sqsQueueArn(s.name);
                          return (
                            <option key={s.url} value={arn}>
                              {s.name}
                            </option>
                          );
                        })}
                      </ConsoleSelect>
                    </Field>
                  ) : null}
                  <ActionButton
                    action="run"
                    disabled={loading || (selectedAttrs?.approximateMessages ?? 0) === 0}
                    onClick={() => void handleStartDlqRedrive()}
                  >
                    Start DLQ redrive
                  </ActionButton>
                </div>
              )}
              {selectedAttrs?.redrivePolicy ? (
                <div className="detail-grid">
                  <DetailField label="Dead-letter queue">
                    <code>{dlqNameFromArn(selectedAttrs.redrivePolicy.deadLetterTargetArn)}</code>
                  </DetailField>
                  <DetailField label="Maximum receives">
                    <code>{selectedAttrs.redrivePolicy.maxReceiveCount}</code>
                  </DetailField>
                </div>
              ) : (
                !dlqSources.length && (
                  <EmptyState
                    resource="dead-letter queue"
                    action="Edit the queue to choose a dead-letter queue and maximum receives."
                  />
                )
              )}
            </>
          )}

          {tab === 'Send and receive' && (
            <>
              <div className="action-panel">
                <h3 className="text-sm font-medium">Send message</h3>
                <Textarea
                  rows={3}
                  className="font-mono text-sm"
                  value={sendBody}
                  onChange={(e) => setSendBody(e.target.value)}
                  placeholder='{"event":"created"}'
                />
                {queueTypeLabel(selected.name, selectedAttrs) === 'FIFO' ? (
                  <Field label="Message group ID" hint="Required for FIFO sends">
                    <Input
                      value={sendGroupId}
                      onChange={(e) => setSendGroupId(e.target.value)}
                      placeholder="default"
                    />
                  </Field>
                ) : null}
                <ActionButton
                  action="send"
                  disabled={loading || !sendBody.trim()}
                  onClick={() => void handleSend()}
                >
                  Send message
                </ActionButton>
              </div>

              <div className="action-panel">
                <h3 className="text-sm font-medium">Receive messages</h3>
                <div className="form-row flex flex-wrap items-end gap-3">
                  <Field label="Maximum messages (1–10)">
                    <Input
                      type="number"
                      min={1}
                      max={10}
                      value={pollMax}
                      onChange={(e) => setPollMax(e.target.value)}
                      className="w-28"
                    />
                  </Field>
                  <ActionButton action="run" disabled={loading} onClick={() => void handlePoll()}>
                    Poll for messages
                  </ActionButton>
                </div>
                {queueInflight.length ? (
                  <div className="table-scroll mt-3">
                    <DataTable>
                      <DataTableHead>
                        <tr>
                          <th>Body</th>
                          <th>Receipt handle</th>
                          <th>Receives</th>
                          <th>Visible again in</th>
                          <th aria-label="Actions" />
                        </tr>
                      </DataTableHead>
                      <DataTableBody>
                        {queueInflight.map((m) => (
                          <tr key={m.receiptHandle}>
                            <td className="max-w-xs break-all font-mono text-xs">{m.body}</td>
                            <td className="max-w-[8rem] truncate font-mono text-xs">
                              {m.receiptHandle}
                            </td>
                            <td>{m.receiveCount}</td>
                            <td>{Math.max(0, Math.ceil((m.visibleAgainAt - tick) / 1000))} s</td>
                            <td>
                              <div className="inline-actions">
                                <ActionButton
                                  action="delete"
                                  iconOnly
                                  disabled={loading}
                                  title="Delete message"
                                  aria-label="Delete message"
                                  onClick={() => void handleDeleteInflight(m)}
                                />
                                <ActionButton
                                  action="restore"
                                  disabled={loading}
                                  onClick={() => void handleReturnInflight(m)}
                                >
                                  Return
                                </ActionButton>
                              </div>
                            </td>
                          </tr>
                        ))}
                      </DataTableBody>
                    </DataTable>
                  </div>
                ) : (
                  <p className="text-sm text-muted-foreground">
                    Received messages stay hidden for the visibility timeout; delete them before it
                    expires or they become visible again (Simulith does not auto-move to DLQ yet).
                  </p>
                )}
              </div>

              <Panel title="Available messages (peek)">
                {peekMessages.length ? (
                  <div className="table-scroll">
                    <DataTable>
                      <DataTableHead>
                        <tr>
                          <th>Message ID</th>
                          <th>Body</th>
                          <th>Receive count</th>
                        </tr>
                      </DataTableHead>
                      <DataTableBody>
                        {peekMessages.map((m) => (
                          <tr key={m.messageId}>
                            <td className="font-mono text-xs">{m.messageId.slice(0, 13)}</td>
                            <td className="break-all font-mono text-xs">{m.body}</td>
                            <td>{m.receiveCount ?? 0}</td>
                          </tr>
                        ))}
                      </DataTableBody>
                    </DataTable>
                  </div>
                ) : (
                  <EmptyState resource="messages" action="Send a message to this queue." />
                )}
              </Panel>
            </>
          )}
        </Panel>
      )}

      <FormDialog
        open={formDialog !== ''}
        onOpenChange={(open) => {
          if (!open) setFormDialog('');
        }}
        title={formDialog === 'create' ? 'Create queue' : `Edit ${selected?.name ?? 'queue'}`}
        submitLabel={formDialog === 'create' ? 'Create queue' : 'Save'}
        busy={loading}
        onSubmit={() => submitQueueForm()}
      >
        {formDialog === 'create' && (
          <FormSection title="Details">
            <Field label="Type">
              <ConsoleSelect
                value={form.queueType}
                aria-label="Queue type"
                onChange={(e) =>
                  setForm((f) => ({ ...f, queueType: e.target.value as 'Standard' | 'FIFO' }))
                }
              >
                <option value="Standard">Standard</option>
                <option value="FIFO">FIFO</option>
              </ConsoleSelect>
            </Field>
            <Field
              fullWidth
              label="Name"
              hint={form.queueType === 'FIFO' ? '.fifo is appended automatically' : undefined}
            >
              <Input
                value={form.name}
                onChange={(e) => setForm((f) => ({ ...f, name: e.target.value }))}
                placeholder="my-queue"
              />
            </Field>
          </FormSection>
        )}
        <FormSection title="Configuration">
          <Field label="Visibility timeout (seconds)">
            <Input
              type="number"
              value={form.visibility}
              onChange={(e) => setForm((f) => ({ ...f, visibility: e.target.value }))}
            />
          </Field>
          <Field label="Message retention period (seconds)">
            <Input
              type="number"
              value={form.retention}
              onChange={(e) => setForm((f) => ({ ...f, retention: e.target.value }))}
            />
          </Field>
          <Field label="Delivery delay (seconds)">
            <Input
              type="number"
              value={form.delay}
              onChange={(e) => setForm((f) => ({ ...f, delay: e.target.value }))}
            />
          </Field>
        </FormSection>
        <FormSection title="Dead-letter queue">
          <Field label="Dead-letter queue">
            <ConsoleSelect
              value={form.dlqName}
              aria-label="Dead-letter queue"
              onChange={(e) => setForm((f) => ({ ...f, dlqName: e.target.value }))}
            >
              <option value="">—</option>
              {queues
                .filter((q) => q.url !== selectedUrl || formDialog === 'create')
                .map((q) => (
                  <option key={q.url} value={q.name}>
                    {q.name}
                  </option>
                ))}
            </ConsoleSelect>
          </Field>
          {form.dlqName ? (
            <Field label="Maximum receives">
              <Input
                type="number"
                value={form.maxReceive}
                onChange={(e) => setForm((f) => ({ ...f, maxReceive: e.target.value }))}
              />
            </Field>
          ) : null}
        </FormSection>
        {formErr ? <div className="inline-error text-sm text-destructive">{formErr}</div> : null}
      </FormDialog>

      <ConfirmDialog
        open={purgeDialog}
        title={`Purge ${selected?.name ?? 'queue'}?`}
        consequence="All messages in the queue are deleted permanently."
        confirmLabel="Purge"
        tone="warn"
        busy={loading}
        onConfirm={() => void handlePurge()}
        onOpenChange={setPurgeDialog}
      />
      <ConfirmDialog
        open={deleteQueueDialog}
        title={`Delete queue ${selected?.name ?? ''}?`}
        consequence="The queue and all its messages are removed."
        confirmLabel="Delete"
        tone="bad"
        busy={loading}
        onConfirm={() => void handleDeleteQueue()}
        onOpenChange={setDeleteQueueDialog}
      />
    </>
  );
}
