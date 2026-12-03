import { useId, useState } from "react";
import type { ReactNode } from "react";
import { Button } from "@/components/Button";
import { ChevronDownIcon } from "@/components/icons";

interface CurationSectionProps {
  title: string;
  included: number;
  total: number;
  /** Omit to hide the include all control (for example when the section is empty). */
  onSetAll?: (included: boolean) => void;
  intro?: string;
  children: ReactNode;
}

export function CurationSection({
  title,
  included,
  total,
  onSetAll,
  intro,
  children,
}: CurationSectionProps) {
  const [open, setOpen] = useState(true);
  const bodyId = useId();
  const allIncluded = total > 0 && included === total;

  return (
    <section className="rounded-[var(--radius-lg)] border border-[var(--border-subtle)]">
      <div className="flex flex-wrap items-center gap-2 pr-2">
        <h3 className="min-w-0 flex-1">
          <button
            type="button"
            aria-expanded={open}
            aria-controls={bodyId}
            onClick={() => setOpen(!open)}
            className="flex min-h-11 w-full items-center gap-2 rounded-[var(--radius-lg)] px-3 text-left
              text-sm font-semibold text-[var(--text-primary)] transition-colors hover:bg-[var(--bg-hover)]
              focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-[var(--accent-default)]"
          >
            <ChevronDownIcon
              width={16}
              height={16}
              className={`shrink-0 text-[var(--text-secondary)] transition-transform ${open ? "" : "-rotate-90"}`}
              aria-hidden="true"
            />
            {title}
          </button>
        </h3>
        <span className="text-xs tabular-nums text-[var(--text-secondary)]">
          {included} of {total} included
        </span>
        {onSetAll && total > 0 && (
          <Button
            type="button"
            variant="ghost"
            size="sm"
            className="touch:min-h-11"
            aria-label={`${allIncluded ? "Exclude" : "Include"} all in ${title}`}
            onClick={() => onSetAll(!allIncluded)}
          >
            {allIncluded ? "Exclude all" : "Include all"}
          </Button>
        )}
      </div>
      <div id={bodyId} hidden={!open} className="border-t border-[var(--border-subtle)] px-3 pb-2">
        {intro && <p className="pt-3 text-xs text-[var(--text-secondary)]">{intro}</p>}
        {children}
      </div>
    </section>
  );
}
