import { Fragment, useCallback, useEffect, useId, useMemo, useRef, useState } from "react";
import type { KeyboardEvent as ReactKeyboardEvent } from "react";
import { createPortal } from "react-dom";
import { isAxiosError } from "axios";
import { useLocation, useNavigate } from "react-router";
import { Button } from "@/components/Button";
import { LiveRegion } from "@/components/LiveRegion";
import { ChevronRightIcon, PlusIcon, SearchIcon, SpinnerIcon } from "@/components/icons";
import { EnterHint, PaletteOption, SearchResultRow } from "@/components/search/SearchResultRow";
import { useAnnouncer } from "@/hooks/useAnnouncer";
import { useDebouncedValue } from "@/hooks/useDebouncedValue";
import { SEARCH_INPUT_ID, SEARCH_MODAL_ID } from "@/hooks/useSearchShortcut";
import { useSearchPaletteQuery } from "@/hooks/queries/useSearchQuery";
import { useAppConfig } from "@/hooks/queries/useConfigQuery";
import {
  QUICK_ACTIONS,
  SEARCH_MAX_LENGTH,
  SEARCH_MIN_LENGTH,
  SEARCH_TYPE_LABELS,
  SEARCH_TYPE_ORDER,
  buildSearchHref,
  codePointLength,
  countLabel,
  goToDestinations,
  isApplePlatform,
  searchResultPath,
} from "@/lib/search";
import type { SearchNavigationState } from "@/lib/search";
import { useAuthStore } from "@/stores/auth";
import { useUIStore } from "@/stores/ui";
import type { SearchItem, SearchType } from "@/types";

type PaletteOptionData =
  | { kind: "item"; id: string; item: SearchItem }
  | { kind: "see-all"; id: string; type: SearchType; total: number }
  | { kind: "link"; id: string; label: string; path: string; icon: "plus" | "arrow" }
  | { kind: "create-win"; id: string }
  | { kind: "open-page"; id: string };

interface Section {
  key: string;
  heading?: string;
  options: PaletteOptionData[];
}

const ACTION_AND_DESTINATION_CAP = 3;

/** Mounted once in App. The dialog only exists while open, so every open starts empty. */
export function SearchPalette() {
  const open = useUIStore((s) => !!s.modals[SEARCH_MODAL_ID]);
  const closeModal = useUIStore((s) => s.closeModal);
  const close = useCallback(() => closeModal(SEARCH_MODAL_ID), [closeModal]);
  if (!open) return null;
  return <PaletteDialog onClose={close} />;
}

function visibleTrigger(): HTMLElement | null {
  const triggers = document.querySelectorAll<HTMLElement>("[data-search-trigger]");
  for (const t of triggers) {
    if (t.getClientRects().length > 0) return t;
  }
  return null;
}

function PaletteDialog({ onClose }: { onClose: () => void }) {
  const navigate = useNavigate();
  const location = useLocation();
  const isAdmin = useAuthStore((s) => !!s.user?.is_admin);
  const { data: appConfig } = useAppConfig();
  const { message: announcement, announce } = useAnnouncer();

  const [apple] = useState(isApplePlatform);
  // Read during the first render, before the input takes focus.
  const [opener] = useState(() => document.activeElement);
  const [openedAt] = useState(location.key);

  const [input, setInput] = useState("");
  const [activeId, setActiveId] = useState<string | null>(null);
  const inputRef = useRef<HTMLInputElement>(null);
  const dialogRef = useRef<HTMLDivElement>(null);
  const overlayRef = useRef<HTMLDivElement>(null);
  const lastAnnounced = useRef<string | null>(null);
  const listboxId = useId();
  const messageId = useId();

  const trimmed = input.trim();
  const length = codePointLength(trimmed);
  const searching = length >= SEARCH_MIN_LENGTH;
  const debounced = useDebouncedValue(trimmed, 200);
  const query = useSearchPaletteQuery(debounced);

  const data = searching ? query.data : undefined;
  const pending = searching && (debounced !== trimmed || query.isFetching);
  const failed = searching && query.isError && !query.isFetching;
  // Only a query over the word limit is rejected as a bad request; retrying it cannot help.
  const tooManyWords = failed && isAxiosError(query.error) && query.error.response?.status === 400;
  const settled = searching && !!data && !query.isPlaceholderData;
  const noResults = settled && (!data.searchable || data.total === 0);

  // A new settled response makes its first option active again.
  const settledData = query.isPlaceholderData ? undefined : query.data;
  const [lastSettled, setLastSettled] = useState(settledData);
  if (settledData !== lastSettled) {
    setLastSettled(settledData);
    setActiveId(null);
  }

  const supportEnabled = !!appConfig?.polar_enabled;
  const sections = useMemo<Section[]>(() => {
    const out: Section[] = [];

    if (data?.searchable) {
      const byType = new Map(data.groups.map((g) => [g.type, g]));
      for (const type of SEARCH_TYPE_ORDER) {
        const group = byType.get(type);
        if (!group || group.total === 0 || group.items.length === 0) continue;
        const options: PaletteOptionData[] = group.items.map((item) => ({
          kind: "item",
          id: `search-opt-${item.type}-${item.id}`,
          item,
        }));
        if (group.total > group.items.length) {
          options.push({
            kind: "see-all",
            id: `search-opt-see-all-${type}`,
            type,
            total: group.total,
          });
        }
        out.push({ key: type, heading: SEARCH_TYPE_LABELS[type].heading, options });
      }
    }

    if (noResults) {
      out.push({
        key: "next",
        options: [
          { kind: "create-win", id: "search-opt-create-win" },
          { kind: "open-page", id: "search-opt-open-page" },
        ],
      });
    }

    const needle = trimmed.toLowerCase();
    const cap = searching ? ACTION_AND_DESTINATION_CAP : Infinity;
    const actions = QUICK_ACTIONS.filter((a) => a.label.toLowerCase().includes(needle)).slice(
      0,
      cap,
    );
    if (actions.length > 0) {
      out.push({
        key: "actions",
        heading: "Actions",
        options: actions.map((a) => ({
          kind: "link",
          id: `search-opt-action-${a.key}`,
          label: a.label,
          path: a.path,
          icon: "plus",
        })),
      });
    }
    const destinations = goToDestinations({ isAdmin, supportEnabled })
      .filter((d) => d.label.toLowerCase().includes(needle))
      .slice(0, cap);
    if (destinations.length > 0) {
      out.push({
        key: "goto",
        heading: "Go to",
        options: destinations.map((d) => ({
          kind: "link",
          id: `search-opt-goto-${d.key}`,
          label: d.label,
          path: d.path,
          icon: "arrow",
        })),
      });
    }
    return out;
  }, [data, noResults, trimmed, searching, isAdmin, supportEnabled]);

  const options = useMemo(() => sections.flatMap((s) => s.options), [sections]);
  const activeOption = options.find((o) => o.id === activeId) ?? options[0] ?? null;
  const activeOptionId = activeOption?.id ?? null;

  // Focus, scroll lock and focus return, as in Modal. Modal itself is not used
  // because it forces a title bar and a document level Escape handler.
  useEffect(() => {
    document.body.style.overflow = "hidden";
    inputRef.current?.focus();
    return () => {
      document.body.style.overflow = "";
      if (opener instanceof HTMLElement && opener.isConnected && opener !== document.body) {
        opener.focus();
      } else {
        visibleTrigger()?.focus();
      }
    };
  }, [opener]);

  // Escape and the focus trap, on the dialog itself so they apply whichever of
  // its controls has focus.
  useEffect(() => {
    const dialog = dialogRef.current;
    if (!dialog) return;
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === "Escape" && !e.isComposing) {
        e.preventDefault();
        e.stopPropagation();
        onClose();
        return;
      }
      if (e.key !== "Tab") return;
      const focusable = dialog.querySelectorAll<HTMLElement>(
        'button, [href], input, select, textarea, [tabindex]:not([tabindex="-1"])',
      );
      const visible = Array.from(focusable).filter((el) => el.getClientRects().length > 0);
      if (visible.length === 0) return;
      const first = visible[0];
      const last = visible[visible.length - 1];
      if (visible.length === 1) {
        e.preventDefault();
        first.focus();
      } else if (e.shiftKey && document.activeElement === first) {
        e.preventDefault();
        last.focus();
      } else if (!e.shiftKey && document.activeElement === last) {
        e.preventDefault();
        first.focus();
      }
    };
    dialog.addEventListener("keydown", onKeyDown);
    return () => dialog.removeEventListener("keydown", onKeyDown);
  }, [onClose]);

  // Browser back or forward while open leaves the page the palette was opened on.
  useEffect(() => {
    if (location.key !== openedAt) onClose();
  }, [location.key, openedAt, onClose]);

  useEffect(() => {
    if (activeOptionId) {
      document.getElementById(activeOptionId)?.scrollIntoView({ block: "nearest" });
    }
  }, [activeOptionId]);

  // One announcement per settled response, never per keystroke.
  useEffect(() => {
    if (codePointLength(debounced) < SEARCH_MIN_LENGTH) return;
    if (query.isPlaceholderData || !query.data) return;
    if (lastAnnounced.current === debounced) return;
    lastAnnounced.current = debounced;
    const total = query.data.searchable ? query.data.total : 0;
    announce(total === 0 ? "No results" : total === 1 ? "1 result" : `${total} results`);
  }, [debounced, query.isPlaceholderData, query.data, announce]);

  const go = (path: string, withFocus = true) => {
    const state: SearchNavigationState | undefined = withFocus
      ? {
          fromSearch: true,
          ...(searching ? { searchReturn: buildSearchHref({ q: trimmed }) } : {}),
        }
      : undefined;
    // Close first so focus is back on the page before an unsaved changes
    // prompt can open; navigating through the router keeps that prompt working.
    onClose();
    navigate(path, { state });
  };

  const activate = (option: PaletteOptionData) => {
    switch (option.kind) {
      case "item":
        go(searchResultPath(option.item));
        break;
      case "see-all":
        go(buildSearchHref({ q: trimmed, type: option.type }));
        break;
      case "link":
        go(option.path);
        break;
      case "create-win":
        // WinsList focuses the prefilled title itself.
        go(`/wins?new=1&title=${encodeURIComponent(trimmed)}`, false);
        break;
      case "open-page":
        go(buildSearchHref({ q: trimmed }));
        break;
    }
  };

  const onInputKeyDown = (e: ReactKeyboardEvent<HTMLInputElement>) => {
    if (e.nativeEvent.isComposing) return;
    const count = options.length;
    const index = activeOption ? options.indexOf(activeOption) : -1;
    switch (e.key) {
      case "ArrowDown":
        if (count === 0) return;
        e.preventDefault();
        setActiveId(options[(index + 1) % count].id);
        break;
      case "ArrowUp":
        if (count === 0) return;
        e.preventDefault();
        setActiveId(options[(index - 1 + count) % count].id);
        break;
      case "Home":
        if (count === 0) return;
        e.preventDefault();
        setActiveId(options[0].id);
        break;
      case "End":
        if (count === 0) return;
        e.preventDefault();
        setActiveId(options[count - 1].id);
        break;
      case "Enter":
        if (apple ? e.metaKey : e.ctrlKey) {
          e.preventDefault();
          if (searching) go(buildSearchHref({ q: trimmed }));
          return;
        }
        if (activeOption) {
          e.preventDefault();
          activate(activeOption);
        }
        break;
    }
  };

  const renderOption = (option: PaletteOptionData) => {
    const active = option.id === activeOptionId;
    const shared = {
      id: option.id,
      active,
      onActivate: () => activate(option),
      onHover: () => setActiveId(option.id),
    };
    if (option.kind === "item") {
      return <SearchResultRow key={option.id} item={option.item} {...shared} />;
    }
    let label: string;
    let icon: "plus" | "arrow" | null = null;
    let emphasis = false;
    switch (option.kind) {
      case "see-all":
        label = `See all ${countLabel(option.type, option.total)}`;
        emphasis = true;
        break;
      case "link":
        label = option.label;
        icon = option.icon;
        break;
      case "create-win":
        label = `New win titled “${trimmed}”`;
        icon = "plus";
        break;
      case "open-page":
        label = "Open the search page with filters";
        icon = "arrow";
        break;
    }
    const Icon = icon === "plus" ? PlusIcon : icon === "arrow" ? ChevronRightIcon : null;
    return (
      <PaletteOption key={option.id} {...shared}>
        {Icon && (
          <Icon
            width={16}
            height={16}
            className="shrink-0 text-[var(--text-secondary)]"
            aria-hidden="true"
          />
        )}
        <span
          className={`min-w-0 flex-1 truncate text-sm text-[var(--text-primary)] ${
            emphasis ? "font-semibold underline underline-offset-2" : "font-medium"
          }`}
        >
          {label}
        </span>
        {active && <EnterHint />}
      </PaletteOption>
    );
  };

  const showShortHint = length === 1;
  const describedBy = showShortHint || noResults ? messageId : undefined;

  return createPortal(
    <div
      ref={overlayRef}
      className="animate-fade-in fixed inset-0 z-50 flex items-start justify-center bg-black/60"
      onClick={(e) => {
        if (e.target === overlayRef.current) onClose();
      }}
      role="presentation"
    >
      <div
        ref={dialogRef}
        role="dialog"
        aria-modal="true"
        aria-label="Search"
        className="animate-scale-in mt-2 flex max-h-[min(70dvh,560px)] w-[calc(100vw-2rem)]
          max-w-[576px] flex-col overflow-hidden rounded-[14px] border border-[var(--border-default)]
          bg-[var(--bg-base)] shadow-[0_16px_40px_rgba(28,25,23,0.28)] sm:mt-[12vh]"
      >
        <div
          className="flex h-14 shrink-0 items-center gap-2.5 border-b border-[var(--border-subtle)] px-4
            text-[var(--text-secondary)] focus-within:shadow-[inset_0_-2px_0_var(--accent-default)]"
        >
          <SearchIcon width={18} height={18} className="shrink-0" aria-hidden="true" />
          <input
            ref={inputRef}
            id={SEARCH_INPUT_ID}
            type="text"
            role="combobox"
            aria-label="Search your records"
            aria-expanded={options.length > 0}
            aria-controls={listboxId}
            aria-autocomplete="list"
            aria-activedescendant={activeOptionId ?? undefined}
            aria-describedby={describedBy}
            aria-busy={pending}
            maxLength={SEARCH_MAX_LENGTH}
            autoComplete="off"
            autoCorrect="off"
            spellCheck={false}
            placeholder="Search wins, jobs, certifications and more"
            value={input}
            onChange={(e) => {
              const next = e.target.value;
              setInput(next);
              if (codePointLength(next.trim()) < SEARCH_MIN_LENGTH) {
                setActiveId(null);
                lastAnnounced.current = null;
              }
            }}
            onKeyDown={onInputKeyDown}
            className="h-full min-w-0 flex-1 bg-transparent text-base text-[var(--text-primary)]
              placeholder:text-[var(--text-secondary)] focus:outline-hidden"
          />
          {pending && (
            <span className="flex shrink-0 items-center gap-1.5 text-[13px]">
              <SpinnerIcon width={14} height={14} aria-hidden="true" />
              Searching
            </span>
          )}
          <kbd
            className="shrink-0 rounded-[var(--radius-sm)] border border-[var(--border-default)]
              bg-[var(--bg-surface)] px-1.5 py-0.5 font-mono text-xs touch:hidden"
          >
            Esc
          </kbd>
          <button
            type="button"
            onClick={onClose}
            className="hidden min-h-11 shrink-0 items-center rounded-[var(--radius-md)] px-2 text-sm
              font-medium text-[var(--text-primary)] underline underline-offset-2 touch:inline-flex
              focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-[var(--accent-default)]"
          >
            Close
          </button>
        </div>

        <div className="min-h-0 flex-1 overflow-y-auto p-2">
          {showShortHint && (
            <p id={messageId} className="px-2.5 py-2 text-sm text-[var(--text-secondary)]">
              Type one more character to search your records.
            </p>
          )}

          {failed && (
            <div
              role="alert"
              className="mb-2 flex items-center justify-between gap-3 rounded-[var(--radius-lg)] border
                border-[var(--color-error)]/30 bg-[var(--color-error)]/5 px-3 py-2 text-sm
                text-[var(--color-error-text)]"
            >
              <span>
                {tooManyWords
                  ? "Use at most 16 words or phrases."
                  : "Search is unavailable. Try again."}
              </span>
              {!tooManyWords && (
                <Button
                  type="button"
                  variant="secondary"
                  size="sm"
                  className="shrink-0 touch:min-h-11"
                  onClick={() => {
                    void query.refetch();
                    inputRef.current?.focus();
                  }}
                >
                  Retry
                </Button>
              )}
            </div>
          )}

          {noResults && data && (
            <div id={messageId} className="space-y-0.5 px-2.5 py-2 text-sm">
              {data.searchable ? (
                <>
                  <p className="font-medium text-[var(--text-primary)]">
                    No matches for {"“"}
                    {debounced}
                    {"”"}.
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

          <div role="listbox" id={listboxId} aria-label="Search results">
            {sections.map((section, i) => {
              const separated = i > 0 ? "mt-1 border-t border-[var(--border-subtle)] pt-1" : "";
              if (!section.heading) {
                return <Fragment key={section.key}>{section.options.map(renderOption)}</Fragment>;
              }
              const headingId = `search-group-${section.key}`;
              return (
                <div
                  key={section.key}
                  role="group"
                  aria-labelledby={headingId}
                  className={separated}
                >
                  <div
                    id={headingId}
                    role="presentation"
                    className="px-2.5 pb-1 pt-2 text-xs font-semibold text-[var(--text-secondary)]"
                  >
                    {section.heading}
                  </div>
                  {section.options.map(renderOption)}
                </div>
              );
            })}
          </div>
        </div>

        <div
          className="flex shrink-0 flex-wrap gap-x-4 gap-y-1 border-t border-[var(--border-subtle)]
            bg-[var(--bg-surface)] px-4 py-2.5 text-xs text-[var(--text-secondary)] touch:hidden"
        >
          <span>
            <kbd className="font-mono">↑ ↓</kbd> move
          </span>
          <span>
            <kbd className="font-mono">Enter</kbd> open
          </span>
          <span>
            <kbd className="font-mono">{apple ? "⌘ Enter" : "Ctrl Enter"}</kbd> all results
          </span>
          <span>
            <kbd className="font-mono">Esc</kbd> close
          </span>
        </div>
        <LiveRegion message={announcement} />
      </div>
    </div>,
    document.body,
  );
}
