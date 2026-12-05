import { useState, useEffect, useMemo, useCallback, lazy, Suspense } from "react";
import { useNavigate } from "react-router";
import { Topbar } from "@/components/Topbar";
import { Button } from "@/components/Button";
import { Select } from "@/components/Select";
import { ConfirmModal } from "@/components/ConfirmModal";
import { LiveRegion } from "@/components/LiveRegion";
import { WalletIcon, SpinnerIcon } from "@/components/icons";
import {
  useCompensationQuery,
  useDeleteCompensationMutation,
} from "@/hooks/queries/useCompensationQuery";
import { useJobsQuery } from "@/hooks/queries/useJobsQuery";
import { useWorkingTimeQuery } from "@/hooks/queries/useWorkingTimeQuery";
import { formatMoney, totalMinor, PAY_BASIS_LABELS } from "@/lib/money";
import {
  PAY_BASIS_UNITS,
  annualTotalMinor,
  assumptionsNote,
  buildPaySeries,
  formatRate,
  screenReaderSummary,
  todayT,
} from "@/lib/annualise";
import type { Compensation, PayBasis, WorkingTime } from "@/types";
import { WorkingTimeDialog } from "./WorkingTimeDialog";

// recharts is heavy, so the chart loads as its own chunk only when it is shown.
const CompensationTrendChart = lazy(() =>
  import("./CompensationTrendChart").then((m) => ({ default: m.CompensationTrendChart })),
);

function formatDate(date: string): string {
  return new Date(date).toLocaleDateString("en-GB", {
    day: "numeric",
    month: "short",
    year: "numeric",
  });
}

// On rate rows only base carries the entry's unit; bonus, equity and other are
// always yearly amounts.
function breakdownParts(entry: Compensation): string[] {
  const { amounts, currency, pay_basis } = entry;
  const unit = PAY_BASIS_UNITS[pay_basis];
  const yearly = unit ? " a year" : "";
  const parts: string[] = [
    `Base ${formatRate(amounts.base, currency, pay_basis)}${unit ? ` ${unit}` : ""}`,
  ];
  if (amounts.bonus > 0) parts.push(`Bonus ${formatMoney(amounts.bonus, currency)}${yearly}`);
  if (amounts.equity > 0) parts.push(`Equity ${formatMoney(amounts.equity, currency)}${yearly}`);
  if (amounts.other > 0) parts.push(`Other ${formatMoney(amounts.other, currency)}${yearly}`);
  return parts;
}

function headline(entry: Compensation): string {
  if (PAY_BASIS_UNITS[entry.pay_basis]) {
    return formatRate(entry.amounts.base, entry.currency, entry.pay_basis);
  }
  return formatMoney(totalMinor(entry.amounts), entry.currency);
}

// Shown on monthly, weekly, daily and hourly rows (product decision, 9 Nov 2026).
function aboutYearly(entry: Compensation, wt: WorkingTime | undefined): string | null {
  if (!wt || !PAY_BASIS_UNITS[entry.pay_basis]) return null;
  const annual = annualTotalMinor(entry, wt);
  return annual === null ? null : `About ${formatMoney(annual, entry.currency)} a year`;
}

export default function CompensationList() {
  const navigate = useNavigate();
  const { data: entries, isLoading, isError } = useCompensationQuery();
  const { data: jobs, isPending: jobsPending } = useJobsQuery();
  const { workingTime, loadFailed } = useWorkingTimeQuery();
  const [assumptionsOpen, setAssumptionsOpen] = useState(false);
  const [announcement, setAnnouncement] = useState("");
  const deleteMutation = useDeleteCompensationMutation();
  const [deleteTarget, setDeleteTarget] = useState<Compensation | null>(null);

  const currencies = useMemo(() => {
    const set = new Set<string>();
    entries?.forEach((e) => set.add(e.currency));
    return Array.from(set).sort();
  }, [entries]);

  // Default the chart to the most recent entry's currency. Totals are only
  // meaningful within a single currency, so the chart never mixes them.
  const [selectedCurrency, setSelectedCurrency] = useState("");
  useEffect(() => {
    if (currencies.length > 0 && !currencies.includes(selectedCurrency)) {
      setSelectedCurrency(entries?.[0]?.currency ?? currencies[0]);
    }
  }, [currencies, selectedCurrency, entries]);

  const jobLabel = useMemo(() => {
    const map = new Map<string, string>();
    jobs?.forEach((j) => map.set(j.id, `${j.title} at ${j.company}`));
    return map;
  }, [jobs]);

  const grouped = useMemo(() => {
    const groups: { jobId: string; label: string; items: Compensation[] }[] = [];
    const index = new Map<string, number>();
    entries?.forEach((e) => {
      if (!index.has(e.job_id)) {
        index.set(e.job_id, groups.length);
        groups.push({
          jobId: e.job_id,
          label: jobLabel.get(e.job_id) ?? "Unknown role",
          items: [],
        });
      }
      groups[index.get(e.job_id)!].items.push(e);
    });
    return groups;
  }, [entries, jobLabel]);

  const chartEntries = useMemo(
    () => entries?.filter((e) => e.currency === selectedCurrency) ?? [],
    [entries, selectedCurrency],
  );

  // The chart, its note and the screen reader summary all come from one series so
  // they cannot drift apart. Nothing is drawn until working time and jobs have
  // loaded, so the chart never draws with defaults and then redraws.
  const today = todayT();
  const ready = !!workingTime && !jobsPending;
  const series = useMemo(
    () => (ready ? buildPaySeries(chartEntries, jobs ?? [], workingTime, today) : null),
    [ready, chartEntries, jobs, workingTime, today],
  );
  const bases = useMemo(
    () => new Set<PayBasis>(chartEntries.map((e) => e.pay_basis)),
    [chartEntries],
  );
  const summary = useMemo(
    () =>
      series && workingTime
        ? screenReaderSummary(series, bases, workingTime, selectedCurrency, today)
        : null,
    [series, bases, workingTime, selectedCurrency, today],
  );
  const recurringInCurrency = chartEntries.some((e) => e.pay_basis !== "one_off");

  const handleDelete = useCallback(() => {
    if (!deleteTarget) return;
    deleteMutation.mutate(deleteTarget.id, {
      onSuccess: () => setDeleteTarget(null),
    });
  }, [deleteTarget, deleteMutation]);

  const hasEntries = !isLoading && !isError && entries && entries.length > 0;

  return (
    <>
      <Topbar title="Compensation" />
      <div className="mx-auto max-w-3xl space-y-6 p-4 lg:p-6">
        <div className="flex items-center justify-between gap-3">
          <p className="text-sm text-[var(--text-secondary)]">
            Your private pay history. Encrypted, and never shown on your public profile.
          </p>
          <Button size="sm" onClick={() => navigate("/compensation/new")}>
            Add entry
          </Button>
        </div>

        {isLoading && (
          <div className="flex items-center justify-center py-16" role="status">
            <SpinnerIcon
              width={28}
              height={28}
              className="animate-spin text-[var(--accent-default)]"
              aria-hidden="true"
            />
            <span className="sr-only">Loading compensation...</span>
          </div>
        )}

        {isError && (
          <div
            className="rounded-[var(--radius-lg)] border border-[var(--color-error)]/30
              bg-[var(--color-error)]/5 p-4 text-center text-sm text-[var(--color-error-text)]"
            role="alert"
          >
            Failed to load compensation. Please try again later.
          </div>
        )}

        {!isLoading && !isError && (!entries || entries.length === 0) && (
          <div className="py-16 text-center">
            <WalletIcon
              width={48}
              height={48}
              className="mx-auto mb-4 text-[var(--accent-default)]"
              aria-hidden="true"
            />
            <h2 className="mb-1 text-lg font-semibold text-[var(--text-primary)]">
              No compensation logged yet
            </h2>
            <p className="mb-4 text-sm text-[var(--text-secondary)]">
              Track base, bonus and equity over time so you always know what you have earned.
            </p>
            <Button size="sm" onClick={() => navigate("/compensation/new")}>
              Log your first entry
            </Button>
          </div>
        )}

        {hasEntries && (
          <>
            {/* Trend */}
            <section
              className="rounded-[var(--radius-lg)] border border-[var(--border-subtle)]
                bg-[var(--bg-surface)] p-4"
              aria-labelledby="comp-trend-heading"
            >
              <div className="mb-3 flex items-center justify-between gap-3">
                <h2
                  id="comp-trend-heading"
                  className="text-sm font-semibold text-[var(--text-primary)]"
                >
                  Yearly pay over time
                </h2>
                {currencies.length > 1 && (
                  <div className="w-32">
                    <Select
                      aria-label="Chart currency"
                      value={selectedCurrency}
                      onChange={(e) => setSelectedCurrency(e.target.value)}
                    >
                      {currencies.map((c) => (
                        <option key={c} value={c}>
                          {c}
                        </option>
                      ))}
                    </Select>
                  </div>
                )}
              </div>
              {series && !recurringInCurrency && (
                <p className="mb-3 text-sm text-[var(--text-secondary)]">
                  No recurring pay recorded in {selectedCurrency}. One-off payments are shown as
                  dots along the bottom.
                </p>
              )}
              {summary && (
                <div className="sr-only">
                  {summary.map((line) => (
                    <p key={line}>{line}</p>
                  ))}
                </div>
              )}
              <div aria-hidden="true">
                {series ? (
                  <Suspense fallback={<div className="h-[220px] sm:h-[260px]" />}>
                    <CompensationTrendChart
                      series={series}
                      currency={selectedCurrency}
                      today={today}
                    />
                  </Suspense>
                ) : (
                  <div className="h-[220px] sm:h-[260px]" />
                )}
              </div>
              {workingTime && (
                <div className="mt-3 flex flex-wrap items-baseline gap-x-2 gap-y-1">
                  <p className="text-xs text-[var(--text-secondary)]">
                    {assumptionsNote(bases, workingTime, loadFailed)}
                  </p>
                  <Button variant="ghost" size="sm" onClick={() => setAssumptionsOpen(true)}>
                    Edit assumptions
                  </Button>
                </div>
              )}
            </section>

            {/* Entries grouped by role */}
            <div className="space-y-6">
              {grouped.map((group) => (
                <section key={group.jobId} aria-labelledby={`comp-group-${group.jobId}`}>
                  <h2
                    id={`comp-group-${group.jobId}`}
                    className="mb-2 text-sm font-semibold text-[var(--text-primary)]"
                  >
                    {group.label}
                  </h2>
                  <ul className="space-y-3">
                    {group.items.map((entry) => (
                      <li
                        key={entry.id}
                        className="group rounded-[var(--radius-lg)] border
                          border-[var(--border-subtle)] bg-[var(--bg-surface)] p-4
                          transition-colors hover:border-[var(--border-default)]"
                      >
                        <div className="flex items-start justify-between gap-3">
                          <div className="min-w-0 flex-1">
                            <div className="flex flex-wrap items-baseline gap-x-2 gap-y-1">
                              <span className="text-base font-semibold text-[var(--text-primary)]">
                                {headline(entry)}
                              </span>
                              <span className="text-xs text-[var(--text-tertiary)]">
                                {PAY_BASIS_UNITS[entry.pay_basis] ??
                                  PAY_BASIS_LABELS[entry.pay_basis] ??
                                  entry.pay_basis}
                              </span>
                              <time
                                dateTime={entry.effective_date}
                                className="text-xs text-[var(--text-tertiary)]"
                              >
                                {formatDate(entry.effective_date)}
                              </time>
                            </div>
                            {aboutYearly(entry, workingTime) && (
                              <p className="mt-0.5 text-sm text-[var(--text-secondary)] tabular-nums">
                                {aboutYearly(entry, workingTime)}
                              </p>
                            )}
                            <p className="mt-1.5 text-sm text-[var(--text-secondary)]">
                              {breakdownParts(entry).join(" · ")}
                            </p>
                            {entry.amounts.note && (
                              <p className="mt-1 text-sm text-[var(--text-tertiary)]">
                                {entry.amounts.note}
                              </p>
                            )}
                          </div>
                          <div
                            className="flex shrink-0 gap-1 opacity-0 transition-opacity
                              group-hover:opacity-100 group-focus-within:opacity-100 touch:opacity-100"
                          >
                            <Button
                              variant="ghost"
                              size="sm"
                              onClick={() => navigate(`/compensation/${entry.id}/edit`)}
                              aria-label={`Edit compensation from ${formatDate(entry.effective_date)}`}
                            >
                              Edit
                            </Button>
                            <Button
                              variant="ghost"
                              size="sm"
                              onClick={() => setDeleteTarget(entry)}
                              aria-label={`Delete compensation from ${formatDate(entry.effective_date)}`}
                            >
                              Delete
                            </Button>
                          </div>
                        </div>
                      </li>
                    ))}
                  </ul>
                </section>
              ))}
            </div>
          </>
        )}
      </div>

      {assumptionsOpen && workingTime && (
        <WorkingTimeDialog
          open
          onClose={() => setAssumptionsOpen(false)}
          saved={workingTime}
          onSaved={() =>
            // Toggle a trailing space so a second save is announced again.
            setAnnouncement((m) =>
              m === "Working time assumptions saved."
                ? "Working time assumptions saved.\u00a0"
                : "Working time assumptions saved.",
            )
          }
        />
      )}
      <LiveRegion message={announcement} />

      <ConfirmModal
        open={!!deleteTarget}
        onClose={() => setDeleteTarget(null)}
        onConfirm={handleDelete}
        title="Delete compensation entry"
        message={
          deleteTarget
            ? `Delete the compensation entry from ${formatDate(deleteTarget.effective_date)}? This cannot be undone.`
            : ""
        }
        confirmLabel="Delete"
        loading={deleteMutation.isPending}
      />
    </>
  );
}
