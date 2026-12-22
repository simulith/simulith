import type { ReactNode } from "react";
import { cn } from "@/lib/utils";

export function DataTable({
  children,
  className,
  empty,
}: {
  children: ReactNode;
  className?: string;
  empty?: ReactNode;
}) {
  if (empty) {
    return <>{empty}</>;
  }
  return (
    <div className={cn("table-scroll data-table-shell", className)}>
      <table className="data-table w-full">{children}</table>
    </div>
  );
}

export function DataTableHead({ children }: { children: ReactNode }) {
  return <thead className="data-table-head sticky top-0 z-[1] bg-background">{children}</thead>;
}

export function DataTableBody({ children }: { children: ReactNode }) {
  return <tbody className="data-table-body">{children}</tbody>;
}

/** Lovable-style selectable table row (full-width list + detail below, not split-view). */
export function ClickableRow({
  selected,
  onSelect,
  children,
  className,
}: {
  selected: boolean;
  onSelect: () => void;
  children: ReactNode;
  className?: string;
}) {
  return (
    <tr
      onClick={onSelect}
      className={cn(selected ? "clickable-row selected" : "clickable-row", className)}
    >
      {children}
    </tr>
  );
}
