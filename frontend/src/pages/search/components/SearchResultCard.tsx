import { forwardRef } from "react";
import { Link } from "react-router";
import { CategoryBadge } from "@/components/CategoryBadge";
import { TagBadge } from "@/components/TagBadge";
import { HighlightedText } from "@/components/search/HighlightedText";
import { ResultTitle, itemContext, showsDate } from "@/components/search/SearchResultRow";
import { formatSearchDate, searchResultPath } from "@/lib/search";
import type { SearchNavigationState } from "@/lib/search";
import type { SearchItem } from "@/types";

interface SearchResultCardProps {
  item: SearchItem;
  navigationState: SearchNavigationState;
}

/**
 * One result on the search page. The title is a router link, so an unsaved
 * changes guard elsewhere still applies and the record opens with the way back
 * to these results in its router state.
 */
export const SearchResultCard = forwardRef<HTMLAnchorElement, SearchResultCardProps>(
  ({ item, navigationState }, ref) => {
    const context = itemContext(item);
    return (
      <li
        className="flex flex-col gap-2 rounded-[var(--radius-lg)] border border-[var(--border-default)]
          bg-[var(--bg-surface)] px-[18px] py-4"
      >
        <div className="flex items-start justify-between gap-3">
          <h3 className="min-w-0 text-base font-medium">
            <Link
              ref={ref}
              to={searchResultPath(item)}
              state={navigationState}
              className="inline-flex min-h-6 items-center rounded-sm text-[var(--text-primary)] underline
                underline-offset-2 hover:text-[var(--text-secondary)] focus-visible:outline-none
                focus-visible:ring-2 focus-visible:ring-[var(--accent-default)] touch:min-h-11"
            >
              <span className="min-w-0 break-words">
                <ResultTitle item={item} />
              </span>
            </Link>
          </h3>
          {showsDate(item) && (
            <time
              dateTime={item.date}
              className="shrink-0 pt-0.5 text-[13px] text-[var(--text-secondary)]"
            >
              {formatSearchDate(item.date)}
            </time>
          )}
        </div>
        {item.snippet && (
          <p className="line-clamp-3 text-sm text-[var(--text-secondary)]">
            <HighlightedText segments={item.snippet} />
          </p>
        )}
        {context && <p className="text-[13px] text-[var(--text-secondary)]">{context}</p>}
        {item.type === "win" && (
          <div className="flex flex-wrap items-center gap-2">
            <CategoryBadge category={item.meta.category} />
            {item.meta.tags.map((tag) => (
              <TagBadge key={tag.id} tag={tag} />
            ))}
          </div>
        )}
      </li>
    );
  },
);

SearchResultCard.displayName = "SearchResultCard";
