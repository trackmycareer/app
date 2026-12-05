import { Fragment } from "react";
import type { SearchSegment } from "@/types";

// Tint, weight and underline together, so a match never relies on colour alone.
const MARK =
  "rounded-[2px] bg-[var(--accent-default)]/18 font-semibold text-inherit underline " +
  "decoration-[var(--accent-text)] decoration-1 underline-offset-2";

/** Renders server segments as plain text nodes and <mark>. Never parses HTML. */
export function HighlightedText({ segments }: { segments: SearchSegment[] }) {
  return (
    <>
      {segments.map((segment, i) =>
        segment.match ? (
          <mark key={i} className={MARK}>
            {segment.text}
          </mark>
        ) : (
          <Fragment key={i}>{segment.text}</Fragment>
        ),
      )}
    </>
  );
}
