import { useId, useMemo, useState } from "react";
import type { HeatmapEntry } from "@/types";

interface ActivityHeatmapProps {
  data: HeatmapEntry[];
  days?: number;
}

const DAY_LABELS = ["", "Mon", "", "Wed", "", "Fri", ""];

// Local calendar date as "YYYY-MM-DD". toISOString() would convert to UTC first and,
// during British Summer Time, label every square with the previous day.
function localDateKey(d: Date): string {
  const month = String(d.getMonth() + 1).padStart(2, "0");
  const day = String(d.getDate()).padStart(2, "0");
  return `${d.getFullYear()}-${month}-${day}`;
}

function getIntensityClass(count: number): string {
  if (count === 0) return "bg-[var(--heatmap-0)]";
  if (count === 1) return "bg-[var(--heatmap-1)]";
  if (count <= 3) return "bg-[var(--heatmap-2)]";
  if (count <= 6) return "bg-[var(--heatmap-3)]";
  return "bg-[var(--heatmap-4)]";
}

function formatDate(dateStr: string): string {
  // Parsed as local midnight; a bare "YYYY-MM-DD" is read as UTC and can show the previous day.
  return new Date(`${dateStr}T00:00:00`).toLocaleDateString("en-GB", {
    weekday: "short",
    day: "numeric",
    month: "short",
    year: "numeric",
  });
}

export function ActivityHeatmap({ data, days = 365 }: ActivityHeatmapProps) {
  const [tooltip, setTooltip] = useState<{
    text: string;
    x: number;
    y: number;
  } | null>(null);
  const [showTable, setShowTable] = useState(false);
  const tableId = useId();

  const { weeks, monthLabels, windowStart } = useMemo(() => {
    const countMap = new Map<string, number>();
    for (const entry of data) {
      countMap.set(entry.date, entry.count);
    }

    const today = new Date();
    today.setHours(0, 0, 0, 0);

    const startDate = new Date(today);
    startDate.setDate(startDate.getDate() - days + 1);
    const firstDay = localDateKey(startDate);
    // Align to start of week (Monday)
    const dayOfWeek = startDate.getDay();
    const mondayOffset = dayOfWeek === 0 ? -6 : 1 - dayOfWeek;
    startDate.setDate(startDate.getDate() + mondayOffset);

    const weeksArr: { date: string; count: number; dayOfWeek: number }[][] = [];
    const months: { label: string; col: number }[] = [];
    let lastMonth = -1;
    const cursor = new Date(startDate);

    while (cursor <= today) {
      const week: { date: string; count: number; dayOfWeek: number }[] = [];
      for (let d = 0; d < 7; d++) {
        const dateStr = localDateKey(cursor);
        const isInRange = cursor <= today;
        week.push({
          date: dateStr,
          count: isInRange ? (countMap.get(dateStr) ?? 0) : -1,
          dayOfWeek: d,
        });

        if (d === 0 && cursor.getMonth() !== lastMonth) {
          lastMonth = cursor.getMonth();
          months.push({
            label: cursor.toLocaleDateString("en-GB", { month: "short" }),
            col: weeksArr.length,
          });
        }

        cursor.setDate(cursor.getDate() + 1);
      }
      weeksArr.push(week);
    }

    // A label in the last two columns would overhang the grid and widen the scroll area.
    const labels = months.filter((m) => m.col < weeksArr.length - 2);
    // A partial first month leaves its label running into the next one ("OctNov").
    if (labels.length > 1 && labels[1].col - labels[0].col <= 2) labels.shift();

    return { weeks: weeksArr, monthLabels: labels, windowStart: firstDay };
  }, [data, days]);

  const totalContributions = useMemo(() => data.reduce((sum, e) => sum + e.count, 0), [data]);

  // The grid only reveals a day's count on hover or tap, so the same data is
  // offered as a table for keyboard and screen reader users (and anyone else).
  const activeDays = useMemo(
    () =>
      weeks
        .flat()
        // The grid starts on a Monday, up to six days before the window; the
        // table sticks to the period its caption describes.
        .filter((cell) => cell.count > 0 && cell.date >= windowStart)
        .sort((a, b) => b.date.localeCompare(a.date)),
    [weeks, windowStart],
  );

  return (
    <div className="relative">
      <div className="mb-3 flex items-center justify-between gap-3">
        <p className="text-xs text-[var(--text-secondary)]">
          {totalContributions} activit{totalContributions === 1 ? "y" : "ies"} in the last {days}{" "}
          days
        </p>
        {activeDays.length > 0 && (
          <button
            type="button"
            onClick={() => setShowTable((v) => !v)}
            aria-expanded={showTable}
            aria-controls={tableId}
            className="rounded-sm py-1 text-xs text-[var(--text-secondary)] underline underline-offset-2
              hover:text-[var(--text-primary)] focus-visible:outline-none focus-visible:ring-2
              focus-visible:ring-[var(--accent-default)]"
          >
            Table view
          </button>
        )}
      </div>

      {/* tabIndex -1 stops browsers making this scroller a tab stop on narrow screens:
          its content is hidden from assistive technology, so the stop would be unnamed. */}
      <div className="overflow-x-auto pb-2" tabIndex={-1} onTouchStart={() => setTooltip(null)}>
        {/* Hidden from assistive technology: the summary above and the table carry the data. */}
        <div className="inline-flex flex-col gap-1" aria-hidden="true">
          {/* Month labels */}
          <div className="flex gap-[2px] sm:gap-[3px]">
            {/* Matches the day label column so month labels line up with the grid. */}
            <span aria-hidden="true" className="w-5 shrink-0 sm:w-7" />
            {weeks.map((_, weekIdx) => {
              const monthEntry = monthLabels.find((m) => m.col === weekIdx);
              return (
                <div key={weekIdx} className="relative h-3 w-[9px] sm:w-[13px]">
                  {/* Absolutely positioned so the label neither inherits the parent's
                      taller line box (which pushed it down into the grid in Firefox)
                      nor widens its one-week column. */}
                  {monthEntry && (
                    <span
                      className="absolute left-0 top-0 whitespace-nowrap text-[10px] leading-3
                        text-[var(--text-tertiary)]"
                    >
                      {monthEntry.label}
                    </span>
                  )}
                </div>
              );
            })}
          </div>

          {/* Grid rows */}
          {[0, 1, 2, 3, 4, 5, 6].map((dayIdx) => (
            <div key={dayIdx} className="flex items-center gap-[2px] sm:gap-[3px]">
              <span className="w-5 text-right text-[8px] text-[var(--text-tertiary)] sm:w-7 sm:text-[10px]">
                {DAY_LABELS[dayIdx]}
              </span>
              {weeks.map((week, weekIdx) => {
                const cell = week[dayIdx];
                if (!cell || cell.count < 0) {
                  return (
                    <div
                      key={weekIdx}
                      className="h-[9px] w-[9px] rounded-sm sm:h-[13px] sm:w-[13px]"
                    />
                  );
                }
                return (
                  <div
                    key={weekIdx}
                    className={`h-[9px] w-[9px] rounded-sm sm:h-[13px] sm:w-[13px] ${getIntensityClass(cell.count)}`}
                    onMouseEnter={(e) => {
                      const rect = e.currentTarget.getBoundingClientRect();
                      setTooltip({
                        text: `${cell.count} activit${cell.count === 1 ? "y" : "ies"} on ${formatDate(cell.date)}`,
                        x: rect.left + rect.width / 2,
                        y: rect.top,
                      });
                    }}
                    onMouseLeave={() => setTooltip(null)}
                    onClick={(e) => {
                      const rect = e.currentTarget.getBoundingClientRect();
                      setTooltip((prev) =>
                        prev && prev.text.includes(cell.date)
                          ? null
                          : {
                              text: `${cell.count} activit${cell.count === 1 ? "y" : "ies"} on ${formatDate(cell.date)}`,
                              x: rect.left + rect.width / 2,
                              y: rect.top,
                            },
                      );
                    }}
                    role="presentation"
                  />
                );
              })}
            </div>
          ))}
        </div>
      </div>

      {showTable && (
        <div
          id={tableId}
          // A scrollable region must be focusable for keyboard users to scroll it, and
          // Safari does not make scroll containers focusable on its own.
          // eslint-disable-next-line jsx-a11y/no-noninteractive-tabindex
          tabIndex={0}
          role="region"
          aria-label="Days with activity"
          className="mt-3 max-h-64 overflow-y-auto rounded-[var(--radius-md)] border
            border-[var(--border-default)] focus-visible:outline-none focus-visible:ring-2
            focus-visible:ring-[var(--accent-default)]"
        >
          {/* Separate borders so the header's bottom border stays with the sticky header. */}
          <table className="w-full border-separate border-spacing-0 text-left text-xs">
            <caption className="sr-only">
              Days with activity in the last {days} days, newest first
            </caption>
            <thead className="sticky top-0 bg-[var(--bg-surface)]">
              <tr>
                <th
                  scope="col"
                  className="border-b border-[var(--border-default)] px-3 py-2 font-medium
                    text-[var(--text-secondary)]"
                >
                  Date
                </th>
                <th
                  scope="col"
                  className="border-b border-[var(--border-default)] px-3 py-2 text-right font-medium
                    text-[var(--text-secondary)]"
                >
                  Activities
                </th>
              </tr>
            </thead>
            <tbody>
              {activeDays.map((cell) => (
                <tr
                  key={cell.date}
                  className="[&>td]:border-b [&>td]:border-[var(--border-subtle)] last:[&>td]:border-b-0"
                >
                  <td className="px-3 py-1.5 text-[var(--text-primary)]">
                    {formatDate(cell.date)}
                  </td>
                  <td className="px-3 py-1.5 text-right tabular-nums text-[var(--text-primary)]">
                    {cell.count}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}

      {/* Tooltip */}
      {tooltip && (
        <div
          className="pointer-events-none fixed z-50 -translate-x-1/2 -translate-y-full
            rounded-[var(--radius-md)] bg-[var(--bg-elevated)] px-2.5 py-1.5
            text-xs text-[var(--text-primary)] shadow-lg"
          style={{ left: tooltip.x, top: tooltip.y - 6 }}
        >
          {tooltip.text}
        </div>
      )}

      {/* Legend */}
      <div
        aria-hidden="true"
        className="mt-2 flex items-center justify-end gap-1.5 text-[10px] text-[var(--text-tertiary)]"
      >
        <span>Less</span>
        <div className="h-[9px] w-[9px] sm:h-[11px] sm:w-[11px] rounded-sm bg-[var(--heatmap-0)]" />
        <div className="h-[9px] w-[9px] sm:h-[11px] sm:w-[11px] rounded-sm bg-[var(--heatmap-1)]" />
        <div className="h-[9px] w-[9px] sm:h-[11px] sm:w-[11px] rounded-sm bg-[var(--heatmap-2)]" />
        <div className="h-[9px] w-[9px] sm:h-[11px] sm:w-[11px] rounded-sm bg-[var(--heatmap-4)]" />
        <span>More</span>
      </div>
    </div>
  );
}
