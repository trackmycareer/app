import { addMonths, fromISO, isValidISODate, toISO } from "@/lib/dates";
import type { Job, PeriodPreset } from "@/types";

export interface DateRange {
  from: string;
  to: string;
}

export const MAX_CUSTOM_MONTHS = 24;

export interface PeriodInput {
  preset: PeriodPreset;
  jobId: string;
  customFrom: string;
  customTo: string;
}

export interface CustomErrors {
  from?: string;
  to?: string;
}

/** Open-ended jobs that have already started. A future start would give an inverted range. */
export function currentJobs(jobs: Job[], today: string): Job[] {
  return jobs.filter((j) => !j.end_date && j.start_date <= today);
}

/** From the later of the job start and 12 months ago, to today. */
export function currentJobRange(job: Job, today: string): DateRange & { capped: boolean } {
  const yearAgo = addMonths(today, -12);
  const capped = job.start_date < yearAgo;
  return { from: capped ? yearAgo : job.start_date, to: today, capped };
}

/** The previous full calendar quarter. */
export function lastQuarterRange(today: string): DateRange {
  const d = fromISO(today);
  const quarterStartMonth = Math.floor(d.getMonth() / 3) * 3;
  const start = new Date(d.getFullYear(), quarterStartMonth - 3, 1);
  const end = new Date(d.getFullYear(), quarterStartMonth, 0);
  return { from: toISO(start), to: toISO(end) };
}

export function lastSixMonthsRange(today: string): DateRange {
  return { from: addMonths(today, -6), to: today };
}

export function validateCustom(from: string, to: string): CustomErrors {
  const errors: CustomErrors = {};
  if (!from || !isValidISODate(from)) errors.from = "Choose a start date.";
  if (!to || !isValidISODate(to)) errors.to = "Choose an end date.";
  if (errors.from || errors.to) return errors;
  if (to < from) errors.to = "The end date must be on or after the start date.";
  else if (to > addMonths(from, MAX_CUSTOM_MONTHS))
    errors.to = `Custom periods can be up to ${MAX_CUSTOM_MONTHS} months long.`;
  return errors;
}

export function pickCurrentJob(jobs: Job[], jobId: string, today: string): Job | undefined {
  const current = currentJobs(jobs, today);
  return current.find((j) => j.id === jobId) ?? current[0];
}

export function resolveRange(
  input: PeriodInput,
  jobs: Job[],
  today: string,
): { range: DateRange | null; errors: CustomErrors } {
  switch (input.preset) {
    case "current_job": {
      const job = pickCurrentJob(jobs, input.jobId, today);
      return { range: job ? currentJobRange(job, today) : null, errors: {} };
    }
    case "last_quarter":
      return { range: lastQuarterRange(today), errors: {} };
    case "last_6_months":
      return { range: lastSixMonthsRange(today), errors: {} };
    case "custom": {
      const errors = validateCustom(input.customFrom, input.customTo);
      const ok = !errors.from && !errors.to;
      return { range: ok ? { from: input.customFrom, to: input.customTo } : null, errors };
    }
  }
}

/** Jobs whose dates overlap the range. */
export function overlappingJobs(jobs: Job[], range: DateRange): Job[] {
  return jobs.filter((j) => j.start_date <= range.to && (!j.end_date || j.end_date >= range.from));
}

export function joinNames(names: string[]): string {
  if (names.length <= 1) return names.join("");
  return `${names.slice(0, -1).join(", ")} and ${names[names.length - 1]}`;
}

export function multiJobMessage(jobs: Job[]): string {
  const companies = Array.from(new Set(jobs.map((j) => j.company)));
  const two = companies.length === 2;
  const count = two ? "two" : String(companies.length);
  // Only shown while every win in the period is included, so wins linked to any
  // of these roles, or to none, are in the list.
  return (
    `This period covers ${count} roles: ${joinNames(companies)}. Wins from ${two ? "both" : "all of them"} are included, so check the list below before you share. ` +
    "To show one role only, choose it under Wins to include."
  );
}

/** First day of the month containing the date. */
export function startOfMonth(value: string): string {
  return `${value.slice(0, 7)}-01`;
}
