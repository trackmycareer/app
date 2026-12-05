import { Button } from "@/components/Button";
import { Notice } from "@/components/Notice";
import { formatLongDate } from "@/lib/dates";
import type { ReviewPrefillBasis } from "@/types";

/** What the review reminder link said about the period, parsed by PacketBuilder. */
export interface ReviewPrefillInfo {
  /** "January review", from the review date's month. Null when the link had none. */
  label: string | null;
  basis: ReviewPrefillBasis | null;
  /** Start date the link asked for, before any client-side cap. */
  requestedFrom: string;
  /** Start date actually used. */
  from: string;
  capped: boolean;
}

function reason(info: ReviewPrefillInfo): string {
  const from = formatLongDate(info.from);
  if (info.capped) {
    return `The suggested start, ${formatLongDate(info.requestedFrom)}, is more than 24 months ago. Packets cover up to 24 months, so the period starts on ${from}.`;
  }
  switch (info.basis) {
    case "last_packet":
      return `The period starts on ${from}, the day after your last packet for this role, and ends today.`;
    case "previous_review":
      return `No earlier packet for this role, so the period starts at your last review month, ${from}.`;
    case "role_start":
      return `This is your first review in this role, so the period starts when you joined, ${from}.`;
    default:
      return `The period starts on ${from} and ends today.`;
  }
}

interface PrefillNoticeProps {
  info: ReviewPrefillInfo;
  onChange: () => void;
}

// First thing in step 1 when the builder is opened from a review reminder. It
// names the review and why the start date was chosen; it goes once the user
// edits the period.
export function PrefillNotice({ info, onChange }: PrefillNoticeProps) {
  return (
    <Notice
      tone={info.capped ? "warning" : "info"}
      action={
        <Button type="button" variant="secondary" size="sm" className="min-h-11" onClick={onChange}>
          Change<span className="sr-only"> the period</span>
        </Button>
      }
    >
      <p>
        Set up for your{" "}
        {info.label ? <strong className="font-semibold">{info.label}</strong> : "next review"}.{" "}
        {reason(info)}
      </p>
    </Notice>
  );
}
