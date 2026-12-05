import { useEffect, useMemo, useRef, useState } from "react";
import type { FormEvent } from "react";
import { useLocation, useSearchParams } from "react-router";
import { isAxiosError } from "axios";
import { Topbar } from "@/components/Topbar";
import { Button } from "@/components/Button";
import { LiveRegion } from "@/components/LiveRegion";
import { CATEGORY_OPTIONS } from "@/components/CategoryBadge";
import { CloseIcon } from "@/components/icons";
import { useAnnouncer } from "@/hooks/useAnnouncer";
import { useSearchResultsQuery } from "@/hooks/queries/useSearchQuery";
import { useTagsQuery } from "@/hooks/queries/useTagsQuery";
import { isValidISODate } from "@/lib/dates";
import {
  DATE_PRESETS,
  SEARCH_MAX_LENGTH,
  SEARCH_MIN_LENGTH,
  SEARCH_TYPE_LABELS,
  SEARCH_TYPE_ORDER,
  codePointLength,
  countLabel,
  isDatePreset,
  isSearchType,
  presetRange,
} from "@/lib/search";
import type { SearchDatePreset, SearchNavigationState } from "@/lib/search";
import type { SearchSort, SearchType } from "@/types";
import { SearchFilters } from "./components/SearchFilters";
import { SearchResultCard } from "./components/SearchResultCard";
import { SearchResultsSkeleton } from "./components/SearchResultsSkeleton";

const PAGE_SIZE = 20;
const UUID = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;
const CATEGORY_VALUES = new Set(CATEGORY_OPTIONS.map((o) => o.value));

const SHORT_QUERY_HINT = "Type at least 2 characters to search.";
const SHORT_QUERY_HINT_ID = "search-page-q-hint";

function quoted(text: string): string {
  return `“${text}”`;
}

function categoryName(value: string): string {
  return CATEGORY_OPTIONS.find((o) => o.value === value)?.label ?? value;
}

interface FilterChip {
  key: string;
  label: string;
  remove: (next: URLSearchParams) => void;
}

export default function SearchPage() {
  const [searchParams, setSearchParams] = useSearchParams();
  const location = useLocation();
  const { data: tags } = useTagsQuery();
  const { message, announce } = useAnnouncer();
  const inputRef = useRef<HTMLInputElement>(null);
  const resultsRef = useRef<HTMLElement>(null);

  // The URL is the only state. Anything malformed in it is ignored rather than
  // sent to the API, so a hand edited link degrades to a wider search.
  const rawQ = searchParams.get("q") ?? "";
  const q = rawQ.trim();
  const qLength = codePointLength(q);
  const urlType = isSearchType(searchParams.get("type"))
    ? (searchParams.get("type") as SearchType)
    : undefined;
  const dateParam = searchParams.get("date");
  const date: SearchDatePreset = isDatePreset(dateParam) ? dateParam : "any";
  const fromParam = searchParams.get("from") ?? "";
  const toParam = searchParams.get("to") ?? "";
  const customFrom = date === "custom" && isValidISODate(fromParam) ? fromParam : "";
  const customTo = date === "custom" && isValidISODate(toParam) ? toParam : "";
  const categoryParam = searchParams.get("category") ?? "";
  const tagParam = searchParams.get("tag") ?? "";
  const category = urlType === "win" && CATEGORY_VALUES.has(categoryParam) ? categoryParam : "";
  const tag = urlType === "win" && UUID.test(tagParam) ? tagParam : "";
  const sort: SearchSort = searchParams.get("sort") === "newest" ? "newest" : "relevance";

  const preset = presetRange(date);
  const dateFrom = date === "custom" ? customFrom : (preset.from ?? "");
  const dateTo = date === "custom" ? customTo : (preset.to ?? "");
  const rangeError =
    dateFrom && dateTo && dateFrom > dateTo
      ? "The start date must be on or before the end date."
      : null;
  const tooLong = qLength > SEARCH_MAX_LENGTH;
  const canSearch = qLength >= SEARCH_MIN_LENGTH && !tooLong && !rangeError;

  const apiParams = useMemo(
    () => ({
      q,
      type: urlType,
      date_from: dateFrom || undefined,
      date_to: dateTo || undefined,
      category: category || undefined,
      tag: tag || undefined,
      sort: sort === "newest" ? sort : undefined,
    }),
    [q, urlType, dateFrom, dateTo, category, tag, sort],
  );
  const results = useSearchResultsQuery(apiParams, { enabled: canSearch });
  const pages = results.data?.pages ?? [];
  const first = pages[0];
  const items = pages.flatMap((p) => p.items);
  const displayType: SearchType = urlType ?? first?.type ?? "win";

  // The type buttons keep their counts while a new type or filter loads, so the
  // pressed button (and keyboard focus on it) never disappears mid change.
  const [counts, setCounts] = useState<Record<SearchType, number> | null>(null);
  const [countsFor, setCountsFor] = useState(q);
  if (countsFor !== q) {
    setCountsFor(q);
    setCounts(null);
  }
  const freshCounts = first?.counts ?? null;
  if (freshCounts && freshCounts !== counts) setCounts(freshCounts);

  // The field follows the URL when back or forward changes the query.
  const [draft, setDraft] = useState(rawQ);
  const [draftFor, setDraftFor] = useState(rawQ);
  if (draftFor !== rawQ) {
    setDraftFor(rawQ);
    setDraft(rawQ);
  }

  const update = (mutate: (next: URLSearchParams) => void) => {
    setSearchParams(
      (prev) => {
        const next = new URLSearchParams(prev);
        mutate(next);
        return next;
      },
      { replace: true },
    );
  };

  const onSubmit = (e: FormEvent) => {
    e.preventDefault();
    const nextQ = draft.trim();
    // The hint under the form is not live, so a short search would otherwise do nothing audible.
    if (codePointLength(nextQ) < SEARCH_MIN_LENGTH) announce(SHORT_QUERY_HINT);
    if (nextQ === q) {
      if (canSearch) void results.refetch();
      return;
    }
    // A new query is a new history entry; filter changes replace it.
    setSearchParams((prev) => {
      const next = new URLSearchParams(prev);
      next.set("q", nextQ);
      return next;
    });
  };

  const setType = (type: SearchType) =>
    update((next) => {
      next.set("type", type);
      if (type !== "win") {
        next.delete("category");
        next.delete("tag");
      }
    });

  const setDate = (value: SearchDatePreset) =>
    update((next) => {
      if (value === "any") next.delete("date");
      else next.set("date", value);
      if (value !== "custom") {
        next.delete("from");
        next.delete("to");
      }
    });

  const setBound = (key: "from" | "to", value: string) =>
    update((next) => {
      if (value) next.set(key, value);
      else next.delete(key);
    });

  // Category and tag filter wins only, so choosing one pins the type to wins.
  const setWinFilter = (key: "category" | "tag", value: string) =>
    update((next) => {
      next.set("type", "win");
      if (value) next.set(key, value);
      else next.delete(key);
    });

  const setSort = (value: SearchSort) =>
    update((next) => {
      if (value === "relevance") next.delete("sort");
      else next.set("sort", value);
    });

  const chips: FilterChip[] = [];
  if (urlType) {
    chips.push({
      key: "type",
      label: `Type: ${SEARCH_TYPE_LABELS[urlType].heading}`,
      remove: (next) => {
        next.delete("type");
        next.delete("category");
        next.delete("tag");
      },
    });
  }
  if (date !== "any") {
    chips.push({
      key: "date",
      label: `Date: ${DATE_PRESETS.find((p) => p.value === date)?.label ?? date}`,
      remove: (next) => {
        next.delete("date");
        next.delete("from");
        next.delete("to");
      },
    });
  }
  if (category) {
    chips.push({
      key: "category",
      label: `Category: ${categoryName(category)}`,
      remove: (next) => next.delete("category"),
    });
  }
  if (tag) {
    const name = tags?.find((t) => t.id === tag)?.name;
    chips.push({
      key: "tag",
      label: name ? `Tag: ${name}` : "Tag",
      remove: (next) => next.delete("tag"),
    });
  }
  const hasFilters = chips.length > 0;

  const clearFilters = () => {
    update((next) => {
      for (const key of ["type", "date", "from", "to", "category", "tag"]) next.delete(key);
    });
    inputRef.current?.focus();
  };

  const navigationState: SearchNavigationState = {
    fromSearch: true,
    searchReturn: `${location.pathname}${location.search}`,
  };

  // One announcement per settled first page for a new set of parameters.
  const paramsKey = JSON.stringify(apiParams);
  const lastAnnounced = useRef<string | null>(null);
  useEffect(() => {
    if (!canSearch || !first || results.isPending) return;
    if (lastAnnounced.current === paramsKey) return;
    lastAnnounced.current = paramsKey;
    const label = SEARCH_TYPE_LABELS[first.type];
    if (first.total > 0) announce(`${countLabel(first.type, first.total)} found`);
    else if (hasFilters) announce(`No ${label.plural} match these filters.`);
    else if (!first.searchable) announce("Those words are too common to search on.");
    else announce("No results");
  }, [canSearch, first, results.isPending, paramsKey, hasFilters, announce]);

  // After "Load more", focus moves to the first new result.
  const linkRefs = useRef<(HTMLAnchorElement | null)[]>([]);
  const pendingFocus = useRef<number | null>(null);
  useEffect(() => {
    const index = pendingFocus.current;
    if (index === null || items.length <= index) return;
    pendingFocus.current = null;
    linkRefs.current[index]?.focus();
  }, [items.length]);

  const loadMore = () => {
    pendingFocus.current = items.length;
    void results.fetchNextPage();
  };

  const total = first?.total ?? 0;
  const remaining = Math.min(PAGE_SIZE, total - items.length);
  const badRequest =
    results.isError && isAxiosError(results.error) && results.error.response?.status === 400;
  const otherMatches = counts
    ? SEARCH_TYPE_ORDER.filter((t) => t !== displayType).reduce((sum, t) => sum + counts[t], 0)
    : 0;

  return (
    <>
      <Topbar title="Search" />
      <LiveRegion message={message} />
      <div className="mx-auto max-w-3xl space-y-5 p-4 lg:p-6">
        <form role="search" onSubmit={onSubmit} className="flex gap-2.5">
          <label htmlFor="search-page-q" className="sr-only">
            Search
          </label>
          <input
            ref={inputRef}
            id="search-page-q"
            type="search"
            value={draft}
            onChange={(e) => setDraft(e.target.value)}
            maxLength={SEARCH_MAX_LENGTH}
            autoComplete="off"
            spellCheck={false}
            aria-describedby={qLength < SEARCH_MIN_LENGTH ? SHORT_QUERY_HINT_ID : undefined}
            className="h-11 min-w-0 flex-1 rounded-[var(--radius-lg)] border border-[var(--border-strong)]
              bg-[var(--bg-base)] px-3.5 text-base text-[var(--text-primary)] focus:outline-none
              focus:ring-2 focus:ring-[var(--accent-default)] focus:ring-offset-1
              focus:ring-offset-[var(--bg-base)]"
          />
          <Button type="submit" className="h-11 shrink-0">
            Search
          </Button>
        </form>

        {qLength < SEARCH_MIN_LENGTH && (
          <p id={SHORT_QUERY_HINT_ID} className="text-sm text-[var(--text-secondary)]">
            {SHORT_QUERY_HINT}
          </p>
        )}

        {tooLong && (
          <p className="text-sm text-[var(--text-secondary)]">
            Searches can be at most 200 characters.
          </p>
        )}

        {qLength >= SEARCH_MIN_LENGTH && !tooLong && (
          <>
            <SearchFilters
              activeType={displayType}
              counts={counts}
              date={date}
              from={date === "custom" ? fromParam : ""}
              to={date === "custom" ? toParam : ""}
              rangeError={rangeError}
              category={category}
              tag={tag}
              sort={sort}
              tags={tags}
              onTypeChange={setType}
              onDateChange={setDate}
              onFromChange={(v) => setBound("from", v)}
              onToChange={(v) => setBound("to", v)}
              onCategoryChange={(v) => setWinFilter("category", v)}
              onTagChange={(v) => setWinFilter("tag", v)}
              onSortChange={setSort}
            />

            <section
              ref={resultsRef}
              tabIndex={-1}
              aria-label="Search results"
              className="space-y-3 focus:outline-none"
            >
              {canSearch && results.isPending && <SearchResultsSkeleton />}

              {canSearch && results.isError && !first && (
                <div
                  role="alert"
                  className="space-y-2 rounded-[var(--radius-lg)] border border-[var(--color-error)]/30
                    bg-[var(--color-error)]/5 p-4 text-sm text-[var(--color-error-text)]"
                >
                  {badRequest ? (
                    <p className="font-medium">
                      This search could not be run. Use at most 16 words or phrases.
                    </p>
                  ) : (
                    <>
                      <p className="font-medium">Search is unavailable. Try again.</p>
                      <p>Your records are safe. This only affects search.</p>
                      <Button
                        type="button"
                        variant="secondary"
                        size="sm"
                        className="touch:min-h-11"
                        onClick={() => {
                          // The skeleton replaces this alert, Retry included, so hand focus
                          // to the section first; the next Tab reaches the outcome.
                          resultsRef.current?.focus();
                          void results.refetch();
                        }}
                      >
                        Retry
                      </Button>
                    </>
                  )}
                </div>
              )}

              {canSearch && first && total > 0 && (
                <>
                  <h2 className="text-sm text-[var(--text-secondary)]">
                    {countLabel(first.type, total)} {total === 1 ? "matches" : "match"} {quoted(q)}
                  </h2>
                  <ol className="space-y-3">
                    {items.map((item, i) => (
                      <SearchResultCard
                        key={`${item.type}-${item.id}`}
                        ref={(el) => {
                          linkRefs.current[i] = el;
                        }}
                        item={item}
                        navigationState={navigationState}
                      />
                    ))}
                  </ol>
                  {results.isFetchNextPageError && (
                    <p role="alert" className="text-sm text-[var(--color-error-text)]">
                      More results could not be loaded. Try again.
                    </p>
                  )}
                  {results.hasNextPage && (
                    <div className="flex justify-center pt-1">
                      <Button
                        type="button"
                        variant="secondary"
                        className="touch:min-h-11"
                        loading={results.isFetchingNextPage}
                        onClick={loadMore}
                      >
                        {remaining > 0 ? `Load ${remaining} more` : "Load more"}
                      </Button>
                    </div>
                  )}
                </>
              )}

              {canSearch && first && total === 0 && hasFilters && (
                <div className="space-y-3 rounded-[var(--radius-lg)] border border-[var(--border-default)] bg-[var(--bg-surface)] p-4">
                  <ul className="flex flex-wrap gap-2" aria-label="Active filters">
                    {chips.map((chip) => (
                      <li
                        key={chip.key}
                        className="inline-flex items-center gap-1 rounded-[var(--radius-sm)] bg-[var(--bg-elevated)]
                          py-0.5 pl-2.5 pr-0.5 text-sm text-[var(--text-primary)]"
                      >
                        {chip.label}
                        <button
                          type="button"
                          aria-label={`Remove filter ${chip.label}`}
                          onClick={() => {
                            update(chip.remove);
                            inputRef.current?.focus();
                          }}
                          className="flex min-h-7 min-w-7 items-center justify-center rounded-[var(--radius-sm)]
                            text-[var(--text-secondary)] hover:bg-[var(--bg-hover)] hover:text-[var(--text-primary)]
                            focus-visible:outline-none focus-visible:ring-2
                            focus-visible:ring-[var(--accent-default)] touch:min-h-11 touch:min-w-11"
                        >
                          <CloseIcon width={14} height={14} aria-hidden="true" />
                        </button>
                      </li>
                    ))}
                  </ul>
                  <p className="font-medium text-[var(--text-primary)]">
                    No {SEARCH_TYPE_LABELS[displayType].plural} match these filters.
                  </p>
                  {otherMatches > 0 && (
                    <p className="text-sm text-[var(--text-secondary)]">
                      {otherMatches} {otherMatches === 1 ? "match" : "matches"} in other types.
                    </p>
                  )}
                  <Button
                    type="button"
                    variant="secondary"
                    size="sm"
                    className="touch:min-h-11"
                    onClick={clearFilters}
                  >
                    Clear filters
                  </Button>
                </div>
              )}

              {canSearch && first && total === 0 && !hasFilters && (
                <div className="space-y-1 py-6 text-sm">
                  {first.searchable ? (
                    <>
                      <p className="font-medium text-[var(--text-primary)]">
                        No matches for {quoted(q)}.
                      </p>
                      <p className="text-[var(--text-secondary)]">
                        Searches match the start of your last word, so check the spelling.
                      </p>
                    </>
                  ) : (
                    <p className="text-[var(--text-primary)]">
                      Those words are too common to search on. Try a more specific word.
                    </p>
                  )}
                </div>
              )}
            </section>
          </>
        )}
      </div>
    </>
  );
}
