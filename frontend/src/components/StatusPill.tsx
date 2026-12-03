import type { ReactNode } from "react";

export type StatusTone = "active" | "neutral" | "attention" | "stopped" | "info";

const DOT: Record<StatusTone, string> = {
  active: "bg-[var(--color-success)]",
  neutral: "bg-[var(--border-strong)]",
  attention: "bg-[var(--color-warning)]",
  stopped: "bg-[var(--color-error)]",
  info: "bg-[var(--accent-default)]",
};

// The word carries the meaning; the dot is decoration only.
export function StatusPill({ tone, children }: { tone: StatusTone; children: ReactNode }) {
  return (
    <span
      className="inline-flex items-center gap-1.5 rounded-full border border-[var(--border-default)]
        px-2 py-0.5 text-xs font-medium text-[var(--text-secondary)]"
    >
      <span className={`h-1.5 w-1.5 shrink-0 rounded-full ${DOT[tone]}`} aria-hidden="true" />
      {children}
    </span>
  );
}
