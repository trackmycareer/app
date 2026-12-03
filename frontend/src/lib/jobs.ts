import type { Job } from "@/types";

export interface GroupedJobs {
  current: Job[];
  past: Job[];
}

function day(value: string): string {
  return value.slice(0, 10);
}

// Splits roles into current (no end date) and past, each newest first, which is
// the order people scan when picking the role a win belongs to.
export function groupJobs(jobs: Job[]): GroupedJobs {
  const sorted = [...jobs].sort((a, b) => day(b.start_date).localeCompare(day(a.start_date)));
  return {
    current: sorted.filter((j) => !j.end_date),
    past: sorted.filter((j) => !!j.end_date),
  };
}

export function jobLabel(job: Pick<Job, "title" | "company">): string {
  return `${job.title}, ${job.company}`;
}

// Returns the role a date falls within, but only when exactly one role covers it.
// Overlapping roles are ambiguous, so we would rather suggest nothing than guess.
export function findCoveringJob(jobs: Job[], date: string): Job | null {
  if (!date) return null;
  const target = day(date);
  const matches = jobs.filter(
    (j) => day(j.start_date) <= target && (!j.end_date || day(j.end_date) >= target),
  );
  return matches.length === 1 ? matches[0] : null;
}

export const EMPLOYMENT_TYPE_LABELS: Record<string, string> = {
  full_time: "Full-time",
  part_time: "Part-time",
  contract: "Contract",
  freelance: "Freelance",
  internship: "Internship",
  education: "Education",
  volunteer: "Volunteer",
};

export const WORK_MODE_LABELS: Record<string, string> = {
  onsite: "On-site",
  hybrid: "Hybrid",
  remote: "Remote",
};

// Unknown values (for example from an older import) fall back to the raw value
// rather than disappearing.
export function employmentTypeLabel(value: string): string {
  return EMPLOYMENT_TYPE_LABELS[value] ?? value;
}

export function workModeLabel(value: string): string {
  return WORK_MODE_LABELS[value] ?? value;
}
