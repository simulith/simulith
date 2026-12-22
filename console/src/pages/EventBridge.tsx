import { useCallback, useEffect, useMemo, useState } from 'react';
import { toast } from 'sonner';
import { Input } from '@/components/ui/input';
import { Textarea } from '@/components/ui/textarea';
import {
  ActionButton,
  CodeBlock,
  ConfirmDialog,
  ConsoleSelect,
  CopyButton,
  CopyField,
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
import { fetchEventBridgeRules, type EventBridgeRulePeek } from '../services/admin';
import {
  createEventBus,
  deleteEventBus,
  deleteRule,
  describeRule,
  lambdaFunctionArn,
  listEventBuses,
  listRules,
  listTargets,
  putEvents,
  putRule,
  putRuleTargets,
  removeRuleTargets,
  type RuleDetail,
  type RuleSummary,
  type RuleTarget,
} from '../services/eventbridge';
import { listFunctions } from '../services/lambda';

const DEFAULT_PUT_DETAIL = '{\n  "orderId": "42"\n}';
const DEFAULT_EVENT_PATTERN = '{\n  "source": ["my.app"],\n  "detail-type": ["OrderCreated"]\n}';
type CreateRuleMode = 'Schedule' | 'Event pattern';

function ruleType(r: RuleSummary): string {
  if (r.scheduleExpression?.trim()) return 'Scheduled';
  return 'Event pattern';
}

function stateTone(state?: string): 'ok' | 'warn' | 'neutral' {
  const s = (state ?? '').toUpperCase();
  if (s === 'ENABLED') return 'ok';
  if (s === 'DISABLED') return 'warn';
  return 'neutral';
}

export default function EventBridgePage() {
  const [rules, setRules] = useState<RuleSummary[]>([]);
  const [filter, setFilter] = useState('');
  const [peekByName, setPeekByName] = useState<Record<string, EventBridgeRulePeek>>({});
  const [selectedName, setSelectedName] = useState('');
  const [detail, setDetail] = useState<RuleDetail | null>(null);
  const [targets, setTargets] = useState<RuleTarget[]>([]);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const [sendOpen, setSendOpen] = useState(false);
  const [eventBuses, setEventBuses] = useState<string[]>(['default']);
  const [sendBus, setSendBus] = useState('default');
  const [sendSource, setSendSource] = useState('');
  const [sendDetailType, setSendDetailType] = useState('');
  const [sendDetailJson, setSendDetailJson] = useState('');
  const [sendBusy, setSendBusy] = useState(false);
  const [lastSendResult, setLastSendResult] = useState<string | null>(null);

  const [createOpen, setCreateOpen] = useState(false);
  const [editingRule, setEditingRule] = useState(false);
  const [createBusy, setCreateBusy] = useState(false);
  const [createState, setCreateState] = useState<'ENABLED' | 'DISABLED'>('ENABLED');
  const [createBuses, setCreateBuses] = useState<string[]>(['default']);
  const [createBus, setCreateBus] = useState('default');
  const [createMode, setCreateMode] = useState<CreateRuleMode>('Schedule');
  const [newRuleName, setNewRuleName] = useState('');
  const [scheduleExpression, setScheduleExpression] = useState('');
  const [eventPatternJson, setEventPatternJson] = useState('');
  const [ruleDescription, setRuleDescription] = useState('');
  const [lambdaTarget, setLambdaTarget] = useState('');
  const [lambdaOptions, setLambdaOptions] = useState<string[]>([]);
  const [targetInputJson, setTargetInputJson] = useState('');

  const [deleteDialog, setDeleteDialog] = useState(false);
  const [deleteBusy, setDeleteBusy] = useState(false);

  const [buses, setBuses] = useState<string[]>(['default']);
  const [createBusOpen, setCreateBusOpen] = useState(false);
  const [newBusName, setNewBusName] = useState('');
  const [createBusBusy, setCreateBusBusy] = useState(false);
  const [deleteBusName, setDeleteBusName] = useState<string | null>(null);
  const [deleteBusBusy, setDeleteBusBusy] = useState(false);

  const filteredRules = useMemo(() => {
    const q = filter.trim().toLowerCase();
    if (!q) return rules;
    return rules.filter((r) => r.name.toLowerCase().includes(q));
  }, [rules, filter]);

  const refreshEventBuses = useCallback(async () => {
    try {
      const listed = await listEventBuses();
      setBuses(listed);
      setEventBuses(listed);
      setCreateBuses(listed);
      return listed;
    } catch {
      const fallback = ['default'];
      setBuses(fallback);
      setEventBuses(fallback);
      setCreateBuses(fallback);
      return fallback;
    }
  }, []);

  const loadRules = useCallback(async () => {
    setError(null);
    setLoading(true);
    try {
      const [listed, peek] = await Promise.all([listRules(), fetchEventBridgeRules()]);
      setRules(listed);
      const map: Record<string, EventBridgeRulePeek> = {};
      for (const r of peek.rules ?? []) {
        map[r.name] = r;
      }
      setPeekByName(map);
      if (listed.length > 0 && !listed.some((r) => r.name === selectedName)) {
        setSelectedName(listed[0].name);
      }
      if (listed.length === 0) {
        setSelectedName('');
        setDetail(null);
        setTargets([]);
      }
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to list EventBridge rules');
      setRules([]);
    } finally {
      setLoading(false);
    }
  }, [selectedName]);

  useEffect(() => {
    void loadRules();
    void refreshEventBuses();
  }, [loadRules, refreshEventBuses]);

  useEffect(() => {
    if (!selectedName) {
      setDetail(null);
      setTargets([]);
      return;
    }
    let cancelled = false;
    (async () => {
      setLoading(true);
      setError(null);
      try {
        const [d, t] = await Promise.all([describeRule(selectedName), listTargets(selectedName)]);
        if (cancelled) return;
        setDetail(d);
        setTargets(t);
      } catch (err) {
        if (cancelled) return;
        setDetail(null);
        setTargets([]);
        setError(err instanceof Error ? err.message : 'Failed to load rule detail');
      } finally {
        if (!cancelled) setLoading(false);
      }
    })();
    return () => {
      cancelled = true;
    };
  }, [selectedName]);

  const peek = selectedName ? peekByName[selectedName] : undefined;
  const stateValue = detail?.state ?? peek?.state;

  useEffect(() => {
    if (!sendOpen) return;
    let cancelled = false;
    void (async () => {
      try {
        const buses = await listEventBuses();
        if (cancelled) return;
        setEventBuses(buses);
        setSendBus((prev) => (buses.includes(prev) ? prev : buses[0] ?? 'default'));
      } catch {
        if (!cancelled) setEventBuses(['default']);
      }
    })();
    return () => {
      cancelled = true;
    };
  }, [sendOpen]);

  useEffect(() => {
    if (!createOpen) return;
    let cancelled = false;
    void (async () => {
      try {
        const [buses, fns] = await Promise.all([listEventBuses(), listFunctions()]);
        if (cancelled) return;
        setCreateBuses(buses);
        setCreateBus((prev) => (buses.includes(prev) ? prev : buses[0] ?? 'default'));
        const names = fns.map((f) => f.name).filter(Boolean);
        setLambdaOptions(names);
        setLambdaTarget((prev) => (prev && names.includes(prev) ? prev : names[0] ?? ''));
      } catch {
        if (!cancelled) {
          setCreateBuses(['default']);
          setLambdaOptions([]);
        }
      }
    })();
    return () => {
      cancelled = true;
    };
  }, [createOpen]);

  async function handleSendEvent(): Promise<boolean> {
    let detailStr: string;
    try {
      const parsed = JSON.parse(sendDetailJson) as unknown;
      if (parsed === null || typeof parsed !== 'object' || Array.isArray(parsed)) {
        toast.error('Detail must be a JSON object');
        return false;
      }
      detailStr = JSON.stringify(parsed);
    } catch {
      toast.error('Detail must be valid JSON');
      return false;
    }
    if (!sendSource.trim() || !sendDetailType.trim()) {
      toast.error('Source and detail-type are required');
      return false;
    }
    setSendBusy(true);
    setLastSendResult(null);
    try {
      const result = await putEvents({
        source: sendSource,
        detailType: sendDetailType,
        detailJson: detailStr,
        eventBusName: sendBus,
      });
      if (result.failedEntryCount > 0) {
        const msg = result.entries
          .map((e) => [e.errorCode, e.errorMessage].filter(Boolean).join(': '))
          .filter(Boolean)
          .join('; ');
        setLastSendResult(msg || `${result.failedEntryCount} failed`);
        toast.error('PutEvents returned failed entries');
        return false;
      }
      const eventId = result.entries[0]?.eventId;
      toast.success(eventId ? `Event sent (${eventId})` : 'Event sent');
      setLastSendResult(eventId ? `EventId: ${eventId}` : 'Success');
      return true;
    } catch (err) {
      const msg = err instanceof Error ? err.message : 'PutEvents failed';
      setLastSendResult(msg);
      toast.error(msg);
      return false;
    } finally {
      setSendBusy(false);
    }
  }

  function openCreateRuleDialog() {
    setEditingRule(false);
    setNewRuleName('');
    setRuleDescription('');
    setCreateMode('Schedule');
    setScheduleExpression('');
    setEventPatternJson('');
    setTargetInputJson('');
    setCreateState('ENABLED');
    setCreateOpen(true);
  }

  function openEditRuleDialog() {
    if (!selectedName || !detail) return;
    setEditingRule(true);
    setNewRuleName(selectedName);
    setCreateBus(detail.eventBusName ?? 'default');
    setRuleDescription(detail.description ?? '');
    if (detail.scheduleExpression?.trim()) {
      setCreateMode('Schedule');
      setScheduleExpression(detail.scheduleExpression);
    } else {
      setCreateMode('Event pattern');
      setEventPatternJson(detail.eventPattern ?? DEFAULT_EVENT_PATTERN);
    }
    setCreateState((detail.state === 'DISABLED' ? 'DISABLED' : 'ENABLED') as 'ENABLED' | 'DISABLED');
    const fnTarget = targets.find((t) => t.arn.includes(':function:'));
    if (fnTarget) {
      const fnName = fnTarget.arn.split(':function:').pop()?.split(':')[0] ?? '';
      setLambdaTarget(fnName);
      setTargetInputJson(fnTarget.input ?? '');
    } else {
      setLambdaTarget('');
      setTargetInputJson('');
    }
    setCreateOpen(true);
  }

  async function handleToggleRuleState() {
    if (!selectedName || !detail) return;
    const next = stateValue === 'ENABLED' ? 'DISABLED' : 'ENABLED';
    setLoading(true);
    try {
      await putRule({
        name: selectedName,
        eventBusName: detail.eventBusName,
        scheduleExpression: detail.scheduleExpression,
        eventPattern: detail.eventPattern,
        description: detail.description,
        state: next,
      });
      toast.success(`Rule ${next.toLowerCase()}`);
      await loadRules();
      const d = await describeRule(selectedName);
      setDetail(d);
    } catch (err) {
      toast.error(err instanceof Error ? err.message : 'Failed to update rule state');
    } finally {
      setLoading(false);
    }
  }

  async function handleCreateRule(): Promise<boolean> {
    const name = newRuleName.trim();
    if (!name) {
      toast.error('Rule name is required');
      return false;
    }
    if (!editingRule && rules.some((r) => r.name === name)) {
      toast.error(`Rule ${name} already exists on this bus.`);
      return false;
    }
    let schedule = '';
    let pattern = '';
    if (createMode === 'Schedule') {
      schedule = scheduleExpression.trim();
      if (!schedule) {
        toast.error('Schedule expression is required');
        return false;
      }
    } else {
      try {
        const parsed = JSON.parse(eventPatternJson) as unknown;
        if (parsed === null || typeof parsed !== 'object' || Array.isArray(parsed)) {
          toast.error('Event pattern must be a JSON object');
          return false;
        }
        pattern = JSON.stringify(parsed);
      } catch {
        toast.error('Event pattern must be valid JSON');
        return false;
      }
    }
    let targetInput: string | undefined;
    if (targetInputJson.trim()) {
      try {
        JSON.parse(targetInputJson);
        targetInput = targetInputJson.trim();
      } catch {
        toast.error('Target input must be valid JSON');
        return false;
      }
    }
    setCreateBusy(true);
    setError(null);
    try {
      await putRule({
        name,
        eventBusName: createBus,
        scheduleExpression: schedule || undefined,
        eventPattern: pattern || undefined,
        description: ruleDescription,
        state: createState,
      });
      if (lambdaTarget.trim()) {
        if (editingRule && targets.length > 0) {
          await removeRuleTargets(
            name,
            targets.map((t) => t.id),
            createBus,
          );
        }
        await putRuleTargets(
          name,
          [{ id: '1', arn: lambdaFunctionArn(lambdaTarget), input: targetInput }],
          createBus,
        );
      }
      toast.success(editingRule ? `Rule ${name} updated` : `Rule ${name} created`);
      setEditingRule(false);
      setNewRuleName('');
      setRuleDescription('');
      setTargetInputJson('');
      setSelectedName(name);
      await loadRules();
      return true;
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to create rule');
      toast.error(err instanceof Error ? err.message : 'Failed to create rule');
      return false;
    } finally {
      setCreateBusy(false);
    }
  }

  async function handleCreateEventBus() {
    const name = newBusName.trim();
    if (!name) {
      toast.error('Enter an event bus name');
      return false;
    }
    setCreateBusBusy(true);
    setError(null);
    try {
      await createEventBus(name);
      toast.success(`Event bus ${name} created`);
      setNewBusName('');
      setCreateBusOpen(false);
      const listed = await refreshEventBuses();
      setSendBus((prev) => (listed.includes(prev) ? prev : listed[0] ?? 'default'));
      setCreateBus((prev) => (listed.includes(prev) ? prev : listed[0] ?? 'default'));
      return true;
    } catch (err) {
      toast.error(err instanceof Error ? err.message : 'Failed to create event bus');
      return false;
    } finally {
      setCreateBusBusy(false);
    }
  }

  async function handleDeleteEventBus() {
    if (!deleteBusName) return;
    setDeleteBusBusy(true);
    setError(null);
    try {
      await deleteEventBus(deleteBusName);
      toast.success(`Event bus ${deleteBusName} deleted`);
      setDeleteBusName(null);
      const listed = await refreshEventBuses();
      setSendBus((prev) => (listed.includes(prev) ? prev : 'default'));
      setCreateBus((prev) => (listed.includes(prev) ? prev : 'default'));
    } catch (err) {
      toast.error(err instanceof Error ? err.message : 'Failed to delete event bus');
    } finally {
      setDeleteBusBusy(false);
    }
  }

  async function handleDeleteRule(): Promise<void> {
    if (!selectedName) return;
    const bus = detail?.eventBusName ?? peek?.eventBusName ?? 'default';
    setDeleteBusy(true);
    setError(null);
    try {
      if (targets.length > 0) {
        await removeRuleTargets(
          selectedName,
          targets.map((t) => t.id),
          bus,
        );
      }
      await deleteRule(selectedName, bus);
      toast.success(`Rule ${selectedName} deleted`);
      setSelectedName('');
      setDetail(null);
      setTargets([]);
      await loadRules();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to delete rule');
      toast.error(err instanceof Error ? err.message : 'Failed to delete rule');
    } finally {
      setDeleteBusy(false);
      setDeleteDialog(false);
    }
  }

  return (
    <>
      <PageHeader
        title="EventBridge"
        description="Create and manage schedule and event-pattern rules."
        actions={
          <div className="flex flex-wrap items-center gap-2">
            <ActionButton action="create" onClick={openCreateRuleDialog}>
              Create rule
            </ActionButton>
            <ActionButton
              action="send"
              disabled={loading}
              onClick={() => {
                setSendSource('');
                setSendDetailType('');
                setSendDetailJson('');
                setSendOpen(true);
              }}
            >
              Send test event
            </ActionButton>
            <ActionButton
              action="refresh"
              disabled={loading}
              onClick={() => void loadRules()}
            >
              Refresh
            </ActionButton>
          </div>
        }
      />

      <Notice dismissible>
        Last invoked time comes from Simulith admin peek (not AWS ListRules). Rules support schedule or
        event pattern plus optional Lambda target (same APIs as{' '}
        <code>examples/terraform/eventbridge</code>).
      </Notice>

      {error && (
        <Notice warning dismissible>
          {error}
        </Notice>
      )}

      {lastSendResult && (
        <Notice dismissible>
          Last PutEvents: {lastSendResult}
        </Notice>
      )}

      <FormDialog
        open={sendOpen}
        onOpenChange={setSendOpen}
        title="Send test event"
        description="PutEvents on the local event bus (pattern rules must match source and detail-type)."
        submitLabel="Send event"
        busy={sendBusy}
        onSubmit={() => handleSendEvent()}
      >
        <FormSection title="Test event">
          <Field label="Event bus">
            <ConsoleSelect
              value={sendBus}
              aria-label="Event bus"
              onChange={(e) => setSendBus(e.target.value)}
            >
              {eventBuses.map((name) => (
                <option key={name} value={name}>
                  {name}
                </option>
              ))}
            </ConsoleSelect>
          </Field>
          <Field label="Source" hint="Matches event-pattern source, e.g. my.app">
            <Input
              value={sendSource}
              onChange={(e) => setSendSource(e.target.value)}
              placeholder="my.app"
            />
          </Field>
          <Field label="Detail type" hint="Matches event-pattern detail-type">
            <Input
              value={sendDetailType}
              onChange={(e) => setSendDetailType(e.target.value)}
              placeholder="OrderCreated"
            />
          </Field>
          <Field
            fullWidth
            label="Detail (JSON object)"
            hint="Must match an event-pattern rule on the selected bus."
          >
            <Textarea
              className="min-h-[120px] font-mono text-xs"
              spellCheck={false}
              value={sendDetailJson}
              onChange={(e) => setSendDetailJson(e.target.value)}
              placeholder='{"orderId": "42"}'
            />
            <div className="inline-actions mt-1">
              <ActionButton
                action="load"
                type="button"
                onClick={() => setSendDetailJson(DEFAULT_PUT_DETAIL)}
              >
                Use example
              </ActionButton>
            </div>
          </Field>
        </FormSection>
      </FormDialog>

      <FormDialog
        open={createOpen}
        onOpenChange={(open) => {
          setCreateOpen(open);
          if (!open) setEditingRule(false);
        }}
        title={editingRule ? 'Edit rule' : 'Create rule'}
        description="PutRule on the local event bus. Attach an optional Lambda target with PutTargets."
        submitLabel={editingRule ? 'Update rule' : 'Create rule'}
        busy={createBusy}
        onSubmit={() => handleCreateRule()}
      >
        <FormSection title="Details">
          <Field fullWidth label="Name">
            <Input
              value={newRuleName}
              disabled={editingRule}
              onChange={(e) => setNewRuleName(e.target.value)}
              placeholder="my-rule"
            />
          </Field>
          <Field fullWidth label="Description (optional)">
            <Input
              value={ruleDescription}
              onChange={(e) => setRuleDescription(e.target.value)}
              placeholder="Optional description"
            />
          </Field>
          <Field label="Event bus">
            <ConsoleSelect
              value={createBus}
              aria-label="Event bus for rule"
              onChange={(e) => setCreateBus(e.target.value)}
            >
              {createBuses.map((name) => (
                <option key={name} value={name}>
                  {name}
                </option>
              ))}
            </ConsoleSelect>
          </Field>
          <Field label="Rule type">
            <ConsoleSelect
              value={createMode}
              aria-label="Rule type"
              onChange={(e) => setCreateMode(e.target.value as CreateRuleMode)}
            >
              <option value="Schedule">Schedule</option>
              <option value="Event pattern">Event pattern</option>
            </ConsoleSelect>
          </Field>
          <Field label="State">
            <ConsoleSelect
              value={createState}
              aria-label="Rule state"
              onChange={(e) => setCreateState(e.target.value as 'ENABLED' | 'DISABLED')}
            >
              <option value="ENABLED">ENABLED</option>
              <option value="DISABLED">DISABLED</option>
            </ConsoleSelect>
          </Field>
        </FormSection>
        <FormSection title={createMode === 'Schedule' ? 'Schedule' : 'Event pattern'}>
          {createMode === 'Schedule' ? (
            <Field
              label="Schedule expression"
              hint="rate(5 minutes) or cron(0 12 * * ? *)"
            >
              <Input
                value={scheduleExpression}
                onChange={(e) => setScheduleExpression(e.target.value)}
                placeholder="rate(5 minutes)"
              />
            </Field>
          ) : (
            <Field
              fullWidth
              label="Event pattern (JSON)"
              hint="e.g. source and detail-type arrays"
            >
              <Textarea
                rows={5}
                className="font-mono text-xs"
                spellCheck={false}
                value={eventPatternJson}
                onChange={(e) => setEventPatternJson(e.target.value)}
                placeholder='{"source": ["my.app"], "detail-type": ["OrderCreated"]}'
              />
              <div className="inline-actions mt-1">
                <ActionButton
                  action="load"
                  type="button"
                  onClick={() => setEventPatternJson(DEFAULT_EVENT_PATTERN)}
                >
                  Use example
                </ActionButton>
              </div>
            </Field>
          )}
        </FormSection>
        <FormSection title="Target">
          <Field label="Target Lambda function">
            <ConsoleSelect
              value={lambdaTarget}
              aria-label="Lambda function target"
              onChange={(e) => setLambdaTarget(e.target.value)}
            >
              <option value="">No target</option>
              {lambdaOptions.map((fn) => (
                <option key={fn} value={fn}>
                  {fn}
                </option>
              ))}
            </ConsoleSelect>
          </Field>
          {lambdaTarget ? (
            <Field
              fullWidth
              label="Target input JSON (optional)"
              hint="Static input passed to Lambda on invoke"
            >
              <Textarea
                className="min-h-[80px] font-mono text-xs"
                spellCheck={false}
                value={targetInputJson}
                onChange={(e) => setTargetInputJson(e.target.value)}
                placeholder='{"key": "value"}'
              />
            </Field>
          ) : null}
        </FormSection>
      </FormDialog>

      <ConfirmDialog
        open={deleteDialog}
        onOpenChange={setDeleteDialog}
        title={selectedName ? `Delete rule ${selectedName}?` : 'Delete rule?'}
        consequence="Removes targets then deletes the rule from local state."
        confirmLabel="Delete rule"
        tone="bad"
        busy={deleteBusy}
        onConfirm={() => void handleDeleteRule()}
      />

      <ConfirmDialog
        open={deleteBusName !== null}
        onOpenChange={(open) => !open && setDeleteBusName(null)}
        title={deleteBusName ? `Delete event bus ${deleteBusName}?` : 'Delete event bus?'}
        consequence="The bus must have no rules. The default bus cannot be deleted."
        confirmLabel="Delete event bus"
        tone="bad"
        busy={deleteBusBusy}
        onConfirm={() => void handleDeleteEventBus()}
      />

      <FormDialog
        open={createBusOpen}
        onOpenChange={setCreateBusOpen}
        title="Create event bus"
        description="CreateEventBus on the local runtime (not the default bus)."
        submitLabel="Create"
        busy={createBusBusy}
        onSubmit={() => handleCreateEventBus()}
      >
        <FormSection title="Event bus">
          <Field fullWidth label="Name">
            <Input
              value={newBusName}
              onChange={(e) => setNewBusName(e.target.value)}
              placeholder="my-app-bus"
              className="font-mono text-sm"
            />
          </Field>
        </FormSection>
      </FormDialog>

      <Panel
        title="Event buses"
        className="mb-4"
        actions={
          <ActionButton action="create" disabled={loading} onClick={() => setCreateBusOpen(true)}>
            Create event bus
          </ActionButton>
        }
      >
        <div className="table-scroll">
          <table>
            <thead>
              <tr>
                <th>Name</th>
                <th aria-label="Actions" />
              </tr>
            </thead>
            <tbody>
              {buses.map((name) => (
                <tr key={name}>
                  <td>
                    <code>{name}</code>
                  </td>
                  <td>
                    {name !== 'default' ? (
                      <ActionButton
                        action="delete"
                        iconOnly
                        disabled={loading || deleteBusBusy}
                        title="Delete event bus"
                        aria-label="Delete event bus"
                        onClick={() => setDeleteBusName(name)}
                      />
                    ) : (
                      <span className="text-muted-foreground text-sm">Built-in</span>
                    )}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </Panel>

      <div className="split-view">
        <Panel title="Rules" actions={<span className="count">{rules.length}</span>}>
          <SearchInput value={filter} onChange={setFilter} placeholder="Filter rules…" />
          {filteredRules.length ? (
            <div className="table-scroll">
              <table>
                <thead>
                  <tr>
                    <th>Name</th>
                    <th>Status</th>
                    <th>Type</th>
                    <th>Bus</th>
                  </tr>
                </thead>
                <tbody>
                  {filteredRules.map((r) => {
                    const peekRow = peekByName[r.name];
                    const state = r.state ?? peekRow?.state;
                    const bus = r.eventBusName ?? peekRow?.eventBusName ?? 'default';
                    return (
                      <tr
                        key={r.name}
                        className={
                          selectedName === r.name ? 'clickable-row selected' : 'clickable-row'
                        }
                        onClick={() => setSelectedName(r.name)}
                      >
                        <td>
                          <code>{r.name}</code>
                        </td>
                        <td>
                          {state ? (
                            <StatusBadge tone={stateTone(state)}>{state}</StatusBadge>
                          ) : (
                            '—'
                          )}
                        </td>
                        <td>{ruleType(r)}</td>
                        <td>{bus}</td>
                      </tr>
                    );
                  })}
                </tbody>
              </table>
            </div>
          ) : (
            <EmptyState resource="rules" action="Use Create rule to add a schedule or event pattern." />
          )}
        </Panel>

        {selectedName ? (
          <Panel
            title="Rule details"
            actions={
              <div className="inline-actions">
                <ActionButton
                  action="toggle"
                  disabled={loading || !detail}
                  onClick={() => void handleToggleRuleState()}
                >
                  {stateValue === 'ENABLED' ? 'Disable' : 'Enable'}
                </ActionButton>
                <ActionButton action="edit" disabled={loading || !detail} onClick={openEditRuleDialog}>
                  Edit
                </ActionButton>
                <ActionButton
                  action="delete"
                  iconOnly
                  disabled={loading}
                  title="Delete rule"
                  aria-label="Delete rule"
                  onClick={() => setDeleteDialog(true)}
                />
              </div>
            }
          >
            <div className="detail-grid">
              <div className="detail-field">
                <span>Name</span>
                <div className="copy-value">
                  <code>{selectedName}</code>
                  <CopyButton value={selectedName} label="Copy name" />
                </div>
              </div>
              {(detail?.arn ?? peek?.arn) ? (
                <CopyField label="ARN" value={detail?.arn ?? peek?.arn ?? ''} />
              ) : null}
              <DetailField label="Status">
                {stateValue ? (
                  <StatusBadge tone={stateTone(stateValue)}>{stateValue}</StatusBadge>
                ) : (
                  '—'
                )}
              </DetailField>
              <DetailField label="Event bus">{detail?.eventBusName ?? peek?.eventBusName ?? '—'}</DetailField>
              <DetailField label="Description">
                {detail?.description ?? peek?.description ?? '—'}
              </DetailField>
              {detail?.eventPattern ? (
                <div className="detail-field">
                  <span>Event pattern</span>
                  <CodeBlock value={detail.eventPattern} />
                </div>
              ) : (
                <DetailField label="Schedule expression">
                  {detail?.scheduleExpression ?? peek?.scheduleExpression ?? '—'}
                </DetailField>
              )}
              <DetailField label="Targets">
                {targets.length ? (
                  targets.map((t) => (
                    <code key={t.id} className="block">
                      {t.arn.includes(':function:')
                        ? `Lambda function · ${t.arn.split(':function:').pop()?.split(':')[0]}`
                        : t.arn}
                    </code>
                  ))
                ) : (
                  <p className="text-sm text-muted-foreground">No targets</p>
                )}
              </DetailField>
              <DetailField label="Last invoked">{peek?.lastInvokedAt || '—'}</DetailField>
            </div>
            {targets.some((t) => t.input) ? (
              <div className="mt-4 space-y-2">
                {targets
                  .filter((t) => t.input)
                  .map((t) => (
                    <div key={`${t.id}-input`} className="detail-field">
                      <span>Target input — {t.id}</span>
                      <CodeBlock value={t.input ?? ''} />
                    </div>
                  ))}
              </div>
            ) : null}
          </Panel>
        ) : (
          <Panel title="Rule details">
            <EmptyState resource="rule selection" action="Select a rule to inspect it." />
          </Panel>
        )}
      </div>
    </>
  );
}
