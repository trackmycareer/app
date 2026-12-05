import type { PromptSlot, PromptWeekday } from "@/types";

export const WEEKDAYS: { value: PromptWeekday; label: string; plural: string }[] = [
  { value: 1, label: "Monday", plural: "Mondays" },
  { value: 2, label: "Tuesday", plural: "Tuesdays" },
  { value: 3, label: "Wednesday", plural: "Wednesdays" },
  { value: 4, label: "Thursday", plural: "Thursdays" },
  { value: 5, label: "Friday", plural: "Fridays" },
];

export const SLOTS: { value: PromptSlot; label: string; time: string }[] = [
  { value: "morning", label: "Morning", time: "09:00" },
  { value: "afternoon", label: "Afternoon", time: "15:00" },
  { value: "evening", label: "Evening", time: "19:00" },
];

export const MONTHS = [
  "January",
  "February",
  "March",
  "April",
  "May",
  "June",
  "July",
  "August",
  "September",
  "October",
  "November",
  "December",
];

export function weekdayLabel(weekday: number): string {
  return WEEKDAYS.find((d) => d.value === weekday)?.label ?? "Friday";
}

export function slotLabel(slot: PromptSlot): string {
  return SLOTS.find((s) => s.value === slot)?.label ?? "Afternoon";
}

export function slotTime(slot: PromptSlot): string {
  return SLOTS.find((s) => s.value === slot)?.time ?? "15:00";
}

/** "January and July", "January, April and July". */
export function joinMonths(months: number[]): string {
  const names = [...months].sort((a, b) => a - b).map((m) => MONTHS[m - 1]);
  if (names.length <= 1) return names.join("");
  return `${names.slice(0, -1).join(", ")} and ${names[names.length - 1]}`;
}

/** The browser's IANA zone, or null when the runtime cannot say. */
export function detectTimezone(): string | null {
  try {
    const zone = Intl.DateTimeFormat().resolvedOptions().timeZone;
    return zone && zone !== "Local" ? zone : null;
  } catch {
    return null;
  }
}

// Calendar date of an instant in a zone as "YYYY-MM-DD", so two instants can be
// compared by local day whatever the reader's own zone is.
function localDateKey(date: Date, timeZone: string | undefined): string {
  return new Intl.DateTimeFormat("en-CA", {
    timeZone: safeZone(timeZone),
    year: "numeric",
    month: "2-digit",
    day: "2-digit",
  }).format(date);
}

function dayDiff(fromKey: string, toKey: string): number {
  const a = Date.parse(`${fromKey}T00:00:00Z`);
  const b = Date.parse(`${toKey}T00:00:00Z`);
  return Math.round((b - a) / 86_400_000);
}

/** "today", "tomorrow", "in 7 days" for an instant, counted in local days. */
export function relativeDays(iso: string, timeZone?: string | null, now = new Date()): string {
  const zone = timeZone ?? undefined;
  const days = dayDiff(localDateKey(now, zone), localDateKey(new Date(iso), zone));
  if (days <= 0) return "today";
  if (days === 1) return "tomorrow";
  return `in ${days} days`;
}

function safeZone(timeZone: string | null | undefined): string | undefined {
  if (!timeZone) return undefined;
  try {
    new Intl.DateTimeFormat("en-GB", { timeZone });
    return timeZone;
  } catch {
    return undefined;
  }
}

/** "Friday 11 December 2026, 15:00" in the given zone. */
export function formatPromptDateTime(iso: string, timeZone?: string | null): string {
  const zone = safeZone(timeZone);
  const date = new Date(iso);
  const day = new Intl.DateTimeFormat("en-GB", {
    timeZone: zone,
    weekday: "long",
    day: "numeric",
    month: "long",
    year: "numeric",
  }).format(date);
  const time = new Intl.DateTimeFormat("en-GB", {
    timeZone: zone,
    hour: "2-digit",
    minute: "2-digit",
    hourCycle: "h23",
  }).format(date);
  return `${day.replace(/,/g, "")}, ${time}`;
}

/** "Friday 11 December 2026" in the given zone. */
export function formatPromptDate(iso: string, timeZone?: string | null): string {
  return new Intl.DateTimeFormat("en-GB", {
    timeZone: safeZone(timeZone),
    weekday: "long",
    day: "numeric",
    month: "long",
    year: "numeric",
  })
    .format(new Date(iso))
    .replace(/,/g, "");
}

/** "Friday 11 December, 15:00" in the given zone, for short confirmations. */
export function formatPromptShort(iso: string, timeZone?: string | null): string {
  const zone = safeZone(timeZone);
  const date = new Date(iso);
  const day = new Intl.DateTimeFormat("en-GB", {
    timeZone: zone,
    weekday: "long",
    day: "numeric",
    month: "long",
  })
    .format(date)
    .replace(/,/g, "");
  const time = new Intl.DateTimeFormat("en-GB", {
    timeZone: zone,
    hour: "2-digit",
    minute: "2-digit",
    hourCycle: "h23",
  }).format(date);
  return `${day}, ${time}`;
}
