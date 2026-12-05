import { useEffect, useRef, useState } from "react";
import { Link } from "react-router";
import { Topbar } from "@/components/Topbar";
import { SectionError } from "@/components/SectionError";
import { CardSkeleton } from "@/components/skeletons/CardSkeleton";
import { FileTextIcon, PlusIcon } from "@/components/icons";
import { usePacketsQuery } from "@/hooks/queries/usePacketsQuery";
import { useWinsQuery } from "@/hooks/queries/useWinsQuery";
import { useUpcomingReviewsQuery } from "@/hooks/queries/useReviewsQuery";
import type { PacketSummary } from "@/types";
import { DeletePacketModal } from "./components/DeletePacketModal";
import { NoWinsEmptyState, PRIMARY_LINK } from "./components/NoWinsEmptyState";
import { PacketRow } from "./components/PacketRow";
import { ReviewDiscoveryCard } from "./components/ReviewDiscoveryCard";
import { UpcomingReviewCard } from "./components/UpcomingReviewCard";

function NewPacketLink() {
  return (
    <Link to="/packets/new" className={`${PRIMARY_LINK} shrink-0 gap-1.5 px-3 py-1.5`}>
      <PlusIcon width={16} height={16} aria-hidden="true" />
      New packet
    </Link>
  );
}

export default function PacketsList() {
  const { data: packets, isLoading, isError } = usePacketsQuery();
  const winsQuery = useWinsQuery({ limit: 1 });
  const reviewsQuery = useUpcomingReviewsQuery();
  const introRef = useRef<HTMLParagraphElement>(null);
  const [deleteTarget, setDeleteTarget] = useState<PacketSummary | null>(null);
  // The deleted row's Delete button unmounts when the list refetches, so focus
  // would fall to the body. Move it to the list (or the empty state) instead.
  const focusAfterDelete = useRef(false);
  const listRef = useRef<HTMLUListElement>(null);
  const emptyHeadingRef = useRef<HTMLHeadingElement>(null);
  useEffect(() => {
    if (!focusAfterDelete.current) return;
    focusAfterDelete.current = false;
    (listRef.current ?? emptyHeadingRef.current)?.focus();
  }, [packets]);

  const winsTotal = winsQuery.data?.total;
  const noWins = winsTotal === 0;
  const empty = !isLoading && !isError && (packets?.length ?? 0) === 0;
  // Due reviews show while their reminder window is open and no packet for the
  // role was saved in the last six weeks. Discovery asks about one role at a time.
  const dueReviews = (reviewsQuery.data?.upcoming ?? []).filter(
    (r) => r.in_window && !r.recent_packet,
  );
  const discovery = reviewsQuery.data?.discovery[0];

  return (
    <>
      <Topbar title="Review packets" />
      <div className="mx-auto max-w-3xl space-y-6 p-4 lg:p-6">
        <div className="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
          <p
            ref={introRef}
            tabIndex={-1}
            className="text-sm text-[var(--text-secondary)] focus:outline-none"
          >
            Turn the wins from a review period into a document you can paste into your review tool,
            print, or share with your manager.
          </p>
          {!noWins && !empty && <NewPacketLink />}
        </div>

        {!noWins &&
          dueReviews.map((review) => <UpcomingReviewCard key={review.job_id} review={review} />)}

        {!noWins && discovery && dueReviews.length === 0 && (
          <ReviewDiscoveryCard role={discovery} onDismissed={() => introRef.current?.focus()} />
        )}

        {isLoading && (
          <div role="status" className="space-y-3">
            <span className="sr-only">Loading review packets...</span>
            <CardSkeleton />
            <CardSkeleton />
            <CardSkeleton />
          </div>
        )}

        {isError && (
          <SectionError message="Could not load your review packets. Please try again later." />
        )}

        {empty && noWins && <NoWinsEmptyState />}

        {empty && !noWins && !winsQuery.isLoading && (
          <div className="py-16 text-center">
            <FileTextIcon
              width={40}
              height={40}
              className="mx-auto mb-4 text-[var(--accent-default)]"
              aria-hidden="true"
            />
            <h2
              ref={emptyHeadingRef}
              tabIndex={-1}
              className="mb-1 text-lg font-semibold text-[var(--text-primary)] focus:outline-none"
            >
              Build your first review packet
            </h2>
            <p className="mx-auto mb-6 max-w-md text-sm text-[var(--text-secondary)]">
              Pick a period, choose which wins go in and add a short intro. You get a document in
              your own words that you can paste, print or share with your manager.
            </p>
            <NewPacketLink />
          </div>
        )}

        {!isLoading && !isError && packets && packets.length > 0 && (
          <ul
            ref={listRef}
            tabIndex={-1}
            aria-label="Your review packets"
            className="space-y-3 focus:outline-none"
          >
            {packets.map((p, i) => (
              <PacketRow key={p.id} packet={p} index={i} onDelete={setDeleteTarget} />
            ))}
          </ul>
        )}
      </div>
      <DeletePacketModal
        packet={deleteTarget}
        onClose={() => setDeleteTarget(null)}
        onDeleted={() => {
          focusAfterDelete.current = true;
        }}
      />
    </>
  );
}
