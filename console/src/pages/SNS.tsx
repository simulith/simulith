import { useCallback, useEffect, useMemo, useState } from 'react';
import { toast } from 'sonner';
import { Input } from '@/components/ui/input';
import { Textarea } from '@/components/ui/textarea';
import {
  ActionButton,
  CodeBlock,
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
  Tabs,
} from '@/components/console-ui';
import { awsRegion } from '../config';
import { fetchSNSMessages, type SNSPublishPeek } from '../services/admin';
import { listFunctions } from '../services/lambda';
import { listQueues, simulithAccountId } from '../services/sqs';
import {
  createTopic,
  deleteTopic,
  getTopicAttributes,
  listSubscriptionsByTopic,
  listTopics,
  publishToTopic,
  setTopicAttribute,
  subscribeToTopic,
  unsubscribe,
  type SNSSubscriptionSummary,
  type SNSTopicSummary,
} from '../services/sns';

export default function SNSPage() {
  const [topics, setTopics] = useState<SNSTopicSummary[]>([]);
  const [subCountByArn, setSubCountByArn] = useState<Record<string, number>>({});
  const [filter, setFilter] = useState('');
  const [selectedArn, setSelectedArn] = useState('');
  const [subscriptions, setSubscriptions] = useState<SNSSubscriptionSummary[]>([]);
  const [messages, setMessages] = useState<SNSPublishPeek[]>([]);
  const [detailTab, setDetailTab] = useState('Subscriptions');
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const [createOpen, setCreateOpen] = useState(false);
  const [newTopicName, setNewTopicName] = useState('');
  const [newTopicType, setNewTopicType] = useState<'Standard' | 'FIFO'>('Standard');
  const [formError, setFormError] = useState<string | null>(null);
  const [subFilter, setSubFilter] = useState('');
  const [pubGroupId, setPubGroupId] = useState('');
  const [pubDedupId, setPubDedupId] = useState('');
  const [pubAttributes, setPubAttributes] = useState('');
  const [subscribeOpen, setSubscribeOpen] = useState(false);
  const [subProtocol, setSubProtocol] = useState('sqs');
  const [subEndpoint, setSubEndpoint] = useState('');
  const [queueNames, setQueueNames] = useState<string[]>([]);
  const [functionNames, setFunctionNames] = useState<string[]>([]);
  const [pubSubject, setPubSubject] = useState('');
  const [pubMessage, setPubMessage] = useState('');
  const [deleteTopicOpen, setDeleteTopicOpen] = useState(false);
  const [unsubscribeOpen, setUnsubscribeOpen] = useState(false);
  const [unsubscribeTarget, setUnsubscribeTarget] = useState<SNSSubscriptionSummary | null>(null);
  const [topicAttributes, setTopicAttributes] = useState<Record<string, string>>({});
  const [attrDisplayName, setAttrDisplayName] = useState('');
  const [attrContentBasedDedup, setAttrContentBasedDedup] = useState(false);

  const filteredTopics = useMemo(() => {
    const q = filter.trim().toLowerCase();
    if (!q) return topics;
    return topics.filter((t) => t.name.toLowerCase().includes(q));
  }, [topics, filter]);

  const loadTopics = useCallback(async () => {
    setError(null);
    setLoading(true);
    try {
      const listed = await listTopics();
      setTopics(listed);
      const counts: Record<string, number> = {};
      await Promise.all(
        listed.map(async (t) => {
          const subs = await listSubscriptionsByTopic(t.topicArn);
          counts[t.topicArn] = subs.length;
        }),
      );
      setSubCountByArn(counts);
      if (listed.length > 0 && !listed.some((t) => t.topicArn === selectedArn)) {
        setSelectedArn(listed[0].topicArn);
      }
      if (listed.length === 0) {
        setSelectedArn('');
        setSubscriptions([]);
        setMessages([]);
      }
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to list SNS topics');
      setTopics([]);
    } finally {
      setLoading(false);
    }
  }, [selectedArn]);

  const reloadTopicDetail = useCallback(async (topicArn: string) => {
    const [subs, peek] = await Promise.all([
      listSubscriptionsByTopic(topicArn),
      fetchSNSMessages(50, topicArn),
    ]);
    setSubscriptions(subs);
    setSubCountByArn((prev) => ({ ...prev, [topicArn]: subs.length }));
    setMessages(peek.messages ?? []);
  }, []);

  useEffect(() => {
    void loadTopics();
  }, [loadTopics]);

  useEffect(() => {
    void (async () => {
      try {
        const [queues, fns] = await Promise.all([listQueues(), listFunctions()]);
        setQueueNames(queues.map((q) => q.name));
        setFunctionNames(fns.map((f) => f.name));
      } catch {
        setQueueNames([]);
        setFunctionNames([]);
      }
    })();
  }, []);

  useEffect(() => {
    if (!selectedArn) {
      setSubscriptions([]);
      setMessages([]);
      return;
    }
    let cancelled = false;
    (async () => {
      setLoading(true);
      setError(null);
      try {
        await reloadTopicDetail(selectedArn);
      } catch (err) {
        if (cancelled) return;
        setSubscriptions([]);
        setMessages([]);
        setError(err instanceof Error ? err.message : 'Failed to load topic detail');
      } finally {
        if (!cancelled) setLoading(false);
      }
    })();
    return () => {
      cancelled = true;
    };
  }, [selectedArn, reloadTopicDetail]);

  const loadTopicAttributes = useCallback(async (topicArn: string) => {
    const attrs = await getTopicAttributes(topicArn);
    setTopicAttributes(attrs);
    setAttrDisplayName(attrs.DisplayName ?? '');
    setAttrContentBasedDedup(attrs.ContentBasedDeduplication === 'true');
  }, []);

  useEffect(() => {
    if (!selectedArn || detailTab !== 'Attributes') {
      if (detailTab !== 'Attributes') {
        setTopicAttributes({});
      }
      return;
    }
    let cancelled = false;
    (async () => {
      setLoading(true);
      setError(null);
      try {
        await loadTopicAttributes(selectedArn);
      } catch (err) {
        if (!cancelled) {
          setTopicAttributes({});
          setError(err instanceof Error ? err.message : 'Failed to load topic attributes');
        }
      } finally {
        if (!cancelled) setLoading(false);
      }
    })();
    return () => {
      cancelled = true;
    };
  }, [selectedArn, detailTab, loadTopicAttributes]);

  const selectedTopic = topics.find((t) => t.topicArn === selectedArn) ?? null;
  const selectedFifo = selectedTopic?.name.endsWith('.fifo') ?? false;

  async function handleSaveTopicAttributes() {
    if (!selectedArn) return;
    setLoading(true);
    setError(null);
    try {
      await setTopicAttribute(selectedArn, 'DisplayName', attrDisplayName.trim());
      if (selectedFifo) {
        await setTopicAttribute(
          selectedArn,
          'ContentBasedDeduplication',
          attrContentBasedDedup ? 'true' : 'false',
        );
      }
      toast.success('Topic attributes saved');
      await loadTopicAttributes(selectedArn);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to save topic attributes');
    } finally {
      setLoading(false);
    }
  }

  async function handleCreateTopic(): Promise<boolean> {
    const fifo = newTopicType === 'FIFO';
    let name = newTopicName.trim();
    if (!name) {
      setFormError('Topic name is required.');
      return false;
    }
    if (fifo && !name.endsWith('.fifo')) name += '.fifo';
    if (!fifo && name.endsWith('.fifo')) {
      setFormError('Standard topic names cannot end with .fifo.');
      return false;
    }
    setLoading(true);
    setFormError(null);
    setError(null);
    try {
      const arn = await createTopic(name, { fifo });
      toast.success(`Created topic ${name}`);
      setNewTopicName('');
      setNewTopicType('Standard');
      await loadTopics();
      setSelectedArn(arn);
      return true;
    } catch (err) {
      setFormError(err instanceof Error ? err.message : 'Failed to create topic');
      return false;
    } finally {
      setLoading(false);
    }
  }

  async function handleSubscribe(): Promise<boolean> {
    if (!selectedArn) return false;
    let endpoint = subEndpoint.trim();
    if (subProtocol === 'sqs' && endpoint && !endpoint.startsWith('arn:')) {
      endpoint = `arn:aws:sqs:${awsRegion}:${simulithAccountId}:${endpoint}`;
    }
    if (subProtocol === 'lambda' && endpoint && !endpoint.startsWith('arn:')) {
      endpoint = `arn:aws:lambda:${awsRegion}:${simulithAccountId}:function:${endpoint}`;
    }
    if (!endpoint) {
      setFormError('Subscription endpoint is required.');
      return false;
    }
    const policy = subFilter.trim();
    if (policy) {
      try {
        const parsed = JSON.parse(policy) as unknown;
        if (!parsed || typeof parsed !== 'object' || Array.isArray(parsed)) {
          setFormError('Filter policy must be a JSON object of string arrays.');
          return false;
        }
      } catch {
        setFormError('Filter policy must be valid JSON.');
        return false;
      }
    }
    setLoading(true);
    setFormError(null);
    setError(null);
    try {
      await subscribeToTopic(selectedArn, subProtocol, endpoint, policy);
      toast.success('Subscription created');
      setSubFilter('');
      await reloadTopicDetail(selectedArn);
      return true;
    } catch (err) {
      setFormError(err instanceof Error ? err.message : 'Failed to subscribe');
      return false;
    } finally {
      setLoading(false);
    }
  }

  async function handleDeleteTopic() {
    if (!selectedArn || !selectedTopic) return;
    setLoading(true);
    setError(null);
    try {
      await deleteTopic(selectedArn);
      toast.success(`Deleted topic ${selectedTopic.name}`);
      setDeleteTopicOpen(false);
      setSelectedArn('');
      await loadTopics();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to delete topic');
    } finally {
      setLoading(false);
    }
  }

  async function handleUnsubscribe() {
    if (!selectedArn || !unsubscribeTarget?.subscriptionArn) return;
    setLoading(true);
    setError(null);
    try {
      await unsubscribe(unsubscribeTarget.subscriptionArn);
      toast.success('Subscription removed');
      setUnsubscribeOpen(false);
      setUnsubscribeTarget(null);
      await reloadTopicDetail(selectedArn);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to unsubscribe');
    } finally {
      setLoading(false);
    }
  }

  async function handlePublish() {
    if (!selectedArn) return;
    if (!pubMessage.trim()) {
      toast.error('Enter a message body');
      return;
    }
    const fifo = selectedTopic?.name.endsWith('.fifo') ?? false;
    if (fifo && !pubGroupId.trim()) {
      setError('FIFO topics require a message group id.');
      return;
    }
    if (fifo && !pubDedupId.trim()) {
      setError('FIFO topics require a message deduplication id.');
      return;
    }
    let messageAttributes: Record<string, string> | undefined;
    if (pubAttributes.trim()) {
      try {
        const parsed = JSON.parse(pubAttributes) as unknown;
        if (!parsed || typeof parsed !== 'object' || Array.isArray(parsed)) {
          setError('Message attributes must be a JSON object of strings.');
          return;
        }
        messageAttributes = {};
        for (const [key, value] of Object.entries(parsed as Record<string, unknown>)) {
          if (typeof value !== 'string') {
            setError('Message attribute values must be strings.');
            return;
          }
          messageAttributes[key] = value;
        }
      } catch {
        setError('Message attributes must be valid JSON.');
        return;
      }
    }
    setLoading(true);
    setError(null);
    try {
      await publishToTopic(selectedArn, pubMessage, pubSubject, {
        messageGroupId: fifo ? pubGroupId : undefined,
        messageDeduplicationId: fifo ? pubDedupId : undefined,
        messageAttributes,
      });
      toast.success('Message published');
      await reloadTopicDetail(selectedArn);
      setDetailTab('Delivery log');
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to publish');
    } finally {
      setLoading(false);
    }
  }

  function topicType(name: string): string {
    return name.endsWith('.fifo') ? 'FIFO' : 'Standard';
  }

  function subscriptionStatus(sub: SNSSubscriptionSummary): 'Confirmed' | 'Pending confirmation' {
    return sub.subscriptionArn === 'PendingConfirmation'
      ? 'Pending confirmation'
      : 'Confirmed';
  }

  return (
    <>
      <PageHeader
        title="SNS"
        description="Create topics, manage subscriptions, and publish messages."
        actions={
          <ActionButton
            action="create"
            onClick={() => {
              setFormError(null);
              setCreateOpen(true);
            }}
          >
            Create topic
          </ActionButton>
        }
      />

      <Notice dismissible>
        Messages fan out to SQS and Lambda in this runtime. Email, HTTP, and SMS deliveries are
        simulated; nothing leaves this machine.
      </Notice>

      {error && (
        <Notice warning dismissible>
          {error}
        </Notice>
      )}

      <Panel title="Topics" actions={<span className="count">{topics.length}</span>}>
        <SearchInput value={filter} onChange={setFilter} placeholder="Filter topics…" />
        {filteredTopics.length ? (
          <div className="table-scroll">
            <DataTable>
              <DataTableHead>
                <tr>
                  <th>Name</th>
                  <th>Type</th>
                  <th>ARN</th>
                  <th>Subscriptions</th>
                </tr>
              </DataTableHead>
              <DataTableBody>
                {filteredTopics.map((t) => (
                  <tr
                    key={t.topicArn}
                    className={
                      selectedArn === t.topicArn ? 'clickable-row selected' : 'clickable-row'
                    }
                    onClick={() => setSelectedArn(t.topicArn)}
                  >
                    <td>
                      <code>{t.name}</code>
                    </td>
                    <td>{topicType(t.name)}</td>
                    <td className="max-w-md">
                      <code className="break-all">{t.topicArn}</code>
                    </td>
                    <td>{subCountByArn[t.topicArn] ?? '—'}</td>
                  </tr>
                ))}
              </DataTableBody>
            </DataTable>
          </div>
        ) : (
          <EmptyState resource="topics" action="Use Create topic to add one." />
        )}
      </Panel>

      {selectedTopic && (
        <Panel
          title={selectedTopic.name}
          actions={
            <ActionButton
              action="delete"
              iconOnly
              disabled={loading}
              title="Delete topic"
              aria-label="Delete topic"
              onClick={() => setDeleteTopicOpen(true)}
            />
          }
        >
          <div className="detail-grid">
            <CopyField label="ARN" value={selectedTopic.topicArn} />
            <DetailField label="Type">
              <code>{topicType(selectedTopic.name)}</code>
            </DetailField>
          </div>

          <Tabs
            tabs={['Subscriptions', 'Publish message', 'Delivery log', 'Attributes']}
            active={detailTab}
            onChange={setDetailTab}
          />

          {detailTab === 'Subscriptions' && (
            <>
              <div className="inline-actions mb-3">
                <ActionButton
                  action="create"
                  disabled={loading}
                  onClick={() => {
                    setFormError(null);
                    setSubscribeOpen(true);
                  }}
                >
                  Create subscription
                </ActionButton>
              </div>
              {subscriptions.length ? (
                <div className="table-scroll">
                  <DataTable>
                    <DataTableHead>
                      <tr>
                        <th>Protocol</th>
                        <th>Endpoint</th>
                        <th>Status</th>
                        <th>Filter policy</th>
                        <th aria-label="Actions" />
                      </tr>
                    </DataTableHead>
                    <DataTableBody>
                      {subscriptions.map((s) => (
                        <tr key={s.subscriptionArn}>
                          <td>{s.protocol.toUpperCase()}</td>
                          <td>
                            <code className="break-all">{s.endpoint}</code>
                          </td>
                          <td>
                            <StatusBadge
                              tone={subscriptionStatus(s) === 'Confirmed' ? 'ok' : 'warn'}
                            >
                              {subscriptionStatus(s)}
                            </StatusBadge>
                          </td>
                          <td>
                            <code>—</code>
                          </td>
                          <td>
                            <div className="inline-actions">
                              <ActionButton
                                action="delete"
                                iconOnly
                                disabled={loading}
                                title="Delete subscription"
                                aria-label="Delete subscription"
                                onClick={() => {
                                  setUnsubscribeTarget(s);
                                  setUnsubscribeOpen(true);
                                }}
                              />
                            </div>
                          </td>
                        </tr>
                      ))}
                    </DataTableBody>
                  </DataTable>
                </div>
              ) : (
                <EmptyState
                  resource="subscriptions"
                  action="Create a subscription to an SQS queue, Lambda function, email, or HTTP endpoint."
                />
              )}
            </>
          )}

          {detailTab === 'Publish message' && (
            <div className="action-panel">
              <h3 className="text-sm font-medium">Publish message</h3>
              <Field label="Subject (optional)">
                <Input value={pubSubject} onChange={(e) => setPubSubject(e.target.value)} />
              </Field>
              <Field label="Message body">
                <Textarea
                  rows={5}
                  className="font-mono text-sm"
                  value={pubMessage}
                  onChange={(e) => setPubMessage(e.target.value)}
                  placeholder='{"event":"created"}'
                />
              </Field>
              {selectedTopic?.name.endsWith('.fifo') && (
                <>
                  <Field label="Message group ID">
                    <Input value={pubGroupId} onChange={(e) => setPubGroupId(e.target.value)} />
                  </Field>
                  <Field label="Message deduplication id">
                    <Input value={pubDedupId} onChange={(e) => setPubDedupId(e.target.value)} />
                  </Field>
                </>
              )}
              <Field label="Message attributes (optional JSON)">
                <Textarea
                  rows={3}
                  className="font-mono text-sm"
                  value={pubAttributes}
                  onChange={(e) => setPubAttributes(e.target.value)}
                  placeholder='{"event":"created"}'
                />
              </Field>
              <ActionButton action="send" disabled={loading} onClick={() => void handlePublish()}>
                Publish message
              </ActionButton>
            </div>
          )}

          {detailTab === 'Delivery log' &&
            (messages.length ? (
              messages.map((m) => (
                <div className="action-panel" key={m.messageId}>
                  <h3 className="font-mono text-sm">
                    {m.messageId} · {m.publishedAt?.slice(11, 19) ?? '—'}
                  </h3>
                  <CodeBlock
                    value={{
                      Subject: m.subject || null,
                      Message: m.body,
                      Published: m.publishedAt ?? null,
                    }}
                  />
                </div>
              ))
            ) : (
              <EmptyState resource="published messages" action="Publish a message to see deliveries here." />
            ))}

          {detailTab === 'Attributes' && (
            <div className="panel-stack">
              <Panel title="Editable attributes" className="action-panel">
                <Field label="Display name" hint="Shown in SMS deliveries on AWS; stored locally in Simulith.">
                  <Input
                    value={attrDisplayName}
                    onChange={(e) => setAttrDisplayName(e.target.value)}
                    className="font-mono text-sm"
                  />
                </Field>
                {selectedFifo ? (
                  <Field label="Content-based deduplication">
                    <ConsoleSelect
                      value={attrContentBasedDedup ? 'true' : 'false'}
                      aria-label="Content-based deduplication"
                      onChange={(e) => setAttrContentBasedDedup(e.target.value === 'true')}
                    >
                      <option value="false">Disabled</option>
                      <option value="true">Enabled</option>
                    </ConsoleSelect>
                  </Field>
                ) : null}
                <ActionButton
                  action="save"
                  disabled={loading}
                  onClick={() => void handleSaveTopicAttributes()}
                >
                  Save attributes
                </ActionButton>
              </Panel>

              {Object.keys(topicAttributes).length ? (
                <div className="table-scroll">
                  <DataTable>
                    <DataTableHead>
                      <tr>
                        <th>Attribute</th>
                        <th>Value</th>
                      </tr>
                    </DataTableHead>
                    <DataTableBody>
                      {Object.entries(topicAttributes)
                        .sort(([a], [b]) => a.localeCompare(b))
                        .map(([key, value]) => (
                          <tr key={key}>
                            <td>
                              <code>{key}</code>
                            </td>
                            <td className="max-w-xl">
                              <code className="break-all whitespace-pre-wrap">{value || '—'}</code>
                            </td>
                          </tr>
                        ))}
                    </DataTableBody>
                  </DataTable>
                </div>
              ) : (
                <EmptyState resource="topic attributes" action="Select a topic to load GetTopicAttributes." />
              )}
            </div>
          )}
        </Panel>
      )}

      <FormDialog
        open={createOpen}
        onOpenChange={(open) => {
          setCreateOpen(open);
          if (!open) setFormError(null);
        }}
        title="Create topic"
        submitLabel="Create topic"
        busy={loading}
        onSubmit={() => handleCreateTopic()}
      >
        {formError && createOpen && <Notice warning>{formError}</Notice>}
        <FormSection title="Details">
          <Field label="Type">
            <ConsoleSelect
              value={newTopicType}
              aria-label="Topic type"
              onChange={(e) => setNewTopicType(e.target.value as 'Standard' | 'FIFO')}
            >
              <option value="Standard">Standard</option>
              <option value="FIFO">FIFO</option>
            </ConsoleSelect>
          </Field>
          <Field
            fullWidth
            label="Name"
            hint={newTopicType === 'FIFO' ? '.fifo is appended automatically' : undefined}
          >
            <Input
              value={newTopicName}
              onChange={(e) => setNewTopicName(e.target.value)}
              placeholder={newTopicType === 'FIFO' ? 'my-topic' : 'my-topic'}
            />
          </Field>
        </FormSection>
      </FormDialog>

      <FormDialog
        open={subscribeOpen}
        onOpenChange={(open) => {
          setSubscribeOpen(open);
          if (!open) setFormError(null);
        }}
        title={`Create subscription on ${selectedTopic?.name ?? 'topic'}`}
        submitLabel="Create"
        busy={loading}
        onSubmit={() => handleSubscribe()}
      >
        {formError && subscribeOpen && <Notice warning>{formError}</Notice>}
        <FormSection title="Subscription">
          <Field label="Protocol">
            <ConsoleSelect
              value={subProtocol}
              aria-label="Protocol"
              onChange={(e) => {
                const v = e.target.value;
                setSubProtocol(v);
                if (v === 'sqs') setSubEndpoint(queueNames[0] ?? '');
                else if (v === 'lambda') setSubEndpoint(functionNames[0] ?? '');
                else setSubEndpoint('');
              }}
            >
              <option value="sqs">sqs</option>
              <option value="lambda">lambda</option>
              <option value="email">email</option>
              <option value="http">http</option>
              <option value="https">https</option>
            </ConsoleSelect>
          </Field>
          <Field fullWidth label="Endpoint">
            {subProtocol === 'sqs' ? (
              <ConsoleSelect
                value={subEndpoint}
                aria-label="SQS queue"
                onChange={(e) => setSubEndpoint(e.target.value)}
              >
                <option value="">Select queue</option>
                {queueNames.map((n) => (
                  <option key={n} value={n}>
                    {n}
                  </option>
                ))}
              </ConsoleSelect>
            ) : subProtocol === 'lambda' ? (
              <ConsoleSelect
                value={subEndpoint}
                aria-label="Lambda function"
                onChange={(e) => setSubEndpoint(e.target.value)}
              >
                <option value="">Select function</option>
                {functionNames.map((n) => (
                  <option key={n} value={n}>
                    {n}
                  </option>
                ))}
              </ConsoleSelect>
            ) : (
              <Input
                value={subEndpoint}
                onChange={(e) => setSubEndpoint(e.target.value)}
                placeholder={
                  subProtocol === 'email' ? 'dev@example.com' : 'https://example.local/hook'
                }
              />
            )}
          </Field>
          <Field fullWidth label="Filter policy (optional JSON)">
            <Textarea
              rows={3}
              className="font-mono text-sm"
              value={subFilter}
              onChange={(e) => setSubFilter(e.target.value)}
              placeholder='{"event":["created"]}'
            />
          </Field>
        </FormSection>
      </FormDialog>

      <ConfirmDialog
        open={deleteTopicOpen}
        onOpenChange={setDeleteTopicOpen}
        title="Delete topic?"
        consequence={
          selectedTopic
            ? `Permanently delete topic "${selectedTopic.name}" and its subscriptions?`
            : ''
        }
        confirmLabel="Delete topic"
        tone="bad"
        busy={loading}
        onConfirm={() => void handleDeleteTopic()}
      />

      <ConfirmDialog
        open={unsubscribeOpen}
        onOpenChange={(open) => {
          setUnsubscribeOpen(open);
          if (!open) setUnsubscribeTarget(null);
        }}
        title="Delete subscription?"
        consequence={
          unsubscribeTarget
            ? `${unsubscribeTarget.endpoint} stops receiving messages from this topic.`
            : ''
        }
        confirmLabel="Delete"
        tone="bad"
        busy={loading}
        onConfirm={() => void handleUnsubscribe()}
      />
    </>
  );
}
