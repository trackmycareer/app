import { useId, useRef, useState } from "react";
import { Button } from "@/components/Button";
import { SectionError } from "@/components/SectionError";
import { SectionLoader } from "@/components/SectionLoader";
import { ChevronDownIcon, LinkIcon } from "@/components/icons";
import type { Announce } from "@/hooks/useAnnouncer";
import { useShareLinksQuery } from "@/hooks/queries/useShareLinksQuery";
import { CARD_CLASS } from "../styles";
import { CreateShareLinkDrawer } from "./CreateShareLinkDrawer";
import { PastLinkRow, ShareLinkRow } from "./ShareLinkRow";

interface ShareLinksPanelProps {
  packetId: string;
  periodLabel: string;
  announce: Announce;
  className?: string;
}

export function ShareLinksPanel({
  packetId,
  periodLabel,
  announce,
  className = "",
}: ShareLinksPanelProps) {
  const { data: links, isLoading, isError } = useShareLinksQuery(packetId);
  const [drawerOpen, setDrawerOpen] = useState(false);
  const [pastOpen, setPastOpen] = useState(false);
  const createRef = useRef<HTMLButtonElement>(null);
  const pastId = useId();

  const active = (links ?? []).filter((l) => l.status === "active");
  const past = (links ?? []).filter((l) => l.status !== "active");

  return (
    <section aria-labelledby="share-links-heading" className={`${CARD_CLASS} p-4 ${className}`}>
      <h3 id="share-links-heading" className="text-sm font-semibold text-[var(--text-primary)]">
        Share links
      </h3>
      <p className="mt-1 text-sm text-[var(--text-secondary)]">
        Give each person their own link so you can see whether it was opened and stop it on its own.
        Anyone with a link can read this packet until it expires or you revoke it.
      </p>
      <Button
        ref={createRef}
        variant="secondary"
        size="sm"
        className="mt-3 touch:min-h-11"
        icon={<LinkIcon width={16} height={16} aria-hidden="true" />}
        // The drawer needs the active link count to apply the 20 link limit, so it
        // only opens once the links have loaded.
        loading={isLoading}
        onClick={() => setDrawerOpen(true)}
      >
        Create share link
      </Button>

      {isLoading && <SectionLoader label="share links" />}
      {isError && (
        <div className="mt-3">
          <SectionError message="Could not load share links." />
        </div>
      )}

      {links && links.length === 0 && (
        <p className="mt-3 text-xs text-[var(--text-secondary)]">No share links yet.</p>
      )}

      {active.length > 0 && (
        <ul aria-labelledby="share-links-heading" className="mt-4 space-y-3">
          {active.map((link) => (
            <ShareLinkRow
              key={link.id}
              link={link}
              packetId={packetId}
              announce={announce}
              onRevoked={() => requestAnimationFrame(() => createRef.current?.focus())}
            />
          ))}
        </ul>
      )}

      {past.length > 0 && (
        <div className="mt-4">
          <button
            type="button"
            aria-expanded={pastOpen}
            aria-controls={pastId}
            onClick={() => setPastOpen(!pastOpen)}
            className="flex min-h-11 items-center gap-1.5 rounded-[var(--radius-md)] text-sm font-medium
              text-[var(--text-secondary)] hover:text-[var(--text-primary)] focus-visible:outline-none
              focus-visible:ring-2 focus-visible:ring-[var(--accent-default)]"
          >
            <ChevronDownIcon
              width={16}
              height={16}
              className={`transition-transform ${pastOpen ? "" : "-rotate-90"}`}
              aria-hidden="true"
            />
            Past links ({past.length})
          </button>
          <ul id={pastId} hidden={!pastOpen} className="mt-2 space-y-3">
            {past.map((link) => (
              <PastLinkRow key={link.id} link={link} />
            ))}
          </ul>
        </div>
      )}

      <CreateShareLinkDrawer
        open={drawerOpen}
        onClose={() => setDrawerOpen(false)}
        packetId={packetId}
        periodLabel={periodLabel}
        announce={announce}
        activeCount={active.length}
      />
    </section>
  );
}
