import { Link } from "react-router";
import { FileTextIcon } from "@/components/icons";

const LINK =
  "inline-flex items-center justify-center rounded-[var(--radius-md)] px-4 py-2 text-sm font-medium " +
  "transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-offset-2 " +
  "focus-visible:ring-offset-[var(--bg-base)]";

export const PRIMARY_LINK =
  `${LINK} bg-[var(--button-primary-bg)] text-[var(--button-primary-text)] ` +
  "hover:bg-[var(--accent-bright)] focus-visible:ring-[var(--accent-default)]";

export const SECONDARY_LINK =
  `${LINK} border border-[var(--border-default)] bg-[var(--bg-elevated)] text-[var(--text-primary)] ` +
  "hover:bg-[var(--bg-hover)] focus-visible:ring-[var(--accent-default)]";

/** Shown instead of the list or builder when the user has no wins at all. */
export function NoWinsEmptyState() {
  return (
    <div className="py-16 text-center">
      <FileTextIcon
        width={40}
        height={40}
        className="mx-auto mb-4 text-[var(--accent-default)]"
        aria-hidden="true"
      />
      <h2 className="mb-1 text-lg font-semibold text-[var(--text-primary)]">
        Packets are built from your wins
      </h2>
      <p className="mx-auto max-w-md text-sm text-[var(--text-secondary)]">
        Record a few wins first, or import them from your CV, then come back here to build a packet.
      </p>
      <div className="mt-6 flex flex-col justify-center gap-3 sm:flex-row">
        <Link to="/wins" className={PRIMARY_LINK}>
          Record a win
        </Link>
        <Link to="/import" className={SECONDARY_LINK}>
          Import from CV
        </Link>
      </div>
    </div>
  );
}
