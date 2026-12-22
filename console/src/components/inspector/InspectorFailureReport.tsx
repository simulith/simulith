import { useMemo } from "react";
import { ExternalLink, Mail } from "lucide-react";

import { CopyButton } from "@/components/console-ui";
import { Input } from "@/components/ui/input";
import { Textarea } from "@/components/ui/textarea";
import type { InspectorRequest } from "@/services/admin";
import {
  buildInspectorFailureReport,
  formatInspectorFailureReportPlainText,
  openInspectorFailureMailto,
} from "@/lib/inspector-mailto-report.mjs";

type Props = {
  request: InspectorRequest;
};

export function InspectorFailureReport({ request }: Props) {
  const report = useMemo(() => buildInspectorFailureReport(request), [request]);

  if (!report) return null;

  const plain = formatInspectorFailureReportPlainText(report);

  const openGmail = () => {
    window.open(report.gmailComposeHref, "_blank", "noopener,noreferrer");
  };

  return (
    <div
      className="rounded-md border border-border bg-muted/20 p-3 text-xs space-y-3"
      data-testid="inspector-failure-report"
      data-mailto-href={report.mailtoHref}
      data-gmail-href={report.gmailComposeHref}
    >
      <p className="text-muted-foreground">
        This failure is not a documented limit. Review the report below and send it to{" "}
        <span className="font-mono text-foreground">{report.to}</span> (no request bodies,
        headers, or IP).
      </p>

      <div
        className="space-y-2.5 rounded-md border border-border bg-background/60 p-3"
        data-testid="inspector-failure-compose"
      >
        <div className="space-y-1">
          <label className="text-[10px] font-medium uppercase tracking-wide text-muted-foreground">
            To
          </label>
          <Input readOnly value={report.to} className="h-8 font-mono text-xs" />
        </div>
        <div className="space-y-1">
          <label className="text-[10px] font-medium uppercase tracking-wide text-muted-foreground">
            Subject
          </label>
          <Input readOnly value={report.subject} className="h-8 text-xs" />
        </div>
        <div className="space-y-1">
          <label className="text-[10px] font-medium uppercase tracking-wide text-muted-foreground">
            Message
          </label>
          <Textarea
            readOnly
            value={report.body}
            rows={6}
            className="min-h-[120px] resize-y font-mono text-[11px]"
          />
        </div>
      </div>

      <div className="flex flex-wrap items-center gap-2">
        <button
          type="button"
          onClick={openGmail}
          className="inline-flex items-center gap-2 rounded-md bg-primary px-3 py-1.5 text-xs font-medium text-primary-foreground hover:bg-primary/90"
        >
          <ExternalLink className="h-3.5 w-3.5" />
          Open in Gmail
        </button>
        <button
          type="button"
          onClick={() => openInspectorFailureMailto(report.mailtoHref)}
          className="inline-flex items-center gap-2 rounded-md border border-border bg-background px-3 py-1.5 text-xs font-medium hover:bg-muted/50"
        >
          <Mail className="h-3.5 w-3.5" />
          Open mail app
        </button>
        <CopyButton value={plain} label="Copy report" />
      </div>

      <p className="text-[10px] text-muted-foreground">
        Use <span className="text-foreground">Open in Gmail</span> if no desktop mail app opens
        (common on Windows or inside IDE browsers). You still send the email from your account.
      </p>
    </div>
  );
}
