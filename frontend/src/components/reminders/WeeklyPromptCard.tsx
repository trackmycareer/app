import { useMemo, useRef, useState } from "react";
import { Link } from "react-router";
import { useQueryClient } from "@tanstack/react-query";
import { Button } from "@/components/Button";
import { ChoiceChips } from "@/components/ChoiceChips";
import { SectionError } from "@/components/SectionError";
import { StatusPill } from "@/components/StatusPill";
import { ToggleSwitch } from "@/components/ToggleSwitch";
import { SaveFeedback } from "@/components/reminders/SaveFeedback";
import { TimezoneSelect } from "@/components/reminders/TimezoneSelect";
import { useAppConfig } from "@/hooks/queries/useConfigQuery";
import { userKeys } from "@/hooks/queries/useUserQuery";
import {
  useResumeWeeklyPromptMutation,
  useUpdateWeeklyPromptMutation,
  useWeeklyPromptQuery,
} from "@/hooks/queries/useWeeklyPromptQuery";
import { useSavedStatus } from "@/hooks/useSavedStatus";
import { formatTimestampDate } from "@/lib/dates";
import {
  SLOTS,
  WEEKDAYS,
  detectTimezone,
  formatPromptDate,
  formatPromptDateTime,
  relativeDays,
  slotLabel,
  slotTime,
  weekdayLabel,
} from "@/lib/reminders";
import type { PromptSlot, PromptWeekday, WeeklyPromptUpdate } from "@/types";

type Failure = { message: string; retry: () => void };

export function WeeklyPromptCard() {
  const { data, isLoading, isError } = useWeeklyPromptQuery();
  const config = useAppConfig();
  // Until config loads, assume email works so the time choice does not flicker in.
  const instanceSendsEmail = config.data?.email_enabled ?? true;
  const updateMutation = useUpdateWeeklyPromptMutation();
  const resumeMutation = useResumeWeeklyPromptMutation();
  const queryClient = useQueryClient();
  const saved = useSavedStatus();
  const [failure, setFailure] = useState<Failure | null>(null);
  const detected = useMemo(detectTimezone, []);
  const headingRef = useRef<HTMLHeadingElement>(null);

  const save = (patch: WeeklyPromptUpdate, failMessage: string) => {
    setFailure(null);
    saved.clear();
    updateMutation.mutate(patch, {
      onSuccess: () => {
        saved.show();
        if (patch.timezone) queryClient.invalidateQueries({ queryKey: userKeys.all });
      },
      onError: () => setFailure({ message: failMessage, retry: () => save(patch, failMessage) }),
    });
  };

  const resume = () => {
    setFailure(null);
    saved.clear();
    resumeMutation.mutate(undefined, {
      onSuccess: () => {
        // The Resume button goes away with the paused state, so focus moves to
        // the card heading instead of falling to the page.
        headingRef.current?.focus();
        saved.show("Weekly prompt is back on");
      },
      onError: () =>
        setFailure({
          message: "Could not resume the weekly prompt. It is still paused.",
          retry: resume,
        }),
    });
  };

  const heading = (
    <h3
      id="weekly-prompt-heading"
      ref={headingRef}
      tabIndex={-1}
      className="text-base font-semibold tracking-[-0.3px] text-[var(--text-primary)] focus:outline-none"
    >
      Weekly prompt
    </h3>
  );

  if (isLoading || !data) {
    return (
      <section
        aria-labelledby="weekly-prompt-heading"
        className="rounded-[var(--radius-xl)] border border-[var(--border-default)] bg-[var(--bg-surface)] p-5"
      >
        {heading}
        <div className="mt-3">
          {isError ? (
            <SectionError message="Could not load your weekly prompt settings. Reload the page to try again." />
          ) : (
            <p role="status" className="text-xs text-[var(--text-secondary)]">
              Loading your weekly prompt…
            </p>
          )}
        </div>
      </section>
    );
  }

  const on = data.enabled;
  const paused = data.status === "paused";
  const zone = data.timezone ?? detected ?? "UTC";
  // Dashboard only: the instance has no SMTP, or (defensively) the address is
  // not verified. The card still works; there is just no email.
  const noSmtp = !instanceSendsEmail;
  const unverified = instanceSendsEmail && !data.email_available;

  const toggle = (next: boolean) => {
    const patch: WeeklyPromptUpdate = { enabled: next };
    // Capture the browser zone on first use. A stored zone is never replaced
    // automatically, so travelling does not move the prompt.
    if (next && !data.timezone) patch.timezone = detected ?? "UTC";
    save(
      patch,
      next
        ? "Could not turn on the weekly prompt. It is still off."
        : "Could not turn off the weekly prompt. It is still on.",
    );
  };

  const description = noSmtp
    ? "A card on your dashboard on the day you choose, until you log a win that week."
    : "One email at the end of your week asking what is worth writing down. If you have already logged a win that week, we skip it.";

  return (
    <section
      aria-labelledby="weekly-prompt-heading"
      className="rounded-[var(--radius-xl)] border border-[var(--border-default)] bg-[var(--bg-surface)] p-5"
    >
      <div className="flex flex-wrap items-center gap-2">
        {heading}
        {paused && <StatusPill tone="attention">Paused</StatusPill>}
        {on && !paused && unverified && <StatusPill tone="neutral">Dashboard only</StatusPill>}
      </div>
      <p className="mt-1 text-sm text-[var(--text-secondary)]">{description}</p>

      <div className="mt-2 divide-y divide-[var(--border-subtle)]">
        <ToggleSwitch label="Send me a weekly prompt" checked={on} onChange={toggle} />
      </div>

      {paused && (
        <div className="mt-3 space-y-3 rounded-[var(--radius-lg)] bg-[var(--bg-elevated)] p-4">
          <p className="text-sm text-[var(--text-primary)]">
            {data.paused_at ? `Paused on ${formatTimestampDate(data.paused_at)}. ` : "Paused. "}
            We pause it after four prompts in a row with no new wins. Your day and time are kept:{" "}
            {weekdayLabel(data.weekday)}
            {noSmtp ? "" : `, ${data.slot_time || slotTime(data.slot)}`}, {zone}.
          </p>
          <Button onClick={resume} loading={resumeMutation.isPending}>
            Resume weekly prompt
          </Button>
        </div>
      )}

      {on && !paused && unverified && (
        <p className="mt-3 text-sm text-[var(--text-secondary)]">
          We cannot email you until your address is verified. Until then the prompt shows as a card
          on your dashboard on {weekdayLabel(data.weekday)}s.{" "}
          <Link
            to="/verify-email-required"
            className="font-medium text-[var(--text-primary)] underline underline-offset-2 hover:decoration-2"
          >
            Verify your email
          </Link>
        </p>
      )}

      {on && !paused && (
        <div className="mt-4 space-y-4">
          <ChoiceChips<PromptWeekday>
            legend="Day"
            name="weekly-prompt-day"
            value={data.weekday}
            options={WEEKDAYS.map((d) => ({ value: d.value, label: d.label }))}
            onChange={(weekday) =>
              save(
                { weekday },
                `Could not save ${weekdayLabel(weekday)}. ${weekdayLabel(data.weekday)} is still set.`,
              )
            }
          />

          {noSmtp ? (
            <p className="text-sm text-[var(--text-secondary)]">
              This instance does not send email, so there is no time to choose. Ask your
              administrator to set up SMTP for email prompts.
            </p>
          ) : (
            <ChoiceChips<PromptSlot>
              legend="Time"
              name="weekly-prompt-slot"
              value={data.slot}
              options={SLOTS.map((s) => ({
                value: s.value,
                label: (
                  <>
                    {s.label} <span className="font-mono text-xs">{s.time}</span>
                  </>
                ),
              }))}
              onChange={(slot) =>
                save(
                  { slot },
                  `Could not save ${slotLabel(slot)}. ${slotLabel(data.slot)} is still set.`,
                )
              }
            />
          )}

          <TimezoneSelect
            value={zone}
            detected={detected}
            hint="Taken from your browser when you turned this on. It does not change when you travel."
            onChange={(timezone) =>
              save({ timezone }, `Could not save ${timezone}. ${zone} is still set.`)
            }
          />

          {data.next_prompt_at && (
            <p className="text-sm text-[var(--text-secondary)]">
              {noSmtp || unverified ? "Next card: " : "Next prompt: "}
              <strong className="font-semibold text-[var(--text-primary)]">
                {noSmtp || unverified
                  ? formatPromptDate(data.next_prompt_at, zone)
                  : formatPromptDateTime(data.next_prompt_at, zone)}
              </strong>{" "}
              ({relativeDays(data.next_prompt_at, zone)})
            </p>
          )}
        </div>
      )}

      <div className="mt-3 space-y-2">
        <SaveFeedback
          saved={saved.message}
          error={failure?.message ?? null}
          onRetry={failure?.retry}
          retrying={updateMutation.isPending || resumeMutation.isPending}
        />
      </div>
    </section>
  );
}
