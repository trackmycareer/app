import { useEffect } from "react";
import { Link, useLocation } from "react-router";
import { useQueryClient } from "@tanstack/react-query";
import { searchKeys } from "@/hooks/queries/useSearchQuery";
import { readSearchReturn } from "@/lib/search";

const LINK =
  "mt-4 inline-block text-sm font-medium text-[var(--accent-text)] underline underline-offset-2";

export function PacketNotFound() {
  const location = useLocation();
  const queryClient = useQueryClient();
  const searchReturn = readSearchReturn(location.state);

  // Search results may still list the deleted packet.
  useEffect(() => {
    void queryClient.invalidateQueries({ queryKey: searchKeys.all });
  }, [queryClient]);

  return (
    <div className="py-16 text-center">
      <h2 className="mb-1 text-lg font-semibold text-[var(--text-primary)]">Packet not found</h2>
      <p className="text-sm text-[var(--text-secondary)]">It may have been deleted.</p>
      <div className="flex flex-wrap justify-center gap-x-6">
        {searchReturn && (
          <Link to={searchReturn} state={{ fromSearch: true }} className={LINK}>
            Back to search results
          </Link>
        )}
        <Link to="/packets" className={LINK}>
          Back to review packets
        </Link>
      </div>
    </div>
  );
}
