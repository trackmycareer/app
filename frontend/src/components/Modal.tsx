import { useEffect, useRef, useCallback, useId } from "react";
import type { ReactNode, RefObject } from "react";
import { createPortal } from "react-dom";
import { CloseIcon } from "@/components/icons";

interface ModalProps {
  open: boolean;
  onClose: () => void;
  title: string;
  // Short explanatory text, read out with the title when the dialog opens. Leave
  // it out for dialogs whose body is a form, so the fields are not read as prose.
  description?: ReactNode;
  children: ReactNode;
  // Element to focus when the modal opens. Defaults to the first button or input.
  initialFocusRef?: RefObject<HTMLElement | null>;
  // Focused on close when the element that opened the modal has since left the
  // page, so focus does not fall to the document body.
  returnFocusFallbackRef?: RefObject<HTMLElement | null>;
}

export function Modal({
  open,
  onClose,
  title,
  description,
  children,
  initialFocusRef,
  returnFocusFallbackRef,
}: ModalProps) {
  const dialogRef = useRef<HTMLDivElement>(null);
  const overlayRef = useRef<HTMLDivElement>(null);
  const previousActiveElement = useRef<Element | null>(null);
  const titleId = useId();
  const descriptionId = useId();

  const handleKeyDown = useCallback(
    (e: KeyboardEvent) => {
      if (e.key === "Escape") onClose();
    },
    [onClose],
  );

  useEffect(() => {
    if (!open || !dialogRef.current) return;

    const dialog = dialogRef.current;
    const handleTab = (e: KeyboardEvent) => {
      if (e.key !== "Tab") return;

      const focusable = dialog.querySelectorAll<HTMLElement>(
        'button, [href], input, select, textarea, [tabindex]:not([tabindex="-1"])',
      );
      if (focusable.length === 0) return;

      const first = focusable[0];
      const last = focusable[focusable.length - 1];

      if (e.shiftKey && document.activeElement === first) {
        e.preventDefault();
        last.focus();
      } else if (!e.shiftKey && document.activeElement === last) {
        e.preventDefault();
        first.focus();
      }
    };

    dialog.addEventListener("keydown", handleTab);
    return () => dialog.removeEventListener("keydown", handleTab);
  }, [open]);

  // Keyed on `open` alone so a new onClose identity on re-render does not
  // restore focus out of the dialog and back in again.
  useEffect(() => {
    if (!open) return;
    previousActiveElement.current = document.activeElement;
    document.body.style.overflow = "hidden";
    const raf = requestAnimationFrame(() => {
      const target =
        initialFocusRef?.current ?? dialogRef.current?.querySelector<HTMLElement>("button, input");
      target?.focus();
    });
    return () => {
      cancelAnimationFrame(raf);
      document.body.style.overflow = "";
      const prev = previousActiveElement.current;
      if (prev instanceof HTMLElement && prev.isConnected) {
        prev.focus();
      } else {
        // The fallback is read at close on purpose: it must be the node on the page now.
        // eslint-disable-next-line react-hooks/exhaustive-deps
        returnFocusFallbackRef?.current?.focus();
      }
    };
    // The focus refs are stable ref objects; reading them only on open and close is intended.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [open]);

  useEffect(() => {
    if (!open) return;
    document.addEventListener("keydown", handleKeyDown);
    return () => document.removeEventListener("keydown", handleKeyDown);
  }, [open, handleKeyDown]);

  if (!open) return null;

  return createPortal(
    <div
      ref={overlayRef}
      className="animate-fade-in fixed inset-0 z-50 flex items-center justify-center bg-black/60 p-4"
      onClick={(e) => {
        if (e.target === overlayRef.current) onClose();
      }}
      role="presentation"
    >
      <div
        ref={dialogRef}
        role="dialog"
        aria-modal="true"
        aria-labelledby={titleId}
        aria-describedby={description ? descriptionId : undefined}
        className="animate-scale-in w-full max-w-lg rounded-[var(--radius-xl)] border
          border-[var(--border-default)] bg-[var(--bg-surface)] shadow-xl"
      >
        <div
          className="flex items-center justify-between border-b border-[var(--border-subtle)]
            px-5 py-4"
        >
          <h2 id={titleId} className="text-lg font-semibold text-[var(--text-primary)]">
            {title}
          </h2>
          <button
            onClick={onClose}
            className="flex items-center justify-center rounded-[var(--radius-sm)] p-2 min-h-11 min-w-11
              text-[var(--text-tertiary)] transition-colors hover:bg-[var(--bg-hover)]
              hover:text-[var(--text-primary)]"
            aria-label="Close"
          >
            <CloseIcon width={18} height={18} />
          </button>
        </div>
        <div className="p-5">
          {description && (
            <p id={descriptionId} className="mb-6 text-sm text-[var(--text-secondary)]">
              {description}
            </p>
          )}
          {children}
        </div>
      </div>
    </div>,
    document.body,
  );
}
