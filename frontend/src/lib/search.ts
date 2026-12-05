import { addMonths, todayISO } from "@/lib/dates";
import type { SearchItem, SearchSort, SearchType } from "@/types";

/** Group order in the palette and segment order on the results page. */
export const SEARCH_TYPE_ORDER: SearchType[] = [
  "win",
  "job",
  "certification",
  "skill",
  "application",
  "packet",
  "tag",
];

export const SEARCH_TYPE_LABELS: Record<
  SearchType,
  { heading: string; singular: string; plural: string }
> = {
  win: { heading: "Wins", singular: "win", plural: "wins" },
  job: { heading: "Jobs", singular: "job", plural: "jobs" },
  certification: {
    heading: "Certifications",
    singular: "certification",
    plural: "certifications",
  },
  skill: { heading: "Skills", singular: "skill", plural: "skills" },
  application: { heading: "Applications", singular: "application", plural: "applications" },
  packet: { heading: "Review packets", singular: "review packet", plural: "review packets" },
  tag: { heading: "Tags", singular: "tag", plural: "tags" },
};

export function isSearchType(value: unknown): value is SearchType {
  return typeof value === "string" && (SEARCH_TYPE_ORDER as string[]).includes(value);
}

/** "1 win", "12 wins". */
export function countLabel(type: SearchType, n: number): string {
  const { singular, plural } = SEARCH_TYPE_LABELS[type];
  return `${n} ${n === 1 ? singular : plural}`;
}

/** Code points, the same way the server counts runes. */
export function codePointLength(value: string): number {
  return Array.from(value).length;
}

export const SEARCH_MIN_LENGTH = 2;
export const SEARCH_MAX_LENGTH = 200;

/** Where each result opens. Built here, never taken from the API. */
export function searchResultPath(item: Pick<SearchItem, "type" | "id">): string {
  const id = encodeURIComponent(item.id);
  switch (item.type) {
    case "win":
      return `/wins/${id}/edit`;
    case "job":
      return `/jobs/${id}/edit`;
    case "certification":
      return `/certifications/${id}/edit`;
    case "skill":
      return `/skills/${id}/edit`;
    case "application":
      return `/applications/${id}/edit`;
    case "packet":
      return `/packets/${id}`;
    case "tag":
      return `/wins?tag=${id}`;
  }
}

export function isApplePlatform(): boolean {
  if (typeof navigator === "undefined") return false;
  const nav = navigator as Navigator & { userAgentData?: { platform?: string } };
  const platform = nav.userAgentData?.platform || navigator.platform || "";
  return /mac|iphone|ipad/i.test(platform);
}

/** Visible shortcut text: "⌘K" or "Ctrl K". */
export function shortcutLabel(): string {
  return isApplePlatform() ? "⌘K" : "Ctrl K";
}

/** Spoken shortcut name: "Command K" or "Control K". */
export function shortcutName(): string {
  return isApplePlatform() ? "Command K" : "Control K";
}

export interface PaletteLink {
  /** Used in the option id, so it must be stable and URL safe. */
  key: string;
  label: string;
  path: string;
}

export const QUICK_ACTIONS: PaletteLink[] = [
  { key: "new-win", label: "New win", path: "/wins/new" },
  { key: "new-certification", label: "New certification", path: "/certifications/new" },
  { key: "new-application", label: "Add application", path: "/applications/new" },
  { key: "new-packet", label: "New review packet", path: "/packets/new" },
];

interface Destination extends PaletteLink {
  only?: "admin" | "support";
}

// The Sidebar's destinations, in the same order and with the same visibility.
const DESTINATIONS: Destination[] = [
  { key: "dashboard", label: "Dashboard", path: "/" },
  { key: "wins", label: "Wins", path: "/wins" },
  { key: "packets", label: "Review packets", path: "/packets" },
  { key: "jobs", label: "Jobs", path: "/jobs" },
  { key: "compensation", label: "Compensation", path: "/compensation" },
  { key: "applications", label: "Applications", path: "/applications" },
  { key: "certifications", label: "Certifications", path: "/certifications" },
  { key: "skills", label: "Skills", path: "/skills" },
  { key: "achievements", label: "Achievements", path: "/achievements" },
  { key: "notifications", label: "Notifications", path: "/notifications" },
  { key: "import", label: "Import", path: "/import" },
  { key: "export", label: "Export", path: "/export" },
  { key: "profile", label: "Profile", path: "/profile" },
  { key: "security", label: "Security", path: "/security" },
  { key: "support", label: "Support", path: "/support", only: "support" },
  { key: "admin-users", label: "Admin users", path: "/admin/users", only: "admin" },
  { key: "admin-settings", label: "App settings", path: "/admin/settings", only: "admin" },
  { key: "admin-badges", label: "Admin badges", path: "/admin/badges", only: "admin" },
];

export function goToDestinations(opts: { isAdmin: boolean; supportEnabled: boolean }) {
  return DESTINATIONS.filter(
    (d) =>
      !d.only ||
      (d.only === "admin" && opts.isAdmin) ||
      (d.only === "support" && opts.supportEnabled),
  );
}

export type SearchDatePreset = "any" | "this_year" | "last_6_months" | "custom";

export const DATE_PRESETS: { value: SearchDatePreset; label: string }[] = [
  { value: "any", label: "Any time" },
  { value: "this_year", label: "This year" },
  { value: "last_6_months", label: "Last 6 months" },
  { value: "custom", label: "Custom range" },
];

export function isDatePreset(value: unknown): value is SearchDatePreset {
  return DATE_PRESETS.some((p) => p.value === value);
}

/** Date bounds for a preset, in the browser's local calendar. */
export function presetRange(preset: SearchDatePreset): { from?: string; to?: string } {
  const today = todayISO();
  if (preset === "this_year") {
    const year = today.slice(0, 4);
    return { from: `${year}-01-01`, to: `${year}-12-31` };
  }
  if (preset === "last_6_months") return { from: addMonths(today, -6), to: today };
  return {};
}

export interface SearchPageParams {
  q: string;
  type?: SearchType;
  date?: SearchDatePreset;
  from?: string;
  to?: string;
  category?: string;
  tag?: string;
  sort?: SearchSort;
}

/** "/search?q=...", leaving out anything unset or at its default. */
export function buildSearchHref(params: SearchPageParams): string {
  const sp = new URLSearchParams();
  sp.set("q", params.q);
  if (params.type) sp.set("type", params.type);
  if (params.date && params.date !== "any") sp.set("date", params.date);
  if (params.date === "custom") {
    if (params.from) sp.set("from", params.from);
    if (params.to) sp.set("to", params.to);
  }
  if (params.type === "win") {
    if (params.category) sp.set("category", params.category);
    if (params.tag) sp.set("tag", params.tag);
  }
  if (params.sort && params.sort !== "relevance") sp.set("sort", params.sort);
  return `/search?${sp.toString()}`;
}

/**
 * Router state set when a record is opened from search. Only a path on the
 * search page is accepted, so a crafted state can never become an open redirect.
 */
export function readSearchReturn(state: unknown): string | null {
  if (!state || typeof state !== "object") return null;
  const value = (state as { searchReturn?: unknown }).searchReturn;
  if (typeof value !== "string") return null;
  return value === "/search" || value.startsWith("/search?") ? value : null;
}

/** State passed with every navigation that starts in search. */
export interface SearchNavigationState {
  searchReturn?: string;
  /** Asks App to move focus to the start of the main content on arrival. */
  fromSearch: true;
}

const SHORT_DATE: Intl.DateTimeFormatOptions = {
  day: "numeric",
  month: "short",
  year: "numeric",
  timeZone: "UTC",
};

function utcDate(value: string): Date {
  return new Date(`${value.slice(0, 10)}T00:00:00Z`);
}

/** "14 Mar 2026" */
export function formatSearchDate(value: string): string {
  return utcDate(value).toLocaleDateString("en-GB", SHORT_DATE);
}

/** "Apr 2021" */
export function formatMonthYear(value: string): string {
  return utcDate(value).toLocaleDateString("en-GB", {
    month: "short",
    year: "numeric",
    timeZone: "UTC",
  });
}
