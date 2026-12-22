import { useCallback, useEffect, useState } from 'react';
import { toast } from 'sonner';
import { Input } from '@/components/ui/input';
import { Textarea } from '@/components/ui/textarea';
import {
  ActionButton,
  CodeBlock,
  ConfirmDialog,
  ConsoleSelect,
  DataTable,
  DataTableBody,
  DataTableHead,
  EmptyState,
  Field,
  FormDialog,
  FormSection,
  Notice,
  PageHeader,
  Panel,
  StatusBadge,
  Tabs,
} from '@/components/console-ui';
import { deleteSESOutboxMessage, fetchSESOutbox, type SESOutboxMessage } from '../services/admin';
import {
  createTemplate,
  deleteIdentity,
  deleteTemplate,
  getIdentityVerification,
  getTemplate,
  listIdentities,
  listTemplates,
  sendEmail,
  sendTemplatedEmail,
  updateTemplate,
  verifyEmailIdentity,
  type SESTemplateSummary,
} from '../services/ses';

const DEFAULT_TEMPLATE_DATA = '{\n  "name": "console"\n}';

function parseAddressList(raw: string): string[] {
  return raw
    .split(/[,;\s]+/)
    .map((s) => s.trim())
    .filter(Boolean);
}

export default function SESPage() {
  const [tab, setTab] = useState('Identities');
  const [templatePreview, setTemplatePreview] = useState<
    Record<string, { subject: string; body: string }>
  >({});
  const [editTemplateName, setEditTemplateName] = useState<string | null>(null);
  const [identities, setIdentities] = useState<string[]>([]);
  const [verification, setVerification] = useState<Record<string, string>>({});
  const [templates, setTemplates] = useState<SESTemplateSummary[]>([]);
  const [messages, setMessages] = useState<SESOutboxMessage[]>([]);
  const [selectedId, setSelectedId] = useState('');
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const [sendOpen, setSendOpen] = useState(false);
  const [sendBusy, setSendBusy] = useState(false);
  const [sendSource, setSendSource] = useState('');
  const [sendTo, setSendTo] = useState('user@example.com');
  const [sendSubject, setSendSubject] = useState('Test from Simulith Console');
  const [sendText, setSendText] = useState('Hello from the Simulith Console SES panel.');
  const [sendHtml, setSendHtml] = useState('');
  const [sendTemplate, setSendTemplate] = useState('');
  const [sendTemplateData, setSendTemplateData] = useState(DEFAULT_TEMPLATE_DATA);
  const [lastSendResult, setLastSendResult] = useState<string | null>(null);

  const [verifyIdentityOpen, setVerifyIdentityOpen] = useState(false);
  const [newIdentityEmail, setNewIdentityEmail] = useState('');
  const [createTemplateOpen, setCreateTemplateOpen] = useState(false);
  const [newTemplateName, setNewTemplateName] = useState('');
  const [newTemplateSubject, setNewTemplateSubject] = useState('Hello {{name}}');
  const [newTemplateText, setNewTemplateText] = useState('Hi {{name}}, welcome from Simulith.');
  const [newTemplateHtml, setNewTemplateHtml] = useState('');
  const [deleteIdentityTarget, setDeleteIdentityTarget] = useState<string | null>(null);
  const [deleteTemplateTarget, setDeleteTemplateTarget] = useState<string | null>(null);
  const [deleteOutboxTarget, setDeleteOutboxTarget] = useState<SESOutboxMessage | null>(null);

  const load = useCallback(async (preferMessageId?: string) => {
    setError(null);
    setLoading(true);
    try {
      const [ids, tmpl, outbox] = await Promise.all([
        listIdentities(),
        listTemplates(),
        fetchSESOutbox(50),
      ]);
      setIdentities(ids);
      setTemplates(tmpl);
      const previews: Record<string, { subject: string; body: string }> = {};
      await Promise.all(
        tmpl.map(async (t) => {
          try {
            const full = await getTemplate(t.name);
            previews[t.name] = {
              subject: full.subjectPart,
              body: full.textPart ?? full.htmlPart ?? '',
            };
          } catch {
            previews[t.name] = { subject: '—', body: '' };
          }
        }),
      );
      setTemplatePreview(previews);
      const msgs = outbox.messages ?? [];
      setMessages(msgs);
      const attrs = await getIdentityVerification(ids);
      setVerification(attrs);
      const pickId =
        preferMessageId && msgs.some((m) => m.messageId === preferMessageId)
          ? preferMessageId
          : msgs.length > 0 && !msgs.some((m) => m.messageId === selectedId)
            ? msgs[0]!.messageId
            : selectedId;
      if (msgs.length === 0) {
        setSelectedId('');
      } else if (pickId && msgs.some((m) => m.messageId === pickId)) {
        setSelectedId(pickId);
      }
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to load SES data');
      setIdentities([]);
      setTemplates([]);
      setMessages([]);
    } finally {
      setLoading(false);
    }
  }, [selectedId]);

  useEffect(() => {
    void load();
  }, [load]);

  useEffect(() => {
    if (!sendOpen) return;
    const verified = identities.filter((id) => (verification[id] ?? 'Success') === 'Success');
    setSendSource((prev) => {
      if (prev && verified.includes(prev)) return prev;
      return verified[0] ?? identities[0] ?? 'demo@simulith.local';
    });
    setSendTemplate((prev) => {
      if (prev && templates.some((t) => t.name === prev)) return prev;
      return '';
    });
  }, [sendOpen, identities, templates, verification]);

  async function handleVerifyIdentity(): Promise<boolean> {
    const email = newIdentityEmail.trim();
    if (!email) {
      toast.error('Email address is required');
      return false;
    }
    setLoading(true);
    setError(null);
    try {
      await verifyEmailIdentity(email);
      toast.success(`Verified identity ${email} (local)`);
      setVerifyIdentityOpen(false);
      setNewIdentityEmail('');
      await load();
      return true;
    } catch (err) {
      setError(err instanceof Error ? err.message : 'VerifyEmailIdentity failed');
      return false;
    } finally {
      setLoading(false);
    }
  }

  async function handleDeleteIdentityConfirm() {
    if (!deleteIdentityTarget) return;
    const id = deleteIdentityTarget;
    setLoading(true);
    setError(null);
    try {
      await deleteIdentity(id);
      toast.success(`Deleted identity ${id}`);
      await load();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'DeleteIdentity failed');
    } finally {
      setLoading(false);
      setDeleteIdentityTarget(null);
    }
  }

  async function handleSaveTemplate(): Promise<boolean> {
    const name = newTemplateName.trim();
    const subjectPart = newTemplateSubject.trim();
    if (!name || !subjectPart) {
      toast.error('Template name and subject are required');
      return false;
    }
    setLoading(true);
    setError(null);
    try {
      const payload = {
        templateName: name,
        subjectPart,
        textPart: newTemplateText.trim() || undefined,
        htmlPart: newTemplateHtml.trim() || undefined,
      };
      if (editTemplateName) {
        await updateTemplate(payload);
        toast.success(`Saved ${name}`);
      } else {
        await createTemplate(payload);
        toast.success(`Created template ${name}`);
      }
      setCreateTemplateOpen(false);
      setEditTemplateName(null);
      setNewTemplateName('');
      await load();
      return true;
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Template save failed');
      return false;
    } finally {
      setLoading(false);
    }
  }

  async function openEditTemplate(name: string) {
    setLoading(true);
    setError(null);
    try {
      const full = await getTemplate(name);
      setEditTemplateName(name);
      setNewTemplateName(name);
      setNewTemplateSubject(full.subjectPart);
      setNewTemplateText(full.textPart ?? '');
      setNewTemplateHtml(full.htmlPart ?? '');
      setCreateTemplateOpen(true);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to load template');
    } finally {
      setLoading(false);
    }
  }

  async function handleDeleteTemplateConfirm() {
    if (!deleteTemplateTarget) return;
    const name = deleteTemplateTarget;
    setLoading(true);
    setError(null);
    try {
      await deleteTemplate(name);
      toast.success(`Deleted template ${name}`);
      await load();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'DeleteTemplate failed');
    } finally {
      setLoading(false);
      setDeleteTemplateTarget(null);
    }
  }

  async function handleSend(): Promise<boolean> {
    const source = sendSource.trim();
    const toAddresses = parseAddressList(sendTo);
    if (!source) {
      toast.error('Source identity is required');
      return false;
    }
    if (toAddresses.length === 0) {
      toast.error('At least one destination address is required');
      return false;
    }
    setSendBusy(true);
    setLastSendResult(null);
    try {
      let messageId: string;
      const template = sendTemplate.trim();
      if (template) {
        const dataTrim = sendTemplateData.trim() || '{}';
        try {
          JSON.parse(dataTrim);
        } catch {
          toast.error('Template data must be valid JSON');
          return false;
        }
        messageId = await sendTemplatedEmail({
          source,
          toAddresses,
          template,
          templateDataJson: dataTrim,
        });
      } else {
        const subject = sendSubject.trim();
        if (!subject) {
          toast.error('Subject is required');
          return false;
        }
        messageId = await sendEmail({
          source,
          toAddresses,
          subject,
          textBody: sendText.trim() || undefined,
          htmlBody: sendHtml.trim() || undefined,
        });
      }
      toast.success(`Message captured (${messageId})`);
      setLastSendResult(`MessageId: ${messageId}`);
      setTab('Outbox');
      await load(messageId);
      return true;
    } catch (err) {
      const msg = err instanceof Error ? err.message : 'Send failed';
      setLastSendResult(msg);
      toast.error(msg);
      return false;
    } finally {
      setSendBusy(false);
    }
  }

  const selected = messages.find((m) => m.messageId === selectedId) ?? null;
  const verifiedIdentities = identities.filter(
    (id) => (verification[id] ?? 'Success') === 'Success',
  );

  function identityType(id: string) {
    return id.includes('@') ? 'Email address' : 'Domain';
  }

  function verificationTone(status: string | undefined): 'ok' | 'warn' | 'neutral' {
    if (status === 'Success') return 'ok';
    if (status === 'Pending') return 'warn';
    return 'neutral';
  }

  function verificationLabel(status: string | undefined): string {
    if (status === 'Success') return 'Verified';
    if (status === 'Pending') return 'Pending';
    return status ?? '—';
  }

  return (
    <>
      <PageHeader
        title="SES"
        description="Manage identities, templates, and send mail to the local outbox."
        actions={
          <div className="flex flex-wrap items-center gap-2">
            <ActionButton
              action="send"
              disabled={loading || verifiedIdentities.length === 0}
              onClick={() => {
                setSendSource(verifiedIdentities[0] ?? '');
                setSendOpen(true);
              }}
            >
              Send test email
            </ActionButton>
            <ActionButton action="refresh" disabled={loading} onClick={() => void load()}>
              Refresh
            </ActionButton>
          </div>
        }
      />

      <Notice warning dismissible>
        Mail is captured locally in the outbox and is never delivered. Verification is simulated on
        VerifyEmailIdentity.
      </Notice>

      {error && (
        <Notice warning dismissible>
          {error}
        </Notice>
      )}

      {lastSendResult && (
        <Notice dismissible>
          Last send: {lastSendResult}
        </Notice>
      )}

      <Tabs tabs={['Identities', 'Templates', 'Outbox']} active={tab} onChange={setTab} />

      {tab === 'Identities' && (
        <Panel
          title="Verified identities"
          actions={
            <ActionButton
              action="create"
              disabled={loading}
              onClick={() => {
                setNewIdentityEmail('');
                setVerifyIdentityOpen(true);
              }}
            >
              Create identity
            </ActionButton>
          }
        >
          {identities.length ? (
            <DataTable>
              <DataTableHead>
                <tr>
                  <th>Identity</th>
                  <th>Type</th>
                  <th>Status</th>
                  <th />
                </tr>
              </DataTableHead>
              <DataTableBody>
                {identities.map((id) => {
                  const status = verification[id] ?? 'Success';
                  return (
                    <tr key={id}>
                      <td>
                        <code>{id}</code>
                      </td>
                      <td>{identityType(id)}</td>
                      <td>
                        <StatusBadge tone={verificationTone(status)}>
                          {verificationLabel(status)}
                        </StatusBadge>
                      </td>
                      <td>
                        <div className="form-row">
                          {status !== 'Success' && (
                            <ActionButton
                              action="confirm"
                              iconOnly
                              disabled={loading}
                              title="Verify identity"
                              aria-label="Verify identity"
                              onClick={() => void verifyEmailIdentity(id).then(() => load())}
                            />
                          )}
                          <ActionButton
                            action="delete"
                            iconOnly
                            disabled={loading}
                            title="Delete identity"
                            aria-label="Delete identity"
                            onClick={() => setDeleteIdentityTarget(id)}
                          />
                        </div>
                      </td>
                    </tr>
                  );
                })}
              </DataTableBody>
            </DataTable>
          ) : (
            <EmptyState resource="identities" action="Create an email or domain identity." />
          )}
        </Panel>
      )}

      {tab === 'Templates' && (
        <Panel
          title="Email templates"
          actions={
            <ActionButton
              action="create"
              disabled={loading}
              onClick={() => {
                setEditTemplateName(null);
                setNewTemplateName('');
                setNewTemplateSubject('Hello {{name}}');
                setNewTemplateText('Hi {{name}}, welcome from Simulith.');
                setNewTemplateHtml('');
                setCreateTemplateOpen(true);
              }}
            >
              Create template
            </ActionButton>
          }
        >
          {templates.length ? (
            <DataTable>
              <DataTableHead>
                <tr>
                  <th>Name</th>
                  <th>Subject</th>
                  <th>Body</th>
                  <th />
                </tr>
              </DataTableHead>
              <DataTableBody>
                {templates.map((t) => (
                  <tr key={t.name}>
                    <td>
                      <code>{t.name}</code>
                    </td>
                    <td>{templatePreview[t.name]?.subject ?? '—'}</td>
                    <td className="cell-value">{templatePreview[t.name]?.body || '—'}</td>
                    <td>
                      <div className="form-row">
                        <ActionButton
                          action="edit"
                          iconOnly
                          disabled={loading}
                          title="Edit template"
                          aria-label="Edit template"
                          onClick={() => void openEditTemplate(t.name)}
                        />
                        <ActionButton
                          action="delete"
                          iconOnly
                          disabled={loading}
                          title="Delete template"
                          aria-label="Delete template"
                          onClick={() => setDeleteTemplateTarget(t.name)}
                        />
                      </div>
                    </td>
                  </tr>
                ))}
              </DataTableBody>
            </DataTable>
          ) : (
            <EmptyState resource="templates" action="Create a template with {{placeholders}}." />
          )}
        </Panel>
      )}

      {tab === 'Outbox' && (
        <Panel title="Local outbox">
          {messages.length ? (
            <>
              <DataTable>
                <DataTableHead>
                  <tr>
                    <th>To</th>
                    <th>Subject</th>
                    <th>Sent</th>
                    <th />
                  </tr>
                </DataTableHead>
                <DataTableBody>
                  {messages.map((m) => (
                    <tr
                      key={m.messageId}
                      className={
                        m.messageId === selectedId ? 'clickable-row selected' : 'clickable-row'
                      }
                      onClick={() => setSelectedId(m.messageId)}
                    >
                      <td>
                        <code>{(m.destinations ?? []).join(', ') || '—'}</code>
                      </td>
                      <td>{m.subject ?? '—'}</td>
                      <td>{m.createdAt ? new Date(m.createdAt).toLocaleTimeString() : '—'}</td>
                      <td>
                        <ActionButton
                          action="delete"
                          iconOnly
                          disabled={loading}
                          title="Delete message"
                          aria-label="Delete message"
                          onClick={(e) => {
                            e.stopPropagation();
                            setDeleteOutboxTarget(m);
                          }}
                        />
                      </td>
                    </tr>
                  ))}
                </DataTableBody>
              </DataTable>
              {selected && (
                <div className="panel-stack" style={{ marginTop: 16 }}>
                  <CodeBlock
                    value={{
                      From: selected.source,
                      To: (selected.destinations ?? []).join(', '),
                      Subject: selected.subject,
                      Template: selected.templateName,
                      Body: selected.textBody ?? selected.htmlBody ?? selected.rawData,
                    }}
                  />
                </div>
              )}
            </>
          ) : (
            <EmptyState
              resource="captured messages"
              action="Send a test email from a verified identity."
            />
          )}
        </Panel>
      )}

      <FormDialog
        open={sendOpen}
        onOpenChange={setSendOpen}
        title="Send test email"
        description="SendEmail or SendTemplatedEmail — mail is captured to the local outbox, not delivered via SMTP."
        submitLabel="Send"
        busy={sendBusy}
        onSubmit={() => handleSend()}
      >
        <FormSection title="Message">
          <Field label="From">
            {verifiedIdentities.length > 0 ? (
              <ConsoleSelect
                value={sendSource}
                aria-label="From identity"
                onChange={(e) => setSendSource(e.target.value)}
              >
                {verifiedIdentities.map((id) => (
                  <option key={id} value={id}>
                    {id}
                  </option>
                ))}
              </ConsoleSelect>
            ) : (
              <Input
                value={sendSource}
                onChange={(e) => setSendSource(e.target.value)}
                placeholder="demo@simulith.local"
              />
            )}
          </Field>
          <Field label="To" hint="Comma-separated">
            <Input
              value={sendTo}
              onChange={(e) => setSendTo(e.target.value)}
              className="font-mono text-sm"
            />
          </Field>
          <Field fullWidth label="Template (optional)">
            <ConsoleSelect
              value={sendTemplate}
              aria-label="Template"
              onChange={(e) => setSendTemplate(e.target.value)}
            >
              <option value="">—</option>
              {templates.map((t) => (
                <option key={t.name} value={t.name}>
                  {t.name}
                </option>
              ))}
            </ConsoleSelect>
          </Field>
          {sendTemplate.trim() ? (
            <Field fullWidth label="Template data (JSON)">
              <Textarea
                rows={3}
                value={sendTemplateData}
                onChange={(e) => setSendTemplateData(e.target.value)}
                className="font-mono text-sm"
              />
            </Field>
          ) : (
            <>
              <Field label="Subject">
                <Input value={sendSubject} onChange={(e) => setSendSubject(e.target.value)} />
              </Field>
              <Field fullWidth label="Body">
                <Textarea
                  rows={4}
                  value={sendText}
                  onChange={(e) => setSendText(e.target.value)}
                  className="font-mono text-sm"
                />
              </Field>
              <Field fullWidth label="HTML body (optional)">
                <Textarea
                  rows={3}
                  value={sendHtml}
                  onChange={(e) => setSendHtml(e.target.value)}
                  className="font-mono text-sm"
                />
              </Field>
            </>
          )}
        </FormSection>
      </FormDialog>

      <FormDialog
        open={verifyIdentityOpen}
        onOpenChange={setVerifyIdentityOpen}
        title="Create identity"
        description="VerifyEmailIdentity — email addresses auto-verify locally (no real SMTP)."
        submitLabel="Create"
        busy={loading}
        onSubmit={() => handleVerifyIdentity()}
      >
        <FormSection title="Identity">
          <Field fullWidth label="Email address or domain">
            <Input
              className="font-mono text-sm"
              value={newIdentityEmail}
              onChange={(e) => setNewIdentityEmail(e.target.value)}
              placeholder="sender@example.com"
            />
          </Field>
        </FormSection>
      </FormDialog>

      <FormDialog
        open={createTemplateOpen}
        onOpenChange={(open) => {
          setCreateTemplateOpen(open);
          if (!open) setEditTemplateName(null);
        }}
        title={editTemplateName ? `Edit ${editTemplateName}` : 'Create template'}
        description="Use {{name}} placeholders for SendTemplatedEmail."
        submitLabel={editTemplateName ? 'Save' : 'Create'}
        busy={loading}
        onSubmit={() => handleSaveTemplate()}
      >
        <FormSection title="Template">
          <Field fullWidth label="Template name">
            <Input
              className="font-mono text-sm"
              value={newTemplateName}
              readOnly={Boolean(editTemplateName)}
              onChange={(e) => setNewTemplateName(e.target.value)}
              placeholder="my-template"
            />
          </Field>
          <Field label="Subject">
            <Input value={newTemplateSubject} onChange={(e) => setNewTemplateSubject(e.target.value)} />
          </Field>
          <Field fullWidth label="Body" hint="Use {{name}} placeholders">
            <Textarea
              rows={5}
              className="font-mono text-sm"
              value={newTemplateText}
              onChange={(e) => setNewTemplateText(e.target.value)}
            />
          </Field>
          <Field fullWidth label="HTML body (optional)">
            <Textarea
              rows={3}
              className="font-mono text-sm"
              value={newTemplateHtml}
              onChange={(e) => setNewTemplateHtml(e.target.value)}
            />
          </Field>
        </FormSection>
      </FormDialog>

      <ConfirmDialog
        open={deleteIdentityTarget != null}
        onOpenChange={(open) => {
          if (!open) setDeleteIdentityTarget(null);
        }}
        title="Delete identity?"
        consequence={
          deleteIdentityTarget
            ? `Remove verified identity "${deleteIdentityTarget}"? Seeded demo identity can be restored via Seed.`
            : ''
        }
        confirmLabel="Delete"
        tone="bad"
        busy={loading}
        onConfirm={() => void handleDeleteIdentityConfirm()}
      />

      <ConfirmDialog
        open={deleteTemplateTarget != null}
        onOpenChange={(open) => {
          if (!open) setDeleteTemplateTarget(null);
        }}
        title="Delete template?"
        consequence={
          deleteTemplateTarget
            ? `Delete template "${deleteTemplateTarget}"? Templated sends using this name will fail until recreated.`
            : ''
        }
        confirmLabel="Delete"
        tone="bad"
        busy={loading}
        onConfirm={() => void handleDeleteTemplateConfirm()}
      />

      <ConfirmDialog
        open={deleteOutboxTarget != null}
        onOpenChange={(open) => {
          if (!open) setDeleteOutboxTarget(null);
        }}
        title="Delete message?"
        consequence="This captured message is removed from the local SES outbox."
        confirmLabel="Delete"
        tone="bad"
        busy={loading}
        onConfirm={() =>
          void (async () => {
            if (!deleteOutboxTarget?.messageId) return;
            setLoading(true);
            setError(null);
            try {
              await deleteSESOutboxMessage(deleteOutboxTarget.messageId);
              toast.success('Message deleted');
              const removedId = deleteOutboxTarget.messageId;
              setDeleteOutboxTarget(null);
              if (selectedId === removedId) setSelectedId('');
              await load();
            } catch (err) {
              setError(err instanceof Error ? err.message : 'Failed to delete message');
            } finally {
              setLoading(false);
            }
          })()
        }
      />
    </>
  );
}
