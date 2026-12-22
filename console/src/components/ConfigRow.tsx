import type { ReactNode } from 'react';

type ConfigRowProps = {
  label: string;
  value?: string | number;
  children?: ReactNode;
  labelWidth?: string;
};

export default function ConfigRow({
  label,
  value,
  children,
  labelWidth = '9rem',
}: ConfigRowProps) {
  return (
    <div
      className="grid gap-2 text-sm"
      style={{ gridTemplateColumns: `${labelWidth} 1fr` }}
    >
      <span className="text-slate-400">{label}</span>
      {children ?? (
        <span className="font-mono text-xs break-all text-slate-200">{value ?? '—'}</span>
      )}
    </div>
  );
}
