import { SearchIcon } from "@/components/icons";
import { SEARCH_MODAL_ID } from "@/hooks/useSearchShortcut";
import { shortcutLabel, shortcutName } from "@/lib/search";
import { useUIStore } from "@/stores/ui";

/**
 * Topbar entry point to the palette: a field-like button from 1024px, a 44px
 * icon button below that. Both carry data-search-trigger so the palette can
 * return focus to whichever is visible when its opener has gone.
 */
export function SearchTrigger() {
  const openModal = useUIStore((s) => s.openModal);
  const open = () => openModal(SEARCH_MODAL_ID);

  return (
    <div className="ml-auto flex items-center">
      <button
        type="button"
        data-search-trigger
        aria-haspopup="dialog"
        aria-label={`Search (${shortcutName()})`}
        onClick={open}
        className="hidden h-10 w-[280px] items-center touch:h-11 gap-2 rounded-[var(--radius-md)] border
          border-[var(--border-strong)] bg-[var(--bg-base)] pl-3 pr-2 text-sm text-[var(--text-secondary)]
          transition-colors hover:bg-[var(--bg-hover)] hover:text-[var(--text-primary)]
          focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-[var(--accent-muted)]
          focus-visible:ring-offset-2 focus-visible:ring-offset-[var(--bg-surface)] lg:flex"
      >
        <SearchIcon width={16} height={16} aria-hidden="true" />
        <span>Search</span>
        <kbd
          aria-hidden="true"
          className="ml-auto rounded-[var(--radius-sm)] border border-[var(--border-default)]
            bg-[var(--bg-surface)] px-1.5 py-0.5 font-mono text-xs text-[var(--text-secondary)]"
        >
          {shortcutLabel()}
        </kbd>
      </button>
      <button
        type="button"
        data-search-trigger
        aria-haspopup="dialog"
        aria-label="Search"
        onClick={open}
        className="flex h-11 w-11 items-center justify-center rounded-[var(--radius-sm)]
          text-[var(--text-secondary)] hover:bg-[var(--bg-hover)] hover:text-[var(--text-primary)]
          focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-[var(--accent-muted)] lg:hidden"
      >
        <SearchIcon width={20} height={20} aria-hidden="true" />
      </button>
    </div>
  );
}
