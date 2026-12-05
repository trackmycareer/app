import { useEffect, useRef } from "react";
import { Link, useLocation } from "react-router";
import { useQueryClient } from "@tanstack/react-query";
import { isAxiosError } from "axios";
import { Button } from "@/components/Button";
import { Notice } from "@/components/Notice";
import { SectionError } from "@/components/SectionError";
import { searchKeys } from "@/hooks/queries/useSearchQuery";
import { readSearchReturn } from "@/lib/search";

/**
 * True when a record read failed because the record is not there. A malformed
 * id (400) is treated the same way: from the user's side it is a link to
 * something that does not exist.
 */
export function isNotFoundError(error: unknown): boolean {
  const status = isAxiosError(error) ? error.response?.status : undefined;
  return status === 404 || status === 400;
}

const ACTION_LINK =
  "inline-flex min-h-6 items-center text-sm font-medium text-[var(--text-primary)] underline " +
  "underline-offset-2 hover:text-[var(--text-secondary)] focus-visible:outline-none " +
  "focus-visible:ring-2 focus-visible:ring-[var(--accent-default)] touch:min-h-11";

interface ItemGoneNoticeProps {
  /** Singular, lower case: "win". */
  typeLabel: string;
  /** Plural, lower case: "wins". Defaults to typeLabel plus "s". */
  listLabel?: string;
  listPath: string;
}

/**
 * Shown in place of an edit form when the record no longer exists, so an empty
 * form can never be saved. Offers the way back the user came: the search
 * results when they arrived from search, otherwise the list.
 */
export function ItemGoneNotice({ typeLabel, listLabel, listPath }: ItemGoneNoticeProps) {
  const location = useLocation();
  const queryClient = useQueryClient();
  const ref = useRef<HTMLDivElement>(null);
  const searchReturn = readSearchReturn(location.state);

  useEffect(() => {
    ref.current?.focus();
    // Search results may still list the deleted record.
    void queryClient.invalidateQueries({ queryKey: searchKeys.all });
  }, [queryClient]);

  return (
    <Notice
      ref={ref}
      tone="warning"
      focusable
      action={
        searchReturn ? (
          <Link to={searchReturn} state={{ fromSearch: true }} className={ACTION_LINK}>
            Back to search results
          </Link>
        ) : (
          <Link to={listPath} className={ACTION_LINK}>
            Back to {listLabel ?? `${typeLabel}s`}
          </Link>
        )
      }
    >
      That {typeLabel} no longer exists. It may have been deleted in another tab.
    </Notice>
  );
}

interface RecordLoadErrorProps extends ItemGoneNoticeProps {
  error: unknown;
  onRetry: () => void;
}

/** The edit pages' read failure: the gone notice for a missing record, else a retry. */
export function RecordLoadError({ error, onRetry, ...notice }: RecordLoadErrorProps) {
  if (isNotFoundError(error)) return <ItemGoneNotice {...notice} />;
  return (
    <div className="space-y-3">
      <SectionError message={`This ${notice.typeLabel} could not be loaded.`} />
      <div className="flex justify-center">
        <Button
          type="button"
          variant="secondary"
          size="sm"
          className="touch:min-h-11"
          onClick={() => {
            // The loading state replaces this button, so focus would fall to the body.
            document.getElementById("main-content")?.focus();
            onRetry();
          }}
        >
          Retry
        </Button>
      </div>
    </div>
  );
}
