import { useEffect, useRef } from "react";
import { Button } from "@/components/Button";
import { LiveRegion } from "@/components/LiveRegion";
import { useAnnouncer } from "@/hooks/useAnnouncer";

interface FormActionBarProps {
  dirty: boolean;
  saving: boolean;
  mode: "edit" | "create";
  // Primary button label in create mode. Edit mode always reads "Save changes".
  submitLabel?: string;
  onDiscard?: () => void;
  onCancel?: () => void;
  message?: string;
}

// The form's action row. With unsaved changes it sticks to the bottom of the
// viewport so Save is always in reach; it must be the last child of the <form>
// so the sticky bar stays within the form.
export function FormActionBar({
  dirty,
  saving,
  mode,
  submitLabel = "Save",
  onDiscard,
  onCancel,
  message = "You have unsaved changes",
}: FormActionBarProps) {
  const barRef = useRef<HTMLDivElement>(null);
  const { message: announcement, announce } = useAnnouncer();
  // Announced once per round of editing. It re-arms only on Discard or when a
  // save starts, so undoing a change back to the original and typing again does
  // not repeat it.
  const announced = useRef(false);
  const focusAfterDiscard = useRef(false);

  useEffect(() => {
    if (dirty && !announced.current) {
      announced.current = true;
      announce(message);
    }
  }, [dirty, message, announce]);

  useEffect(() => {
    if (saving) announced.current = false;
  }, [saving]);

  // Discard unmounts its own button, so focus goes to the button that takes its
  // place (Cancel, or Save when there is none) once the form has reverted. This
  // keeps the user where they were rather than jumping up the page.
  useEffect(() => {
    if (!dirty && focusAfterDiscard.current) {
      focusAfterDiscard.current = false;
      barRef.current?.querySelector<HTMLButtonElement>("button")?.focus();
    }
  }, [dirty]);

  // Keeps focused fields clear of the sticky bar while the window scrolls.
  useEffect(() => {
    if (!dirty) return;
    // Sized for the bar when it wraps to two rows on narrow screens.
    document.documentElement.classList.add("scroll-pb-32");
    return () => document.documentElement.classList.remove("scroll-pb-32");
  }, [dirty]);

  const handleDiscard = () => {
    announced.current = false;
    focusAfterDiscard.current = true;
    onDiscard?.();
    announce("Changes discarded");
  };

  const showDiscard = mode === "edit" && dirty && !!onDiscard;

  return (
    <div
      ref={barRef}
      className={`-mx-3 flex flex-wrap items-center justify-end gap-3 rounded-[var(--radius-lg)] border px-3
        py-3 transition-[background-color,border-color,box-shadow] duration-200
        motion-reduce:transition-none print:hidden ${
          dirty
            ? `sticky bottom-3 z-20 border-[var(--border-default)] bg-[var(--bg-surface)] shadow-lg
              shadow-stone-900/10 dark:border-[var(--border-strong)] dark:shadow-black/40
              [@media(max-height:30rem)]:static`
            : "border-transparent bg-transparent shadow-none"
        }`}
    >
      {dirty && (
        <div className="mr-auto flex min-w-0 items-center gap-2 text-sm text-[var(--text-secondary)]">
          <span
            aria-hidden="true"
            className="size-2 shrink-0 rounded-full bg-[var(--accent-warm)]"
          />
          <span className="hidden truncate sm:inline">{message}</span>
          <span className="truncate sm:hidden">Unsaved</span>
        </div>
      )}
      {showDiscard ? (
        <Button type="button" variant="secondary" onClick={handleDiscard} disabled={saving}>
          Discard
        </Button>
      ) : (
        onCancel && (
          <Button type="button" variant="secondary" onClick={onCancel} disabled={saving}>
            Cancel
          </Button>
        )
      )}
      <Button type="submit" loading={saving}>
        {mode === "edit" ? "Save changes" : submitLabel}
      </Button>
      <LiveRegion message={announcement} />
    </div>
  );
}
