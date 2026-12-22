import type { AttributeValue } from '@aws-sdk/client-dynamodb';
import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { X } from 'lucide-react';
import { toast } from 'sonner';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { Textarea } from '@/components/ui/textarea';
import {
  ActionButton,
  ComingSoonTooltip,
  ConfirmDialog,
  ConsoleSelect,
  CopyButton,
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
  ResourceList,
  ResourceRow,
  SearchInput,
  StatusBadge,
  Tabs,
} from '@/components/console-ui';
import {
  getItemDocument,
  parseJsonDocument,
  putItemDocument,
} from '../services/dynamodb-document';
import {
  createGlobalSecondaryIndex,
  createTable,
  deleteGlobalSecondaryIndex,
  updateGlobalSecondaryIndexThroughput,
  deleteItem,
  deleteTable,
  describeTableGsis,
  describeTableKeys,
  describeTableSummary,
  isServerFilterOp,
  isUnaryFilterOp,
  listTables,
  type GsiSummary,
  type ScalarType,
  type TableSummary,
  putItem,
  queryTable,
  scanTable,
  updateTableStream,
  updateItem,
  type StreamViewType,
  type ItemRow,
  type TableKeys,
} from '../services/dynamodb';
import {
  describeTableStream,
  loadRecentStreamRecords,
  type StreamRecordRow,
  type TableStreamSummary,
} from '../services/dynamodb-streams';

type ItemEditorMode = 'simple' | 'json';
type BrowseMode = 'scan' | 'query';

function parseExtraAttributes(text: string): Record<string, string> {
  const attrs: Record<string, string> = {};
  for (const line of text.split('\n')) {
    const trimmed = line.trim();
    if (!trimmed) continue;
    const eq = trimmed.indexOf('=');
    if (eq <= 0) continue;
    attrs[trimmed.slice(0, eq).trim()] = trimmed.slice(eq + 1).trim();
  }
  return attrs;
}

function defaultPutJsonTemplate(keys: TableKeys): string {
  const doc: Record<string, unknown> = {
    [keys.hashKey]: '',
    profile: { name: 'Ada', tags: ['a', 'b'] },
  };
  if (keys.rangeKey) {
    doc[keys.rangeKey] = '';
  }
  return JSON.stringify(doc, null, 2);
}

const MAX_CELL_CHARS = 96;
const MAX_ATTR_COLUMNS = 16;

function itemAttributeColumns(items: ItemRow[], keys: TableKeys): string[] {
  const names = new Set<string>();
  for (const row of items) {
    for (const k of Object.keys(row)) names.add(k);
  }
  const rest = [...names]
    .filter((k) => k !== keys.hashKey && k !== keys.rangeKey)
    .sort((a, b) => a.localeCompare(b));
  const cols = [keys.hashKey];
  if (keys.rangeKey) cols.push(keys.rangeKey);
  const merged = [...cols, ...rest];
  return merged.length > MAX_ATTR_COLUMNS ? merged.slice(0, MAX_ATTR_COLUMNS) : merged;
}

function formatAttributeCell(raw: string | undefined): { text: string; title?: string } {
  if (raw === undefined || raw === '') return { text: '—' };
  const trimmed = raw.trim();
  if (trimmed.length <= MAX_CELL_CHARS) return { text: trimmed };
  return { text: `${trimmed.slice(0, MAX_CELL_CHARS)}…`, title: raw };
}

type ExploreFilter = { attr: string; op: string; value: string };

type AppliedExplore = {
  mode: BrowseMode;
  indexName?: string;
  keys: TableKeys;
  hashValue: string;
  skOp: string;
  sk: string;
  filters: ExploreFilter[];
};

const FILTER_OPS: { value: string; label: string; enabled: boolean }[] = [
  { value: '=', label: 'Equal to', enabled: true },
  { value: '<>', label: 'Not equal to', enabled: true },
  { value: '>', label: 'Greater than', enabled: true },
  { value: '>=', label: 'Greater than or equal to', enabled: true },
  { value: '<', label: 'Less than', enabled: true },
  { value: '<=', label: 'Less than or equal to', enabled: true },
  { value: 'contains', label: 'Contains', enabled: true },
  { value: 'begins_with', label: 'Begins with', enabled: true },
  { value: 'exists', label: 'Exists', enabled: true },
  { value: 'not_exists', label: 'Not exists', enabled: true },
];

function itemRowKey(row: ItemRow, keys: TableKeys): string {
  if (keys.rangeKey) {
    return `${row[keys.hashKey] ?? ''}|${row[keys.rangeKey] ?? ''}`;
  }
  return row[keys.hashKey] ?? '';
}

export default function DynamoDBPage() {
  const [tables, setTables] = useState<string[]>([]);
  const [selected, setSelected] = useState('');
  const [tableKeys, setTableKeys] = useState<TableKeys | null>(null);
  const [items, setItems] = useState<ItemRow[]>([]);
  const [lastKey, setLastKey] = useState<Record<string, AttributeValue> | undefined>();
  const [pageStarts, setPageStarts] = useState<(Record<string, AttributeValue> | undefined)[]>([
    undefined,
  ]);
  const [pageIndex, setPageIndex] = useState(0);
  const [tablesLoading, setTablesLoading] = useState(false);
  const [tableMetaLoading, setTableMetaLoading] = useState(false);
  const [itemsLoading, setItemsLoading] = useState(false);
  const [actionBusy, setActionBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const [createOpen, setCreateOpen] = useState(false);
  const [newTableName, setNewTableName] = useState('');
  const [newHashKey, setNewHashKey] = useState('id');
  const [newRangeKey, setNewRangeKey] = useState('');
  const [newBilling, setNewBilling] = useState('PAY_PER_REQUEST');
  const [newTableClass, setNewTableClass] = useState('STANDARD');
  const [newRcu, setNewRcu] = useState('5');
  const [newWcu, setNewWcu] = useState('5');
  const [deleteTableDialog, setDeleteTableDialog] = useState(false);

  const [putOpen, setPutOpen] = useState(false);
  const [putMode, setPutMode] = useState<ItemEditorMode>('simple');
  const [putKeyValues, setPutKeyValues] = useState<Record<string, string>>({});
  const [putExtras, setPutExtras] = useState('');
  const [putJsonText, setPutJsonText] = useState('');

  const [editRow, setEditRow] = useState<ItemRow | null>(null);
  const [editMode, setEditMode] = useState<ItemEditorMode>('simple');
  const [editValues, setEditValues] = useState<Record<string, string>>({});
  const [editJsonText, setEditJsonText] = useState('');
  const [editJsonLoading, setEditJsonLoading] = useState(false);
  const [deleteItemDialog, setDeleteItemDialog] = useState<ItemRow | null>(null);

  const [browseMode, setBrowseMode] = useState<BrowseMode>('scan');
  const [queryPartition, setQueryPartition] = useState('');
  const [querySkOp, setQuerySkOp] = useState('=');
  const [querySk, setQuerySk] = useState('');
  const [querySk2, setQuerySk2] = useState('');
  const [draftFilters, setDraftFilters] = useState<ExploreFilter[]>([]);
  const [selectedIndex, setSelectedIndex] = useState('');
  const [appliedExplore, setAppliedExplore] = useState<AppliedExplore | null>(null);
  const appliedExploreRef = useRef<AppliedExplore | null>(null);
  const [tableGsis, setTableGsis] = useState<GsiSummary[]>([]);
  const [tableFilter, setTableFilter] = useState('');
  const [detailTab, setDetailTab] = useState('Explore items');
  const [tableSummary, setTableSummary] = useState<TableSummary | null>(null);
  const [checkedRowKeys, setCheckedRowKeys] = useState<string[]>([]);
  const [clientPageSize, setClientPageSize] = useState(10);
  const [clientPage, setClientPage] = useState(0);
  const [bulkDeleteOpen, setBulkDeleteOpen] = useState(false);
  const [gsiOpen, setGsiOpen] = useState(false);
  const [gsiName, setGsiName] = useState('');
  const [gsiHash, setGsiHash] = useState('');
  const [gsiHashType, setGsiHashType] = useState<ScalarType>('S');
  const [gsiRange, setGsiRange] = useState('');
  const [gsiRangeType, setGsiRangeType] = useState<ScalarType>('S');
  const [gsiProjection, setGsiProjection] = useState<'ALL' | 'KEYS_ONLY'>('ALL');
  const [gsiRcu, setGsiRcu] = useState('5');
  const [gsiWcu, setGsiWcu] = useState('5');
  const [gsiError, setGsiError] = useState<string | null>(null);
  const [deleteGsiName, setDeleteGsiName] = useState<string | null>(null);
  const [editGsiThroughput, setEditGsiThroughput] = useState<GsiSummary | null>(null);
  const [editGsiRcu, setEditGsiRcu] = useState('5');
  const [editGsiWcu, setEditGsiWcu] = useState('5');
  const [tableKeysCache, setTableKeysCache] = useState<Record<string, TableKeys>>({});
  const [streamSummary, setStreamSummary] = useState<TableStreamSummary | null>(null);
  const [streamRecords, setStreamRecords] = useState<StreamRecordRow[]>([]);
  const [streamsLoading, setStreamsLoading] = useState(false);
  const [streamsRecordsLoading, setStreamsRecordsLoading] = useState(false);
  const [streamsError, setStreamsError] = useState<string | null>(null);
  const [enableStreamOpen, setEnableStreamOpen] = useState(false);
  const [streamViewType, setStreamViewType] = useState<StreamViewType>('NEW_AND_OLD_IMAGES');
  const [streamActionBusy, setStreamActionBusy] = useState(false);
  const [disableStreamOpen, setDisableStreamOpen] = useState(false);

  const filteredTables = useMemo(
    () => tables.filter((name) => name.toLowerCase().includes(tableFilter.toLowerCase())),
    [tables, tableFilter],
  );

  const refreshStreams = useCallback(async () => {
    if (!selected) return;
    setStreamsError(null);
    setStreamsLoading(true);
    setStreamSummary(null);
    setStreamRecords([]);
    try {
      const summary = await describeTableStream(selected);
      setStreamSummary(summary);
      if (summary) {
        setStreamsRecordsLoading(true);
        const recs = await loadRecentStreamRecords(summary);
        setStreamRecords(recs);
      }
    } catch (err) {
      setStreamsError(err instanceof Error ? err.message : 'Failed to load stream');
    } finally {
      setStreamsLoading(false);
      setStreamsRecordsLoading(false);
    }
  }, [selected]);

  async function reloadTableMeta() {
    if (!selected) return;
    const summary = await describeTableSummary(selected);
    setTableSummary(summary);
  }

  async function handleEnableStream() {
    if (!selected) return false;
    setStreamActionBusy(true);
    setStreamsError(null);
    try {
      await updateTableStream(selected, true, streamViewType);
      toast.success(`Stream enabled on ${selected} (${streamViewType})`);
      setEnableStreamOpen(false);
      await reloadTableMeta();
      await refreshStreams();
      return true;
    } catch (err) {
      toast.error(err instanceof Error ? err.message : 'Failed to enable stream');
      return false;
    } finally {
      setStreamActionBusy(false);
    }
  }

  async function handleDisableStream() {
    if (!selected) return;
    setStreamActionBusy(true);
    setStreamsError(null);
    try {
      await updateTableStream(selected, false);
      toast.success(`Stream disabled on ${selected}`);
      setDisableStreamOpen(false);
      await reloadTableMeta();
      await refreshStreams();
    } catch (err) {
      toast.error(err instanceof Error ? err.message : 'Failed to disable stream');
    } finally {
      setStreamActionBusy(false);
    }
  }

  useEffect(() => {
    if (detailTab === 'Streams' && selected) {
      void refreshStreams();
    }
  }, [detailTab, selected, refreshStreams]);

  const loadTables = useCallback(async () => {
    setError(null);
    setTablesLoading(true);
    try {
      const names = await listTables();
      setTables(names);
      names.forEach((name) => {
        void describeTableKeys(name)
          .then((keys) => {
            setTableKeysCache((prev) => ({ ...prev, [name]: keys }));
          })
          .catch(() => {});
      });
      if (names.length === 0) {
        setSelected('');
        setItems([]);
        setTableKeys(null);
        setTableSummary(null);
      } else {
        setSelected((prev) => (prev && names.includes(prev) ? prev : names[0]));
      }
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to list tables');
    } finally {
      setTablesLoading(false);
    }
  }, []);

  const loadPage = useCallback(
    async (startKey: Record<string, AttributeValue> | undefined, explore: AppliedExplore) => {
      if (!selected) return;
      setError(null);
      setItemsLoading(true);
      try {
        const filters = explore.filters.filter((f) => f.attr.trim());
        const page =
          explore.mode === 'query'
            ? await queryTable(
                selected,
                explore.keys,
                {
                  hashValue: explore.hashValue,
                  rangeEquals: explore.skOp === '=' ? explore.sk : undefined,
                  rangeBeginsWith: explore.skOp === 'begins_with' ? explore.sk : undefined,
                  indexName: explore.indexName,
                  filters,
                },
                startKey,
              )
            : await scanTable(
                selected,
                startKey,
                filters,
                explore.mode === 'scan' ? explore.indexName : undefined,
              );
        setItems(page.items);
        setLastKey(page.lastKey);
        appliedExploreRef.current = explore;
        setAppliedExplore(explore);
        setClientPage(0);
        setCheckedRowKeys([]);
      } catch (err) {
        setError(
          err instanceof Error
            ? err.message
            : explore.mode === 'query'
              ? 'Failed to query table'
              : 'Failed to scan table',
        );
      } finally {
        setItemsLoading(false);
      }
    },
    [selected],
  );

  const resetScanPagination = useCallback(() => {
    setPageStarts([undefined]);
    setPageIndex(0);
  }, []);

  const refreshItems = useCallback(async () => {
    const explore =
      appliedExploreRef.current ??
      (tableKeys
        ? {
            mode: 'scan' as const,
            keys: tableKeys,
            hashValue: '',
            skOp: '=',
            sk: '',
            filters: [],
          }
        : null);
    if (!explore) return;
    resetScanPagination();
    await loadPage(undefined, explore);
  }, [loadPage, resetScanPagination, tableKeys]);

  const goToPage = useCallback(
    (index: number) => {
      const explore = appliedExploreRef.current;
      if (!explore) return;
      const start = pageStarts[index];
      setPageIndex(index);
      void loadPage(start, explore);
    },
    [loadPage, pageStarts],
  );

  const handleNextPage = useCallback(() => {
    if (!lastKey) return;
    if (pageIndex + 1 < pageStarts.length) {
      goToPage(pageIndex + 1);
      return;
    }
    setPageStarts((prev) => [...prev, lastKey]);
    setPageIndex(pageIndex + 1);
    const explore = appliedExploreRef.current;
    if (!explore) return;
    void loadPage(lastKey, explore);
  }, [goToPage, lastKey, pageIndex, pageStarts.length, loadPage]);

  const handlePrevPage = useCallback(() => {
    if (pageIndex > 0) goToPage(pageIndex - 1);
  }, [goToPage, pageIndex]);

  useEffect(() => {
    void loadTables();
  }, [loadTables]);

  useEffect(() => {
    if (!selected) {
      setTableKeys(null);
      setTableSummary(null);
      setTableGsis([]);
      setSelectedIndex('');
      setItems([]);
      setLastKey(undefined);
      appliedExploreRef.current = null;
      setAppliedExplore(null);
      return;
    }

    let cancelled = false;
    resetScanPagination();
    setQueryPartition('');
    setQuerySk('');
    setQuerySk2('');
    setQuerySkOp('=');
    setDraftFilters([]);
    setSelectedIndex('');
    setItems([]);
    setLastKey(undefined);
    setTableKeys(null);
    setTableSummary(null);
    setTableGsis([]);
    setCheckedRowKeys([]);
    appliedExploreRef.current = null;
    setAppliedExplore(null);
    setClientPage(0);
    setTableMetaLoading(true);
    setError(null);

    void (async () => {
      try {
        const keys = await describeTableKeys(selected);
        const summary = await describeTableSummary(selected);
        const gsis = await describeTableGsis(selected);
        if (cancelled) return;
        setTableSummary(summary);
        setTableGsis(gsis);
        setTableKeys(keys);
        setTableKeysCache((prev) => ({ ...prev, [selected]: keys }));
        const initial: Record<string, string> = {};
        initial[keys.hashKey] = '';
        if (keys.rangeKey) initial[keys.rangeKey] = '';
        setPutKeyValues(initial);
        setPutJsonText(defaultPutJsonTemplate(keys));
      } catch (err) {
        if (cancelled) return;
        setTableKeys(null);
        setTableSummary(null);
        setError(err instanceof Error ? err.message : 'Failed to describe table');
      } finally {
        if (!cancelled) setTableMetaLoading(false);
      }
    })();

    return () => {
      cancelled = true;
    };
  }, [selected, resetScanPagination]);

  const selectedGsi = tableGsis.find((gsi) => gsi.name === selectedIndex);
  const queryKeys: TableKeys | null = selectedGsi
    ? { hashKey: selectedGsi.hashKey, rangeKey: selectedGsi.rangeKey }
    : tableKeys;

  function handleBrowseModeChange(tab: string) {
    const mode: BrowseMode = tab === 'Scan' ? 'scan' : 'query';
    setBrowseMode(mode);
  }

  function handleIndexChange(name: string) {
    setSelectedIndex(name);
    setQueryPartition('');
    setQuerySk('');
    setQuerySk2('');
    setQuerySkOp('=');
  }

  function handleRunExplore() {
    if (!queryKeys) return;
    if (browseMode === 'query' && !queryPartition.trim()) {
      setError('Partition key value is required for Query');
      return;
    }
    if (
      browseMode === 'query' &&
      queryKeys.rangeKey &&
      querySk.trim() &&
      !['=', 'begins_with'].includes(querySkOp)
    ) {
      setError(
        `Sort key operator "${querySkOp}" is not supported in Console yet. Use = or begins_with, or CLI/SDK.`,
      );
      return;
    }
    const filters = draftFilters.filter((f) => f.attr.trim());
    const unsupported = filters.find((f) => !isServerFilterOp(f.op));
    if (unsupported) {
      setError(`Filter operator "${unsupported.op}" is not supported.`);
      return;
    }
    const missingValue = filters.find((f) => !isUnaryFilterOp(f.op) && !f.value.trim());
    if (missingValue) {
      setError(`Filter value is required for attribute "${missingValue.attr}".`);
      return;
    }
    const explore: AppliedExplore = {
      mode: browseMode,
      indexName: selectedIndex || undefined,
      keys: queryKeys,
      hashValue: queryPartition,
      skOp: querySkOp,
      sk: querySk,
      filters,
    };
    setError(null);
    resetScanPagination();
    void loadPage(undefined, explore);
  }

  function handleResetExplore() {
    setBrowseMode('scan');
    setSelectedIndex('');
    setQueryPartition('');
    setQuerySk('');
    setQuerySk2('');
    setQuerySkOp('=');
    setDraftFilters([]);
    setItems([]);
    setLastKey(undefined);
    appliedExploreRef.current = null;
    setAppliedExplore(null);
    setCheckedRowKeys([]);
    setClientPage(0);
    resetScanPagination();
    setError(null);
  }

  const filteredItems = items;

  const attributeColumns = useMemo(
    () => (tableKeys ? itemAttributeColumns(filteredItems, tableKeys) : []),
    [filteredItems, tableKeys],
  );

  const clientPageCount = Math.max(1, Math.ceil(filteredItems.length / clientPageSize));
  const pageRows = useMemo(
    () =>
      filteredItems.slice(clientPage * clientPageSize, (clientPage + 1) * clientPageSize),
    [filteredItems, clientPage, clientPageSize],
  );

  const toolbarSelectedRows = useMemo(() => {
    if (!tableKeys) return [];
    return filteredItems.filter((row) => checkedRowKeys.includes(itemRowKey(row, tableKeys)));
  }, [filteredItems, checkedRowKeys, tableKeys]);

  async function handleDuplicateSelected() {
    const row = toolbarSelectedRows[0];
    if (!row || !tableKeys) return;
    setActionBusy(true);
    setError(null);
    try {
      const json = await loadItemJsonDocument(row);
      setPutMode('json');
      setPutJsonText(json);
      setPutOpen(true);
      toast.message('Change the partition key (and sort key if any) before saving the duplicate.');
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to load item for duplicate');
    } finally {
      setActionBusy(false);
    }
  }

  function exportItemsCsv() {
    if (!tableKeys || !filteredItems.length) return;
    const cols = attributeColumns;
    const esc = (s: string) => `"${s.replace(/"/g, '""')}"`;
    const csv = [
      cols.map(esc).join(','),
      ...filteredItems.map((row) => cols.map((c) => esc(row[c] ?? '')).join(',')),
    ].join('\n');
    const url = URL.createObjectURL(new Blob([csv], { type: 'text/csv' }));
    const a = document.createElement('a');
    a.href = url;
    a.download = `${selected || 'results'}.csv`;
    a.click();
    URL.revokeObjectURL(url);
    toast.success(`Downloaded ${filteredItems.length} item(s) as CSV`);
  }

  function handleExplorePagePrev() {
    if (clientPage > 0) {
      setClientPage((p) => p - 1);
      return;
    }
    if (pageIndex > 0) handlePrevPage();
  }

  function handleExplorePageNext() {
    const pageCount = Math.max(1, Math.ceil(filteredItems.length / clientPageSize));
    if (clientPage + 1 < pageCount) {
      setClientPage((p) => p + 1);
      return;
    }
    if (lastKey) handleNextPage();
  }

  function openCreateIndex() {
    setGsiName('');
    setGsiHash('');
    setGsiHashType('S');
    setGsiRange('');
    setGsiRangeType('S');
    setGsiProjection('ALL');
    setGsiRcu('5');
    setGsiWcu('5');
    setGsiError(null);
    setGsiOpen(true);
  }

  async function handleCreateIndex(): Promise<boolean> {
    if (!selected) return false;
    const indexName = gsiName.trim();
    const hashKey = gsiHash.trim();
    const rangeKey = gsiRange.trim();
    if (!indexName || !hashKey) {
      setGsiError('Index name and partition key are required');
      return false;
    }
    let provisioned: { read: number; write: number } | undefined;
    if (tableSummary?.billingMode === 'PROVISIONED') {
      const read = Number(gsiRcu);
      const write = Number(gsiWcu);
      if (!Number.isInteger(read) || read < 1 || !Number.isInteger(write) || write < 1) {
        setGsiError('Read and write capacity must be integers of at least 1');
        return false;
      }
      provisioned = { read, write };
    }
    setActionBusy(true);
    setGsiError(null);
    try {
      await createGlobalSecondaryIndex(selected, {
        indexName,
        hashKey,
        hashKeyType: gsiHashType,
        rangeKey: rangeKey || undefined,
        rangeKeyType: rangeKey ? gsiRangeType : undefined,
        projection: gsiProjection,
        provisioned,
      });
      toast.success(`Index ${indexName} created`);
      const [summary, gsis] = await Promise.all([
        describeTableSummary(selected),
        describeTableGsis(selected),
      ]);
      setTableSummary(summary);
      setTableGsis(gsis);
      return true;
    } catch (err) {
      setGsiError(err instanceof Error ? err.message : 'Failed to create index');
      return false;
    } finally {
      setActionBusy(false);
    }
  }

  function openEditGsiThroughput(gsi: GsiSummary) {
    setEditGsiThroughput(gsi);
    setEditGsiRcu(String(gsi.readCapacity ?? 5));
    setEditGsiWcu(String(gsi.writeCapacity ?? 5));
  }

  async function handleUpdateGsiThroughput(): Promise<boolean> {
    if (!selected || !editGsiThroughput) return false;
    const read = Number(editGsiRcu);
    const write = Number(editGsiWcu);
    if (!Number.isFinite(read) || read < 1 || !Number.isFinite(write) || write < 1) {
      setError('Read and write capacity units must be at least 1');
      return false;
    }
    setActionBusy(true);
    setError(null);
    try {
      await updateGlobalSecondaryIndexThroughput(selected, editGsiThroughput.name, read, write);
      toast.success(`Index ${editGsiThroughput.name} throughput updated`);
      const [summary, gsis] = await Promise.all([
        describeTableSummary(selected),
        describeTableGsis(selected),
      ]);
      setTableSummary(summary);
      setTableGsis(gsis);
      setEditGsiThroughput(null);
      return true;
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to update index throughput');
      return false;
    } finally {
      setActionBusy(false);
    }
  }

  async function handleDeleteGsi(): Promise<void> {
    if (!selected || !deleteGsiName) return;
    setActionBusy(true);
    setError(null);
    try {
      await deleteGlobalSecondaryIndex(selected, deleteGsiName);
      toast.success(`Index ${deleteGsiName} deleted`);
      if (selectedIndex === deleteGsiName) {
        setSelectedIndex('');
        setBrowseMode('scan');
      }
      const [summary, gsis] = await Promise.all([
        describeTableSummary(selected),
        describeTableGsis(selected),
      ]);
      setTableSummary(summary);
      setTableGsis(gsis);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to delete index');
    } finally {
      setActionBusy(false);
      setDeleteGsiName(null);
    }
  }

  async function handleCreateTable(): Promise<boolean> {
    const name = newTableName.trim();
    const hashKey = newHashKey.trim() || 'id';
    if (!name) {
      setError('Table name is required');
      return false;
    }
    if (
      newRangeKey.trim() ||
      newBilling !== 'PAY_PER_REQUEST' ||
      newTableClass !== 'STANDARD'
    ) {
      setError(
        'Only on-demand tables with a String partition key are supported from the Console. Use CLI/SDK for sort keys, provisioned capacity, or Standard-IA.',
      );
      return false;
    }
    setActionBusy(true);
    setError(null);
    try {
      await createTable(name, hashKey);
      toast.success(`Table ${name} created`);
      setNewTableName('');
      setSelected(name);
      await loadTables();
      return true;
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to create table');
      return false;
    } finally {
      setActionBusy(false);
    }
  }

  async function handleDeleteTable() {
    if (!selected) return;
    setTablesLoading(true);
    setError(null);
    try {
      await deleteTable(selected);
      toast.success(`Table ${selected} deleted`);
      setSelected('');
      await loadTables();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to delete table');
    } finally {
      setTablesLoading(false);
      setDeleteTableDialog(false);
    }
  }

  async function handlePutItem(): Promise<boolean> {
    if (!selected || !tableKeys) return false;
    setActionBusy(true);
    setError(null);
    try {
      const item = { ...putKeyValues, ...parseExtraAttributes(putExtras) };
      if (!item[tableKeys.hashKey]?.trim()) {
        setError(`${tableKeys.hashKey} is required`);
        return false;
      }
      await putItem(selected, item);
      toast.success('Item saved');
      setPutExtras('');
      const reset: Record<string, string> = {};
      reset[tableKeys.hashKey] = '';
      if (tableKeys.rangeKey) reset[tableKeys.rangeKey] = '';
      setPutKeyValues(reset);
      await refreshItems();
      return true;
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to put item');
      return false;
    } finally {
      setActionBusy(false);
    }
  }

  async function handlePutJsonItem(): Promise<boolean> {
    if (!selected || !tableKeys) return false;
    setActionBusy(true);
    setError(null);
    try {
      const doc = parseJsonDocument(putJsonText);
      const hashValue = doc[tableKeys.hashKey];
      if (hashValue === undefined || hashValue === null || String(hashValue).trim() === '') {
        setError(`${tableKeys.hashKey} is required in JSON document`);
        return false;
      }
      await putItemDocument(selected, doc);
      toast.success('Item saved (JSON document)');
      setPutJsonText(defaultPutJsonTemplate(tableKeys));
      await refreshItems();
      return true;
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to put JSON item');
      return false;
    } finally {
      setActionBusy(false);
    }
  }

  function itemKeyFromRow(row: ItemRow): Record<string, string> | null {
    if (!tableKeys) return null;
    const key: Record<string, string> = {
      [tableKeys.hashKey]: row[tableKeys.hashKey],
    };
    if (tableKeys.rangeKey) {
      key[tableKeys.rangeKey] = row[tableKeys.rangeKey];
    }
    return key;
  }

  async function loadItemJsonDocument(row: ItemRow): Promise<string> {
    if (!selected || !tableKeys) return '';
    const key = itemKeyFromRow(row);
    if (!key) return '';
    const doc = await getItemDocument(selected, key, tableKeys);
    return JSON.stringify(doc, null, 2);
  }

  async function startEdit(row: ItemRow) {
    if (!selected || !tableKeys) return;
    setEditRow(row);
    setEditValues({ ...row });
    setEditMode('json');
    setEditJsonText('');
    setEditJsonLoading(true);
    setError(null);
    try {
      setEditJsonText(await loadItemJsonDocument(row));
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to load item for JSON edit');
      setEditJsonText('');
    } finally {
      setEditJsonLoading(false);
    }
  }

  async function handleUpdateItem(): Promise<boolean> {
    if (!selected || !tableKeys || !editRow) return false;
    const key = itemKeyFromRow(editRow);
    if (!key) return false;
    setActionBusy(true);
    setError(null);
    try {
      await updateItem(selected, key, editValues, tableKeys);
      toast.success('Item updated');
      setEditRow(null);
      await refreshItems();
      return true;
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to update item');
      return false;
    } finally {
      setActionBusy(false);
    }
  }

  async function handleSaveJsonEdit(): Promise<boolean> {
    if (!selected || !tableKeys || !editRow) return false;
    setActionBusy(true);
    setError(null);
    try {
      const doc = parseJsonDocument(editJsonText);
      const hashValue = doc[tableKeys.hashKey];
      if (hashValue === undefined || hashValue === null || String(hashValue).trim() === '') {
        setError(`${tableKeys.hashKey} is required in JSON document`);
        return false;
      }
      if (String(hashValue) !== editRow[tableKeys.hashKey]) {
        setError(`${tableKeys.hashKey} cannot be changed in JSON edit`);
        return false;
      }
      if (tableKeys.rangeKey) {
        const rangeValue = doc[tableKeys.rangeKey];
        if (String(rangeValue ?? '') !== editRow[tableKeys.rangeKey]) {
          setError(`${tableKeys.rangeKey} cannot be changed in JSON edit`);
          return false;
        }
      }
      await putItemDocument(selected, doc);
      toast.success('Item saved (JSON document replaces full item)');
      setEditRow(null);
      await refreshItems();
      return true;
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to save JSON item');
      return false;
    } finally {
      setActionBusy(false);
    }
  }

  async function handleDeleteItem() {
    if (!selected || !tableKeys || !deleteItemDialog) return;
    setActionBusy(true);
    setError(null);
    try {
      const key: Record<string, string> = {
        [tableKeys.hashKey]: deleteItemDialog[tableKeys.hashKey],
      };
      if (tableKeys.rangeKey) {
        key[tableKeys.rangeKey] = deleteItemDialog[tableKeys.rangeKey];
      }
      await deleteItem(selected, key, tableKeys);
      toast.success('Item deleted');
      await refreshItems();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to delete item');
    } finally {
      setActionBusy(false);
      setDeleteItemDialog(null);
    }
  }

  async function handleDeleteCheckedItems() {
    if (!selected || !tableKeys || checkedRowKeys.length === 0) return;
    setActionBusy(true);
    setError(null);
    try {
      const rows = items.filter((row) => checkedRowKeys.includes(itemRowKey(row, tableKeys)));
      for (const row of rows) {
        const key = itemKeyFromRow(row);
        if (key) await deleteItem(selected, key, tableKeys);
      }
      toast.success(`Deleted ${rows.length} item${rows.length === 1 ? '' : 's'}`);
      setCheckedRowKeys([]);
      await refreshItems();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to delete items');
    } finally {
      setActionBusy(false);
      setBulkDeleteOpen(false);
    }
  }

  return (
    <>
      <PageHeader
        title="DynamoDB"
        description="Create tables, explore items with scan or query, and manage indexes."
        actions={
          <>
            <ActionButton action="refresh" disabled={tablesLoading} onClick={() => void loadTables()}>
              Refresh
            </ActionButton>
            <ActionButton action="create" onClick={() => setCreateOpen(true)}>
              Create table
            </ActionButton>
          </>
        }
      />

      <Notice dismissible>
        Scalar fields use Simple mode; Map/List attributes use JSON document mode (GetItem → edit →
        PutItem). Explore can query a GSI and filter with =, &lt;&gt;, &lt;, &lt;=, &gt;, &gt;=.
        Create index is on the Indexes tab. Explore filters include contains, begins_with, and attribute_exists.
      </Notice>

      {error && (
        <Notice warning dismissible>
          {error}
        </Notice>
      )}

      <div className="split-view ddb-layout">
        <Panel title="Tables" actions={<span className="count">{filteredTables.length}</span>}>
          <SearchInput
            value={tableFilter}
            onChange={setTableFilter}
            placeholder="Find tables by name"
          />
          {filteredTables.length ? (
            <ResourceList className="mt-2.5">
              {filteredTables.map((name) => {
                const keys = tableKeysCache[name] ?? (selected === name ? tableKeys : null);
                const subtitle = keys
                  ? `${keys.hashKey}${keys.rangeKey ? ` · ${keys.rangeKey}` : ''}${
                      selected === name && tableSummary?.itemCount !== undefined
                        ? ` · ${tableSummary.itemCount} items`
                        : ''
                    }`
                  : 'table';
                return (
                  <ResourceRow
                    key={name}
                    selected={selected === name}
                    onClick={() => setSelected(name)}
                    title={name}
                    subtitle={subtitle}
                    status={selected === name ? (tableSummary?.tableStatus ?? 'ACTIVE') : 'ACTIVE'}
                    statusTone="ok"
                  />
                );
              })}
            </ResourceList>
          ) : (
            <EmptyState
              resource="tables"
              action={
                tables.length
                  ? 'No table matches this filter.'
                  : 'Create a table or seed demo data from the Dashboard.'
              }
            />
          )}
        </Panel>

        <div className="min-w-0">
          {selected ? (
            tableMetaLoading && !tableKeys ? (
              <Panel title={selected}>
                <EmptyState resource={selected} action="Loading table metadata…" />
              </Panel>
            ) : !tableKeys ? (
              <Panel title={selected}>
                <EmptyState resource={selected} action="Could not load this table." />
              </Panel>
            ) : (
              <>
              <div className="object-head">
                <div>
                  <h2>{selected}</h2>
                  {tableSummary?.tableArn ? (
                    <div className="copy-value">
                      <code>{tableSummary.tableArn}</code>
                      <CopyButton value={tableSummary.tableArn} label="Copy ARN" />
                    </div>
                  ) : null}
                </div>
                <div className="inline-actions">
                  <ActionButton
                    action="delete"
                    disabled={tablesLoading || tableMetaLoading}
                    onClick={() => setDeleteTableDialog(true)}
                  >
                    Delete table
                  </ActionButton>
                </div>
              </div>
              <Tabs
                tabs={['Overview', 'Explore items', 'Indexes', 'Streams']}
                active={detailTab}
                onChange={setDetailTab}
              />
              {detailTab === 'Overview' && (
                <Panel title="General information">
                  <div className="detail-grid">
                    <div className="detail-field">
                      <span>Partition key</span>
                      <code>{tableKeys.hashKey} (String)</code>
                    </div>
                    <div className="detail-field">
                      <span>Sort key</span>
                      <code>{tableKeys.rangeKey ? `${tableKeys.rangeKey} (String)` : '—'}</code>
                    </div>
                    <div className="detail-field">
                      <span>Capacity mode</span>
                      <code>
                        {tableSummary?.billingMode === 'PROVISIONED' &&
                        tableSummary.readCapacity !== undefined
                          ? `Provisioned (${tableSummary.readCapacity} RCU / ${tableSummary.writeCapacity ?? '—'} WCU)`
                          : 'On-demand'}
                      </code>
                    </div>
                    <div className="detail-field">
                      <span>Table class</span>
                      <code>
                        {tableSummary?.tableClass === 'STANDARD_INFREQUENT_ACCESS'
                          ? 'DynamoDB Standard-IA'
                          : 'DynamoDB Standard'}
                      </code>
                    </div>
                    <div className="detail-field">
                      <span>Item count</span>
                      <code>
                        {tableSummary?.itemCount !== undefined
                          ? String(tableSummary.itemCount)
                          : String(items.length)}
                      </code>
                    </div>
                    <div className="detail-field">
                      <span>Approximate size</span>
                      <code>{`${new Blob([JSON.stringify(items)]).size} bytes`}</code>
                    </div>
                    <div className="detail-field">
                      <span>Global secondary indexes</span>
                      <code>{tableSummary?.gsiCount ?? tableGsis.length}</code>
                    </div>
                    <div className="detail-field">
                      <span>Creation date</span>
                      <code>
                        {tableSummary?.creationDate
                          ? tableSummary.creationDate.toISOString()
                          : '—'}
                      </code>
                    </div>
                  </div>
                </Panel>
              )}
              {detailTab === 'Streams' && (
                <Panel
                  title="DynamoDB stream"
                  actions={
                    <div className="inline-actions">
                      {!streamSummary || streamSummary.streamStatus !== 'ENABLED' ? (
                        <ActionButton
                          action="create"
                          disabled={streamsLoading || streamActionBusy || !selected}
                          onClick={() => setEnableStreamOpen(true)}
                        >
                          Enable stream
                        </ActionButton>
                      ) : (
                        <ActionButton
                          action="remove"
                          disabled={streamsLoading || streamActionBusy || !selected}
                          onClick={() => setDisableStreamOpen(true)}
                        >
                          Disable stream
                        </ActionButton>
                      )}
                      <ActionButton
                        action="refresh"
                        disabled={streamsLoading || !selected}
                        onClick={() => void refreshStreams()}
                      >
                        Refresh
                      </ActionButton>
                    </div>
                  }
                >
                  {streamsError ? (
                    <Notice warning>{streamsError}</Notice>
                  ) : streamsLoading ? (
                    <p className="text-sm text-muted-foreground">Loading stream…</p>
                  ) : !streamSummary ? (
                    <EmptyState
                      resource="stream"
                      action="Enable a stream with UpdateTable StreamSpecification, then refresh."
                    />
                  ) : (
                    <>
                      <div className="detail-grid mb-4">
                        <div className="detail-field">
                          <span>Stream ARN</span>
                          <div className="copy-value">
                            <code className="text-xs break-all">{streamSummary.streamArn}</code>
                            <CopyButton value={streamSummary.streamArn} label="Copy ARN" />
                          </div>
                        </div>
                        <div className="detail-field">
                          <span>Status</span>
                          <code>{streamSummary.streamStatus}</code>
                        </div>
                        <div className="detail-field">
                          <span>View type</span>
                          <code>{streamSummary.streamViewType}</code>
                        </div>
                        <div className="detail-field">
                          <span>Shard ID</span>
                          <code>{streamSummary.shardId}</code>
                        </div>
                      </div>
                      <div className="space-y-2">
                        <h3 className="text-sm font-semibold">
                          Recent records ({streamRecords.length})
                        </h3>
                        {streamsRecordsLoading ? (
                          <p className="text-sm text-muted-foreground">Loading records…</p>
                        ) : streamRecords.length === 0 ? (
                          <EmptyState
                            resource="stream records"
                            action="Write items to the table, then refresh."
                          />
                        ) : (
                          <DataTable>
                            <DataTableHead>
                              <tr>
                                <th>Event</th>
                                <th>Sequence #</th>
                                <th>Keys</th>
                              </tr>
                            </DataTableHead>
                            <DataTableBody>
                              {streamRecords.map((row, idx) => (
                                <tr key={`${row.sequenceNumber}-${idx}`}>
                                  <td>
                                    <StatusBadge tone="neutral">{row.eventName}</StatusBadge>
                                  </td>
                                  <td className="font-mono text-xs">{row.sequenceNumber}</td>
                                  <td className="font-mono text-xs max-w-md truncate" title={row.keysPreview}>
                                    {row.keysPreview}
                                  </td>
                                </tr>
                              ))}
                            </DataTableBody>
                          </DataTable>
                        )}
                      </div>
                    </>
                  )}
                </Panel>
              )}
              {detailTab === 'Indexes' && (
                <Panel
                  title={`Global secondary indexes (${tableSummary?.gsiCount ?? 0})`}
                  actions={
                    <ActionButton action="create" onClick={() => openCreateIndex()}>
                      Create index
                    </ActionButton>
                  }
                >
                  {tableGsis.length ? (
                    <DataTable>
                      <DataTableHead>
                        <tr>
                          <th>Name</th>
                          <th>Status</th>
                          <th>Partition key</th>
                          <th>Sort key</th>
                          <th>Projected attributes</th>
                          {tableSummary?.billingMode === 'PROVISIONED' ? (
                            <>
                              <th>Read capacity</th>
                              <th>Write capacity</th>
                            </>
                          ) : null}
                          <th aria-label="Actions" />
                        </tr>
                      </DataTableHead>
                      <DataTableBody>
                        {tableGsis.map((gsi) => (
                          <tr key={gsi.name}>
                            <td>
                              <code>{gsi.name}</code>
                            </td>
                            <td>
                              <StatusBadge tone="ok">{gsi.status}</StatusBadge>
                            </td>
                            <td>
                              <code>
                                {gsi.hashKey} ({gsi.hashKeyType})
                              </code>
                            </td>
                            <td>
                              <code>{gsi.rangeKey ? `${gsi.rangeKey} (${gsi.rangeKeyType})` : '—'}</code>
                            </td>
                            <td>{gsi.projection}</td>
                            {tableSummary?.billingMode === 'PROVISIONED' ? (
                              <>
                                <td>
                                  <code>{gsi.readCapacity ?? '—'}</code>
                                </td>
                                <td>
                                  <code>{gsi.writeCapacity ?? '—'}</code>
                                </td>
                              </>
                            ) : null}
                            <td onClick={(e) => e.stopPropagation()}>
                              <div className="inline-actions">
                                {tableSummary?.billingMode === 'PROVISIONED' ? (
                                  <ActionButton
                                    action="edit"
                                    iconOnly
                                    title="Edit throughput"
                                    aria-label={`Edit throughput for ${gsi.name}`}
                                    disabled={actionBusy}
                                    onClick={() => openEditGsiThroughput(gsi)}
                                  />
                                ) : null}
                                <ActionButton
                                  action="delete"
                                  iconOnly
                                  title="Delete index"
                                  aria-label={`Delete index ${gsi.name}`}
                                  disabled={actionBusy}
                                  onClick={() => setDeleteGsiName(gsi.name)}
                                />
                              </div>
                            </td>
                          </tr>
                        ))}
                      </DataTableBody>
                    </DataTable>
                  ) : (
                    <EmptyState
                      resource="indexes"
                      action="Create a global secondary index, or use Scan/Query on the table."
                    />
                  )}
                </Panel>
              )}
              {detailTab === 'Explore items' && (
                <>
                  <Panel title="Scan or query items">
                    <div className="form-stack">
                      <div className="form-row">
                        <div className="segmented">
                          {(['Scan', 'Query'] as const).map((m) => (
                            <button
                              key={m}
                              type="button"
                              aria-pressed={browseMode === m.toLowerCase()}
                              onClick={() => handleBrowseModeChange(m)}
                            >
                              {m}
                            </button>
                          ))}
                        </div>
                        <select
                          aria-label="Table or index"
                          className="ddb-index-select"
                          value={selectedIndex}
                          onChange={(e) => handleIndexChange(e.target.value)}
                        >
                          <option value="">Table – {selected}</option>
                          {tableGsis.map((gsi) => (
                            <option key={gsi.name} value={gsi.name}>
                              Index – {gsi.name}
                            </option>
                          ))}
                        </select>
                      </div>
                      {browseMode === 'query' && queryKeys && (
                        <div className="form-row flex-wrap">
                          <Field label={`${queryKeys.hashKey} (partition key)`}>
                            <Input
                              value={queryPartition}
                              placeholder="Enter partition key value"
                              onChange={(e) => setQueryPartition(e.target.value)}
                            />
                          </Field>
                          {queryKeys.rangeKey && (
                            <>
                              <Field label={`${queryKeys.rangeKey} (sort key)`}>
                                <select
                                  className="native-select"
                                  value={querySkOp}
                                  onChange={(e) => setQuerySkOp(e.target.value)}
                                  aria-label="Sort key condition"
                                >
                                  {['=', '<', '<=', '>', '>=', 'between', 'begins_with'].map((o) => (
                                    <option key={o} value={o}>
                                      {o === 'between'
                                        ? 'Between'
                                        : o === 'begins_with'
                                          ? 'Begins with'
                                          : o}
                                    </option>
                                  ))}
                                </select>
                              </Field>
                              <Field label="Value">
                                <Input
                                  value={querySk}
                                  onChange={(e) => setQuerySk(e.target.value)}
                                />
                              </Field>
                              {querySkOp === 'between' && (
                                <Field label="And">
                                  <Input
                                    value={querySk2}
                                    onChange={(e) => setQuerySk2(e.target.value)}
                                  />
                                </Field>
                              )}
                            </>
                          )}
                        </div>
                      )}
                      <div className="filters">
                        <span className="subtle-label">Filters – optional</span>
                        {draftFilters.map((f, i) => (
                          <div className="form-row" key={`filter-${i}`}>
                            <Input
                              className="w-40"
                              value={f.attr}
                              placeholder="Attribute name"
                              onChange={(e) =>
                                setDraftFilters((prev) =>
                                  prev.map((x, j) =>
                                    j === i ? { ...x, attr: e.target.value } : x,
                                  ),
                                )
                              }
                            />
                            <select
                              className="native-select w-44"
                              value={f.op}
                              onChange={(e) =>
                                setDraftFilters((prev) =>
                                  prev.map((x, j) => (j === i ? { ...x, op: e.target.value } : x)),
                                )
                              }
                            >
                              {FILTER_OPS.map((op) => (
                                <option key={op.value} value={op.value} disabled={!op.enabled}>
                                  {op.label}
                                </option>
                              ))}
                            </select>
                            {!f.op.includes('exists') && (
                              <Input
                                className="w-40"
                                value={f.value}
                                placeholder="Value"
                                onChange={(e) =>
                                  setDraftFilters((prev) =>
                                    prev.map((x, j) =>
                                      j === i ? { ...x, value: e.target.value } : x,
                                    ),
                                  )
                                }
                              />
                            )}
                            <Button
                              size="icon"
                              variant="ghost"
                              title="Remove filter"
                              onClick={() =>
                                setDraftFilters((prev) => prev.filter((_, j) => j !== i))
                              }
                            >
                              <X className="h-4 w-4" />
                            </Button>
                          </div>
                        ))}
                        <ActionButton
                          action="create"
                          onClick={() =>
                            setDraftFilters((prev) => [...prev, { attr: '', op: '=', value: '' }])
                          }
                        >
                          Add filter
                        </ActionButton>
                        <p className="text-xs text-muted-foreground">
                          Filters are sent as a server-side FilterExpression (AND). Values are
                          strings. Unary exists / not_exists omit the value field.
                        </p>
                      </div>
                      <div className="form-row">
                        <ActionButton action="run" disabled={itemsLoading} onClick={() => handleRunExplore()}>
                          Run
                        </ActionButton>
                        <ActionButton action="reset" disabled={itemsLoading} onClick={() => handleResetExplore()}>
                          Reset
                        </ActionButton>
                      </div>
                    </div>
                  </Panel>
                  <Panel
                    title={`Items returned (${filteredItems.length})`}
                    description={
                      appliedExplore
                        ? `${appliedExplore.mode === 'query' ? 'Query' : 'Scan'} on ${
                            appliedExplore.indexName
                              ? `index ${appliedExplore.indexName}`
                              : `table ${selected}`
                          }`
                        : 'Run scan or query to load items.'
                    }
                    actions={
                      <div className="inline-actions flex flex-wrap gap-2">
                        <ActionButton
                          action="edit"
                          disabled={toolbarSelectedRows.length !== 1 || editJsonLoading}
                          onClick={() => void startEdit(toolbarSelectedRows[0]!)}
                        >
                          Edit
                        </ActionButton>
                        <ActionButton
                          action="copy"
                          disabled={toolbarSelectedRows.length !== 1 || actionBusy}
                          onClick={() => void handleDuplicateSelected()}
                        >
                          Duplicate
                        </ActionButton>
                        <ActionButton
                          action="delete"
                          disabled={checkedRowKeys.length === 0}
                          onClick={() => setBulkDeleteOpen(true)}
                        >
                          Delete
                        </ActionButton>
                        <ActionButton action="download" disabled={!items.length} onClick={() => exportItemsCsv()}>
                          CSV
                        </ActionButton>
                        <ActionButton
                          action="create"
                          onClick={() => {
                            setPutMode('json');
                            setPutOpen(true);
                          }}
                        >
                          Create item
                        </ActionButton>
                      </div>
                    }
                  >
                    {pageRows.length ? (
                      <>
                        <DataTable>
                          <DataTableHead>
                            <tr>
                              <th className="check-cell">
                                <input
                                  type="checkbox"
                                  aria-label="Select page"
                                  checked={
                                    pageRows.length > 0 &&
                                    pageRows.every((row) =>
                                      checkedRowKeys.includes(itemRowKey(row, tableKeys)),
                                    )
                                  }
                                  onChange={(e) => {
                                    const pageKeys = pageRows.map((row) => itemRowKey(row, tableKeys));
                                    if (e.target.checked) {
                                      setCheckedRowKeys((prev) => [...new Set([...prev, ...pageKeys])]);
                                    } else {
                                      setCheckedRowKeys((prev) =>
                                        prev.filter((k) => !pageKeys.includes(k)),
                                      );
                                    }
                                  }}
                                />
                              </th>
                              {attributeColumns.map((col) => (
                                <th key={col}>
                                  {col}
                                  {col === tableKeys.hashKey && <span className="key-tag">PK</span>}
                                  {tableKeys.rangeKey && col === tableKeys.rangeKey && (
                                    <span className="key-tag">SK</span>
                                  )}
                                </th>
                              ))}
                            </tr>
                          </DataTableHead>
                          <DataTableBody>
                            {pageRows.map((row, idx) => {
                              const key = itemRowKey(row, tableKeys);
                              const rowChecked = checkedRowKeys.includes(key);
                              return (
                                <tr key={`${key}-${idx}`} className={rowChecked ? 'row-checked' : undefined}>
                                  <td className="check-cell" onClick={(e) => e.stopPropagation()}>
                                    <input
                                      type="checkbox"
                                      aria-label={`Select ${key}`}
                                      checked={rowChecked}
                                      onChange={() =>
                                        setCheckedRowKeys((prev) =>
                                          rowChecked ? prev.filter((k) => k !== key) : [...prev, key],
                                        )
                                      }
                                    />
                                  </td>
                                  {attributeColumns.map((col) => {
                                    const cell = formatAttributeCell(row[col]);
                                    const isHash = col === tableKeys.hashKey;
                                    return (
                                      <td key={col} title={cell.title}>
                                        {isHash ? (
                                          <button
                                            type="button"
                                            className="link-button"
                                            onClick={(e) => {
                                              e.stopPropagation();
                                              void startEdit(row);
                                            }}
                                          >
                                            {cell.text}
                                          </button>
                                        ) : (
                                          <code className="cell-value">{cell.text}</code>
                                        )}
                                      </td>
                                    );
                                  })}
                                </tr>
                              );
                            })}
                          </DataTableBody>
                        </DataTable>
                        <div className="pagination">
                          <select
                            value={clientPageSize}
                            aria-label="Page size"
                            onChange={(e) => {
                              setClientPageSize(Number(e.target.value));
                              setClientPage(0);
                            }}
                          >
                            {[10, 25, 50].map((n) => (
                              <option key={n} value={n}>
                                {n} per page
                              </option>
                            ))}
                          </select>
                          <Button
                            variant="outline"
                            size="sm"
                            disabled={itemsLoading || (clientPage === 0 && pageIndex === 0)}
                            onClick={() => handleExplorePagePrev()}
                          >
                            Previous
                          </Button>
                          <span>
                            Page {clientPage + 1} of {clientPageCount}
                            {itemsLoading ? ' · loading…' : ''}
                            {pageIndex > 0 || lastKey ? ` · segment ${pageIndex + 1}` : ''}
                          </span>
                          <Button
                            variant="outline"
                            size="sm"
                            disabled={
                              itemsLoading || (clientPage + 1 >= clientPageCount && !lastKey)
                            }
                            onClick={() => handleExplorePageNext()}
                          >
                            Next
                          </Button>
                        </div>
                      </>
                    ) : (
                      <EmptyState
                        resource="items"
                        action={
                          itemsLoading
                            ? browseMode === 'query'
                              ? 'Running query…'
                              : 'Running scan…'
                            : appliedExplore
                              ? 'No items on this page. Adjust scan/query and Run again.'
                              : 'Choose Scan or Query, then Run — or create the first item.'
                        }
                      />
                    )}
                  </Panel>
                </>
              )}
            </>
            )
          ) : (
            <Panel title="Select a table">
              <EmptyState
                resource="table"
                action="Choose a table from the list to view its details, query items, and manage indexes."
              />
            </Panel>
          )}
        </div>
      </div>

      <FormDialog
        open={gsiOpen}
        onOpenChange={setGsiOpen}
        title="Create index"
        description="One global secondary index. The runtime marks it ACTIVE immediately."
        submitLabel="Create index"
        busy={actionBusy}
        onSubmit={() => handleCreateIndex()}
      >
        <Field label="Index name">
          <Input
            value={gsiName}
            placeholder="status-index"
            onChange={(e) => setGsiName(e.target.value)}
          />
        </Field>
        <div className="form-row">
          <Field label="Partition key" hint="Type must match the stored attribute. The item editor writes strings.">
            <Input
              value={gsiHash}
              placeholder="status"
              onChange={(e) => setGsiHash(e.target.value)}
            />
          </Field>
          <Field label="Type">
            <select
              className="native-select"
              aria-label="Partition key type"
              value={gsiHashType}
              onChange={(e) => setGsiHashType(e.target.value as ScalarType)}
            >
              <option value="S">String</option>
              <option value="N">Number</option>
              <option value="B">Binary</option>
            </select>
          </Field>
        </div>
        <div className="form-row">
          <Field label="Sort key – optional">
            <Input
              value={gsiRange}
              placeholder="createdAt"
              onChange={(e) => setGsiRange(e.target.value)}
            />
          </Field>
          <Field label="Type">
            <select
              className="native-select"
              aria-label="Sort key type"
              value={gsiRangeType}
              onChange={(e) => setGsiRangeType(e.target.value as ScalarType)}
            >
              <option value="S">String</option>
              <option value="N">Number</option>
              <option value="B">Binary</option>
            </select>
          </Field>
        </div>
        <Field label="Projected attributes">
          <select
            className="native-select"
            aria-label="Projected attributes"
            value={gsiProjection}
            onChange={(e) => setGsiProjection(e.target.value as 'ALL' | 'KEYS_ONLY')}
          >
            <option value="ALL">All</option>
            <option value="KEYS_ONLY">Keys only</option>
          </select>
        </Field>
        {tableSummary?.billingMode === 'PROVISIONED' && (
          <div className="form-row">
            <Field label="Read capacity">
              <Input value={gsiRcu} onChange={(e) => setGsiRcu(e.target.value)} />
            </Field>
            <Field label="Write capacity">
              <Input value={gsiWcu} onChange={(e) => setGsiWcu(e.target.value)} />
            </Field>
          </div>
        )}
        {gsiError && <Notice warning>{gsiError}</Notice>}
      </FormDialog>

      <FormDialog
        open={createOpen}
        onOpenChange={setCreateOpen}
        title="Create table"
        description="Table details and settings, as in DynamoDB."
        submitLabel="Create table"
        busy={actionBusy}
        onSubmit={() => handleCreateTable()}
      >
        <FormSection title="Table details">
          <Field fullWidth label="Table name" hint="3–255 characters: a–z, A–Z, 0–9, _ - .">
            <Input
              value={newTableName}
              placeholder="Orders"
              onChange={(e) => setNewTableName(e.target.value)}
            />
          </Field>
          <div className="form-row">
            <Field label="Partition key">
              <Input value={newHashKey} onChange={(e) => setNewHashKey(e.target.value)} />
            </Field>
            <Field label="Type">
              <ConsoleSelect value="S" disabled aria-label="Partition key type">
                <option value="S">String</option>
              </ConsoleSelect>
            </Field>
          </div>
          <ComingSoonTooltip hint="Sort keys on create are CLI/SDK-only in Simulith today.">
            <div className="form-row">
              <Field label="Sort key – optional">
                <Input
                  value={newRangeKey}
                  disabled
                  placeholder="createdAt"
                  onChange={(e) => setNewRangeKey(e.target.value)}
                />
              </Field>
              <Field label="Type">
                <ConsoleSelect value="S" disabled aria-label="Sort key type">
                  <option value="S">String</option>
                </ConsoleSelect>
              </Field>
            </div>
          </ComingSoonTooltip>
          <div className="form-row">
            <Field label="Capacity mode">
              <ConsoleSelect
                value={newBilling}
                aria-label="Capacity mode"
                onChange={(e) => setNewBilling(e.target.value)}
              >
                <option value="PAY_PER_REQUEST">On-demand</option>
                <option value="PROVISIONED">Provisioned</option>
              </ConsoleSelect>
            </Field>
            <Field label="Table class">
              <ConsoleSelect
                value={newTableClass}
                aria-label="Table class"
                onChange={(e) => setNewTableClass(e.target.value)}
              >
                <option value="STANDARD">DynamoDB Standard</option>
                <option value="STANDARD_IA">DynamoDB Standard-IA</option>
              </ConsoleSelect>
            </Field>
          </div>
          {newBilling === 'PROVISIONED' && (
            <div className="form-row">
              <Field label="Read capacity units">
                <Input type="number" min={1} value={newRcu} onChange={(e) => setNewRcu(e.target.value)} />
              </Field>
              <Field label="Write capacity units">
                <Input type="number" min={1} value={newWcu} onChange={(e) => setNewWcu(e.target.value)} />
              </Field>
            </div>
          )}
        </FormSection>
      </FormDialog>

      <FormDialog
        open={putOpen}
        onOpenChange={setPutOpen}
        title="Create item"
        description={selected ? `Table ${selected}` : undefined}
        submitLabel="Create item"
        busy={actionBusy}
        onSubmit={() => (putMode === 'simple' ? handlePutItem() : handlePutJsonItem())}
      >
        <div className="segmented">
          {(
            [
              ['simple', 'Form'],
              ['json', 'JSON view'],
            ] as const
          ).map(([mode, label]) => (
            <button
              key={mode}
              type="button"
              aria-pressed={putMode === mode}
              onClick={() => setPutMode(mode)}
            >
              {label}
            </button>
          ))}
        </div>
        {putMode === 'simple' && tableKeys ? (
          <>
            <Field label={tableKeys.hashKey}>
              <Input
                value={putKeyValues[tableKeys.hashKey] ?? ''}
                onChange={(e) =>
                  setPutKeyValues((prev) => ({ ...prev, [tableKeys.hashKey]: e.target.value }))
                }
              />
            </Field>
            {tableKeys.rangeKey && (
              <Field label={tableKeys.rangeKey}>
                <Input
                  value={putKeyValues[tableKeys.rangeKey] ?? ''}
                  onChange={(e) =>
                    setPutKeyValues((prev) => ({
                      ...prev,
                      [tableKeys.rangeKey!]: e.target.value,
                    }))
                  }
                />
              </Field>
            )}
            <Field label="Extra attributes" hint="One per line: name=value">
              <Textarea
                rows={3}
                value={putExtras}
                placeholder="Name=Alice"
                onChange={(e) => setPutExtras(e.target.value)}
              />
            </Field>
          </>
        ) : (
          <Field label="JSON document" hint="Nested objects become Map; arrays become List.">
            <Textarea
              rows={12}
              spellCheck={false}
              value={putJsonText}
              onChange={(e) => setPutJsonText(e.target.value)}
            />
          </Field>
        )}
      </FormDialog>

      <FormDialog
        open={editRow !== null}
        onOpenChange={(open) => !open && setEditRow(null)}
        title="Edit item"
        submitLabel="Save changes"
        busy={actionBusy || editJsonLoading}
        onSubmit={() => (editMode === 'simple' ? handleUpdateItem() : handleSaveJsonEdit())}
      >
        <div className="segmented">
          {(
            [
              ['simple', 'Form'],
              ['json', 'JSON view'],
            ] as const
          ).map(([mode, label]) => (
            <button
              key={mode}
              type="button"
              aria-pressed={editMode === mode}
              onClick={() => setEditMode(mode)}
            >
              {label}
            </button>
          ))}
        </div>
        {editMode === 'simple' && tableKeys ? (
          <>
            {Object.keys(editValues)
              .sort()
              .map((col) => {
                const isKey = col === tableKeys.hashKey || col === tableKeys.rangeKey;
                return (
                  <Field key={col} label={isKey ? `${col} (key)` : col}>
                    <Input
                      value={editValues[col] ?? ''}
                      disabled={isKey}
                      onChange={(e) =>
                        setEditValues((prev) => ({ ...prev, [col]: e.target.value }))
                      }
                    />
                  </Field>
                );
              })}
            <Notice dismissible>
              Scalar strings from Scan preview. For Map/List, use the JSON document tab.
            </Notice>
          </>
        ) : editJsonLoading ? (
          <p className="text-sm text-muted-foreground">Loading item via GetItem…</p>
        ) : (
          <Field label="JSON document" hint="Save replaces the entire item. Primary keys cannot change.">
            <Textarea
              rows={16}
              spellCheck={false}
              value={editJsonText}
              onChange={(e) => setEditJsonText(e.target.value)}
            />
          </Field>
        )}
      </FormDialog>

      <FormDialog
        open={enableStreamOpen}
        onOpenChange={setEnableStreamOpen}
        title={selected ? `Enable stream on ${selected}` : 'Enable stream'}
        description="UpdateTable StreamSpecification on the local runtime."
        submitLabel="Enable stream"
        busy={streamActionBusy}
        onSubmit={() => handleEnableStream()}
      >
        <FormSection title="Stream">
          <Field label="View type">
            <ConsoleSelect
              value={streamViewType}
              aria-label="Stream view type"
              onChange={(e) => setStreamViewType(e.target.value as StreamViewType)}
            >
              <option value="NEW_AND_OLD_IMAGES">NEW_AND_OLD_IMAGES</option>
              <option value="NEW_IMAGE">NEW_IMAGE</option>
              <option value="OLD_IMAGE">OLD_IMAGE</option>
              <option value="KEYS_ONLY">KEYS_ONLY</option>
            </ConsoleSelect>
          </Field>
        </FormSection>
      </FormDialog>

      <ConfirmDialog
        open={disableStreamOpen}
        onOpenChange={setDisableStreamOpen}
        title={selected ? `Disable stream on ${selected}?` : 'Disable stream?'}
        consequence="Stops stream delivery for this table in local state."
        confirmLabel="Disable stream"
        tone="bad"
        busy={streamActionBusy}
        onConfirm={() => void handleDisableStream()}
      />

      <ConfirmDialog
        open={deleteTableDialog}
        onOpenChange={setDeleteTableDialog}
        title={selected ? `Delete table ${selected}?` : 'Delete table?'}
        consequence="This permanently removes the table and all items in local state."
        confirmLabel="Delete table"
        tone="bad"
        busy={actionBusy}
        onConfirm={() => void handleDeleteTable()}
      />

      <ConfirmDialog
        open={deleteItemDialog !== null}
        onOpenChange={(open) => !open && setDeleteItemDialog(null)}
        title="Delete item?"
        consequence="This removes the item from the table in local state."
        confirmLabel="Delete item"
        tone="bad"
        busy={actionBusy}
        onConfirm={() => void handleDeleteItem()}
      />

      <ConfirmDialog
        open={bulkDeleteOpen}
        onOpenChange={setBulkDeleteOpen}
        title={`Delete ${checkedRowKeys.length} item${checkedRowKeys.length === 1 ? '' : 's'}?`}
        consequence="The selected items are permanently removed from this table."
        confirmLabel="Delete"
        tone="bad"
        busy={actionBusy}
        onConfirm={() => void handleDeleteCheckedItems()}
      />

      <FormDialog
        open={editGsiThroughput !== null}
        onOpenChange={(open) => !open && setEditGsiThroughput(null)}
        title={
          editGsiThroughput ? `Edit throughput — ${editGsiThroughput.name}` : 'Edit index throughput'
        }
        description="UpdateTable GlobalSecondaryIndexUpdates (PROVISIONED tables only)."
        submitLabel="Save throughput"
        busy={actionBusy}
        onSubmit={() => handleUpdateGsiThroughput()}
      >
        <FormSection title="Provisioned throughput">
          <div className="form-row">
            <Field label="Read capacity units">
              <Input
                type="number"
                min={1}
                value={editGsiRcu}
                onChange={(e) => setEditGsiRcu(e.target.value)}
              />
            </Field>
            <Field label="Write capacity units">
              <Input
                type="number"
                min={1}
                value={editGsiWcu}
                onChange={(e) => setEditGsiWcu(e.target.value)}
              />
            </Field>
          </div>
        </FormSection>
      </FormDialog>

      <ConfirmDialog
        open={deleteGsiName !== null}
        onOpenChange={(open) => !open && setDeleteGsiName(null)}
        title={deleteGsiName ? `Delete index ${deleteGsiName}?` : 'Delete index?'}
        consequence="Removes the global secondary index from the table schema in local state."
        confirmLabel="Delete index"
        tone="bad"
        busy={actionBusy}
        onConfirm={() => void handleDeleteGsi()}
      />
    </>
  );
}
