import { Link } from "react-router";
import { formatLongDate } from "@/lib/dates";
import { isSafeInAppPath } from "@/lib/safeNext";
import type { ReviewPrefillBasis, UpcomingReview } from "@/types";
import { SECONDARY_LINK } from "./NoWinsEmptyState";
import { CARD_CLASS } from "../styles";

/** Mirrors review.RelativePhrase on the server so the card and the email agree. */
export function relativeReviewPhrase(days: number): string {
  if (days <= 0) return "today";
  if (days === 1) return "tomorrow";
  if (days < 14) return `in ${days} days`;
  const weeks = Math.round(days / 7);
  return `in ${weeks} weeks`;
}

const BASIS_REASON: Record<ReviewPrefillBasis, string> = {
  last_packet: "since your last packet for this role",
  previous_review: "since your previous review month",
  role_start: "since you started this role",
};

export function UpcomingReviewCard({ review }: { review: UpcomingReview }) {
  const headingId = `upcoming-review-${review.job_id}`;
  const packetPath = isSafeInAppPath(review.packet_path) ? review.packet_path : null;

  return (
    <section aria-labelledby={headingId} className={`${CARD_CLASS} p-5`}>
      <h2 id={headingId} className="text-base font-semibold text-[var(--text-primary)]">
        Your {review.label} is {relativeReviewPhrase(review.days_until)}
      </h2>
      <p className="mt-1 text-sm text-[var(--text-secondary)]">
        {review.job_title}, {review.company}.{" "}
        {review.exact
          ? `On ${formatLongDate(review.review_date)}.`
          : `From ${formatLongDate(review.review_date)}.`}
      </p>
      <p className="mt-1 text-sm text-[var(--text-secondary)]">
        The packet covers {formatLongDate(review.prefill.from)} to today,{" "}
        {BASIS_REASON[review.prefill.basis]}
        {review.prefill.capped ? ", cut to the 24 month limit" : ""}.
      </p>
      <div className="mt-4 flex flex-wrap items-center justify-end gap-3">
        <Link
          to={`/jobs/${encodeURIComponent(review.job_id)}/edit#performance-reviews`}
          className="inline-flex min-h-11 items-center px-1 text-sm font-medium text-[var(--text-primary)]
            underline underline-offset-2 hover:decoration-2"
        >
          Change review months<span className="sr-only"> for {review.job_title}</span>
        </Link>
        {packetPath && (
          <Link to={packetPath} className={`${SECONDARY_LINK} min-h-11`}>
            Start packet<span className="sr-only"> for your {review.label}</span>
          </Link>
        )}
      </div>
    </section>
  );
}
