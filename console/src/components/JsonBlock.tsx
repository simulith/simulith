import { useMemo, useState } from 'react';

type JsonBlockProps = {
  value: string;
  /** Max height before expand toggle appears (CSS value). */
  collapsedMaxHeight?: string;
  className?: string;
};

function formatJson(text: string): string {
  const trimmed = text.trim();
  if (!trimmed) return '(empty)';
  try {
    return JSON.stringify(JSON.parse(trimmed), null, 2);
  } catch {
    return text;
  }
}

export default function JsonBlock({
  value,
  collapsedMaxHeight = '16rem',
  className = '',
}: JsonBlockProps) {
  const [expanded, setExpanded] = useState(false);
  const [copied, setCopied] = useState(false);
  const formatted = useMemo(() => formatJson(value), [value]);

  async function handleCopy() {
    try {
      await navigator.clipboard.writeText(formatted);
      setCopied(true);
      window.setTimeout(() => setCopied(false), 1500);
    } catch {
      setCopied(false);
    }
  }

  return (
    <div className={`rounded-md border border-slate-800 bg-slate-950 ${className}`}>
      <div className="flex items-center justify-end gap-2 border-b border-slate-800 px-2 py-1">
        <button
          type="button"
          className="rounded px-2 py-0.5 text-[11px] text-slate-400 hover:bg-slate-800 hover:text-slate-200"
          onClick={() => setExpanded((prev) => !prev)}
        >
          {expanded ? 'Collapse' : 'Expand'}
        </button>
        <button
          type="button"
          className="rounded px-2 py-0.5 text-[11px] text-slate-400 hover:bg-slate-800 hover:text-slate-200"
          onClick={() => void handleCopy()}
        >
          {copied ? 'Copied' : 'Copy'}
        </button>
      </div>
      <pre
        className="overflow-auto p-3 text-xs font-mono text-slate-200"
        style={expanded ? undefined : { maxHeight: collapsedMaxHeight }}
      >
        {formatted}
      </pre>
    </div>
  );
}
