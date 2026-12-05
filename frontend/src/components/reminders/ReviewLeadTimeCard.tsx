import { useState } from "react";
import { Link } from "react-router";
import { ChoiceChips } from "@/components/ChoiceChips";
import { SaveFeedback } from "@/components/reminders/SaveFeedback";
import { useJobsQuery } from "@/hooks/queries/useJobsQuery";
import {
  useReminderPreferencesQuery,
  useUpdateReminderPreferencesMutation,
} from "@/hooks/queries/useNotificationsQuery";
import { useSavedStatus } from "@/hooks/useSavedStatus";
import { joinMonths } from "@/lib/reminders";
import type { NotificationPreferences, ReviewLeadWeeks } from "@/types";

const LEADS: { value: ReviewLeadWeeks; label: string }[] = [
  { value: 2, label: "2 weeks before" },
  { value: 4, label: "4 weeks before" },
  { value: 6, label: "6 weeks before" },
];

// Review reminders follow the same email and in-app switches as certificate
// renewals, so the copy says which ones are in force.
function channelPhrase(prefs: NotificationPreferences | undefined): string | null {
  if (!prefs) return "by email and in the app";
  if (prefs.channel_email && prefs.channel_in_app) return "by email and in the app";
  if (prefs.channel_email) return "by email";
  if (prefs.channel_in_app) return "in the app";
  return null;
}

export function ReviewLeadTimeCard() {
  const { data: prefs } = useReminderPreferencesQuery();
  const { data: jobs } = useJobsQuery();
  const updateMutation = useUpdateReminderPreferencesMutation({ toastOnError: false });
  const saved = useSavedStatus();
  const [failed, setFailed] = useState<{
    attempted: ReviewLeadWeeks;
    kept: ReviewLeadWeeks;
  } | null>(null);

  const lead = prefs?.review_lead_weeks ?? 4;
  const channels = channelPhrase(prefs);
  const roles = (jobs ?? []).filter(
    (j) => !j.end_date && j.review?.reminders && j.review.months.length > 0,
  );

  const change = (value: ReviewLeadWeeks) => {
    const kept = lead;
    setFailed(null);
    saved.clear();
    updateMutation.mutate(
      { review_lead_weeks: value },
      {
        onSuccess: () => saved.show(),
        onError: () => setFailed({ attempted: value, kept }),
      },
    );
  };

  return (
    <section
      aria-labelledby="review-reminders-heading"
      className="rounded-[var(--radius-xl)] border border-[var(--border-default)] bg-[var(--bg-surface)] p-5"
    >
      <h3
        id="review-reminders-heading"
        className="text-base font-semibold tracking-[-0.3px] text-[var(--text-primary)]"
      >
        Performance reviews
      </h3>
      <p className="mt-1 text-sm text-[var(--text-secondary)]">
        {channels
          ? `Review months are set on each role. We remind you once, ${channels}, so you can start your packet before the self review is due. The email and in-app switches under Certificate renewals apply here too.`
          : "Review months are set on each role. Email and in-app reminders are both switched off under Certificate renewals, so review reminders are not sent. Turn one of them on to get them."}
      </p>

      <div className="mt-4">
        <ChoiceChips<ReviewLeadWeeks>
          legend="Remind me"
          name="review-lead-weeks"
          value={lead}
          options={LEADS}
          onChange={change}
        />
      </div>

      <p className="mt-4 text-sm text-[var(--text-secondary)]">
        {roles.length === 0 ? (
          <>
            No role has review months yet. Add them on your current role in{" "}
            <Link
              to="/jobs"
              className="font-medium text-[var(--text-primary)] underline underline-offset-2 hover:decoration-2"
            >
              Jobs
            </Link>
            .
          </>
        ) : (
          <>
            Set on {roles.length === 1 ? "1 role" : `${roles.length} roles`}:{" "}
            {roles.map((role, i) => (
              <span key={role.id}>
                {i > 0 && "; "}
                {role.title}, {role.company} ({joinMonths(role.review?.months ?? [])}).{" "}
                <Link
                  to={`/jobs/${role.id}/edit#performance-reviews`}
                  className="font-medium text-[var(--text-primary)] underline underline-offset-2 hover:decoration-2"
                >
                  Edit role<span className="sr-only">: {role.title}</span>
                </Link>
              </span>
            ))}
          </>
        )}
      </p>

      <div className="mt-3">
        <SaveFeedback
          saved={saved.message}
          error={
            failed
              ? `Could not save ${failed.attempted} weeks before. ${failed.kept} weeks before is still set.`
              : null
          }
          onRetry={failed ? () => change(failed.attempted) : undefined}
          retrying={updateMutation.isPending}
        />
      </div>
    </section>
  );
}
