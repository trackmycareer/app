import type { ShareLink, ShareLinkExpiryDays } from "@/types";

const DAY = 24 * 60 * 60 * 1000;

export const EXPIRY_OPTIONS: ShareLinkExpiryDays[] = [30, 7, 90];

/** "10 Nov", in the reader's timezone. */
export function shortDate(ts: string): string {
  return new Date(ts).toLocaleDateString("en-GB", { day: "numeric", month: "short" });
}

export function longDate(ts: string | Date): string {
  return new Date(ts).toLocaleDateString("en-GB", {
    day: "numeric",
    month: "long",
    year: "numeric",
  });
}

export function expiryFromNow(days: number): Date {
  return new Date(Date.now() + days * DAY);
}

export function daysUntil(ts: string): number {
  return Math.ceil((new Date(ts).getTime() - Date.now()) / DAY);
}

export function openedLine(link: ShareLink): string {
  if (!link.first_opened_at || !link.last_opened_at) return "Not opened yet";
  const first = shortDate(link.first_opened_at);
  const last = shortDate(link.last_opened_at);
  return first === last ? `Opened on ${first}` : `Opened, first ${first}, last ${last}`;
}

/** Extend options that would not shorten the current expiry. */
export function extendOptions(link: ShareLink): ShareLinkExpiryDays[] {
  const current = new Date(link.expires_at).getTime();
  return EXPIRY_OPTIONS.filter((d) => expiryFromNow(d).getTime() > current);
}
