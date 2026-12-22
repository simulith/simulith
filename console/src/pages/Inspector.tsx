import { useCallback, useEffect, useMemo, useState } from "react";
import {
  AlertCircle,
  ArrowUpDown,
  Clock,
  Info,
  Search,
  Terminal,
} from "lucide-react";
import { toast } from "sonner";
import { Input } from "@/components/ui/input";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import {
  ActionButton,
  CodeBlock,
  ConfirmDialog,
  ConsoleSelect,
  CopyButton,
  EmptyState,
  PageHeader,
  Panel,
  StatusBadge,
} from "@/components/console-ui";
import {
  ClickableRow,
  DataTable,
  DataTableBody,
  DataTableHead,
} from "@/components/console-ui/data-table";
import {
  clearInspectorRequests,
  fetchInspectorRequests,
  type InspectorRequest,
} from "@/services/admin";
import { cn } from "@/lib/utils";
import {
  isFailedInspectorRequest,
  lookupKnownLimit,
} from "@/lib/inspector-known-limits.mjs";
import { InspectorFailureReport } from "@/components/inspector/InspectorFailureReport";
import { shouldOfferFailureReport } from "@/lib/inspector-mailto-report.mjs";

function KnownLimitHint({
  service,
  action,
  compact = false,
}: {
  service: string;
  action: string;
  compact?: boolean;
}) {
  const limit = lookupKnownLimit(service, action);
  if (!limit) return null;

  return (
    <div
      className={cn(
        "rounded-md border border-sky-500/30 bg-sky-500/10 text-sky-200 flex items-start gap-2",
        compact ? "p-1.5 text-[10px]" : "p-3 text-xs",
      )}
    >
      <Info className={cn("shrink-0", compact ? "h-3 w-3 mt-0" : "h-4 w-4 mt-0.5")} />
      <div>
        {!compact && (
          <strong className="block font-semibold text-sky-100">Documented limit</strong>
        )}
        <span>{limit.message} </span>
        <a
          href={limit.matrixUrl}
          target="_blank"
          rel="noopener noreferrer"
          className="font-medium text-sky-100 underline underline-offset-2 hover:text-white"
        >
          Compatibility matrix
        </a>
      </div>
    </div>
  );
}

const KNOWN_SERVICES = [
  "all",
  "dynamodb",
  "s3",
  "sqs",
  "sns",
  "lambda",
  "apigateway",
  "ssm",
  "secretsmanager",
  "cognito-idp",
  "eventbridge",
  "cloudwatch",
  "cloudformation",
  "iam",
  "kms",
  "rds",
  "ec2",
  "route53",
  "acm",
  "cloudfront",
  "ses",
  "admin",
];

export default function InspectorPage() {
  const [requests, setRequests] = useState<InspectorRequest[]>([]);
  const [totalRecorded, setTotalRecorded] = useState(0);
  const [errorCount, setErrorCount] = useState(0);
  const [loading, setLoading] = useState(false);
  const [autoRefresh, setAutoRefresh] = useState(true);
  const [statusFilter, setStatusFilter] = useState<string>("all");
  const [serviceFilter, setServiceFilter] = useState<string>("all");
  const [searchQuery, setSearchQuery] = useState("");
  const [selectedRequest, setSelectedRequest] = useState<InspectorRequest | null>(null);
  const [clearDialogOpen, setClearDialogOpen] = useState(false);
  const [clearing, setClearing] = useState(false);

  const loadRequests = useCallback(
    async (showToast = false) => {
      try {
        const res = await fetchInspectorRequests({
          limit: 100,
          service: serviceFilter !== "all" ? serviceFilter : undefined,
          status: statusFilter !== "all" ? statusFilter : undefined,
          search: searchQuery.trim() || undefined,
        });
        setRequests(res.requests || []);
        setTotalRecorded(res.totalRecorded || 0);
        setErrorCount(res.errorCount || 0);
        if (showToast) {
          toast.success("Requests refreshed");
        }
      } catch (err) {
        if (showToast) {
          toast.error(err instanceof Error ? err.message : "Failed to load requests");
        }
      }
    },
    [serviceFilter, statusFilter, searchQuery],
  );

  useEffect(() => {
    setLoading(true);
    void loadRequests().finally(() => setLoading(false));
  }, [loadRequests]);

  useEffect(() => {
    if (!autoRefresh) return;
    const interval = setInterval(() => {
      void loadRequests();
    }, 2500);
    return () => clearInterval(interval);
  }, [autoRefresh, loadRequests]);

  const handleClear = async () => {
    setClearing(true);
    try {
      await clearInspectorRequests();
      setRequests([]);
      setTotalRecorded(0);
      setErrorCount(0);
      setSelectedRequest(null);
      setClearDialogOpen(false);
      toast.success("Request history cleared");
    } catch (err) {
      toast.error(err instanceof Error ? err.message : "Failed to clear request history");
    } finally {
      setClearing(false);
    }
  };

  const avgDuration = useMemo(() => {
    if (requests.length === 0) return 0;
    const sum = requests.reduce((acc, r) => acc + (r.durationMs || 0), 0);
    return Math.round(sum / requests.length);
  }, [requests]);

  const uniqueServicesCount = useMemo(() => {
    const set = new Set(requests.map((r) => r.service.toLowerCase()));
    return set.size;
  }, [requests]);

  const formatTime = (ts: string) => {
    try {
      const d = new Date(ts);
      return d.toLocaleTimeString([], { hour: "2-digit", minute: "2-digit", second: "2-digit" });
    } catch {
      return ts;
    }
  };

  const getStatusTone = (code: number): "ok" | "warn" | "bad" | "neutral" => {
    if (code >= 200 && code < 300) return "ok";
    if (code >= 400 && code < 500) return "warn";
    if (code >= 500) return "bad";
    return "neutral";
  };

  return (
    <div className="page-stack">
      <PageHeader
        title="Request Inspector"
        description="Live HTTP/SDK traffic monitor, payload inspection, and runtime error diagnostics."
        actions={
          <div className="flex flex-wrap items-center gap-2">
            {autoRefresh ? (
              <ActionButton action="stop" onClick={() => setAutoRefresh(false)}>
                Pause Live Feed
              </ActionButton>
            ) : (
              <ActionButton action="start" onClick={() => setAutoRefresh(true)}>
                Resume Live Feed
              </ActionButton>
            )}
            <ActionButton
              action="refresh"
              disabled={loading}
              className={cn(loading && "[&_svg]:animate-spin")}
              onClick={() => void loadRequests(true)}
            >
              Refresh
            </ActionButton>
            <ActionButton
              action="delete"
              disabled={requests.length === 0 && totalRecorded === 0}
              onClick={() => setClearDialogOpen(true)}
            >
              Clear History
            </ActionButton>
          </div>
        }
      />

      {/* Summary KPI Cards */}
      <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-3">
        <Panel className="p-4">
          <div className="flex items-center justify-between">
            <span className="text-xs font-medium text-muted-foreground">Recorded Calls</span>
            <Terminal className="h-4 w-4 text-muted-foreground" />
          </div>
          <div className="mt-2 flex items-baseline gap-2">
            <strong className="text-2xl font-bold">{totalRecorded}</strong>
            <span className="text-xs text-muted-foreground">in buffer</span>
          </div>
        </Panel>

        <Panel className="p-4">
          <div className="flex items-center justify-between">
            <span className="text-xs font-medium text-muted-foreground">Errors (4xx / 5xx)</span>
            <AlertCircle className={cn("h-4 w-4", errorCount > 0 ? "text-amber-500" : "text-muted-foreground")} />
          </div>
          <div className="mt-2 flex items-baseline gap-2">
            <strong className={cn("text-2xl font-bold", errorCount > 0 && "text-amber-500")}>
              {errorCount}
            </strong>
            <StatusBadge tone={errorCount > 0 ? "warn" : "ok"} className="text-[10px]">
              {totalRecorded > 0 ? `${Math.round((errorCount / totalRecorded) * 100)}% error rate` : "0%"}
            </StatusBadge>
          </div>
        </Panel>

        <Panel className="p-4">
          <div className="flex items-center justify-between">
            <span className="text-xs font-medium text-muted-foreground">Avg Latency</span>
            <Clock className="h-4 w-4 text-muted-foreground" />
          </div>
          <div className="mt-2 flex items-baseline gap-2">
            <strong className="text-2xl font-bold">{avgDuration}</strong>
            <span className="text-xs text-muted-foreground">ms</span>
          </div>
        </Panel>

        <Panel className="p-4">
          <div className="flex items-center justify-between">
            <span className="text-xs font-medium text-muted-foreground">Active Services</span>
            <ArrowUpDown className="h-4 w-4 text-muted-foreground" />
          </div>
          <div className="mt-2 flex items-baseline gap-2">
            <strong className="text-2xl font-bold">{uniqueServicesCount}</strong>
            <span className="text-xs text-muted-foreground">distinct targets</span>
          </div>
        </Panel>
      </div>

      <Panel className="p-3">
        <div className="flex flex-col md:flex-row items-stretch md:items-center justify-between gap-3">
          {/* Status filters */}
          <div className="flex items-center gap-1 bg-muted/40 p-1 rounded-md">
            {[
              { id: "all", label: "All Calls" },
              { id: "errors", label: `Errors (${errorCount})` },
              { id: "2xx", label: "2xx Success" },
              { id: "4xx", label: "4xx Client Err" },
              { id: "5xx", label: "5xx Server Err" },
            ].map((tab) => (
              <button
                key={tab.id}
                type="button"
                onClick={() => setStatusFilter(tab.id)}
                className={cn(
                  "px-2.5 py-1 text-xs font-medium rounded transition-colors",
                  statusFilter === tab.id
                    ? "bg-background text-foreground shadow-sm"
                    : "text-muted-foreground hover:text-foreground",
                )}
              >
                {tab.label}
              </button>
            ))}
          </div>

          {/* Service & Search filters */}
          <div className="flex items-center gap-2">
            <div className="w-44">
              <ConsoleSelect
                value={serviceFilter}
                aria-label="Filter by service"
                className="h-8 text-xs"
                onChange={(e) => setServiceFilter(e.target.value)}
              >
                {KNOWN_SERVICES.map((svc) => (
                  <option key={svc} value={svc}>
                    {svc === "all" ? "All Services" : svc}
                  </option>
                ))}
              </ConsoleSelect>
            </div>

            <div className="relative w-full md:w-64">
              <Search className="absolute left-2.5 top-2 h-3.5 w-3.5 text-muted-foreground pointer-events-none" />
              <Input
                value={searchQuery}
                onChange={(e) => setSearchQuery(e.target.value)}
                placeholder="Filter by action, path, error..."
                className="h-8 pl-8 text-xs"
              />
            </div>
          </div>
        </div>
      </Panel>

      {/* Requests Stream Table */}
      <Panel
        title="Live Traffic Stream"
        description={
          autoRefresh
            ? "Auto-refreshing every 2.5s. Click any request row to inspect full headers, payloads, and diagnostics."
            : "Feed paused. Click any request row to inspect full headers, payloads, and diagnostics."
        }
      >
        <DataTable
          empty={
            requests.length === 0 ? (
              <EmptyState
                resource="requests recorded"
                action="Send HTTP calls via AWS SDK, Terraform, or CLI to see live diagnostics here."
              />
            ) : undefined
          }
        >
          <DataTableHead>
            <tr>
              <th className="w-24">Time</th>
              <th className="w-20">Status</th>
              <th className="w-20">Method</th>
              <th className="w-28">Service</th>
              <th>Action / Path</th>
              <th className="w-24 text-right">Latency</th>
              <th className="w-32">Diagnostics</th>
            </tr>
          </DataTableHead>
          <DataTableBody>
            {requests.map((req) => (
              <ClickableRow
                key={req.id}
                selected={selectedRequest?.id === req.id}
                onSelect={() => setSelectedRequest(req)}
              >
                <td className="font-mono text-xs text-muted-foreground">
                  {formatTime(req.timestamp)}
                </td>
                <td>
                  <StatusBadge tone={getStatusTone(req.statusCode)}>
                    {req.statusCode}
                  </StatusBadge>
                </td>
                <td>
                  <span className="font-mono text-xs font-semibold px-1.5 py-0.5 rounded bg-muted/50 border border-border">
                    {req.method}
                  </span>
                </td>
                <td>
                  <span className="text-xs font-medium text-foreground">
                    {req.service}
                  </span>
                </td>
                <td>
                  <div className="flex flex-col">
                    <span className="font-mono text-xs font-semibold text-foreground">
                      {req.action}
                    </span>
                    <span className="font-mono text-[11px] text-muted-foreground truncate max-w-md">
                      {req.path}
                    </span>
                  </div>
                </td>
                <td className="text-right font-mono text-xs">
                  {req.durationMs}ms
                </td>
                <td>
                  <div className="flex items-center gap-1.5 flex-wrap">
                    {isFailedInspectorRequest(req) &&
                      lookupKnownLimit(req.service, req.action) && (
                        <span className="inline-flex items-center gap-1 text-[11px] text-sky-400 font-medium">
                          <Info className="h-3 w-3" />
                          <span>Known limit</span>
                        </span>
                      )}
                    {req.error && (
                      <span className="inline-flex items-center gap-1 text-[11px] text-amber-500 font-medium">
                        <AlertCircle className="h-3 w-3" />
                        <span>Error</span>
                      </span>
                    )}
                    {req.warnings && req.warnings.length > 0 && (
                      <span className="inline-flex items-center gap-1 text-[11px] text-blue-400 font-medium">
                        <Info className="h-3 w-3" />
                        <span>Postel</span>
                      </span>
                    )}
                    {!req.error && (!req.warnings || req.warnings.length === 0) && (
                      <span className="text-[11px] text-muted-foreground">—</span>
                    )}
                  </div>
                </td>
              </ClickableRow>
            ))}
          </DataTableBody>
        </DataTable>
      </Panel>

      {/* Request Inspection Detail Dialog */}
      {selectedRequest && (
        <Dialog open={Boolean(selectedRequest)} onOpenChange={(open) => !open && setSelectedRequest(null)}>
          <DialogContent className="max-w-3xl max-h-[85vh] overflow-y-auto">
            <DialogHeader>
              <div className="flex items-center gap-2">
                <StatusBadge tone={getStatusTone(selectedRequest.statusCode)}>
                  {selectedRequest.statusCode}
                </StatusBadge>
                <span className="font-mono text-sm font-semibold px-2 py-0.5 rounded bg-muted">
                  {selectedRequest.method}
                </span>
                <DialogTitle className="font-mono text-base truncate">
                  {selectedRequest.action}
                </DialogTitle>
              </div>
              <DialogDescription className="font-mono text-xs break-all">
                {selectedRequest.path}
              </DialogDescription>
            </DialogHeader>

            <div className="space-y-4 pt-2">
              {/* Error Box if present */}
              {isFailedInspectorRequest(selectedRequest) && (
                <KnownLimitHint
                  service={selectedRequest.service}
                  action={selectedRequest.action}
                />
              )}

              {selectedRequest.error && (
                <div className="rounded-md border border-amber-500/30 bg-amber-500/10 p-3 text-amber-400 text-xs flex items-start gap-2.5">
                  <AlertCircle className="h-4 w-4 shrink-0 mt-0.5" />
                  <div>
                    <strong className="block font-semibold">Error Diagnostics</strong>
                    <span>{selectedRequest.error}</span>
                  </div>
                </div>
              )}

              {shouldOfferFailureReport(selectedRequest) && (
                <InspectorFailureReport request={selectedRequest} />
              )}

              {/* Postel's Law / Graceful Degradation Warnings if present */}
              {selectedRequest.warnings && selectedRequest.warnings.length > 0 && (
                <div className="rounded-md border border-blue-500/30 bg-blue-500/10 p-3 text-blue-300 text-xs flex items-start gap-2.5">
                  <Info className="h-4 w-4 shrink-0 mt-0.5" />
                  <div>
                    <strong className="block font-semibold">Postel's Law Graceful Degradation</strong>
                    <ul className="list-disc list-inside mt-1 space-y-0.5">
                      {selectedRequest.warnings.map((w, idx) => (
                        <li key={idx}>{w}</li>
                      ))}
                    </ul>
                  </div>
                </div>
              )}

              {/* Execution Metadata */}
              <div className="grid grid-cols-2 sm:grid-cols-4 gap-2 rounded-md border border-border bg-muted/20 p-3 text-xs">
                <div>
                  <span className="text-muted-foreground block text-[11px]">Service</span>
                  <span className="font-medium text-foreground">{selectedRequest.service}</span>
                </div>
                <div>
                  <span className="text-muted-foreground block text-[11px]">Duration</span>
                  <span className="font-medium text-foreground">{selectedRequest.durationMs}ms</span>
                </div>
                <div>
                  <span className="text-muted-foreground block text-[11px]">Timestamp</span>
                  <span className="font-medium text-foreground">{formatTime(selectedRequest.timestamp)}</span>
                </div>
                <div>
                  <span className="text-muted-foreground block text-[11px]">Client IP</span>
                  <span className="font-medium text-foreground">{selectedRequest.clientIp || "127.0.0.1"}</span>
                </div>
              </div>

              {/* Request Headers */}
              {selectedRequest.headers && Object.keys(selectedRequest.headers).length > 0 && (
                <div>
                  <div className="flex items-center justify-between mb-1.5">
                    <span className="text-xs font-semibold text-foreground">Request Headers</span>
                    <CopyButton
                      value={JSON.stringify(selectedRequest.headers, null, 2)}
                      label="Copy Headers"
                    />
                  </div>
                  <div className="rounded-md border border-border bg-muted/10 p-2.5 max-h-40 overflow-y-auto font-mono text-[11px] space-y-1">
                    {Object.entries(selectedRequest.headers).map(([k, v]) => (
                      <div key={k} className="flex gap-2">
                        <span className="text-muted-foreground shrink-0">{k}:</span>
                        <span className="text-foreground break-all">{v}</span>
                      </div>
                    ))}
                  </div>
                </div>
              )}

              {/* Request Body */}
              <div>
                <div className="flex items-center justify-between mb-1.5">
                  <span className="text-xs font-semibold text-foreground">Request Payload</span>
                </div>
                {selectedRequest.requestBody ? (
                  <CodeBlock value={selectedRequest.requestBody} />
                ) : (
                  <div className="rounded-md border border-border/50 bg-muted/10 p-3 text-xs text-muted-foreground italic">
                    No request body payload.
                  </div>
                )}
              </div>

              {/* Response Body */}
              <div>
                <div className="flex items-center justify-between mb-1.5">
                  <span className="text-xs font-semibold text-foreground">Response Payload</span>
                </div>
                {selectedRequest.responseBody ? (
                  <CodeBlock value={selectedRequest.responseBody} />
                ) : (
                  <div className="rounded-md border border-border/50 bg-muted/10 p-3 text-xs text-muted-foreground italic">
                    Empty response body.
                  </div>
                )}
              </div>
            </div>
          </DialogContent>
        </Dialog>
      )}

      {/* Clear Confirmation Dialog */}
      <ConfirmDialog
        open={clearDialogOpen}
        onOpenChange={setClearDialogOpen}
        title="Clear Request History"
        consequence="Are you sure you want to clear all captured requests from the in-memory inspection buffer? This action cannot be undone."
        confirmLabel={clearing ? "Clearing…" : "Clear History"}
        tone="bad"
        onConfirm={() => void handleClear()}
      />
    </div>
  );
}
