import { toast } from "sonner";
import { ConfirmModal } from "@/components/ConfirmModal";
import { useDeletePacketMutation } from "@/hooks/queries/usePacketsQuery";
import type { PacketSummary } from "@/types";

export function DeletePacketModal({
  packet,
  onClose,
  onDeleted,
}: {
  packet: PacketSummary | null;
  onClose: () => void;
  onDeleted?: () => void;
}) {
  const mutation = useDeletePacketMutation();
  const active = packet?.links.active ?? 0;
  const message = packet
    ? active > 0
      ? `Delete "${packet.title}"? Its ${active} active share ${active === 1 ? "link" : "links"} will stop working straight away. This cannot be undone.`
      : `Delete "${packet.title}"? This cannot be undone.`
    : "";

  return (
    <ConfirmModal
      open={!!packet}
      onClose={onClose}
      title="Delete packet"
      message={message}
      confirmLabel="Delete packet"
      loading={mutation.isPending}
      onConfirm={() => {
        if (!packet) return;
        mutation.mutate(packet.id, {
          onSuccess: () => {
            toast.success("Packet deleted");
            onClose();
            onDeleted?.();
          },
          onError: () => toast.error("Could not delete the packet. Please try again."),
        });
      }}
    />
  );
}
