import type { WeeklyPromptWeek } from "@/types";

// Eight weeks, oldest first, the last being the current week. Purely visual:
// callers always pair it with a sentence that carries the meaning.
export function WeekRow({ weeks }: { weeks: WeeklyPromptWeek[] }) {
  return (
    <div className="flex gap-1.5" aria-hidden="true">
      {weeks.map((week, i) => {
        const current = i === weeks.length - 1;
        return (
          <span
            key={week.week_start}
            className={[
              "flex h-7 w-7 items-center justify-center rounded-[var(--radius-sm)] text-[13px] font-bold",
              week.logged
                ? "bg-[var(--accent-muted)] text-white"
                : current
                  ? "border border-dashed border-[var(--border-strong)]"
                  : "border border-[var(--border-strong)] bg-[var(--bg-elevated)]",
            ].join(" ")}
          >
            {week.logged ? "✓" : ""}
          </span>
        );
      })}
    </div>
  );
}
