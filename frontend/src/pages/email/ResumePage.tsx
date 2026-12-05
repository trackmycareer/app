import { useState } from "react";
import type { FormEvent } from "react";
import { useParams } from "react-router";
import { Button } from "@/components/Button";
import {
  useEmailActionMutation,
  useEmailActionStatusQuery,
} from "@/hooks/queries/useEmailActionQuery";
import { formatPromptShort, slotTime, weekdayLabel } from "@/lib/reminders";
import {
  CheckingLink,
  EmailActionShell,
  InvalidLink,
  ManageLink,
  ResultHeading,
  isConflict,
  isNotFound,
  useFocusOnChange,
} from "./EmailActionShell";

type Phase = "confirm" | "resumed" | "pausedAgain";

// Landing page for the auto pause email. Mirrors the unsubscribe page: nothing
// happens until the button is pressed, and the result offers an undo.
export default function ResumePage() {
  const { token = "" } = useParams<{ token: string }>();
  const status = useEmailActionStatusQuery(token);
  const mutation = useEmailActionMutation(token);
  const [phase, setPhase] = useState<Phase>("confirm");
  const [error, setError] = useState<string | null>(null);
  const [invalid, setInvalid] = useState(false);
  const headingRef = useFocusOnChange(`${phase}-${invalid}`);

  const act = (action: "resume" | "pause", next: Phase) => {
    setError(null);
    mutation.mutate(action, {
      onSuccess: () => setPhase(next),
      onError: (err) => {
        if (isNotFound(err)) setInvalid(true);
        else if (isConflict(err))
          setError(
            "We could not resume it from this link. Sign in to turn it on from your profile.",
          );
        else setError("Something went wrong and nothing has changed. Try again.");
      },
    });
  };

  const onConfirm = (e: FormEvent) => {
    e.preventDefault();
    act("resume", "resumed");
  };

  const prompt = status.data?.weekly_prompt;
  const nextLine = prompt?.next_prompt_at
    ? `Next one: ${formatPromptShort(prompt.next_prompt_at, prompt.timezone)}.`
    : "You will get it on your chosen day.";

  let body;
  if (status.isLoading) {
    body = <CheckingLink />;
  } else if (invalid || status.isError || !prompt) {
    body = <InvalidLink headingRef={headingRef} />;
  } else if (phase === "resumed") {
    body = (
      <>
        <ResultHeading ref={headingRef}>Weekly prompt is back on</ResultHeading>
        <p className="text-sm text-[var(--text-secondary)]">{nextLine}</p>
        <div className="flex flex-wrap items-center gap-4">
          <Button
            variant="secondary"
            onClick={() => act("pause", "pausedAgain")}
            loading={mutation.isPending}
          >
            Undo
          </Button>
          <ManageLink />
        </div>
      </>
    );
  } else if (phase === "pausedAgain") {
    body = (
      <>
        <ResultHeading ref={headingRef}>Weekly prompt paused again</ResultHeading>
        <p className="text-sm text-[var(--text-secondary)]">
          No prompts are sent until you resume it.
        </p>
        <ManageLink />
      </>
    );
  } else if (!prompt.enabled) {
    body = (
      <>
        <ResultHeading ref={headingRef}>The weekly prompt is off</ResultHeading>
        <p className="text-sm text-[var(--text-secondary)]">
          It has been turned off, so there is nothing to resume. Sign in to turn it on from your
          profile.
        </p>
        <ManageLink />
      </>
    );
  } else if (!prompt.paused) {
    body = (
      <>
        <ResultHeading ref={headingRef}>The weekly prompt is already on</ResultHeading>
        <p className="text-sm text-[var(--text-secondary)]">{nextLine}</p>
        <ManageLink />
      </>
    );
  } else {
    body = (
      <>
        <ResultHeading ref={headingRef}>Resume the weekly prompt?</ResultHeading>
        <p className="text-sm text-[var(--text-secondary)]">
          We paused it after four prompts in a row with no new wins. Resuming starts it again on{" "}
          {weekdayLabel(prompt.weekday)}s at {prompt.slot_time || slotTime(prompt.slot)}.
        </p>
        <form onSubmit={onConfirm}>
          <Button type="submit" loading={mutation.isPending}>
            Resume weekly prompt
          </Button>
        </form>
      </>
    );
  }

  return (
    <EmailActionShell title="Weekly prompt">
      {body}
      {error && !invalid && (
        <p
          role="alert"
          className="rounded-[var(--radius-lg)] border border-[var(--color-error)]/30 bg-[var(--color-error)]/5
            p-3 text-sm text-[var(--color-error-text)]"
        >
          {error}
        </p>
      )}
    </EmailActionShell>
  );
}
