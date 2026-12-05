import type { ReactNode } from "react";
import { HighlightedText } from "@/components/search/HighlightedText";
import { PROFICIENCY_LABELS } from "@/components/ProficiencyDots";
import { STAGE_LABELS } from "@/pages/applications/stages";
import { categoryLabel, certStatusLabel } from "@/lib/packetFormat";
import { countLabel, formatMonthYear, formatSearchDate } from "@/lib/search";
import type { SearchItem, SearchSegment } from "@/types";

function hasText(segments: SearchSegment[] | null | undefined): segments is SearchSegment[] {
  return !!segments && segments.some((s) => s.text.trim() !== "");
}

/**
 * The one line of context under a result's title, built from `meta`. Never
 * shows salary or anything else the API does not send. Wins have no meta line:
 * their snippet, category and tags are shown instead.
 */
export function itemContext(item: SearchItem): ReactNode {
  switch (item.type) {
    case "win":
      return null;
    case "job": {
      const { company, start_date, end_date } = item.meta;
      const period = `${formatMonthYear(start_date)} to ${end_date ? formatMonthYear(end_date) : "Present"}`;
      return hasText(company) ? (
        <>
          <HighlightedText segments={company} />, {period}
        </>
      ) : (
        period
      );
    }
    case "certification": {
      const { provider, status } = item.meta;
      return hasText(provider) ? (
        <>
          <HighlightedText segments={provider} />, {certStatusLabel(status)}
        </>
      ) : (
        certStatusLabel(status)
      );
    }
    case "skill": {
      const { category, proficiency } = item.meta;
      const level = PROFICIENCY_LABELS[proficiency] ?? "";
      return hasText(category) ? (
        <>
          {level}, <HighlightedText segments={category} />
        </>
      ) : (
        level
      );
    }
    case "application": {
      const { company, status } = item.meta;
      const stage = STAGE_LABELS[status] ?? status;
      return hasText(company) ? (
        <>
          <HighlightedText segments={company} />, {stage}
        </>
      ) : (
        stage
      );
    }
    case "packet": {
      const { period_start, period_end, role_label } = item.meta;
      const period = `${formatSearchDate(period_start)} to ${formatSearchDate(period_end)}`;
      return role_label ? `${period}, ${role_label}` : period;
    }
    case "tag":
      return countLabel("win", item.meta.win_count);
  }
}

/** Jobs and packets already state their period in the context line. */
export function showsDate(item: SearchItem): item is SearchItem & { date: string } {
  return !!item.date && item.type !== "job" && item.type !== "packet";
}

export function ResultTitle({ item }: { item: SearchItem }) {
  if (item.type === "tag") {
    return (
      <span
        className="rounded-[var(--radius-sm)] border border-[var(--border-default)] px-1.5 py-px
          font-mono text-[13px]"
      >
        <HighlightedText segments={item.title} />
      </span>
    );
  }
  return <HighlightedText segments={item.title} />;
}

interface SearchResultRowProps {
  item: SearchItem;
  id: string;
  active: boolean;
  onActivate: () => void;
  onHover: () => void;
}

/** One record option in the palette listbox. Focus stays in the input. */
export function SearchResultRow({ item, id, active, onActivate, onHover }: SearchResultRowProps) {
  const context = itemContext(item);
  // The palette has one line, so a win shows its snippet and other types add a
  // snippet after their context only when the match was in their notes.
  let line: ReactNode = context;
  if (item.type === "win") {
    line = item.snippet ? (
      <HighlightedText segments={item.snippet} />
    ) : (
      categoryLabel(item.meta.category)
    );
  } else if (item.snippet) {
    line = (
      <>
        {context}. <HighlightedText segments={item.snippet} />
      </>
    );
  }

  return (
    <PaletteOption id={id} active={active} onActivate={onActivate} onHover={onHover}>
      <div className="min-w-0 flex-1">
        <div className="truncate text-sm font-medium text-[var(--text-primary)]">
          <ResultTitle item={item} />
        </div>
        {line && <div className="truncate text-[13px] text-[var(--text-secondary)]">{line}</div>}
      </div>
      <div className="flex shrink-0 flex-col items-end gap-0.5 text-[13px] text-[var(--text-secondary)]">
        {showsDate(item) && <time dateTime={item.date}>{formatSearchDate(item.date)}</time>}
        {active && <EnterHint />}
      </div>
    </PaletteOption>
  );
}

export function EnterHint() {
  return (
    <kbd aria-hidden="true" className="font-mono text-xs text-[var(--text-secondary)] touch:hidden">
      Enter
    </kbd>
  );
}

interface PaletteOptionProps {
  id: string;
  active: boolean;
  onActivate: () => void;
  onHover: () => void;
  className?: string;
  children: ReactNode;
}

/**
 * Shared option shell. Mouse down is cancelled so the input keeps focus; the
 * keyboard is handled on the input through aria-activedescendant. The active
 * row's tint is only about 1.2:1 against the list, so it also gets an inset
 * outline (3:1 or more in both themes, and kept in forced colours mode).
 */
export function PaletteOption({
  id,
  active,
  onActivate,
  onHover,
  className = "",
  children,
}: PaletteOptionProps) {
  return (
    // Keys are handled on the combobox input, which owns focus for the whole listbox.
    // eslint-disable-next-line jsx-a11y/click-events-have-key-events
    <div
      role="option"
      id={id}
      aria-selected={active ? true : undefined}
      tabIndex={-1}
      onMouseDown={(e) => e.preventDefault()}
      onMouseMove={() => {
        if (!active) onHover();
      }}
      onClick={onActivate}
      className={`flex min-h-10 cursor-pointer items-center gap-3 rounded-[var(--radius-md)] px-2.5 py-2
        touch:min-h-11 ${
          active
            ? "bg-[var(--bg-elevated)] outline-2 -outline-offset-2 outline-[var(--accent-default)]"
            : ""
        } ${className}`}
    >
      {children}
    </div>
  );
}
