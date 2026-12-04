import type { RefObject } from "react";
import { Modal } from "@/components/Modal";
import { Button } from "@/components/Button";

interface ConfirmModalProps {
  open: boolean;
  onClose: () => void;
  onConfirm: () => void;
  title: string;
  message: string;
  confirmLabel?: string;
  /** Destructive by default. Use "primary" for actions that only add or link. */
  confirmVariant?: "danger" | "primary";
  loading?: boolean;
  returnFocusFallbackRef?: RefObject<HTMLElement | null>;
}

export function ConfirmModal({
  open,
  onClose,
  onConfirm,
  title,
  message,
  confirmLabel = "Delete",
  confirmVariant = "danger",
  loading = false,
  returnFocusFallbackRef,
}: ConfirmModalProps) {
  return (
    <Modal
      open={open}
      onClose={onClose}
      title={title}
      description={message}
      returnFocusFallbackRef={returnFocusFallbackRef}
    >
      <div className="flex justify-end gap-3">
        <Button variant="secondary" onClick={onClose} disabled={loading}>
          Cancel
        </Button>
        <Button variant={confirmVariant} onClick={onConfirm} loading={loading}>
          {confirmLabel}
        </Button>
      </div>
    </Modal>
  );
}
