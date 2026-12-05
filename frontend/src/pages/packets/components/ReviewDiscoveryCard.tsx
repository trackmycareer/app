import { Link } from "react-router";
import { Button } from "@/components/Button";
import { useDismissReviewDiscoveryMutation } from "@/hooks/queries/useReviewsQuery";
import type { ReviewDiscovery } from "@/types";
import { SECONDARY_LINK } from "./NoWinsEmptyState";
import { CARD_CLASS } from "../styles";

interface ReviewDiscoveryCardProps {
  role: ReviewDiscovery;
  /** The card unmounts on "Not now", so the page decides where focus goes. */
  onDismissed: () => void;
}

// Asks once per current role for its review months. "Not now" is stored per
// role on the server, so the card does not come back for that role.
export function ReviewDiscoveryCard({ role, onDismissed }: ReviewDiscoveryCardProps) {
  const dismiss = useDismissReviewDiscoveryMutation();

  return (
    <section aria-labelledby="review-discovery-heading" className={`${CARD_CLASS} p-5`}>
      <h2
        id="review-discovery-heading"
        className="text-base font-semibold text-[var(--text-primary)]"
      >
        When is your next review?
      </h2>
      <p className="mt-1 text-sm text-[var(--text-secondary)]">
        Tell us the months your reviews at {role.company} happen in. We will remind you a few weeks
        before and set the packet period for you.
      </p>
      <div className="mt-4 flex flex-wrap items-center justify-end gap-3">
        <Button
          variant="ghost"
          className="min-h-11"
          onClick={() => {
            dismiss.mutate(role.job_id);
            onDismissed();
          }}
        >
          Not now
        </Button>
        <Link
          to={`/jobs/${encodeURIComponent(role.job_id)}/edit#performance-reviews`}
          className={`${SECONDARY_LINK} min-h-11`}
        >
          Set review months
        </Link>
      </div>
    </section>
  );
}
