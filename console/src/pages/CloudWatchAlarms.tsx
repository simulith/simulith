import { useCallback, useEffect, useMemo, useState } from 'react';
import { toast } from 'sonner';
import { Input } from '@/components/ui/input';
import { Textarea } from '@/components/ui/textarea';
import {
  ActionButton,
  ClickableRow,
  ConfirmDialog,
  ConsoleSelect,
  DataTable,
  DataTableBody,
  DataTableHead,
  DetailField,
  EmptyState,
  Field,
  FormDialog,
  FormSection,
  Notice,
  Panel,
  SearchInput,
  StatusBadge,
} from '@/components/console-ui';
import {
  ALARM_STATE_VALUES,
  deleteAlarm,
  listAllAlarms,
  putInputFromAlarmSummary,
  putMetricAlarm,
  setAlarmState,
  type AlarmStateValue,
  type AlarmSummary,
} from '../services/cloudwatchalarms';
import { listTopics, type SNSTopicSummary } from '../services/sns';

const STATISTICS = ['Average', 'Sum', 'Minimum', 'Maximum', 'SampleCount'] as const;

const COMPARISON_OPERATORS = [
  'GreaterThanThreshold',
  'GreaterThanOrEqualToThreshold',
  'LessThanThreshold',
  'LessThanOrEqualToThreshold',
] as const;

function alarmTone(state: string): 'ok' | 'bad' | 'neutral' {
  if (state === 'OK') return 'ok';
  if (state === 'ALARM') return 'bad';
  return 'neutral';
}

function formatCondition(a: AlarmSummary): string {
  return `${a.metricName} ${a.comparisonOperator} ${a.threshold} for ${a.evaluationPeriods} period(s)`;
}

const SNS_NONE = '';
const SNS_CUSTOM = '__custom__';

function formatArnList(arns: string[]): string {
  return arns.length === 0 ? '—' : arns.join(', ');
}

function firstActionArn(arns: string[], topics: SNSTopicSummary[]): string {
  const arn = arns[0]?.trim() ?? '';
  if (!arn) return SNS_NONE;
  if (topics.some((t) => t.topicArn === arn)) return arn;
  return SNS_CUSTOM;
}

export default function CloudWatchAlarmsPanel() {
  const [alarms, setAlarms] = useState<AlarmSummary[]>([]);
  const [filter, setFilter] = useState('');
  const [selectedName, setSelectedName] = useState('');
  const [loading, setLoading] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const [createOpen, setCreateOpen] = useState(false);
  const [deleteOpen, setDeleteOpen] = useState(false);
  const [setStateOpen, setSetStateOpen] = useState(false);
  const [editActionsOpen, setEditActionsOpen] = useState(false);
  const [snsTopics, setSnsTopics] = useState<SNSTopicSummary[]>([]);
  const [createAlarmSns, setCreateAlarmSns] = useState(SNS_NONE);
  const [createCustomAlarmArn, setCreateCustomAlarmArn] = useState('');
  const [createInsufficientDataSns, setCreateInsufficientDataSns] = useState(SNS_NONE);
  const [createCustomInsufficientDataArn, setCreateCustomInsufficientDataArn] = useState('');
  const [editAlarmSns, setEditAlarmSns] = useState(SNS_NONE);
  const [editCustomAlarmArn, setEditCustomAlarmArn] = useState('');
  const [editOkSns, setEditOkSns] = useState(SNS_NONE);
  const [editCustomOkArn, setEditCustomOkArn] = useState('');
  const [editInsufficientDataSns, setEditInsufficientDataSns] = useState(SNS_NONE);
  const [editCustomInsufficientDataArn, setEditCustomInsufficientDataArn] = useState('');
  const [stateValue, setStateValue] = useState<AlarmStateValue>('OK');
  const [stateReason, setStateReason] = useState('Manual state change from Simulith Console');

  const [alarmName, setAlarmName] = useState('');
  const [alarmDescription, setAlarmDescription] = useState('');
  const [namespace, setNamespace] = useState('');
  const [metricName, setMetricName] = useState('');
  const [statistic, setStatistic] = useState<(typeof STATISTICS)[number]>('Average');
  const [period, setPeriod] = useState('60');
  const [evaluationPeriods, setEvaluationPeriods] = useState('1');
  const [threshold, setThreshold] = useState('80');
  const [comparisonOperator, setComparisonOperator] =
    useState<(typeof COMPARISON_OPERATORS)[number]>('GreaterThanThreshold');
  const [dimName, setDimName] = useState('');
  const [dimValue, setDimValue] = useState('');

  const filtered = useMemo(() => {
    const q = filter.trim().toLowerCase();
    if (!q) return alarms;
    return alarms.filter((a) => a.alarmName.toLowerCase().includes(q));
  }, [alarms, filter]);

  const selected = alarms.find((a) => a.alarmName === selectedName) ?? null;

  const loadAlarms = useCallback(async () => {
    setError(null);
    setLoading(true);
    try {
      const listed = await listAllAlarms();
      setAlarms(listed);
      return listed;
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to list alarms');
      setAlarms([]);
      return [];
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void loadAlarms();
  }, [loadAlarms]);

  useEffect(() => {
    if (!createOpen && !editActionsOpen) return;
    void listTopics()
      .then(setSnsTopics)
      .catch(() => setSnsTopics([]));
  }, [createOpen, editActionsOpen]);

  function resolveSnsArn(choice: string, customArn: string): string | undefined {
    if (choice === SNS_NONE) return undefined;
    if (choice === SNS_CUSTOM) {
      const arn = customArn.trim();
      return arn || undefined;
    }
    return choice;
  }

  function arnsFromSns(choice: string, customArn: string): string[] {
    const arn = resolveSnsArn(choice, customArn);
    return arn ? [arn] : [];
  }

  useEffect(() => {
    if (alarms.length === 0) {
      setSelectedName('');
      return;
    }
    setSelectedName((prev) =>
      alarms.some((a) => a.alarmName === prev) ? prev : alarms[0]!.alarmName,
    );
  }, [alarms]);

  async function handleCreate(): Promise<boolean> {
    const periodN = Number(period);
    const evalN = Number(evaluationPeriods);
    const thresholdN = Number(threshold);
    if ((dimName.trim() && !dimValue.trim()) || (!dimName.trim() && dimValue.trim())) {
      setError('Dimension name and value must both be set or both empty.');
      return false;
    }
    const dimensions =
      dimName.trim() && dimValue.trim()
        ? [{ name: dimName.trim(), value: dimValue.trim() }]
        : undefined;

    setError(null);
    setBusy(true);
    try {
      await putMetricAlarm({
        alarmName,
        alarmDescription: alarmDescription.trim() || undefined,
        namespace,
        metricName,
        statistic,
        period: periodN,
        evaluationPeriods: evalN,
        threshold: thresholdN,
        comparisonOperator,
        dimensions,
        alarmActions: arnsFromSns(createAlarmSns, createCustomAlarmArn),
        insufficientDataActions: arnsFromSns(
          createInsufficientDataSns,
          createCustomInsufficientDataArn,
        ),
      });
      toast.success(`Alarm ${alarmName.trim()} created`);
      const name = alarmName.trim();
      await loadAlarms();
      setSelectedName(name);
      return true;
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to create alarm');
      return false;
    } finally {
      setBusy(false);
    }
  }

  function openEditActionsDialog(alarm: AlarmSummary): void {
    setSelectedName(alarm.alarmName);
    setEditActionsOpen(true);
    void listTopics().then((topics) => {
      setSnsTopics(topics);
      const alarmChoice = firstActionArn(alarm.alarmActions, topics);
      const okChoice = firstActionArn(alarm.okActions, topics);
      const insufficientChoice = firstActionArn(alarm.insufficientDataActions, topics);
      setEditAlarmSns(alarmChoice);
      setEditCustomAlarmArn(alarmChoice === SNS_CUSTOM ? (alarm.alarmActions[0] ?? '') : '');
      setEditOkSns(okChoice);
      setEditCustomOkArn(okChoice === SNS_CUSTOM ? (alarm.okActions[0] ?? '') : '');
      setEditInsufficientDataSns(insufficientChoice);
      setEditCustomInsufficientDataArn(
        insufficientChoice === SNS_CUSTOM ? (alarm.insufficientDataActions[0] ?? '') : '',
      );
    });
  }

  async function handleSaveActions(): Promise<boolean> {
    if (!selected) return false;
    setError(null);
    setBusy(true);
    try {
      await putMetricAlarm(
        putInputFromAlarmSummary(selected, {
          alarmActions: arnsFromSns(editAlarmSns, editCustomAlarmArn),
          okActions: arnsFromSns(editOkSns, editCustomOkArn),
          insufficientDataActions: arnsFromSns(editInsufficientDataSns, editCustomInsufficientDataArn),
        }),
      );
      toast.success(`Alarm ${selected.alarmName} actions updated`);
      await loadAlarms();
      return true;
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to update alarm actions');
      return false;
    } finally {
      setBusy(false);
    }
  }

  function openSetStateDialog(alarm: AlarmSummary): void {
    setSelectedName(alarm.alarmName);
    setStateValue(
      ALARM_STATE_VALUES.includes(alarm.stateValue as AlarmStateValue)
        ? (alarm.stateValue as AlarmStateValue)
        : 'INSUFFICIENT_DATA',
    );
    setStateReason('Manual state change from Simulith Console');
    setSetStateOpen(true);
  }

  async function handleSetState(): Promise<boolean> {
    if (!selectedName) return false;
    const reason = stateReason.trim();
    if (!reason) {
      setError('State reason is required');
      return false;
    }
    setError(null);
    setBusy(true);
    try {
      await setAlarmState({
        alarmName: selectedName,
        stateValue,
        stateReason: reason,
      });
      toast.success(`Alarm ${selectedName} set to ${stateValue}`);
      await loadAlarms();
      return true;
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to set alarm state');
      return false;
    } finally {
      setBusy(false);
    }
  }

  async function handleDelete(): Promise<void> {
    if (!selectedName) return;
    setBusy(true);
    setError(null);
    try {
      await deleteAlarm(selectedName);
      toast.success(`Alarm ${selectedName} deleted`);
      setDeleteOpen(false);
      await loadAlarms();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to delete alarm');
    } finally {
      setBusy(false);
    }
  }

  return (
    <>
      <Notice dismissible>
        Metric alarms via DescribeAlarms, PutMetricAlarm, DeleteAlarms, and SetAlarmState. SNS
        topic ARNs for OK, ALARM, and INSUFFICIENT_DATA actions via create or **SNS actions** edit;
        evaluation runs when metrics are published.
      </Notice>

      {error && (
        <Notice warning dismissible>
          {error}
        </Notice>
      )}

      <Panel
        title="Alarms"
        actions={
          <div className="inline-actions">
            <ActionButton action="refresh" disabled={loading} onClick={() => void loadAlarms()}>
              Refresh
            </ActionButton>
            <ActionButton action="create" disabled={busy} onClick={() => setCreateOpen(true)}>
              Create alarm
            </ActionButton>
          </div>
        }
      >
        <SearchInput value={filter} onChange={setFilter} placeholder="Filter alarms…" />
        {filtered.length ? (
          <DataTable>
            <DataTableHead>
              <tr>
                <th>Name</th>
                <th>State</th>
                <th>Condition</th>
                <th>Actions</th>
              </tr>
            </DataTableHead>
            <DataTableBody>
              {filtered.map((a) => (
                <ClickableRow
                  key={a.alarmName}
                  selected={a.alarmName === selectedName}
                  onSelect={() => setSelectedName(a.alarmName)}
                >
                  <td>
                    <code>{a.alarmName}</code>
                  </td>
                  <td>
                    <StatusBadge tone={alarmTone(a.stateValue)}>{a.stateValue}</StatusBadge>
                  </td>
                  <td>{formatCondition(a)}</td>
                  <td onClick={(e) => e.stopPropagation()}>
                    <div className="form-row">
                      <ActionButton
                        action="delete"
                        iconOnly
                        title="Delete alarm"
                        aria-label="Delete alarm"
                        disabled={busy}
                        onClick={() => {
                          setSelectedName(a.alarmName);
                          setDeleteOpen(true);
                        }}
                      />
                    </div>
                  </td>
                </ClickableRow>
              ))}
            </DataTableBody>
          </DataTable>
        ) : (
          <EmptyState resource="alarms" action="Create an alarm or use CLI/Terraform." />
        )}
      </Panel>

      {selected && (
        <div className="panel-stack" style={{ marginTop: 16 }}>
          <Panel
            title={selected.alarmName}
            actions={
              <div className="inline-actions">
                <ActionButton
                  action="edit"
                  disabled={busy}
                  onClick={() => openEditActionsDialog(selected)}
                >
                  SNS actions
                </ActionButton>
                <ActionButton
                  action="edit"
                  disabled={busy}
                  onClick={() => openSetStateDialog(selected)}
                >
                  Set state
                </ActionButton>
                <ActionButton
                  action="delete"
                  iconOnly
                  title="Delete alarm"
                  aria-label="Delete alarm"
                  disabled={busy}
                  onClick={() => setDeleteOpen(true)}
                />
              </div>
            }
          >
            <div className="detail-grid">
              <DetailField label="ARN">
                <code>{selected.alarmArn}</code>
              </DetailField>
              <DetailField label="State">
                <StatusBadge tone={alarmTone(selected.stateValue)}>{selected.stateValue}</StatusBadge>
              </DetailField>
              <DetailField label="Reason">{selected.stateReason || '—'}</DetailField>
              <DetailField label="Description">{selected.alarmDescription || '—'}</DetailField>
              <DetailField label="Namespace">{selected.namespace}</DetailField>
              <DetailField label="Metric">{selected.metricName}</DetailField>
              <DetailField label="Statistic">{selected.statistic}</DetailField>
              <DetailField label="Period">{selected.period}</DetailField>
              <DetailField label="Eval periods">{selected.evaluationPeriods}</DetailField>
              <DetailField label="Threshold">{selected.threshold}</DetailField>
              <DetailField label="Operator">{selected.comparisonOperator}</DetailField>
              <DetailField label="Dimensions">
                {selected.dimensions.length === 0
                  ? '—'
                  : selected.dimensions.map((d) => `${d.name}=${d.value}`).join(', ')}
              </DetailField>
              <DetailField label="Actions enabled">
                {selected.actionsEnabled ? 'true' : 'false'}
              </DetailField>
              <DetailField label="Alarm actions">
                <code className="break-all">{formatArnList(selected.alarmActions)}</code>
              </DetailField>
              <DetailField label="OK actions">
                <code className="break-all">{formatArnList(selected.okActions)}</code>
              </DetailField>
              <DetailField label="Insufficient data actions">
                <code className="break-all">{formatArnList(selected.insufficientDataActions)}</code>
              </DetailField>
            </div>
          </Panel>
        </div>
      )}

      <FormDialog
        open={createOpen}
        onOpenChange={setCreateOpen}
        title="Create metric alarm"
        description="Threshold alarm via PutMetricAlarm (same fields as aws cloudwatch put-metric-alarm)."
        submitLabel="Create"
        busy={busy}
        onSubmit={() => handleCreate()}
      >
        <FormSection title="Alarm">
          <Field fullWidth label="Alarm name">
            <Input
              value={alarmName}
              onChange={(e) => setAlarmName(e.target.value)}
              className="font-mono"
              placeholder="cpu-high"
            />
          </Field>
          <Field fullWidth label="Description (optional)">
            <Textarea
              rows={2}
              value={alarmDescription}
              onChange={(e) => setAlarmDescription(e.target.value)}
            />
          </Field>
          <Field label="Namespace">
            <Input
              value={namespace}
              onChange={(e) => setNamespace(e.target.value)}
              className="font-mono"
              placeholder="Simulith/Demo"
            />
          </Field>
          <Field label="Metric name">
            <Input
              value={metricName}
              onChange={(e) => setMetricName(e.target.value)}
              className="font-mono"
              placeholder="Latency"
            />
          </Field>
          <div className="form-row flex-wrap">
            <Field label="Statistic">
              <ConsoleSelect
                value={statistic}
                aria-label="Statistic"
                onChange={(e) => setStatistic(e.target.value as (typeof STATISTICS)[number])}
              >
                {STATISTICS.map((s) => (
                  <option key={s} value={s}>
                    {s}
                  </option>
                ))}
              </ConsoleSelect>
            </Field>
            <Field label="Condition">
              <ConsoleSelect
                value={comparisonOperator}
                aria-label="Comparison operator"
                onChange={(e) =>
                  setComparisonOperator(e.target.value as (typeof COMPARISON_OPERATORS)[number])
                }
              >
                {COMPARISON_OPERATORS.map((op) => (
                  <option key={op} value={op}>
                    {op}
                  </option>
                ))}
              </ConsoleSelect>
            </Field>
            <Field label="Datapoints">
              <ConsoleSelect
                value={evaluationPeriods}
                aria-label="Evaluation periods"
                onChange={(e) => setEvaluationPeriods(e.target.value)}
              >
                {['1', '2', '3', '5'].map((n) => (
                  <option key={n} value={n}>
                    {n}
                  </option>
                ))}
              </ConsoleSelect>
            </Field>
          </div>
          <div className="form-row flex-wrap">
            <Field label="Period (seconds)">
              <Input
                type="number"
                value={period}
                onChange={(e) => setPeriod(e.target.value)}
                className="font-mono"
                placeholder="60"
              />
            </Field>
            <Field label="Threshold">
              <Input
                type="number"
                value={threshold}
                onChange={(e) => setThreshold(e.target.value)}
                className="font-mono"
                placeholder="80"
              />
            </Field>
          </div>
          <Field label="Dimension (optional)">
            <div className="form-row flex-wrap">
              <Input
                placeholder="Name"
                value={dimName}
                onChange={(e) => setDimName(e.target.value)}
                className="font-mono"
              />
              <Input
                placeholder="Value"
                value={dimValue}
                onChange={(e) => setDimValue(e.target.value)}
                className="font-mono"
              />
            </div>
          </Field>
          <Field label="Notify on ALARM (SNS)">
            <ConsoleSelect
              value={createAlarmSns}
              aria-label="Alarm SNS action"
              onChange={(e) => setCreateAlarmSns(e.target.value)}
            >
              <option value={SNS_NONE}>None</option>
              {snsTopics.map((t) => (
                <option key={t.topicArn} value={t.topicArn}>
                  {t.name}
                </option>
              ))}
              <option value={SNS_CUSTOM}>Custom ARN…</option>
            </ConsoleSelect>
          </Field>
          {createAlarmSns === SNS_CUSTOM && (
            <Field fullWidth label="Alarm action ARN">
              <Input
                value={createCustomAlarmArn}
                onChange={(e) => setCreateCustomAlarmArn(e.target.value)}
                className="font-mono"
                placeholder="arn:aws:sns:…"
              />
            </Field>
          )}
          <Field label="Notify on INSUFFICIENT_DATA (SNS)">
            <ConsoleSelect
              value={createInsufficientDataSns}
              aria-label="Insufficient data SNS action"
              onChange={(e) => setCreateInsufficientDataSns(e.target.value)}
            >
              <option value={SNS_NONE}>None</option>
              {snsTopics.map((t) => (
                <option key={t.topicArn} value={t.topicArn}>
                  {t.name}
                </option>
              ))}
              <option value={SNS_CUSTOM}>Custom ARN…</option>
            </ConsoleSelect>
          </Field>
          {createInsufficientDataSns === SNS_CUSTOM && (
            <Field fullWidth label="Insufficient data action ARN">
              <Input
                value={createCustomInsufficientDataArn}
                onChange={(e) => setCreateCustomInsufficientDataArn(e.target.value)}
                className="font-mono"
                placeholder="arn:aws:sns:…"
              />
            </Field>
          )}
        </FormSection>
      </FormDialog>

      <FormDialog
        open={editActionsOpen}
        onOpenChange={setEditActionsOpen}
        title="SNS alarm actions"
        description="Update OKActions, AlarmActions, and InsufficientDataActions via PutMetricAlarm (SNS ARNs)."
        submitLabel="Save"
        busy={busy}
        onSubmit={() => handleSaveActions()}
      >
        <FormSection title="Actions">
          <DetailField label="Alarm name">
            <code>{selectedName}</code>
          </DetailField>
          <Field label="Notify on ALARM (SNS)">
            <ConsoleSelect
              value={editAlarmSns}
              aria-label="Alarm SNS action"
              onChange={(e) => setEditAlarmSns(e.target.value)}
            >
              <option value={SNS_NONE}>None</option>
              {snsTopics.map((t) => (
                <option key={t.topicArn} value={t.topicArn}>
                  {t.name}
                </option>
              ))}
              <option value={SNS_CUSTOM}>Custom ARN…</option>
            </ConsoleSelect>
          </Field>
          {editAlarmSns === SNS_CUSTOM && (
            <Field fullWidth label="Alarm action ARN">
              <Input
                value={editCustomAlarmArn}
                onChange={(e) => setEditCustomAlarmArn(e.target.value)}
                className="font-mono"
              />
            </Field>
          )}
          <Field label="Notify on OK (SNS)">
            <ConsoleSelect
              value={editOkSns}
              aria-label="OK SNS action"
              onChange={(e) => setEditOkSns(e.target.value)}
            >
              <option value={SNS_NONE}>None</option>
              {snsTopics.map((t) => (
                <option key={t.topicArn} value={t.topicArn}>
                  {t.name}
                </option>
              ))}
              <option value={SNS_CUSTOM}>Custom ARN…</option>
            </ConsoleSelect>
          </Field>
          {editOkSns === SNS_CUSTOM && (
            <Field fullWidth label="OK action ARN">
              <Input
                value={editCustomOkArn}
                onChange={(e) => setEditCustomOkArn(e.target.value)}
                className="font-mono"
              />
            </Field>
          )}
          <Field label="Notify on INSUFFICIENT_DATA (SNS)">
            <ConsoleSelect
              value={editInsufficientDataSns}
              aria-label="Insufficient data SNS action"
              onChange={(e) => setEditInsufficientDataSns(e.target.value)}
            >
              <option value={SNS_NONE}>None</option>
              {snsTopics.map((t) => (
                <option key={t.topicArn} value={t.topicArn}>
                  {t.name}
                </option>
              ))}
              <option value={SNS_CUSTOM}>Custom ARN…</option>
            </ConsoleSelect>
          </Field>
          {editInsufficientDataSns === SNS_CUSTOM && (
            <Field fullWidth label="Insufficient data action ARN">
              <Input
                value={editCustomInsufficientDataArn}
                onChange={(e) => setEditCustomInsufficientDataArn(e.target.value)}
                className="font-mono"
              />
            </Field>
          )}
        </FormSection>
      </FormDialog>

      <FormDialog
        open={setStateOpen}
        onOpenChange={setSetStateOpen}
        title="Set alarm state"
        description="Manual transition via SetAlarmState (OK, ALARM, or INSUFFICIENT_DATA)."
        submitLabel="Set state"
        busy={busy}
        onSubmit={() => handleSetState()}
      >
        <FormSection title="Alarm">
          <DetailField label="Alarm name">
            <code>{selectedName}</code>
          </DetailField>
          <Field label="State value">
            <ConsoleSelect
              value={stateValue}
              aria-label="State value"
              onChange={(e) => setStateValue(e.target.value as AlarmStateValue)}
            >
              {ALARM_STATE_VALUES.map((s) => (
                <option key={s} value={s}>
                  {s}
                </option>
              ))}
            </ConsoleSelect>
          </Field>
          <Field fullWidth label="State reason">
            <Textarea rows={2} value={stateReason} onChange={(e) => setStateReason(e.target.value)} />
          </Field>
        </FormSection>
      </FormDialog>

      <ConfirmDialog
        open={deleteOpen}
        onOpenChange={setDeleteOpen}
        title="Delete alarm?"
        consequence={`Permanently delete ${selectedName}?`}
        confirmLabel="Delete"
        tone="bad"
        busy={busy}
        onConfirm={() => void handleDelete()}
      />
    </>
  );
}
