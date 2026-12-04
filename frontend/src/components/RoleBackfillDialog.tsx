import type { RefObject } from "react";
import { toast } from "sonner";
import { ConfirmModal } from "@/components/ConfirmModal";
import { useRoleBackfillMutation } from "@/hooks/queries/useWinsQuery";
import type { RoleBackfillPreview, RoleBackfillResult } from "@/types";

function wins(count: number): string {
  return `${count} ${count === 1 ? "win" : "wins"}`;
}

/** Label for a button that opens the dialog, e.g. "Link 31 wins to roles". */
export function backfillLabel(linkable: number): string {
  return linkable === 1 ? "Link 1 win to a role" : `Link ${linkable} wins to roles`;
}

function description({ linkable, ambiguous }: RoleBackfillPreview): string {
  const lead = `Link ${wins(linkable)} to the role that covers ${linkable === 1 ? "its" : "their"} date?`;
  const skipped =
    ambiguous > 0
      ? ` ${wins(ambiguous)} ${ambiguous === 1 ? "falls" : "fall"} in more than one role and ${
          ambiguous === 1 ? "stays" : "stay"
        } unlinked.`
      : "";
  return `${lead}${skipped} Wins that already have a role are not changed.`;
}

function successMessage({ linked }: RoleBackfillResult): string {
  if (linked === 0) return "No wins needed linking.";
  return linked === 1 ? "Linked 1 win to a role." : `Linked ${linked} wins to roles.`;
}

interface RoleBackfillDialogProps {
  open: boolean;
  onClose: () => void;
  preview: RoleBackfillPreview | undefined;
  /**
   * Focused after a successful link when the button that opened the dialog has
   * gone, which happens once nothing is left to link.
   */
  fallbackFocusRef: RefObject<HTMLElement | null>;
  onLinked?: (result: RoleBackfillResult) => void;
}

/**
 * Confirms linking every unlinked win to the single role that covers its date.
 * Render it outside whatever shows the trigger, because the trigger can unmount
 * while the dialog is open once the refreshed counts arrive.
 */
export function RoleBackfillDialog({
  open,
  onClose,
  preview,
  fallbackFocusRef,
  onLinked,
}: RoleBackfillDialogProps) {
  const mutation = useRoleBackfillMutation();

  const handleConfirm = () => {
    mutation.mutate(undefined, {
      onSuccess: (result) => {
        toast.success(successMessage(result));
        onLinked?.(result);
        onClose();
      },
      onError: () => {
        toast.error("Could not link your wins to roles. Please try again.");
      },
    });
  };

  return (
    <ConfirmModal
      open={open && !!preview}
      onClose={() => {
        if (!mutation.isPending) onClose();
      }}
      onConfirm={handleConfirm}
      title="Link wins to roles?"
      message={preview ? description(preview) : ""}
      confirmLabel={preview ? `Link ${wins(preview.linkable)}` : "Link wins"}
      confirmVariant="primary"
      loading={mutation.isPending}
      returnFocusFallbackRef={fallbackFocusRef}
    />
  );
}
