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
  EmptyState,
  Field,
  FormDialog,
  FormSection,
  Notice,
  Panel,
  SearchInput,
} from '@/components/console-ui';
import {
  createLogGroup,
  deleteLogGroup,
  deleteLogStream,
  filterLogEvents,
  getLogEvents,
  listLogGroups,
  listLogStreams,
  putLogEvent,
  type LogEventSummary,
  type LogGroupSummary,
  type LogStreamSummary,
} from '../services/cloudwatchlogs';

function formatTs(ms?: number) {
  if (!ms) return '—';
  return new Date(ms).toISOString();
}

type CloudWatchLogsPanelProps = {
  initialLogGroup?: string;
  preferLatestStream?: boolean;
};

function pickDefaultStream(
  listed: LogStreamSummary[],
  previous: string,
  preferLatest: boolean,
): string {
  if (listed.length === 0) return '';
  if (preferLatest) return listed[0]!.name;
  if (previous && listed.some((s) => s.name === previous)) return previous;
  return listed[0]!.name;
}

export default function CloudWatchLogsPanel({
  initialLogGroup,
  preferLatestStream = false,
}: CloudWatchLogsPanelProps) {
  const [groups, setGroups] = useState<LogGroupSummary[]>([]);
  const [streams, setStreams] = useState<LogStreamSummary[]>([]);
  const [events, setEvents] = useState<LogEventSummary[]>([]);
  const [filteredEvents, setFilteredEvents] = useState<LogEventSummary[] | null>(null);
  const [selectedGroup, setSelectedGroup] = useState('');
  const [selectedStream, setSelectedStream] = useState('');
  const [groupFilter, setGroupFilter] = useState('');
  const [streamFilter] = useState('');
  const [logFilterPattern, setLogFilterPattern] = useState('');
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [createGroupOpen, setCreateGroupOpen] = useState(false);
  const [newGroupName, setNewGroupName] = useState('');
  const [writeEventOpen, setWriteEventOpen] = useState(false);
  const [writeStreamName, setWriteStreamName] = useState('');
  const [writeMessage, setWriteMessage] = useState('');
  const [deleteGroupOpen, setDeleteGroupOpen] = useState(false);
  const [deleteStreamOpen, setDeleteStreamOpen] = useState(false);

  const filteredGroups = useMemo(() => {
    const q = groupFilter.trim().toLowerCase();
    if (!q) return groups;
    return groups.filter((g) => g.name.toLowerCase().includes(q));
  }, [groups, groupFilter]);

  const filteredStreams = useMemo(() => {
    const q = streamFilter.trim().toLowerCase();
    if (!q) return streams;
    return streams.filter((s) => s.name.toLowerCase().includes(q));
  }, [streams, streamFilter]);

  const loadGroups = useCallback(async () => {
    setError(null);
    setLoading(true);
    try {
      const listed = await listLogGroups();
      setGroups(listed);
      if (initialLogGroup && listed.some((g) => g.name === initialLogGroup)) {
        setSelectedGroup(initialLogGroup);
      } else if (listed.length > 0 && !listed.some((g) => g.name === selectedGroup)) {
        setSelectedGroup(listed[0]!.name);
      }
      if (listed.length === 0) {
        setSelectedGroup('');
        setSelectedStream('');
        setStreams([]);
        setEvents([]);
        setFilteredEvents(null);
      }
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to list log groups');
      setGroups([]);
    } finally {
      setLoading(false);
    }
  }, [selectedGroup, initialLogGroup]);

  useEffect(() => {
    void loadGroups();
  }, [loadGroups]);

  useEffect(() => {
    if (!selectedGroup) {
      setStreams([]);
      setSelectedStream('');
      setEvents([]);
      setFilteredEvents(null);
      return;
    }
    let cancelled = false;
    (async () => {
      setLoading(true);
      setError(null);
      setFilteredEvents(null);
      try {
        const listed = await listLogStreams(selectedGroup);
        if (cancelled) return;
        setStreams(listed);
        if (listed.length > 0) {
          setSelectedStream((prev) => pickDefaultStream(listed, prev, preferLatestStream));
        } else {
          setSelectedStream('');
          setEvents([]);
        }
      } catch (err) {
        if (cancelled) return;
        setStreams([]);
        setEvents([]);
        setError(err instanceof Error ? err.message : 'Failed to list log streams');
      } finally {
        if (!cancelled) setLoading(false);
      }
    })();
    return () => {
      cancelled = true;
    };
  }, [selectedGroup, preferLatestStream]);

  useEffect(() => {
    if (!selectedGroup || !selectedStream || filteredEvents !== null) {
      if (filteredEvents === null && !selectedStream) setEvents([]);
      return;
    }
    let cancelled = false;
    (async () => {
      setLoading(true);
      setError(null);
      try {
        const listed = await getLogEvents(selectedGroup, selectedStream, 50);
        if (cancelled) return;
        setEvents(listed);
      } catch (err) {
        if (cancelled) return;
        setEvents([]);
        setError(err instanceof Error ? err.message : 'Failed to load log events');
      } finally {
        if (!cancelled) setLoading(false);
      }
    })();
    return () => {
      cancelled = true;
    };
  }, [selectedGroup, selectedStream, filteredEvents]);

  const group = groups.find((g) => g.name === selectedGroup) ?? null;
  const stream = streams.find((s) => s.name === selectedStream) ?? null;
  const displayEvents = filteredEvents ?? events;

  async function handleFilterLogEvents() {
    if (!selectedGroup) return;
    setLoading(true);
    setError(null);
    try {
      const listed = await filterLogEvents(selectedGroup, logFilterPattern, 50);
      setFilteredEvents(listed);
      toast.message(`FilterLogEvents returned ${listed.length} event(s)`);
    } catch (err) {
      setFilteredEvents(null);
      setError(err instanceof Error ? err.message : 'Failed to filter log events');
    } finally {
      setLoading(false);
    }
  }

  function clearFilterResults() {
    setFilteredEvents(null);
  }

  async function reloadStreamEvents(groupName: string, streamName: string) {
    setFilteredEvents(null);
    const listed = await getLogEvents(groupName, streamName, 50);
    setEvents(listed);
  }

  async function handleDeleteLogStream() {
    if (!selectedGroup || !selectedStream) return;
    const groupName = selectedGroup;
    const streamName = selectedStream;
    setLoading(true);
    try {
      await deleteLogStream(groupName, streamName);
      toast.success(`Deleted log stream ${streamName}`);
      setDeleteStreamOpen(false);
      setSelectedStream('');
      setEvents([]);
      setFilteredEvents(null);
      const listed = await listLogStreams(groupName);
      setStreams(listed);
      if (listed.length > 0) {
        setSelectedStream(listed[0]!.name);
      }
    } catch (err) {
      toast.error(err instanceof Error ? err.message : 'Failed to delete log stream');
    } finally {
      setLoading(false);
    }
  }

  async function handleDeleteLogGroup() {
    if (!selectedGroup) return;
    const name = selectedGroup;
    setLoading(true);
    try {
      await deleteLogGroup(name);
      toast.success(`Deleted log group ${name}`);
      setDeleteGroupOpen(false);
      setSelectedGroup('');
      setSelectedStream('');
      setStreams([]);
      setEvents([]);
      setFilteredEvents(null);
      await loadGroups();
    } catch (err) {
      toast.error(err instanceof Error ? err.message : 'Failed to delete log group');
    } finally {
      setLoading(false);
    }
  }

  async function handleCreateLogGroup() {
    const name = newGroupName.trim();
    if (!name) {
      toast.error('Enter a log group name');
      return false;
    }
    setLoading(true);
    try {
      await createLogGroup(name);
      toast.success(`Created log group ${name}`);
      setNewGroupName('');
      setCreateGroupOpen(false);
      await loadGroups();
      setSelectedGroup(name);
      return true;
    } catch (err) {
      toast.error(err instanceof Error ? err.message : 'Failed to create log group');
      return false;
    } finally {
      setLoading(false);
    }
  }

  async function handleWriteLogEvent() {
    if (!selectedGroup) {
      toast.error('Select a log group');
      return false;
    }
    setLoading(true);
    try {
      const streamName = writeStreamName.trim();
      await putLogEvent(selectedGroup, streamName, writeMessage);
      toast.success('Log event written');
      setWriteMessage('');
      setWriteEventOpen(false);
      const listed = await listLogStreams(selectedGroup);
      setStreams(listed);
      const stream =
        streamName && listed.some((s) => s.name === streamName)
          ? streamName
          : pickDefaultStream(listed, streamName, false);
      setSelectedStream(stream);
      if (stream) {
        await reloadStreamEvents(selectedGroup, stream);
      }
      return true;
    } catch (err) {
      toast.error(err instanceof Error ? err.message : 'Failed to write log event');
      return false;
    } finally {
      setLoading(false);
    }
  }

  return (
    <>
      {error && (
        <Notice warning dismissible>
          {error}
        </Notice>
      )}

      <Panel
        title="Log groups"
        actions={
          <div className="inline-actions">
            <ActionButton action="refresh" disabled={loading} onClick={() => void loadGroups()}>
              Refresh
            </ActionButton>
            <ActionButton action="create" disabled={loading} onClick={() => setCreateGroupOpen(true)}>
              Create log group
            </ActionButton>
          </div>
        }
      >
        <SearchInput value={groupFilter} onChange={setGroupFilter} placeholder="Filter log groups…" />
        {filteredGroups.length ? (
          <DataTable>
            <DataTableHead>
              <tr>
                <th>Name</th>
                <th>Streams</th>
                <th>Events</th>
                <th />
              </tr>
            </DataTableHead>
            <DataTableBody>
              {filteredGroups.map((g) => (
                <ClickableRow
                  key={g.name}
                  selected={g.name === selectedGroup}
                  onSelect={() => {
                    setSelectedGroup(g.name);
                    setFilteredEvents(null);
                  }}
                >
                  <td>
                    <code>{g.name}</code>
                  </td>
                  <td>{g.name === selectedGroup ? streams.length : '—'}</td>
                  <td>{g.name === selectedGroup ? displayEvents.length : '—'}</td>
                  <td onClick={(e) => e.stopPropagation()} />
                </ClickableRow>
              ))}
            </DataTableBody>
          </DataTable>
        ) : (
          <EmptyState resource="log groups" action="Create a log group or invoke Lambda to emit logs." />
        )}
      </Panel>

      {group && (
        <div className="panel-stack" style={{ marginTop: 16 }}>
          <Panel
            title={group.name}
            actions={
              <ActionButton
                action="delete"
                iconOnly
                disabled={loading}
                title="Delete log group"
                aria-label="Delete log group"
                onClick={() => setDeleteGroupOpen(true)}
              />
            }
          >
            <div className="form-row flex-wrap">
              <Field label="Log stream">
                <ConsoleSelect
                  value={selectedStream}
                  aria-label="Log stream"
                  onChange={(e) => {
                    setSelectedStream(e.target.value);
                    setFilteredEvents(null);
                  }}
                >
                  {filteredStreams.map((s) => (
                    <option key={s.name} value={s.name}>
                      {s.name}
                    </option>
                  ))}
                </ConsoleSelect>
              </Field>
              <ActionButton
                action="delete"
                disabled={loading || !selectedStream}
                onClick={() => setDeleteStreamOpen(true)}
              >
                Delete log stream
              </ActionButton>
              <ActionButton
                action="create"
                disabled={loading}
                onClick={() => {
                  setWriteStreamName(selectedStream);
                  setWriteEventOpen(true);
                }}
              >
                Write log event
              </ActionButton>
            </div>

            <Panel title="FilterLogEvents" className="action-panel">
              <Field label="Filter pattern" hint="Optional CloudWatch filter pattern">
                <Input
                  value={logFilterPattern}
                  onChange={(e) => setLogFilterPattern(e.target.value)}
                  className="font-mono text-sm"
                  placeholder="ERROR"
                />
              </Field>
              <div className="inline-actions">
                <ActionButton action="run" disabled={loading} onClick={() => void handleFilterLogEvents()}>
                  Run FilterLogEvents
                </ActionButton>
                {filteredEvents !== null ? (
                  <ActionButton action="remove" disabled={loading} onClick={clearFilterResults}>
                    Clear filter results
                  </ActionButton>
                ) : null}
              </div>
            </Panel>

            {displayEvents.length ? (
              <DataTable className="mt-3">
                <DataTableHead>
                  <tr>
                    <th>Timestamp</th>
                    <th>Stream</th>
                    <th>Message</th>
                  </tr>
                </DataTableHead>
                <DataTableBody>
                  {displayEvents.map((ev, i) => (
                    <tr key={`${ev.timestampMs ?? 0}-${i}`}>
                      <td>
                        <code>{formatTs(ev.timestampMs)}</code>
                      </td>
                      <td>
                        <code>{stream?.name ?? '—'}</code>
                      </td>
                      <td>
                        <code className="cell-value">{ev.message}</code>
                      </td>
                    </tr>
                  ))}
                </DataTableBody>
              </DataTable>
            ) : (
              <EmptyState resource="log events" action="Select a stream or run FilterLogEvents." />
            )}
          </Panel>
        </div>
      )}

      <ConfirmDialog
        open={deleteStreamOpen}
        onOpenChange={setDeleteStreamOpen}
        title={stream ? `Delete log stream ${stream.name}?` : 'Delete log stream?'}
        consequence="Removes the stream and its events from local state."
        confirmLabel="Delete log stream"
        tone="bad"
        busy={loading}
        onConfirm={() => void handleDeleteLogStream()}
      />

      <ConfirmDialog
        open={deleteGroupOpen}
        onOpenChange={setDeleteGroupOpen}
        title={group ? `Delete log group ${group.name}?` : 'Delete log group?'}
        consequence="Removes the log group and its streams from local state."
        confirmLabel="Delete log group"
        tone="bad"
        busy={loading}
        onConfirm={() => void handleDeleteLogGroup()}
      />

      <FormDialog
        open={createGroupOpen}
        onOpenChange={setCreateGroupOpen}
        title="Create log group"
        description="Calls CreateLogGroup on the local runtime."
        submitLabel="Create"
        busy={loading}
        onSubmit={() => handleCreateLogGroup()}
      >
        <FormSection title="Log group">
          <Field fullWidth label="Log group name">
            <Input
              value={newGroupName}
              onChange={(e) => setNewGroupName(e.target.value)}
              placeholder="/aws/lambda/my-fn"
              className="font-mono text-sm"
            />
          </Field>
        </FormSection>
      </FormDialog>

      <FormDialog
        open={writeEventOpen}
        onOpenChange={setWriteEventOpen}
        title={`Write log event to ${group?.name ?? 'log group'}`}
        description="PutLogEvents on the stream (CreateLogStream runs automatically if the stream is new)."
        submitLabel="Write"
        busy={loading}
        onSubmit={() => handleWriteLogEvent()}
      >
        <FormSection title="Event">
          <Field fullWidth label="Log stream" hint="Pick an existing stream or enter a new name">
            <ConsoleSelect
              value={streams.some((s) => s.name === writeStreamName) ? writeStreamName : ''}
              aria-label="Existing log stream"
              onChange={(e) => setWriteStreamName(e.target.value)}
            >
              <option value="">Custom name below</option>
              {streams.map((s) => (
                <option key={s.name} value={s.name}>
                  {s.name}
                </option>
              ))}
            </ConsoleSelect>
            <Input
              value={writeStreamName}
              onChange={(e) => setWriteStreamName(e.target.value)}
              placeholder="my-stream"
              className="font-mono text-sm mt-2"
            />
          </Field>
          <Field fullWidth label="Message">
            <Textarea
              rows={4}
              value={writeMessage}
              onChange={(e) => setWriteMessage(e.target.value)}
              className="font-mono text-sm"
              placeholder="Hello from Simulith Console"
            />
          </Field>
        </FormSection>
      </FormDialog>
    </>
  );
}
