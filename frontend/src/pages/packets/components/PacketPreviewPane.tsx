import { PacketDocument } from "@/components/packet/PacketDocument";
import type { PacketDocument as PacketDocumentData } from "@/types";

export function PacketPreviewPane({ packet }: { packet: PacketDocumentData }) {
  return (
    <div className="space-y-3">
      <div>
        <h2 className="text-sm font-semibold text-[var(--text-primary)]">Preview</h2>
        <p className="text-xs text-[var(--text-secondary)]">
          This is what your recipient sees, and what gets copied and printed.
        </p>
      </div>
      <div
        // A scrollable region must be reachable by keyboard so its content can be scrolled (WCAG 2.1.1).
        // eslint-disable-next-line jsx-a11y/no-noninteractive-tabindex
        tabIndex={0}
        role="region"
        aria-label="Packet preview"
        className="rounded-[var(--radius-lg)] border border-[var(--border-subtle)] bg-[var(--bg-base)] p-4
          focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-[var(--accent-default)]
          sm:p-6 xl:max-h-[calc(100vh-var(--topbar-height)-12rem)] xl:overflow-y-auto"
      >
        <PacketDocument packet={packet} headingLevel={3} density="compact" />
      </div>
    </div>
  );
}
