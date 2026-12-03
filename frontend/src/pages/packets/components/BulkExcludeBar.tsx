import { useId } from "react";
import { categoryLabel } from "@/lib/packetFormat";
import type { BuilderWin } from "../builderTypes";
import { bulkMessage } from "../builderState";
import { FOCUS_RING } from "../styles";

interface Group {
  id: string;
  label: string;
  keys: string[];
  included: number;
}

interface BulkExcludeBarProps {
  wins: BuilderWin[];
  onSetIncluded: (keys: string[], included: boolean, message: string) => void;
}

function groupBy(wins: BuilderWin[], pick: (w: BuilderWin) => { id: string; label: string }[]) {
  const map = new Map<string, Group>();
  for (const win of wins) {
    for (const { id, label } of pick(win)) {
      const g = map.get(id) ?? { id, label, keys: [], included: 0 };
      g.keys.push(win.key);
      if (win.included) g.included += 1;
      map.set(id, g);
    }
  }
  return Array.from(map.values()).sort((a, b) => a.label.localeCompare(b.label, "en-GB"));
}

function ChipRow({
  label,
  groups,
  onSetIncluded,
}: {
  label: string;
  groups: Group[];
  onSetIncluded: BulkExcludeBarProps["onSetIncluded"];
}) {
  const labelId = useId();
  if (groups.length === 0) return null;
  return (
    <div className="min-w-0">
      <p id={labelId} className="mb-1.5 text-xs font-medium text-[var(--text-secondary)]">
        {label}
      </p>
      <div
        role="group"
        aria-labelledby={labelId}
        className="flex gap-2 overflow-x-auto pb-1 sm:flex-wrap"
      >
        {groups.map((g) => {
          const total = g.keys.length;
          const state = g.included === total ? "true" : g.included === 0 ? "false" : "mixed";
          const tone =
            state === "true"
              ? "border-[var(--border-default)] bg-[var(--bg-surface)] text-[var(--text-primary)]"
              : state === "false"
                ? "border-dashed border-[var(--border-strong)] bg-transparent text-[var(--text-secondary)] line-through decoration-1"
                : "border-[var(--border-default)] bg-[var(--bg-elevated)] text-[var(--text-primary)]";
          return (
            <button
              key={g.id}
              type="button"
              aria-pressed={state}
              aria-label={`${g.label}, ${g.included} of ${total} included`}
              onClick={() => {
                const include = g.included === 0;
                onSetIncluded(g.keys, include, bulkMessage(include, total, g.label));
              }}
              className={`inline-flex min-h-9 shrink-0 items-center gap-1.5 rounded-full border px-3 text-xs
                font-medium transition-colors touch:min-h-11 ${FOCUS_RING} ${tone}`}
            >
              {g.label}
              {/* Partly included chips show the split, so the state is not carried by shade alone. */}
              <span className="tabular-nums text-[var(--text-secondary)] no-underline">
                {state === "mixed" ? `${g.included}/${total}` : total}
              </span>
            </button>
          );
        })}
      </div>
    </div>
  );
}

export function BulkExcludeBar({ wins, onSetIncluded }: BulkExcludeBarProps) {
  const categories = groupBy(wins, (w) => [
    { id: w.content.category, label: categoryLabel(w.content.category) },
  ]);
  const tags = groupBy(wins, (w) => w.content.tags.map((t) => ({ id: t.id, label: t.name })));
  if (wins.length === 0) return null;
  return (
    <div className="space-y-3">
      <ChipRow label="By category" groups={categories} onSetIncluded={onSetIncluded} />
      <ChipRow label="By tag" groups={tags} onSetIncluded={onSetIncluded} />
    </div>
  );
}
