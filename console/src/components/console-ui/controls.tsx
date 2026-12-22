import { forwardRef, type SelectHTMLAttributes } from "react";
import {
  AlertTriangle,
  ArrowLeft,
  ArrowRight,
  ChevronDown,
  ChevronLeft,
  ChevronRight,
  Copy,
  Download,
  Eye,
  EyeOff,
  KeyRound,
  LockKeyhole,
  Pencil,
  Play,
  Plus,
  Power,
  Rocket,
  RotateCcw,
  RotateCw,
  Save,
  Send,
  ShieldCheck,
  Square,
  Trash2,
  UnlockKeyhole,
  Upload,
  X,
  type LucideIcon,
} from "lucide-react";
import { Button, type ButtonProps } from "@/components/ui/button";
import { Tooltip, TooltipContent, TooltipTrigger } from "@/components/ui/tooltip";
import { cn } from "@/lib/utils";

const actions = {
  create: { icon: Plus, variant: "default", label: "Create" },
  edit: { icon: Pencil, variant: "outline", label: "Edit" },
  save: { icon: Save, variant: "default", label: "Save changes" },
  delete: { icon: Trash2, variant: "danger-outline", label: "Delete" },
  remove: { icon: X, variant: "outline", label: "Remove" },
  copy: { icon: Copy, variant: "outline", label: "Copy" },
  download: { icon: Download, variant: "outline", label: "Download" },
  upload: { icon: Upload, variant: "default", label: "Upload" },
  move: { icon: ArrowRight, variant: "outline", label: "Move" },
  run: { icon: Play, variant: "secondary", label: "Run" },
  send: { icon: Send, variant: "secondary", label: "Send" },
  deploy: { icon: Rocket, variant: "secondary", label: "Deploy" },
  start: { icon: Play, variant: "outline", label: "Start" },
  stop: { icon: Square, variant: "outline", label: "Stop" },
  reboot: { icon: RotateCw, variant: "outline", label: "Reboot" },
  toggle: { icon: Power, variant: "outline", label: "Enable or disable" },
  rotate: { icon: RotateCw, variant: "outline", label: "Rotate" },
  reset: { icon: RotateCcw, variant: "outline", label: "Reset" },
  purge: { icon: AlertTriangle, variant: "warning", label: "Purge" },
  reveal: { icon: Eye, variant: "outline", label: "Reveal" },
  hide: { icon: EyeOff, variant: "outline", label: "Hide" },
  confirm: { icon: ShieldCheck, variant: "outline", label: "Confirm" },
  password: { icon: KeyRound, variant: "outline", label: "Set password" },
  encrypt: { icon: LockKeyhole, variant: "secondary", label: "Encrypt" },
  decrypt: { icon: UnlockKeyhole, variant: "secondary", label: "Decrypt" },
  back: { icon: ArrowLeft, variant: "outline", label: "Back" },
  previous: { icon: ChevronLeft, variant: "outline", label: "Previous" },
  next: { icon: ChevronRight, variant: "outline", label: "Next" },
  cancel: { icon: X, variant: "outline", label: "Cancel" },
  restore: { icon: RotateCcw, variant: "outline", label: "Restore" },
  refresh: { icon: RotateCw, variant: "outline", label: "Refresh" },
  load: { icon: Download, variant: "outline", label: "Load" },
} satisfies Record<string, { icon: LucideIcon; variant: ButtonProps["variant"]; label: string }>;

export type ConsoleAction = keyof typeof actions;

type ActionButtonProps = Omit<ButtonProps, "variant" | "size"> & {
  action: ConsoleAction;
  iconOnly?: boolean;
  size?: "default" | "sm" | "icon";
};

export const ActionButton = forwardRef<HTMLButtonElement, ActionButtonProps>(function ActionButton(
  { action, children, iconOnly = false, size = "sm", title, "aria-label": ariaLabel, className, ...props },
  ref,
) {
  const config = actions[action];
  const Icon = config.icon;
  const compact = iconOnly || size === "icon";
  const text = typeof children === "string" ? children.trim() : undefined;
  const label = ariaLabel ?? title ?? text ?? config.label;
  const showTooltip = compact || title != null;
  const tooltipText = title ?? label;

  const control = (
    <span className={cn("console-action-wrap", compact && "console-action-compact")}>
      <Button
        {...props}
        ref={ref}
        type={props.type ?? "button"}
        variant={config.variant}
        size={compact ? "icon" : size}
        className={cn("console-action", compact && "console-action-icon", className)}
        aria-label={compact ? label : ariaLabel}
        data-action={action}
      >
        <Icon aria-hidden="true" />
        {!compact && (children ?? config.label)}
      </Button>
    </span>
  );

  if (!showTooltip) {
    return control;
  }

  return (
    <Tooltip>
      <TooltipTrigger asChild>{control}</TooltipTrigger>
      <TooltipContent side="top" sideOffset={6}>
        {tooltipText}
      </TooltipContent>
    </Tooltip>
  );
});

export const ConsoleSelect = forwardRef<HTMLSelectElement, SelectHTMLAttributes<HTMLSelectElement>>(
  function ConsoleSelect({ className, children, ...props }, ref) {
    return (
      <span className="console-select-wrap">
        <select {...props} ref={ref} className={cn("console-select", className)}>
          {children}
        </select>
        <ChevronDown aria-hidden="true" />
      </span>
    );
  },
);
