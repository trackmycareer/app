import type { Compensation, Job, PayBasis, WorkingTime } from "@/types";
import { formatMoney, minorToMajor, totalMinor } from "@/lib/money";

// Single source of truth for turning compensation entries into yearly figures.
// The chart, the list's "About £X a year" line and the screen reader summary all
// read from here so they can never disagree. Nothing is rounded in this module
// except at the formatting helpers.

export const DEFAULT_ASSUMPTIONS: WorkingTime = {
  days_per_year: 260,
  hours_per_year: 1950,
  weeks_per_year: 52,
};

const RATE_BASES: readonly PayBasis[] = ["daily", "hourly", "weekly"];

// Units used after a base amount, e.g. "£550 a day". Annual and one-off have none.
export const PAY_BASIS_UNITS: Partial<Record<PayBasis, string>> = {
  monthly: "a month",
  weekly: "a week",
  daily: "a day",
  hourly: "an hour",
};

export const AMOUNTS_HINTS: Partial<Record<PayBasis, string>> = {
  monthly: "Enter base as a monthly amount. Bonus, equity and other are yearly amounts.",
  weekly: "Enter base as a weekly rate. Bonus, equity and other are yearly amounts.",
  daily: "Enter base as a day rate. Bonus, equity and other are yearly amounts.",
  hourly: "Enter base as an hourly rate. Bonus, equity and other are yearly amounts.",
};

// ---------------------------------------------------------------------------
// Dates. Everything is handled as UTC midnight so a "YYYY-MM-DD" string maps
// to the same calendar day for every user, whatever their time zone.

const DAY_MS = 86_400_000;

function dateToT(date: string): number {
  const [y, m, d] = date.slice(0, 10).split("-").map(Number);
  return Date.UTC(y, m - 1, d);
}

// The user's local calendar date, expressed as UTC midnight.
export function todayT(now: Date = new Date()): number {
  return Date.UTC(now.getFullYear(), now.getMonth(), now.getDate());
}

function formatMonthYear(t: number, month: "long" | "short" = "long"): string {
  return new Date(t).toLocaleDateString("en-GB", { month, year: "numeric", timeZone: "UTC" });
}

export function formatDayMonthYear(t: number, month: "long" | "short" = "long"): string {
  return new Date(t).toLocaleDateString("en-GB", {
    day: "numeric",
    month,
    year: "numeric",
    timeZone: "UTC",
  });
}

function formatNumber(n: number): string {
  return n.toLocaleString("en-GB", { maximumFractionDigits: 1 });
}

// Joins with commas and a final "and": "a", "a and b", "a, b and c".
function joinWithAnd(parts: string[]): string {
  if (parts.length <= 1) return parts.join("");
  return `${parts.slice(0, -1).join(", ")} and ${parts[parts.length - 1]}`;
}

// ---------------------------------------------------------------------------
// Annualisation

export function annualFactor(basis: PayBasis, wt: WorkingTime): number | null {
  switch (basis) {
    case "annual":
      return 1;
    case "monthly":
      return 12;
    case "weekly":
      return wt.weeks_per_year;
    case "daily":
      return wt.days_per_year;
    case "hourly":
      return wt.hours_per_year;
    default:
      return null;
  }
}

export function annualBaseMinor(entry: Compensation, wt: WorkingTime): number | null {
  const factor = annualFactor(entry.pay_basis, wt);
  return factor === null ? null : entry.amounts.base * factor;
}

// Bonus, equity and other are always yearly amounts and are never multiplied.
export function annualTotalMinor(entry: Compensation, wt: WorkingTime): number | null {
  const base = annualBaseMinor(entry, wt);
  if (base === null) return null;
  return base + entry.amounts.bonus + entry.amounts.equity + entry.amounts.other;
}

// Like formatMoney, but keeps pence for hourly rates that have them ("£45.50").
export function formatRate(minor: number, currency: string, basis: PayBasis): string {
  if (basis !== "hourly" || minor % 100 === 0) return formatMoney(minor, currency);
  const major = minorToMajor(minor);
  try {
    return new Intl.NumberFormat("en-GB", {
      style: "currency",
      currency,
      minimumFractionDigits: 2,
      maximumFractionDigits: 2,
    }).format(major);
  } catch {
    return `${major.toLocaleString("en-GB", { minimumFractionDigits: 2 })} ${currency}`;
  }
}

// ---------------------------------------------------------------------------
// Pay series: one stepped line of yearly pay for the whole career.

export interface OneOff {
  id: string;
  t: number;
  totalMinor: number;
  label: string;
}

// A stretch of time where one recurring entry sets the yearly pay.
export interface PayRun {
  start: number;
  end: number;
  annualMinor: number;
}

// One row of chart data. annualMinor is null where there is no recurring pay,
// which breaks the line. isChange marks the dates where pay was set.
export interface PayPoint {
  t: number;
  annualMinor: number | null;
  isChange: boolean;
  oneOffs: OneOff[];
}

export interface PaySeries {
  runs: PayRun[];
  gaps: { from: number; to: number }[];
  points: PayPoint[];
  oneOffs: OneOff[];
}

// The latest recurring entry by effective date sets the pay, whichever job it
// belongs to. When that entry's job ends more than a day before the next entry,
// the line stops at the end date and leaves a gap. The last entry holds until
// its job's end date, or until today when the job has no end date. Expects
// entries in a single currency.
export function buildPaySeries(
  entries: Compensation[],
  jobs: Job[],
  wt: WorkingTime,
  today: number,
): PaySeries {
  const jobById = new Map(jobs.map((j) => [j.id, j]));
  const labelFor = (jobId: string) => {
    const job = jobById.get(jobId);
    return job ? `${job.title} at ${job.company}` : "Unknown role";
  };

  // Two entries on the same date: the most recently updated one wins.
  const byDate = new Map<number, Compensation>();
  const oneOffs: OneOff[] = [];
  for (const e of entries) {
    const t = dateToT(e.effective_date);
    if (e.pay_basis === "one_off") {
      const total = totalMinor(e.amounts);
      if (total > 0) oneOffs.push({ id: e.id, t, totalMinor: total, label: labelFor(e.job_id) });
      continue;
    }
    const current = byDate.get(t);
    if (!current || e.updated_at > current.updated_at) byDate.set(t, e);
  }
  oneOffs.sort((a, b) => a.t - b.t);
  const dated = Array.from(byDate.entries()).sort((a, b) => a[0] - b[0]);

  const runs: PayRun[] = [];
  const gaps: { from: number; to: number }[] = [];
  dated.forEach(([start, entry], i) => {
    const endDate = jobById.get(entry.job_id)?.end_date;
    const jobEnd = endDate ? Math.max(dateToT(endDate), start) : null;
    const next = dated[i + 1]?.[0];
    let end: number;
    if (next === undefined) {
      end = jobEnd ?? Math.max(today, start);
    } else if (jobEnd !== null && jobEnd + DAY_MS < next) {
      end = jobEnd;
      gaps.push({ from: jobEnd, to: next });
    } else {
      end = next;
    }
    runs.push({ start, end, annualMinor: annualTotalMinor(entry, wt) ?? 0 });
  });

  // Rows at every change, at each run's end, the day after each gap opens (a
  // null row so the line breaks) and on every one-off date.
  const times = new Set<number>();
  for (const r of runs) times.add(r.start).add(r.end);
  for (const g of gaps) times.add(g.from + DAY_MS);
  for (const o of oneOffs) times.add(o.t);
  const starts = new Set(runs.map((r) => r.start));

  const points = Array.from(times)
    .sort((a, b) => a - b)
    .map((t) => ({
      t,
      annualMinor: annualAt(runs, t),
      isChange: starts.has(t),
      oneOffs: oneOffs.filter((o) => o.t === t),
    }));

  return { runs, gaps, points, oneOffs };
}

// Yearly pay in effect on date t, or null when no recurring pay covers it.
function annualAt(runs: PayRun[], t: number): number | null {
  let found: PayRun | null = null;
  for (const r of runs) {
    if (r.start <= t) found = r;
    else break;
  }
  return found && t <= found.end ? found.annualMinor : null;
}

// ---------------------------------------------------------------------------
// Axes

const SIX_MONTHS_MS = 182.5 * DAY_MS;
const YEAR_MS = 365.25 * DAY_MS;

export function timeDomain(series: PaySeries, today: number): [number, number] | null {
  const times = series.points.map((p) => p.t);
  if (times.length === 0) return null;

  const start = Math.min(...times);
  const end = Math.max(today, ...times);
  const span = end - start;
  if (span < SIX_MONTHS_MS) {
    const centre = start + span / 2;
    return [centre - SIX_MONTHS_MS / 2, centre + SIX_MONTHS_MS / 2];
  }
  const pad = span * 0.02;
  return [start - pad, end + pad];
}

type TickFormat = "year" | "month";

export function timeTicks(
  domain: [number, number],
  maxTicks: number,
): { ticks: number[]; format: TickFormat } {
  const [start, end] = domain;
  const span = end - start;
  let monthsStep: number;
  let format: TickFormat;
  if (span > 3 * YEAR_MS) {
    monthsStep = 12;
    format = "year";
  } else if (span >= YEAR_MS) {
    monthsStep = 6;
    format = "month";
  } else {
    monthsStep = 3;
    format = "month";
  }

  const first = new Date(start);
  let year = first.getUTCFullYear();
  let month = Math.floor(first.getUTCMonth() / monthsStep) * monthsStep;
  let ticks: number[] = [];
  for (;;) {
    const t = Date.UTC(year, month, 1);
    if (t > end) break;
    if (t >= start) ticks.push(t);
    month += monthsStep;
    if (month >= 12) {
      year += Math.floor(month / 12);
      month %= 12;
    }
  }

  while (ticks.length > maxTicks) ticks = ticks.filter((_, i) => i % 2 === 0);
  return { ticks, format };
}

export function formatTick(t: number, format: TickFormat): string {
  return format === "year" ? String(new Date(t).getUTCFullYear()) : formatMonthYear(t, "short");
}

// Picks Y ticks from zero with 3 to 6 "nice" intervals, choosing the lowest top
// that still covers max. Allowing only three fixed intervals could nearly double
// the axis (a £156k peak drew a £300k axis); this keeps headroom small.
export function niceYTicks(max: number): number[] {
  if (!(max > 0)) return [0, 1, 2, 3];
  const magnitude = 10 ** Math.floor(Math.log10(max / 6));
  let best: { step: number; n: number } | null = null;
  for (const scale of [magnitude, magnitude * 10]) {
    for (const m of [1, 1.5, 2, 2.5, 3, 4, 5, 6, 8]) {
      const step = m * scale;
      const n = Math.max(3, Math.ceil(max / step));
      if (n > 6) continue;
      if (!best || step * n < best.step * best.n) best = { step, n };
    }
  }
  const { step, n } = best ?? { step: max / 3, n: 3 };
  return Array.from({ length: n + 1 }, (_, i) => step * i);
}

// ---------------------------------------------------------------------------
// Text built from the series

function presentRateBases(bases: Set<PayBasis>): PayBasis[] {
  return RATE_BASES.filter((b) => bases.has(b));
}

const RATE_NAMES: Record<string, string> = { daily: "day", hourly: "hour", weekly: "week" };

function rateValue(basis: PayBasis, wt: WorkingTime): string {
  switch (basis) {
    case "daily":
      return `${formatNumber(wt.days_per_year)} working days`;
    case "hourly":
      return `${formatNumber(wt.hours_per_year)} hours`;
    default:
      return `${formatNumber(wt.weeks_per_year)} weeks`;
  }
}

function rateParts(
  bases: Set<PayBasis>,
  wt: WorkingTime,
): { names: string; values: string } | null {
  const present = presentRateBases(bases);
  if (present.length === 0) return null;
  const names = joinWithAnd(present.map((b) => RATE_NAMES[b]));
  return {
    names: names.charAt(0).toUpperCase() + names.slice(1),
    values: joinWithAnd(present.map((b) => rateValue(b, wt))),
  };
}

// The note under the chart, listing only the bases present in the currency.
export function assumptionsNote(
  bases: Set<PayBasis>,
  wt: WorkingTime,
  loadFailed: boolean,
): string {
  const sentences: string[] = [];
  const rates = rateParts(bases, wt);
  if (rates) {
    sentences.push(
      `${rates.names} rates are shown as yearly equivalents using ${rates.values} a year.`,
    );
  }
  if (bases.has("monthly")) sentences.push("Monthly pay is multiplied by 12.");
  if (bases.has("one_off")) {
    sentences.push("One-off payments are shown as dots and are not included in the line.");
  }
  if (!rates) {
    sentences.push(
      `Any day, hour or week rates you add will use ${formatNumber(wt.days_per_year)} working days, ${formatNumber(wt.hours_per_year)} hours and ${formatNumber(wt.weeks_per_year)} weeks a year.`,
    );
  }
  if (loadFailed) {
    sentences.push("Your saved assumptions could not be loaded, so the defaults are shown.");
  }
  return sentences.join(" ");
}

export function screenReaderSummary(
  series: PaySeries,
  bases: Set<PayBasis>,
  wt: WorkingTime,
  currency: string,
  today: number,
): string[] {
  const money = (minor: number) => formatMoney(minor, currency);
  const lines: string[] = [];

  const { runs, gaps, oneOffs } = series;
  if (runs.length === 0) {
    lines.push(`No recurring pay recorded in ${currency}.`);
  } else {
    const rates = rateParts(bases, wt);
    lines.push(
      rates
        ? `Yearly pay in ${currency}. ${rates.names} rates use ${rates.values} a year.`
        : `Yearly pay in ${currency}.`,
    );
    const current = annualAt(runs, today);
    lines.push(
      current === null ? "No recurring pay today." : `Current yearly pay is ${money(current)}.`,
    );
    const first = runs[0];
    lines.push(`It started at ${money(first.annualMinor)} in ${formatMonthYear(first.start)}.`);
    const highest = runs.reduce((a, b) => (b.annualMinor > a.annualMinor ? b : a));
    lines.push(
      `The highest was ${money(highest.annualMinor)}, from ${formatMonthYear(highest.start)}.`,
    );
    if (gaps.length > 0) {
      const spans = gaps.map((g) => `${formatMonthYear(g.from)} to ${formatMonthYear(g.to)}`);
      lines.push(`No recurring pay from ${joinWithAnd(spans)}.`);
    }
  }

  if (oneOffs.length > 0) {
    const total = oneOffs.reduce((sum, o) => sum + o.totalMinor, 0);
    const noun = oneOffs.length === 1 ? "one-off payment" : "one-off payments";
    lines.push(`${oneOffs.length} ${noun} totalling ${money(total)}.`);
  }
  return lines;
}
