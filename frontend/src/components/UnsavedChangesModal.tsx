import { useRef } from "react";
import type { Blocker } from "react-router";
import { Button } from "@/components/Button";
import { Modal } from "@/components/Modal";

interface UnsavedChangesModalProps {
  blocker: Blocker;
  description?: string;
}

export function UnsavedChangesModal({
  blocker,
  description = "Your changes have not been saved.",
}: UnsavedChangesModalProps) {
  // Stay is the safe choice, so it takes focus when the dialog opens.
  const stayRef = useRef<HTMLButtonElement>(null);

  return (
    <Modal
      open={blocker.state === "blocked"}
      onClose={() => blocker.reset?.()}
      title="Leave without saving?"
      initialFocusRef={stayRef}
      description={description}
    >
      <div className="flex justify-end gap-3">
        <Button ref={stayRef} type="button" variant="secondary" onClick={() => blocker.reset?.()}>
          Stay
        </Button>
        <Button type="button" variant="danger" onClick={() => blocker.proceed?.()}>
          Leave without saving
        </Button>
      </div>
    </Modal>
  );
}
