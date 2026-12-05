import { useMemo, useRef, useState } from "react";
import { Link } from "react-router";
import { Button } from "@/components/Button";
import { CloseIcon } from "@/components/icons";
import { useAppConfig } from "@/hooks/queries/useConfigQuery";
import {
  useDismissWeeklyPromptOfferMutation,
  useUpdateWeeklyPromptMutation,
  useWeeklyPromptQuery,
} from "@/hooks/queries/useWeeklyPromptQuery";
import { detectTimezone, formatPromptDate, formatPromptShort } from "@/lib/reminders";
import type { WeeklyPromptUpdate } from "@/types";

const LINK_CLASS =
  "inline-flex min-h-11 items-center text-sm font-medium text-[var(--text-primary)] underline underline-offset-2 hover:decoration-2";

// Offered once on the wins page after the third win. The server decides
// eligibility (offer_eligible); dismissing it stores a flag so it never returns.
export function WeeklyPromptOffer({ onDismissed }: { onDismissed: () => void }) {
  const { data } = useWeeklyPromptQuery();
  const config = useAppConfig();
  const sendsEmail = config.data?.email_enabled ?? true;
  const update = useUpdateWeeklyPromptMutation();
  const dismiss = useDismissWeeklyPromptOfferMutation();
  const detected = useMemo(detectTimezone, []);
  const [turnedOn, setTurnedOn] = useState(false);
  const [error, setError] = useState(false);
  const doneRef = useRef<HTMLHeadingElement>(null);

  if (!data || (!data.offer_eligible && !turnedOn)) return null;

  const turnOn = () => {
    setError(false);
    const patch: WeeklyPromptUpdate = { enabled: true, weekday: 5, slot: "afternoon" };
    if (!data.timezone) patch.timezone = detected ?? "UTC";
    update.mutate(patch, {
      onSuccess: () => {
        setTurnedOn(true);
        // The offer's buttons are replaced by the confirmation, so focus follows it.
        requestAnimationFrame(() => doneRef.current?.focus());
      },
      onError: () => setError(true),
    });
  };

  const onDismiss = () => {
    dismiss.mutate();
    onDismissed();
  };

  if (turnedOn) {
    const zone = data.timezone ?? detected;
    return (
      <section
        aria-labelledby="weekly-offer-done"
        className="rounded-[var(--radius-xl)] border border-[var(--border-default)] bg-[var(--bg-surface)] p-4 lg:p-5"
      >
        <h2
          id="weekly-offer-done"
          ref={doneRef}
          tabIndex={-1}
          className="text-base font-semibold text-[var(--text-primary)] focus:outline-none"
        >
          Weekly prompt is on
        </h2>
        <p className="mt-1 text-sm text-[var(--text-secondary)]">
          {data.next_prompt_at
            ? `Next one: ${sendsEmail ? formatPromptShort(data.next_prompt_at, zone) : formatPromptDate(data.next_prompt_at, zone)}.`
            : "You will get it on Fridays."}{" "}
          <Link
            to="/profile#reminders"
            className="font-medium text-[var(--text-primary)] underline underline-offset-2 hover:decoration-2"
          >
            Change day or time
          </Link>
        </p>
      </section>
    );
  }

  return (
    <section
      aria-labelledby="weekly-offer-heading"
      className="rounded-[var(--radius-xl)] border border-[var(--border-default)] bg-[var(--bg-surface)] p-4 lg:p-5"
    >
      <div className="flex items-start justify-between gap-3">
        <h2
          id="weekly-offer-heading"
          className="text-base font-semibold text-[var(--text-primary)]"
        >
          Three wins logged. Want a nudge each week?
        </h2>
        <button
          type="button"
          onClick={onDismiss}
          aria-label="Dismiss weekly prompt offer"
          className="-m-2 flex min-h-11 min-w-11 shrink-0 items-center justify-center rounded-[var(--radius-md)]
            text-[var(--text-tertiary)] hover:bg-[var(--bg-hover)] hover:text-[var(--text-primary)]
            focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-[var(--accent-default)]"
        >
          <CloseIcon width={16} height={16} aria-hidden="true" />
        </button>
      </div>
      <p className="mt-1 text-sm text-[var(--text-secondary)]">
        {sendsEmail
          ? "We can email you on Friday afternoons asking what happened that week. No email if you have already logged something."
          : "We can show a card on your dashboard on Fridays asking what happened that week. It goes away once you log something."}
      </p>
      <div className="mt-3 flex flex-wrap items-center gap-4">
        <Button onClick={turnOn} loading={update.isPending}>
          {sendsEmail ? "Turn on for Fridays, 15:00" : "Turn on for Fridays"}
        </Button>
        <Link to="/profile#reminders" className={LINK_CLASS}>
          Choose a different time
        </Link>
      </div>
      {error && (
        <p role="alert" className="mt-3 text-sm text-[var(--color-error-text)]">
          Could not turn on the weekly prompt. It is still off. Try again.
        </p>
      )}
    </section>
  );
}
