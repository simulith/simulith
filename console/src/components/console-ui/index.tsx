import { useEffect, useState, type ReactNode } from "react";
import { AlertTriangle, Database, Search } from "lucide-react";
import { toast } from "sonner";
import { Button } from "@/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { cn } from "@/lib/utils";
import { Tooltip, TooltipContent, TooltipTrigger } from "@/components/ui/tooltip";
import { ActionButton, type ConsoleAction } from "./controls";

/** Shown on disabled controls until the matching Console feature ships (remove tooltip when wired). */
export const CONSOLE_COMING_SOON_HINT =
  "Coming in a future Simulith Console release.";

export function ComingSoonTooltip({
  children,
  hint = CONSOLE_COMING_SOON_HINT,
}: {
  children: ReactNode;
  hint?: string;
}) {
  return (
    <Tooltip>
      <TooltipTrigger asChild>
        <span className="inline-flex cursor-not-allowed [&_button]:pointer-events-none">{children}</span>
      </TooltipTrigger>
      <TooltipContent side="top" sideOffset={6} className="max-w-xs">
        {hint}
      </TooltipContent>
    </Tooltip>
  );
}

export function PageHeader({
  title,
  description,
  actions,
}: {
  title: string;
  description: string;
  actions?: ReactNode;
}) {
  return (
    <div className="page-heading">
      <div>
        <h1>{title}</h1>
        <p>{description}</p>
      </div>
      {actions && <div className="page-actions">{actions}</div>}
    </div>
  );
}

export function StatusBadge({
  children,
  tone = "neutral",
  className,
}: {
  children: ReactNode;
  tone?: "ok" | "warn" | "bad" | "neutral" | "blue";
  className?: string;
}) {
  return <span className={cn("status-badge", `status-${tone}`, className)}>{children}</span>;
}

export function Notice({
  children,
  warning = false,
  dismissible = false,
}: {
  children: ReactNode;
  warning?: boolean;
  dismissible?: boolean;
}) {
  const [open, setOpen] = useState(true);
  if (!open) return null;
  return (
    <div className={cn("notice", warning && "notice-warning")}>
      <AlertTriangle aria-hidden="true" />
      <span>{children}</span>
      {dismissible && (
        <ActionButton action="remove" iconOnly aria-label="Dismiss notice" onClick={() => setOpen(false)} />
      )}
    </div>
  );
}

/** Short warning used when a selected resource has a side effect the user can miss. */
export function Callout({ children }: { children: ReactNode }) {
  return (
    <div className="notice notice-warning" role="status">
      <AlertTriangle aria-hidden="true" />
      <span>{children}</span>
    </div>
  );
}

export function CopyField({
  label,
  value,
  className,
}: {
  label: string;
  value: string;
  className?: string;
}) {
  if (!value.trim()) return null;
  return (
    <div className={cn("detail-field", className)}>
      <span>{label}</span>
      <div className="copy-value">
        <code>{value}</code>
        <CopyButton value={value} />
      </div>
    </div>
  );
}

export function CopyButton({ value, label = "Copy" }: { value: string; label?: string }) {
  const [copied, setCopied] = useState(false);
  const tip = copied ? "Copied" : label;
  return (
    <ActionButton
      action="copy"
      iconOnly
      disabled={!value?.trim()}
      title={tip}
      aria-label={tip}
      onClick={async () => {
        try {
          await navigator.clipboard.writeText(value);
          setCopied(true);
          toast.success(`${label} copied`);
          window.setTimeout(() => setCopied(false), 1200);
        } catch {
          toast.error("Could not copy. Check clipboard permissions.");
        }
      }}
    />
  );
}

export function CodeBlock({ value }: { value: unknown }) {
  const text = typeof value === "string" ? value : JSON.stringify(value, null, 2);
  return (
    <div className="code-wrap">
      <CopyButton value={text} label="Copy JSON" />
      <pre>{text}</pre>
    </div>
  );
}

export function EmptyState({ resource, action }: { resource: string; action: string }) {
  return (
    <div className="empty-state">
      <Database className="h-6 w-6 text-muted-foreground" />
      <strong>No {resource}</strong>
      <span>{action}</span>
    </div>
  );
}

export function Field({
  label,
  children,
  hint,
  fullWidth = false,
}: {
  label: string;
  children: ReactNode;
  hint?: string;
  fullWidth?: boolean;
}) {
  return (
    <label className={cn("field", fullWidth && "field-full")}>
      <span>{label}</span>
      {children}
      {hint && <small>{hint}</small>}
    </label>
  );
}

export function FormSection({ title, children }: { title: string; children: ReactNode }) {
  return (
    <fieldset className="console-form-section">
      <legend>{title}</legend>
      <div className="console-form-grid">{children}</div>
    </fieldset>
  );
}

export function DetailField({ label, children }: { label: string; children: ReactNode }) {
  return (
    <div className="detail-field">
      <span>{label}</span>
      {children}
    </div>
  );
}

function resolveSubmitAction(submitLabel: string): ConsoleAction {
  if (/save|update|apply/i.test(submitLabel)) return "save";
  if (/send|publish message/i.test(submitLabel)) return "send";
  if (/deploy/i.test(submitLabel)) return "deploy";
  return "create";
}

export function FormDialog({
  open,
  onOpenChange,
  title,
  description,
  submitLabel = "Create",
  submitAction,
  busy = false,
  children,
  onSubmit,
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  title: string;
  description?: string;
  submitLabel?: string;
  submitAction?: ConsoleAction;
  busy?: boolean;
  children: ReactNode;
  onSubmit: () => boolean | void | Promise<boolean | void>;
}) {
  const action = submitAction ?? resolveSubmitAction(submitLabel);
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="console-form-dialog">
        <form
          className="console-dialog-form"
          onSubmit={(event) => {
            event.preventDefault();
            void (async () => {
              const ok = await onSubmit();
              if (ok !== false && !busy) {
                onOpenChange(false);
              }
            })();
          }}
        >
          <DialogHeader>
            <DialogTitle>{title}</DialogTitle>
            {description && <DialogDescription>{description}</DialogDescription>}
          </DialogHeader>
          <div className="console-form-body console-form-grid">{children}</div>
          <DialogFooter className="console-form-footer">
            <ActionButton action="cancel" disabled={busy} onClick={() => onOpenChange(false)}>
              Cancel
            </ActionButton>
            <ActionButton action={action} type="submit" disabled={busy}>
              {busy ? "Working…" : submitLabel}
            </ActionButton>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}

export function Panel({
  title,
  description,
  actions,
  children,
  className,
}: {
  title?: string;
  description?: string;
  actions?: ReactNode;
  children: ReactNode;
  className?: string;
}) {
  return (
    <section className={cn("panel", className)}>
      {(title || actions) && (
        <div className="panel-head">
          <div>
            {title && <h2>{title}</h2>}
            {description && <p>{description}</p>}
          </div>
          {actions}
        </div>
      )}
      {children}
    </section>
  );
}

export function ConfirmDialog({
  open,
  onOpenChange,
  title,
  consequence,
  confirmLabel,
  tone = "warn",
  busy = false,
  onConfirm,
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  title: string;
  consequence: string;
  confirmLabel: string;
  tone?: "warn" | "bad" | "ok";
  busy?: boolean;
  onConfirm: () => void;
}) {
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="console-confirm-dialog">
        <DialogHeader>
          <DialogTitle>{title}</DialogTitle>
          <DialogDescription>{consequence}</DialogDescription>
        </DialogHeader>
        <DialogFooter className="console-confirm-footer">
          <ActionButton action="cancel" disabled={busy} onClick={() => onOpenChange(false)}>
            Cancel
          </ActionButton>
          <Button
            variant={tone === "bad" ? "destructive" : tone === "ok" ? "success" : "warning"}
            disabled={busy}
            onClick={() => {
              onConfirm();
              if (!busy) {
                onOpenChange(false);
              }
            }}
          >
            {busy ? "Working…" : confirmLabel}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}

export function Tabs({
  tabs,
  active,
  onChange,
}: {
  tabs: string[];
  active: string;
  onChange: (tab: string) => void;
}) {
  return (
    <div className="tabs" role="tablist">
      {tabs.map((tab) => (
        <Button
          key={tab}
          role="tab"
          aria-selected={active === tab}
          variant="ghost"
          onClick={() => onChange(tab)}
        >
          {tab}
        </Button>
      ))}
    </div>
  );
}

export function SearchInput({
  value,
  onChange,
  placeholder = "Filter resources",
}: {
  value: string;
  onChange: (value: string) => void;
  placeholder?: string;
}) {
  return (
    <div className="search-input">
      <Search aria-hidden="true" />
      <Input
        aria-label={placeholder}
        value={value}
        placeholder={placeholder}
        onChange={(event) => onChange(event.target.value)}
      />
    </div>
  );
}

export function ResourceList({
  children,
  className,
}: {
  children: ReactNode;
  className?: string;
}) {
  return <div className={cn("resource-list", className)}>{children}</div>;
}

export function ResourceRow({
  title,
  subtitle,
  status,
  statusTone = "ok",
  selected = false,
  onClick,
  className,
  children,
}: {
  title: ReactNode;
  subtitle?: ReactNode;
  status?: ReactNode;
  statusTone?: "ok" | "warn" | "bad" | "neutral" | "blue";
  selected?: boolean;
  onClick?: () => void;
  className?: string;
  children?: ReactNode;
}) {
  return (
    <button
      type="button"
      className={cn("resource-row", selected && "selected", className)}
      onClick={onClick}
    >
      <div>
        <strong>{title}</strong>
        {subtitle && <code>{subtitle}</code>}
        {children}
      </div>
      {status && <StatusBadge tone={statusTone}>{status}</StatusBadge>}
    </button>
  );
}

export { ClickableRow, DataTable, DataTableBody, DataTableHead } from "./data-table";
export { ActionButton, ConsoleSelect, type ConsoleAction } from "./controls";

export function useTransient(value: string, delay = 500) {
  const [shown, setShown] = useState(value);
  useEffect(() => {
    const timer = window.setTimeout(() => setShown(value), delay);
    return () => window.clearTimeout(timer);
  }, [value, delay]);
  return shown;
}
