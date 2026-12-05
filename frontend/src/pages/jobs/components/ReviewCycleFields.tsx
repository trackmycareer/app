import { useEffect, useRef } from "react";
import { Link, useLocation } from "react-router";
import { TextInput } from "@/components/TextInput";
import { addDays, formatLongDate, fromISO, toISO, todayISO } from "@/lib/dates";
import { MONTHS, joinMonths } from "@/lib/reminders";

export interface ReviewDraft {
  reminders: boolean;
  months: number[];
  /** "" when not set. */
  nextDate: string;
}

interface ReviewCycleFieldsProps {
  value: ReviewDraft;
  onChange: (next: ReviewDraft) => void;
  /** Reminders only run for current roles; ended roles get a note instead. */
  current: boolean;
  leadWeeks: number;
  monthsError: string;
  nextDateError: string;
  /** Set once the form has its initial values, so the hash focus lands on real data. */
  ready: boolean;
}

export const REVIEW_SECTION_ID = "performance-reviews";
export const FIRST_MONTH_ID = "review-month-1";

/** Same rule as review.NextOccurrence on the server, for the live summary only. */
function nextOccurrence(
  months: number[],
  nextDate: string,
  today: string,
): { date: string; exact: boolean } | null {
  if (nextDate && nextDate >= today) return { date: nextDate, exact: true };
  if (months.length === 0) return null;
  const start = fromISO(today);
  for (let i = 0; i < 25; i++) {
    const candidate = new Date(start.getFullYear(), start.getMonth() + i, 1);
    if (months.includes(candidate.getMonth() + 1) && toISO(candidate) >= today) {
      return { date: toISO(candidate), exact: false };
    }
  }
  return null;
}

function monthYear(iso: string): string {
  const d = fromISO(iso);
  return `${MONTHS[d.getMonth()]} ${d.getFullYear()}`;
}

function dayMonth(iso: string): string {
  const d = fromISO(iso);
  return `${d.getDate()} ${MONTHS[d.getMonth()]}`;
}

export function ReviewCycleFields({
  value,
  onChange,
  current,
  leadWeeks,
  monthsError,
  nextDateError,
  ready,
}: ReviewCycleFieldsProps) {
  const location = useLocation();
  const remindRef = useRef<HTMLInputElement>(null);
  const sectionRef = useRef<HTMLElement>(null);
  const focused = useRef(false);

  // The packets discovery card and the settings page link to
  // /jobs/:id/edit#performance-reviews; land on the reminder checkbox.
  useEffect(() => {
    if (!ready || focused.current || location.hash !== `#${REVIEW_SECTION_ID}`) return;
    focused.current = true;
    sectionRef.current?.scrollIntoView({ block: "start" });
    remindRef.current?.focus({ preventScroll: true });
  }, [ready, location.hash]);

  const today = todayISO();
  const pastDate = !!value.nextDate && value.nextDate < today;
  const showPastWarning = pastDate && !nextDateError;
  const occurrence = nextOccurrence(value.months, value.nextDate, today);
  const remindOn = occurrence ? toISO(addDays(fromISO(occurrence.date), -7 * leadWeeks)) : null;

  const toggleMonth = (month: number, checked: boolean) => {
    const months = checked
      ? [...value.months, month].sort((a, b) => a - b)
      : value.months.filter((m) => m !== month);
    onChange({ ...value, months });
  };

  const leadLink = (
    <Link
      to="/profile#reminders"
      className="font-medium text-[var(--accent-text)] underline hover:text-[var(--text-primary)]"
    >
      Change how far ahead
    </Link>
  );

  let summary = null;
  if (value.reminders && occurrence && remindOn) {
    const lead = `${leadWeeks} weeks`;
    const remindLine =
      remindOn <= today
        ? `It is less than ${lead} away, so the reminder is due now.`
        : occurrence.exact
          ? `We remind you on ${formatLongDate(remindOn)}, ${lead} before ${formatLongDate(occurrence.date)}.`
          : `We remind you ${lead} before ${dayMonth(occurrence.date)}, on ${formatLongDate(remindOn)}.`;
    summary = (
      <p className="text-sm text-[var(--text-secondary)]">
        Next review:{" "}
        <strong className="font-semibold text-[var(--text-primary)]">
          {occurrence.exact ? formatLongDate(occurrence.date) : monthYear(occurrence.date)}
        </strong>
        . {remindLine}
        {occurrence.exact && value.months.length > 0
          ? ` After that we go back to ${joinMonths(value.months)}.`
          : ""}{" "}
        {leadLink}
      </p>
    );
  }

  return (
    <section
      ref={sectionRef}
      id={REVIEW_SECTION_ID}
      aria-labelledby="performance-reviews-heading"
      className="scroll-mt-20 space-y-4 border-t border-[var(--border-subtle)] pt-5"
    >
      <div>
        <h2
          id="performance-reviews-heading"
          className="text-base font-semibold text-[var(--text-primary)]"
        >
          Performance reviews
        </h2>
        <p className="mt-1 text-sm text-[var(--text-secondary)]">
          We remind you before each review and set up your packet to cover everything since the last
          one.
        </p>
      </div>

      {!current ? (
        <p className="rounded-[var(--radius-lg)] bg-[var(--bg-elevated)] p-3 text-sm text-[var(--text-secondary)]">
          This role has ended, so review reminders have stopped. Your months are kept if you remove
          the end date.
        </p>
      ) : (
        <>
          <label className="flex min-h-11 items-center gap-2 text-sm text-[var(--text-primary)]">
            <input
              ref={remindRef}
              type="checkbox"
              checked={value.reminders}
              onChange={(e) => onChange({ ...value, reminders: e.target.checked })}
              className="h-4 w-4 accent-[var(--accent-muted)]"
            />
            Remind me before reviews in this role
          </label>

          {value.reminders && (
            <>
              <fieldset
                aria-describedby={`review-months-hint${monthsError ? " review-months-error" : ""}`}
                aria-invalid={monthsError ? true : undefined}
                className={[
                  "rounded-[var(--radius-lg)] border p-3",
                  monthsError ? "border-[var(--color-error)]" : "border-transparent",
                ].join(" ")}
              >
                <legend className="px-1 text-sm font-medium text-[var(--text-secondary)]">
                  Which months do your reviews happen in?
                </legend>
                <p id="review-months-hint" className="mb-3 text-xs text-[var(--text-secondary)]">
                  Pick every month you have one. Most people know the month, not the date.
                </p>
                <div className="grid grid-cols-3 gap-2 sm:grid-cols-6">
                  {MONTHS.map((name, i) => {
                    const month = i + 1;
                    const checked = value.months.includes(month);
                    return (
                      <label
                        key={name}
                        className={[
                          "flex min-h-11 cursor-pointer items-center gap-1.5 rounded-[var(--radius-md)] border px-2.5 text-sm",
                          "has-[:focus-visible]:ring-2 has-[:focus-visible]:ring-[var(--accent-default)]",
                          checked
                            ? "border-[var(--accent-default)] bg-[var(--accent-subtle)] font-semibold"
                            : "border-[var(--border-default)] bg-[var(--bg-base)] font-medium",
                        ].join(" ")}
                      >
                        <input
                          id={month === 1 ? FIRST_MONTH_ID : undefined}
                          type="checkbox"
                          checked={checked}
                          onChange={(e) => toggleMonth(month, e.target.checked)}
                          className="h-4 w-4 accent-[var(--accent-muted)] focus:outline-none"
                        />
                        <span aria-hidden="true">{name.slice(0, 3)}</span>
                        <span className="sr-only">{name}</span>
                      </label>
                    );
                  })}
                </div>
                {monthsError && (
                  <p
                    id="review-months-error"
                    className="mt-2 text-sm font-medium text-[var(--color-error-text)]"
                  >
                    {monthsError}
                  </p>
                )}
              </fieldset>

              <div className="sm:max-w-xs">
                <TextInput
                  id="review-next-date"
                  label="Next review date (optional)"
                  type="date"
                  value={value.nextDate}
                  onChange={(e) => onChange({ ...value, nextDate: e.target.value })}
                  hint="Only if you know it. It replaces the month for the next review, then we go back to your months."
                  error={nextDateError}
                  aria-describedby={showPastWarning ? "review-next-date-warning" : undefined}
                />
              </div>
              {showPastWarning && (
                <p
                  id="review-next-date-warning"
                  className="text-sm text-[var(--color-warning-text)]"
                >
                  That date has passed, so we will use your months instead. Clear it or pick a new
                  date.
                </p>
              )}

              {summary}
            </>
          )}
        </>
      )}
    </section>
  );
}
