import { forwardRef, useEffect, useRef } from "react";
import type { ReactNode, RefObject } from "react";
import { Link } from "react-router";
import { BriefcaseIcon, SpinnerIcon } from "@/components/icons";
import type { EmailActionStatus } from "@/types";

export const MANAGE_PATH = "/profile#reminders";
export const SIGN_IN_TO_MANAGE = `/login?next=${encodeURIComponent(MANAGE_PATH)}`;

export const LINK_CLASS =
  "inline-flex min-h-11 items-center font-medium text-[var(--text-primary)] underline underline-offset-2 hover:decoration-2";

/** Shared page frame for the token pages: wordmark and a single card. */
export function EmailActionShell({ title, children }: { title: string; children: ReactNode }) {
  return (
    <div className="flex min-h-screen flex-col items-center bg-[var(--bg-base)] px-4 py-12">
      <title>{title}</title>
      <meta name="robots" content="noindex, nofollow" />
      <meta name="referrer" content="no-referrer" />
      <header className="mb-8 flex items-center gap-2 text-lg font-semibold text-[var(--text-primary)]">
        <BriefcaseIcon
          width={24}
          height={24}
          className="text-[var(--accent-default)]"
          aria-hidden="true"
        />
        <span>
          trackmy<span className="text-[var(--accent-default)]">.</span>career
        </span>
      </header>
      <main
        className="w-full max-w-md space-y-4 rounded-[var(--radius-xl)] border border-[var(--border-default)]
          bg-[var(--bg-surface)] p-6 sm:p-8"
      >
        {children}
      </main>
    </div>
  );
}

/** The page's single h1. Programmatically focusable so results can be announced. */
export const ResultHeading = forwardRef<HTMLHeadingElement, { children: ReactNode }>(
  ({ children }, ref) => (
    <h1
      ref={ref}
      tabIndex={-1}
      className="text-xl font-bold tracking-[-0.5px] text-[var(--text-primary)] focus:outline-none"
    >
      {children}
    </h1>
  ),
);
ResultHeading.displayName = "ResultHeading";

export function useFocusOnChange<T>(key: T) {
  const ref = useRef<HTMLHeadingElement>(null);
  const first = useRef(true);
  useEffect(() => {
    if (first.current) {
      first.current = false;
      return;
    }
    ref.current?.focus();
  }, [key]);
  return ref;
}

export function CheckingLink() {
  return (
    <div role="status" className="flex items-center gap-2 text-sm text-[var(--text-secondary)]">
      <SpinnerIcon width={16} height={16} className="animate-spin" aria-hidden="true" />
      Checking your link…
    </div>
  );
}

export function InvalidLink({ headingRef }: { headingRef?: RefObject<HTMLHeadingElement | null> }) {
  return (
    <>
      <ResultHeading ref={headingRef}>This link does not work</ResultHeading>
      <p className="text-sm text-[var(--text-secondary)]">
        It may have been cut short when it was copied, or the account it belongs to has been
        deleted. Nothing has changed.
      </p>
      <p className="text-sm text-[var(--text-secondary)]">
        Sign in to turn reminders on or off from your profile.
      </p>
      <Link to={SIGN_IN_TO_MANAGE} className={LINK_CLASS}>
        Sign in
      </Link>
    </>
  );
}

export function ManageLink() {
  return (
    <Link to={SIGN_IN_TO_MANAGE} className={LINK_CLASS}>
      Manage all reminders
    </Link>
  );
}

export function isNotFound(error: unknown): boolean {
  return (error as { response?: { status?: number } } | null)?.response?.status === 404;
}

export function isConflict(error: unknown): boolean {
  return (error as { response?: { status?: number } } | null)?.response?.status === 409;
}

export type PromptState = EmailActionStatus["weekly_prompt"];
