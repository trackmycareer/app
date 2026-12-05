import { useState } from "react";
import type { FormEvent } from "react";
import { useParams } from "react-router";
import { Button } from "@/components/Button";
import {
  useEmailActionMutation,
  useEmailActionStatusQuery,
} from "@/hooks/queries/useEmailActionQuery";
import { formatPromptShort, weekdayLabel } from "@/lib/reminders";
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

type Phase = "confirm" | "turnedOff" | "backOn";

export default function UnsubscribePage() {
  const { token = "" } = useParams<{ token: string }>();
  const status = useEmailActionStatusQuery(token);
  const mutation = useEmailActionMutation(token);
  const [phase, setPhase] = useState<Phase>("confirm");
  const [error, setError] = useState<string | null>(null);
  const [invalid, setInvalid] = useState(false);
  const headingRef = useFocusOnChange(`${phase}-${invalid}`);

  const act = (action: "turn_off" | "turn_on", next: Phase) => {
    setError(null);
    mutation.mutate(action, {
      onSuccess: () => setPhase(next),
      onError: (err) => {
        if (isNotFound(err)) setInvalid(true);
        else if (isConflict(err))
          setError(
            "We could not turn it back on from this link. Sign in to turn it on from your profile.",
          );
        else setError("Something went wrong and nothing has changed. Try again.");
      },
    });
  };

  const onConfirm = (e: FormEvent) => {
    e.preventDefault();
    act("turn_off", "turnedOff");
  };

  const prompt = status.data?.weekly_prompt;
  const day = prompt ? weekdayLabel(prompt.weekday) : "weekly";

  let body;
  if (status.isLoading) {
    body = <CheckingLink />;
  } else if (invalid || status.isError || !prompt) {
    body = <InvalidLink headingRef={headingRef} />;
  } else if (phase === "turnedOff") {
    body = (
      <>
        <ResultHeading ref={headingRef}>Weekly prompt turned off</ResultHeading>
        <p className="text-sm text-[var(--text-secondary)]">
          You will not get the {day} email again. Your other reminders have not changed.
        </p>
        <div className="flex flex-wrap items-center gap-4">
          <Button
            variant="secondary"
            onClick={() => act("turn_on", "backOn")}
            loading={mutation.isPending}
          >
            Undo
          </Button>
          <ManageLink />
        </div>
      </>
    );
  } else if (phase === "backOn") {
    body = (
      <>
        <ResultHeading ref={headingRef}>Weekly prompt is back on</ResultHeading>
        <p className="text-sm text-[var(--text-secondary)]">
          {prompt.next_prompt_at
            ? `Next one: ${formatPromptShort(prompt.next_prompt_at, prompt.timezone)}.`
            : "You will get it on your chosen day."}
        </p>
        <ManageLink />
      </>
    );
  } else if (!prompt.enabled) {
    body = (
      <>
        <ResultHeading ref={headingRef}>The weekly prompt is already off</ResultHeading>
        <p className="text-sm text-[var(--text-secondary)]">
          You will not get the weekly email. Nothing has changed.
        </p>
        <ManageLink />
      </>
    );
  } else {
    body = (
      <>
        <ResultHeading ref={headingRef}>Turn off the weekly prompt?</ResultHeading>
        <p className="text-sm text-[var(--text-secondary)]">
          We will stop the {day} email. Certificate and review reminders are separate and keep
          going.
        </p>
        <form onSubmit={onConfirm}>
          <Button type="submit" loading={mutation.isPending}>
            Turn off weekly prompt
          </Button>
        </form>
        <p className="text-xs text-[var(--text-secondary)]">
          Mail apps with a built in unsubscribe button skip this page.
        </p>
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
