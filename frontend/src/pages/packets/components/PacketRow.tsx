import { Link } from "react-router";
import { Button } from "@/components/Button";
import { StatusPill } from "@/components/StatusPill";
import { formatDateRange, formatTimestampDate } from "@/lib/dates";
import type { PacketSummary } from "@/types";
import { templateName } from "../templates";
import { plural } from "../styles";
import { MetaLine } from "./MetaLine";

const GHOST_LINK =
  "inline-flex items-center justify-center rounded-[var(--radius-md)] px-3 py-1.5 text-sm font-medium " +
  "text-[var(--text-secondary)] transition-colors hover:bg-[var(--bg-hover)] hover:text-[var(--text-primary)] " +
  "focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-[var(--accent-default)] " +
  "focus-visible:ring-offset-2 focus-visible:ring-offset-[var(--bg-base)] touch:min-h-11";

export function SharePills({ packet }: { packet: PacketSummary }) {
  const { active, expired, revoked } = packet.links;
  return (
    <div className="flex flex-wrap gap-2">
      {active > 0 ? (
        <StatusPill tone="active">
          Shared, {plural(active, "active link", "active links")}
        </StatusPill>
      ) : expired + revoked > 0 ? (
        <StatusPill tone="neutral">Links expired or revoked</StatusPill>
      ) : (
        <StatusPill tone="neutral">Not shared</StatusPill>
      )}
      {packet.any_active_opened && <StatusPill tone="info">Opened</StatusPill>}
      {packet.drift_count > 0 && <StatusPill tone="attention">Your wins have changed</StatusPill>}
    </div>
  );
}

/** Owner-only meta line. The role limit must never reach the shared view. */
export function packetMeta(packet: PacketSummary) {
  return (
    <MetaLine
      parts={[
        formatDateRange(packet.period_start, packet.period_end),
        templateName(packet.template),
        plural(packet.item_count, "item", "items"),
        packet.role_deleted
          ? "Limited to a deleted role"
          : packet.role_label && `Wins from ${packet.role_label} only`,
      ]}
    />
  );
}

export function PacketRow({
  packet,
  index,
  onDelete,
}: {
  packet: PacketSummary;
  index: number;
  onDelete: (packet: PacketSummary) => void;
}) {
  return (
    <li
      className="animate-fade-in-up rounded-[var(--radius-lg)] border border-[var(--border-subtle)]
        bg-[var(--bg-surface)] p-4 transition-colors hover:border-[var(--border-default)]"
      style={{ animationDelay: `${index * 50}ms` }}
    >
      <h3 className="font-medium text-[var(--text-primary)]">
        <Link to={`/packets/${packet.id}`} className="underline-offset-2 hover:underline">
          {packet.title}
        </Link>
      </h3>
      <p className="mt-1 text-xs text-[var(--text-secondary)]">{packetMeta(packet)}</p>
      <p className="text-xs text-[var(--text-secondary)]">
        {packet.content_updated_at
          ? `Updated ${formatTimestampDate(packet.content_updated_at)}`
          : `Created ${formatTimestampDate(packet.created_at)}`}
      </p>
      <div className="mt-3 flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
        <SharePills packet={packet} />
        <div className="flex gap-1">
          <Link
            to={`/packets/${packet.id}`}
            className={GHOST_LINK}
            aria-label={`Open ${packet.title}`}
          >
            Open
          </Link>
          <Button
            variant="ghost"
            size="sm"
            className="touch:min-h-11"
            aria-label={`Delete ${packet.title}`}
            onClick={() => onDelete(packet)}
          >
            Delete
          </Button>
        </div>
      </div>
    </li>
  );
}
