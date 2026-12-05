import { useState } from "react";
import { Link } from "react-router";
import { Button } from "@/components/Button";
import { WeekRow } from "@/components/WeekRow";
import {
  useDismissWeeklyPromptCardMutation,
  useWeeklyPromptSummaryQuery,
} from "@/hooks/queries/useWeeklyPromptQuery";
import { formatDayMonth } from "@/lib/dates";
import { weekdayLabel } from "@/lib/reminders";
import { quickAddPath } from "@/lib/weeklyPromptQuestions";

interface WeeklyPromptDashboardCardProps {
  weekday: number;
  /** Called after "Not this week" so the page can move focus and announce. */
  onDismissed: (announcement: string) => void;
}

// Shown from the chosen day until a win is logged that ISO week. The server
// decides visibility (card.show); this component only draws it.
export function WeeklyPromptDashboardCard({
  weekday,
  onDismissed,
}: WeeklyPromptDashboardCardProps) {
  const { data } = useWeeklyPromptSummaryQuery();
  const dismiss = useDismissWeeklyPromptCardMutation();
  const [error, setError] = useState(false);

  if (!data || !data.card.show) return null;

  const firstWeek = data.weeks[0]?.week_start;
  const day = weekdayLabel(weekday);

  const onNotThisWeek = () => {
    setError(false);
    dismiss.mutate(undefined, {
      onSuccess: () => onDismissed(`Hidden until next ${day}`),
      onError: () => setError(true),
    });
  };

  return (
    <section
      aria-labelledby="weekly-card-heading"
      className="animate-fade-in-up rounded-[var(--radius-xl)] border border-[var(--border-default)]
        bg-[var(--bg-surface)] p-5"
    >
      <h2
        id="weekly-card-heading"
        className="text-lg font-bold tracking-[-0.3px] text-[var(--text-primary)]"
      >
        Anything worth writing down from this week?
      </h2>
      <p className="mt-1 text-sm text-[var(--text-secondary)]">
        A sentence is enough. Pick a question to start.
      </p>

      <ul className="mt-4 flex flex-wrap gap-2">
        {data.card.questions.map((q) => (
          <li key={q.category}>
            <Link
              to={quickAddPath(q.category)}
              className="inline-flex min-h-11 items-center rounded-[var(--radius-md)] border
                border-[var(--border-default)] bg-[var(--bg-base)] px-3.5 text-sm font-medium
                text-[var(--text-primary)] hover:bg-[var(--bg-hover)] focus-visible:outline-none
                focus-visible:ring-2 focus-visible:ring-[var(--accent-default)]"
            >
              {q.text}
            </Link>
          </li>
        ))}
      </ul>

      {data.has_any_wins && (
        <div className="mt-5 flex flex-col gap-2 sm:flex-row sm:items-center sm:gap-4">
          <p className="text-sm font-medium text-[var(--text-primary)]">
            Wins logged in {data.weeks_logged} of the last {data.weeks.length} weeks
          </p>
          <WeekRow weeks={data.weeks} />
        </div>
      )}

      <div className="mt-4 flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
        <p className="text-xs text-[var(--text-secondary)]">
          {data.has_any_wins && firstWeek
            ? `${formatDayMonth(firstWeek)} to this week. A missed week is a gap, not a reset.`
            : "A missed week is a gap, not a reset."}
        </p>
        <Button
          variant="ghost"
          size="sm"
          onClick={onNotThisWeek}
          loading={dismiss.isPending}
          className="min-h-11"
        >
          Not this week
        </Button>
      </div>

      {error && (
        <p role="alert" className="mt-3 text-sm text-[var(--color-error-text)]">
          Could not hide the card. Try again.
        </p>
      )}
    </section>
  );
}
