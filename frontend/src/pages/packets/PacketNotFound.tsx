import { Link } from "react-router";

export function PacketNotFound() {
  return (
    <div className="py-16 text-center">
      <h2 className="mb-1 text-lg font-semibold text-[var(--text-primary)]">Packet not found</h2>
      <p className="text-sm text-[var(--text-secondary)]">It may have been deleted.</p>
      <Link
        to="/packets"
        className="mt-4 inline-block text-sm font-medium text-[var(--accent-text)] underline underline-offset-2"
      >
        Back to review packets
      </Link>
    </div>
  );
}
