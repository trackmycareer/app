import { useRef } from "react";
import { Button } from "@/components/Button";
import { CheckIcon } from "@/components/icons";

interface SaveFeedbackProps {
  saved: string;
  error: string | null;
  onRetry?: () => void;
  retrying?: boolean;
}

// The polite status is always mounted so screen readers pick up the change; the
// alert is inserted on failure, which is what makes it announce.
export function SaveFeedback({ saved, error, onRetry, retrying }: SaveFeedbackProps) {
  // Retrying clears the alert, and "Try again" with it. Focus waits on the status
  // so it is not dropped to the page, and the outcome is announced from there.
  const statusRef = useRef<HTMLParagraphElement>(null);
  const retry = () => {
    statusRef.current?.focus();
    onRetry?.();
  };

  return (
    <>
      <p
        ref={statusRef}
        role="status"
        tabIndex={-1}
        className="flex min-h-5 items-center gap-1.5 text-sm font-medium text-[var(--color-success-text)]
          focus:outline-none"
      >
        {saved && (
          <>
            <CheckIcon width={16} height={16} aria-hidden="true" />
            {saved}
          </>
        )}
      </p>
      {error && (
        <div
          role="alert"
          className="flex flex-col gap-2 rounded-[var(--radius-lg)] border border-[var(--color-error)]/30
            bg-[var(--color-error)]/5 p-3 text-sm text-[var(--color-error-text)] sm:flex-row
            sm:items-center sm:justify-between"
        >
          <span>{error}</span>
          {onRetry && (
            <Button variant="secondary" size="sm" onClick={retry} loading={retrying}>
              Try again
            </Button>
          )}
        </div>
      )}
    </>
  );
}
