import React, { useCallback, useState } from "react";
import { ChevronDown, ChevronRight } from "lucide-react";
import { toast } from "sonner";
import { Textarea } from "@/components/ui/textarea";
import {
  ActionButton,
  CodeBlock,
  EmptyState,
  Notice,
  PageHeader,
  Panel,
  StatusBadge,
} from "@/components/console-ui";
import {
  compatibilityLabel,
  formatTimestamp,
  parseCompatibilityReport,
  reportKey,
  type CompatibilityReport,
  VerifyReportParseError,
} from "@/services/verify-report";
import { cn } from "@/lib/utils";

type LoadedReport = {
  id: string;
  label: string;
  report: CompatibilityReport;
};

const SAMPLE_REPORTS: CompatibilityReport[] = [
  {
    version: 1,
    service: "dynamodb",
    mode: "parity",
    timestamp: "2026-09-25T14:30:00.000Z",
    region: "us-east-1",
    simulithEndpoint: "http://127.0.0.1:4566",
    summary: {
      total: 3,
      passed: 3,
      failed: 0,
      compatibilityPercent: 100,
    },
    scenarios: [
      { name: "CreateTable with HASH primary key", passed: true },
      { name: "PutItem with nested map and binary attributes", passed: true },
      { name: "Scan pagination with LastEvaluatedKey token", passed: true },
    ],
  },
  {
    version: 1,
    service: "s3",
    mode: "parity",
    timestamp: "2026-09-25T14:32:00.000Z",
    region: "us-east-1",
    simulithEndpoint: "http://127.0.0.1:4566",
    summary: {
      total: 2,
      passed: 1,
      failed: 1,
      compatibilityPercent: 50,
    },
    scenarios: [
      { name: "CreateBucket and ListBuckets parity", passed: true },
      {
        name: "Conditional object metadata and cache headers",
        passed: false,
        diff: "Path: $.Metadata.cache-control\nAWS: no-cache\nSimulith: null",
        diffDetail: {
          path: "$.Metadata.cache-control",
          aws: '{"cache-control":"no-cache","content-type":"application/json"}',
          simulith: '{"content-type":"application/json"}',
        },
      },
    ],
  },
];

export default function VerifyPage() {
  const [reports, setReports] = useState<LoadedReport[]>([]);
  const [pasteText, setPasteText] = useState("");
  const [expanded, setExpanded] = useState<string[]>([]);

  const addReport = useCallback((label: string, report: CompatibilityReport) => {
    const id = `${report.service}-${Date.now()}-${Math.random().toString(36).slice(2, 7)}`;
    setReports((prev) => {
      const key = reportKey(report, label);
      const withoutSameService = prev.filter(
        (entry) => reportKey(entry.report, entry.label) !== key,
      );
      return [...withoutSameService, { id, label, report }];
    });
  }, []);

  const loadSamples = () => {
    const loaded: LoadedReport[] = SAMPLE_REPORTS.map((r, i) => ({
      id: `sample-${r.service}-${i}`,
      label: `Sample ${r.service}`,
      report: r,
    }));
    setReports(loaded);
    const failedKeys = loaded.flatMap((lr) =>
      lr.report.scenarios
        .map((s, idx) => (!s.passed ? `${lr.id}-${idx}` : null))
        .filter((k): k is string => k !== null),
    );
    setExpanded(failedKeys);
    toast.success("Sample compatibility reports loaded");
  };

  const clearReports = () => {
    setReports([]);
    setExpanded([]);
    toast.success("Loaded reports cleared");
  };

  const toggleExpanded = (key: string) => {
    setExpanded((prev) =>
      prev.includes(key) ? prev.filter((k) => k !== key) : [...prev, key],
    );
  };

  const handleFiles = (files: FileList | null) => {
    if (!files || files.length === 0) return;

    const readers = Array.from(files).map(
      (file) =>
        new Promise<void>((resolve, reject) => {
          const reader = new FileReader();
          reader.onload = () => {
            try {
              const text = String(reader.result ?? "");
              const report = parseCompatibilityReport(text, file.name);
              addReport(file.name, report);
              resolve();
            } catch (err) {
              reject(err);
            }
          };
          reader.onerror = () => reject(new Error(`Failed to read ${file.name}`));
          reader.readAsText(file);
        }),
    );

    Promise.all(readers)
      .then(() => {
        toast.success(`Loaded ${files.length} report${files.length === 1 ? "" : "s"}`);
      })
      .catch((err) => {
        toast.error(
          err instanceof VerifyReportParseError || err instanceof Error
            ? err.message
            : "Import failed",
        );
      });
  };

  const handlePaste = () => {
    if (!pasteText.trim()) return;
    try {
      const report = parseCompatibilityReport(pasteText, "pasted JSON");
      addReport("pasted JSON", report);
      setPasteText("");
      toast.success(`Loaded ${report.service} report from JSON`);
    } catch (err) {
      toast.error(
        err instanceof VerifyReportParseError ? err.message : "Pasted report is not valid JSON",
      );
    }
  };

  return (
    <div className="space-y-6">
      <PageHeader
        title="Verify"
        description="Inspect imported AWS compatibility reports."
        actions={
          <div className="flex flex-wrap items-center gap-2">
            <ActionButton action="load" onClick={loadSamples}>
              Load sample reports
            </ActionButton>
            {reports.length > 0 && (
              <ActionButton action="remove" onClick={clearReports}>
                Clear loaded reports
              </ActionButton>
            )}
          </div>
        }
      />

      <Notice>
        Run verification with <code>simulith verify</code>. This screen only imports CompatibilityReport JSON.
      </Notice>

      <div className="detail-columns">
        <Panel title="Upload JSON">
          <label className="button-like wide">
            Choose report file
            <input
              type="file"
              accept=".json,application/json"
              multiple
              onChange={(e) => {
                handleFiles(e.target.files);
                e.target.value = "";
              }}
            />
          </label>
          <p className="mt-2 text-xs text-muted-foreground">
            Upload <code>.simulith/verify-last.json</code> or CI verify artifacts (multi-file supported).
          </p>
        </Panel>

        <Panel title="Paste JSON">
          <Textarea
            rows={6}
            value={pasteText}
            onChange={(e) => setPasteText(e.target.value)}
            placeholder='{"version": 1, "service": "dynamodb", ...}'
            className="font-mono text-xs"
          />
          <ActionButton
            action="upload"
            className="mt-3"
            disabled={!pasteText.trim()}
            onClick={handlePaste}
          >
            Import JSON
          </ActionButton>
        </Panel>
      </div>

      {reports.length > 0 ? (
        <div className="space-y-4">
          {reports.map((entry) => {
            const { report } = entry;
            const failed = report.summary.failed;
            const panelTitle = entry.label || `${report.service} report`;

            return (
              <Panel
                key={entry.id}
                title={panelTitle}
                description={`Service: ${report.service}`}
                actions={
                  <StatusBadge tone={failed ? "bad" : "ok"}>
                    {failed ? `${failed} failed` : "All passed"}
                  </StatusBadge>
                }
              >
                <div className="report-summary">
                  <span>
                    Service <strong className="capitalize">{report.service}</strong>
                  </span>
                  <span>
                    Mode <code>{report.mode}</code>
                  </span>
                  <span>{formatTimestamp(report.timestamp)}</span>
                  <span>
                    {report.summary.total} total / {report.summary.passed} passed / {report.summary.failed}{" "}
                    failed
                  </span>
                  <span>
                    Compatibility: <strong>{compatibilityLabel(report)}</strong>
                  </span>
                  {report.region && (
                    <span>
                      Region <code>{report.region}</code>
                    </span>
                  )}
                  {report.simulithEndpoint && (
                    <span>
                      Endpoint <code>{report.simulithEndpoint}</code>
                    </span>
                  )}
                </div>

                {report.cleanupFailed && report.cleanupFailed.length > 0 && (
                  <Notice warning>
                    Cleanup warnings: {report.cleanupFailed.join(", ")}
                  </Notice>
                )}

                <div className="table-scroll mt-4">
                  <table>
                    <thead>
                      <tr>
                        <th>Scenario</th>
                        <th>Result</th>
                      </tr>
                    </thead>
                    <tbody>
                      {report.scenarios.map((scenario, idx) => {
                        const key = `${entry.id}-${idx}`;
                        const isOpen = expanded.includes(key);

                        return (
                          <React.Fragment key={key}>
                            <tr
                              className={cn(!scenario.passed && "clickable-row")}
                              onClick={() => !scenario.passed && toggleExpanded(key)}
                            >
                              <td>
                                {!scenario.passed ? (
                                  isOpen ? (
                                    <ChevronDown className="h-4 w-4 text-muted-foreground" />
                                  ) : (
                                    <ChevronRight className="h-4 w-4 text-muted-foreground" />
                                  )
                                ) : null}
                                {scenario.name}
                              </td>
                              <td>
                                <StatusBadge tone={scenario.passed ? "ok" : "bad"}>
                                  {scenario.passed ? "Passed" : "Failed"}
                                </StatusBadge>
                              </td>
                            </tr>
                            {isOpen && !scenario.passed && (
                              <tr>
                                <td colSpan={2} className="bg-muted/30 p-3">
                                  {scenario.error && (
                                    <div className="mb-2 text-xs text-destructive">
                                      <strong>Error:</strong> {scenario.error}
                                    </div>
                                  )}
                                  {scenario.diffDetail ? (
                                    <div className="diff-grid">
                                      <div>
                                        <span>Path</span>
                                        <code className="text-xs break-all">{scenario.diffDetail.path}</code>
                                      </div>
                                      <div>
                                        <span>AWS</span>
                                        <CodeBlock value={scenario.diffDetail.aws} />
                                      </div>
                                      <div>
                                        <span>Simulith</span>
                                        <CodeBlock value={scenario.diffDetail.simulith} />
                                      </div>
                                    </div>
                                  ) : scenario.diff ? (
                                    <div>
                                      <span className="text-xs uppercase font-semibold text-muted-foreground">
                                        Diff output
                                      </span>
                                      <CodeBlock value={scenario.diff} />
                                    </div>
                                  ) : null}
                                </td>
                              </tr>
                            )}
                          </React.Fragment>
                        );
                      })}
                    </tbody>
                  </table>
                </div>
              </Panel>
            );
          })}
        </div>
      ) : (
        <EmptyState
          resource="reports"
          action="Upload JSON, paste JSON, or load the sample reports."
        />
      )}
    </div>
  );
}
