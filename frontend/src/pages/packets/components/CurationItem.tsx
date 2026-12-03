import { useEffect, useId, useRef, useState } from "react";
import type { ReactNode } from "react";
import { Button } from "@/components/Button";
import { StatusPill } from "@/components/StatusPill";
import { PlusIcon, StarIcon } from "@/components/icons";
import type { ItemFlag } from "../builderTypes";
import { TEXTAREA_CLASS } from "../styles";

const NOTE_MAX = 500;

interface CurationItemProps {
  title: string;
  meta: ReactNode;
  included: boolean;
  onToggle: () => void;
  flag?: ItemFlag;
  /** Wins only. `undefined` hides the description line entirely. */
  description?: string | null;
  highlight?: { pressed: boolean; limitReached: boolean; onToggle: () => void };
  note?: { value: string; onChange: (value: string) => void };
}

const FLAG: Record<Exclude<ItemFlag, null>, { tone: "attention" | "info"; label: string }> = {
  deleted: { tone: "attention", label: "No longer in your wins" },
  updated: { tone: "info", label: "Updated" },
  new: { tone: "info", label: "New" },
};

function NoteEditor({
  title,
  value,
  onChange,
  hidden,
}: {
  title: string;
  value: string;
  onChange: (value: string) => void;
  hidden: boolean;
}) {
  const [open, setOpen] = useState(false);
  const fieldId = useId();
  const helpId = useId();
  const areaRef = useRef<HTMLTextAreaElement>(null);

  useEffect(() => {
    if (open) areaRef.current?.focus();
  }, [open]);

  const hasNote = value.trim().length > 0;

  return (
    <div className={hidden ? "hidden" : "mt-2"}>
      {hasNote && !open && (
        <p className="mb-1 whitespace-pre-line text-sm text-[var(--text-primary)]">{value}</p>
      )}
      <Button
        type="button"
        variant="ghost"
        size="sm"
        aria-expanded={open}
        aria-controls={fieldId}
        aria-label={`${hasNote ? "Edit note" : "Add a note"} for ${title}`}
        icon={<PlusIcon width={14} height={14} aria-hidden="true" />}
        onClick={() => setOpen(!open)}
        className="-ml-3 touch:min-h-11"
      >
        {hasNote ? "Edit note" : "Add a note"}
      </Button>
      <div hidden={!open} className="mt-1">
        <label htmlFor={fieldId} className="text-xs font-medium text-[var(--text-secondary)]">
          Note for this packet
        </label>
        <textarea
          ref={areaRef}
          id={fieldId}
          rows={2}
          maxLength={NOTE_MAX}
          value={value}
          onChange={(e) => onChange(e.target.value)}
          aria-describedby={helpId}
          className={`mt-1 ${TEXTAREA_CLASS}`}
        />
        <p id={helpId} className="text-xs text-[var(--text-secondary)]">
          Only saved in this packet. {value.length} of {NOTE_MAX}
        </p>
      </div>
    </div>
  );
}

export function CurationItem({
  title,
  meta,
  included,
  onToggle,
  flag = null,
  description,
  highlight,
  note,
}: CurationItemProps) {
  const flagInfo = flag ? FLAG[flag] : null;
  let descriptionNode: ReactNode = null;
  if (description !== undefined) {
    descriptionNode = description ? (
      <p className="mt-1 line-clamp-2 text-sm text-[var(--text-secondary)]">{description}</p>
    ) : (
      <p className="mt-1 text-xs italic text-[var(--text-secondary)]">No description</p>
    );
  }

  return (
    <li className="py-2">
      <div className="flex flex-col gap-1 sm:flex-row sm:items-start sm:justify-between sm:gap-3">
        <div className="min-w-0 flex-1">
          <label className="flex min-h-11 cursor-pointer items-center gap-3">
            <input
              type="checkbox"
              checked={included}
              onChange={onToggle}
              className="h-4 w-4 shrink-0 accent-[var(--accent-default)]"
            />
            <span
              className={`text-sm font-medium ${
                included ? "text-[var(--text-primary)]" : "text-[var(--text-secondary)]"
              }`}
            >
              {title}
            </span>
          </label>
          <div className="pl-7">
            <p className="text-xs text-[var(--text-secondary)]">{meta}</p>
            {flag === "deleted" && (
              <p className="mt-0.5 text-xs text-[var(--text-secondary)]">
                This win was deleted. It stays in the packet until you untick it.
              </p>
            )}
            <div className={included ? "" : "hidden"}>{descriptionNode}</div>
            {note && (
              <NoteEditor
                title={title}
                value={note.value}
                onChange={note.onChange}
                hidden={!included}
              />
            )}
          </div>
        </div>
        <div className="flex flex-wrap items-center gap-2 pl-7 sm:pl-0">
          {flagInfo && <StatusPill tone={flagInfo.tone}>{flagInfo.label}</StatusPill>}
          {highlight && (
            <Button
              type="button"
              variant="ghost"
              size="sm"
              aria-pressed={highlight.pressed}
              aria-disabled={!highlight.pressed && highlight.limitReached ? true : undefined}
              onClick={highlight.onToggle}
              className={`touch:min-h-11 ${
                !highlight.pressed && highlight.limitReached ? "opacity-60" : ""
              }`}
              icon={
                <StarIcon
                  width={16}
                  height={16}
                  aria-hidden="true"
                  fill={highlight.pressed ? "currentColor" : "none"}
                  className={highlight.pressed ? "text-[var(--accent-warm-text)]" : ""}
                />
              }
            >
              {/* The name must contain the visible word (WCAG 2.5.3), so the title is sr-only text. */}
              {highlight.pressed ? "Highlighted" : "Highlight"}
              <span className="sr-only"> {title}</span>
            </Button>
          )}
        </div>
      </div>
    </li>
  );
}
