import { useEffect } from "react";
import { useUIStore } from "@/stores/ui";
import { isApplePlatform } from "@/lib/search";

export const SEARCH_MODAL_ID = "search";
export const SEARCH_INPUT_ID = "search-palette-input";

function isEditableTarget(target: EventTarget | null): boolean {
  if (!(target instanceof Element)) return false;
  return !!target.closest(
    'input, textarea, select, [contenteditable]:not([contenteditable="false"])',
  );
}

function anotherDialogIsOpen(): boolean {
  return !!document.querySelector('[role="dialog"][aria-modal="true"], [role="alertdialog"]');
}

/**
 * Cmd+K on Apple platforms, Ctrl+K elsewhere. Never fires inside another text
 * field, select or editable area, nor over another modal dialog. Registered once
 * in App.
 */
export function useSearchShortcut() {
  useEffect(() => {
    const apple = isApplePlatform();

    const handler = (e: KeyboardEvent) => {
      if (typeof e.key !== "string" || e.key.toLowerCase() !== "k") return;
      const modifier = apple ? e.metaKey && !e.ctrlKey : e.ctrlKey && !e.metaKey;
      if (!modifier || e.altKey || e.shiftKey) return;
      if (e.isComposing || e.repeat) return;

      const { modals, openModal } = useUIStore.getState();
      const input = document.getElementById(SEARCH_INPUT_ID);

      // Already open: select the query so the next keystroke replaces it.
      if (modals[SEARCH_MODAL_ID]) {
        if (input instanceof HTMLInputElement) {
          e.preventDefault();
          input.focus();
          input.select();
        }
        return;
      }

      if (isEditableTarget(e.target)) return;
      if (anotherDialogIsOpen()) return;

      // Only now, so the browser keeps Ctrl+K for its own search bar otherwise.
      e.preventDefault();
      openModal(SEARCH_MODAL_ID);
    };

    window.addEventListener("keydown", handler);
    return () => window.removeEventListener("keydown", handler);
  }, []);
}
