import { useEffect, useRef, useState } from "react";
import { Link, useLocation, useNavigate, useParams } from "react-router";
import { isAxiosError } from "axios";
import { Topbar } from "@/components/Topbar";
import { Button } from "@/components/Button";
import { LiveRegion } from "@/components/LiveRegion";
import { Notice } from "@/components/Notice";
import { SectionError } from "@/components/SectionError";
import { Skeleton } from "@/components/skeletons/Skeleton";
import { CardSkeleton } from "@/components/skeletons/CardSkeleton";
import { ChevronRightIcon, PencilIcon } from "@/components/icons";
import { PacketDocument } from "@/components/packet/PacketDocument";
import { useAnnouncer } from "@/hooks/useAnnouncer";
import { usePacketQuery } from "@/hooks/queries/usePacketsQuery";
import { formatDateRange, formatTimestampDate } from "@/lib/dates";
import { useAuthStore } from "@/stores/auth";
import { driftMessage, hasDrift } from "./copy";
import { DeletePacketModal } from "./components/DeletePacketModal";
import { MetaLine } from "./components/MetaLine";
import { PacketActions } from "./components/PacketActions";
import { packetMeta } from "./components/PacketRow";
import { ShareLinksPanel } from "./components/ShareLinksPanel";
import { SECONDARY_LINK } from "./components/NoWinsEmptyState";
import { PacketNotFound } from "./PacketNotFound";

const TEXT_LINK = "text-sm font-medium text-[var(--text-primary)] underline underline-offset-2";

export default function PacketDetail() {
  const { id = "" } = useParams<{ id: string }>();
  const navigate = useNavigate();
  const location = useLocation();
  const senderName = useAuthStore((s) => s.user?.name ?? "");
  const { data: packet, isLoading, isError, error } = usePacketQuery(id);
  const { message, announce } = useAnnouncer();
  const [deleteOpen, setDeleteOpen] = useState(false);
  const headingRef = useRef<HTMLHeadingElement>(null);

  useEffect(() => {
    if (!packet) return;
    const previous = document.title;
    document.title = `${packet.title} · Review packets · trackmy.career`;
    return () => {
      document.title = previous;
    };
  }, [packet]);

  // After a save the builder sends us here; put focus on the page heading once.
  // Later refetches (share link changes, window focus) must not pull focus back.
  const focusHeading = (location.state as { focusHeading?: boolean } | null)?.focusHeading;
  const headingFocused = useRef(false);
  useEffect(() => {
    if (packet && focusHeading && !headingFocused.current) {
      headingFocused.current = true;
      headingRef.current?.focus();
    }
  }, [packet, focusHeading]);

  if (isLoading) {
    return (
      <>
        <Topbar title="Review packets" />
        <div className="mx-auto max-w-6xl space-y-4 p-4 lg:p-6" role="status">
          <span className="sr-only">Loading packet...</span>
          <Skeleton className="h-6 w-64" />
          <Skeleton className="h-4 w-80" />
          <div className="grid gap-6 lg:grid-cols-[minmax(0,1fr)_20rem]">
            <CardSkeleton />
            <CardSkeleton />
          </div>
        </div>
      </>
    );
  }

  if (isError || !packet) {
    const notFound = isAxiosError(error) && error.response?.status === 404;
    return (
      <>
        <Topbar title="Review packets" />
        <div className="mx-auto max-w-6xl p-4 lg:p-6">
          {notFound ? (
            <PacketNotFound />
          ) : (
            <SectionError message="Could not load this packet. Please try again later." />
          )}
        </div>
      </>
    );
  }

  const doc = packet.document;
  const period = formatDateRange(doc.period_start, doc.period_end);
  const printed = new Date().toLocaleDateString("en-GB", {
    day: "numeric",
    month: "long",
    year: "numeric",
  });

  return (
    <>
      <Topbar title="Review packets" />
      <LiveRegion message={message} />
      <div className="mx-auto max-w-6xl space-y-6 p-4 lg:p-6 print:max-w-none print:p-0">
        <header className="space-y-3 print:hidden">
          <Link
            to="/packets"
            className="inline-flex min-h-6 items-center gap-1 text-sm text-[var(--text-secondary)] hover:text-[var(--text-primary)] touch:min-h-11"
          >
            <ChevronRightIcon width={14} height={14} className="rotate-180" aria-hidden="true" />
            Review packets
          </Link>
          <div className="flex flex-col gap-3 sm:flex-row sm:items-start sm:justify-between">
            <div className="min-w-0">
              <h2
                ref={headingRef}
                tabIndex={-1}
                className="text-xl font-semibold tracking-[-0.3px] text-[var(--text-primary)] focus:outline-none"
              >
                {packet.title}
              </h2>
              <p className="mt-1 text-sm text-[var(--text-secondary)]">{packetMeta(packet)}</p>
              <p className="text-sm text-[var(--text-secondary)]">
                <MetaLine
                  parts={[
                    `Created ${formatTimestampDate(packet.created_at)}`,
                    packet.content_updated_at &&
                      `Updated ${formatTimestampDate(packet.content_updated_at)}`,
                  ]}
                />
              </p>
            </div>
            <Link
              to={`/packets/${packet.id}/edit`}
              className={`${SECONDARY_LINK} shrink-0 gap-1.5 px-3 py-1.5`}
            >
              <PencilIcon width={16} height={16} aria-hidden="true" />
              Edit packet
            </Link>
          </div>
          {packet.role_deleted && (
            <Notice
              tone="warning"
              action={
                <Link
                  to={`/packets/${packet.id}/edit`}
                  state={{ focusRole: true }}
                  className={TEXT_LINK}
                >
                  Choose a role
                </Link>
              }
            >
              The role this packet was limited to has been deleted. Choose a role or include all
              wins.
            </Notice>
          )}
          {hasDrift(packet.drift) && (
            <Notice
              tone="info"
              action={
                <Link to={`/packets/${packet.id}/edit?refresh=1`} className={TEXT_LINK}>
                  Review changes
                </Link>
              }
            >
              {driftMessage(packet.drift)}
            </Notice>
          )}
        </header>

        <div
          className="grid gap-6 lg:grid-cols-[minmax(0,1fr)_20rem] lg:grid-rows-[auto_auto_1fr]
            lg:[grid-template-areas:'doc_actions'_'doc_links'_'doc_delete'] print:block"
        >
          <PacketActions
            document={doc}
            announce={announce}
            className="lg:sticky lg:top-[calc(var(--topbar-height)+1.5rem)] lg:z-10 lg:self-start
              lg:[grid-area:actions] print:hidden"
          />
          <div
            className="rounded-[var(--radius-lg)] border border-[var(--border-subtle)] bg-[var(--bg-base)]
              p-4 sm:p-6 lg:[grid-area:doc] print:border-0 print:p-0"
          >
            <PacketDocument
              packet={doc}
              headingLevel={2}
              density="compact"
              showTitle={false}
              printFooter={`${senderName || doc.sender_name} · ${doc.title} · ${period} · Printed ${printed}`}
            />
          </div>
          <ShareLinksPanel
            packetId={packet.id}
            periodLabel={period}
            announce={announce}
            className="lg:[grid-area:links] print:hidden"
          />
          <div className="lg:[grid-area:delete] print:hidden">
            <Button
              variant="ghost"
              size="sm"
              className="touch:min-h-11 hover:!bg-transparent hover:!text-[var(--color-error)]"
              onClick={() => setDeleteOpen(true)}
            >
              Delete packet
            </Button>
          </div>
        </div>
      </div>
      <DeletePacketModal
        packet={deleteOpen ? packet : null}
        onClose={() => setDeleteOpen(false)}
        onDeleted={() => navigate("/packets")}
      />
    </>
  );
}
