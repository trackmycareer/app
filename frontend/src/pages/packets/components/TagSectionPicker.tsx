import { useEffect, useId, useRef, useState } from "react";
import { Link } from "react-router";
import { Button } from "@/components/Button";
import { Notice } from "@/components/Notice";
import { ChevronDownIcon } from "@/components/icons";
import type { Tag } from "@/types";

interface TagSectionPickerProps {
  tags: Tag[];
  selected: string[];
  onChange: (ids: string[], message?: string) => void;
}

/** The server rejects more than this many tag sections. */
const MAX_TAG_SECTIONS = 50;
const LIMIT_MESSAGE = `You can choose up to ${MAX_TAG_SECTIONS} tags.`;

export function TagSectionPicker({ tags, selected, onChange }: TagSectionPickerProps) {
  const helpId = useId();
  const limitId = useId();
  const buttons = useRef(new Map<string, HTMLButtonElement>());
  const [pendingFocus, setPendingFocus] = useState<string | null>(null);

  // Keep focus on the same move button after the row changes position. If it
  // is now disabled (at either end), fall back to the other direction.
  useEffect(() => {
    if (!pendingFocus) return;
    const [id, dir] = pendingFocus.split("|");
    const target = buttons.current.get(`${id}|${dir}`);
    const other = buttons.current.get(`${id}|${dir === "up" ? "down" : "up"}`);
    (target && !target.disabled ? target : other)?.focus();
    setPendingFocus(null);
  }, [pendingFocus]);

  if (tags.length === 0) {
    return (
      <Notice
        tone="info"
        action={
          <Link
            to="/wins"
            className="text-sm font-medium text-[var(--text-primary)] underline underline-offset-2"
          >
            Go to wins
          </Link>
        }
      >
        You have no tags yet. Add tags to your wins to use this template.
      </Notice>
    );
  }

  const byId = new Map(tags.map((t) => [t.id, t]));
  const chosen = selected.map((id) => byId.get(id)).filter((t): t is Tag => !!t);
  const rest = tags
    .filter((t) => !selected.includes(t.id))
    .sort((a, b) => a.name.localeCompare(b.name, "en-GB"));
  const ordered = [...chosen, ...rest];

  // Ids of deleted tags can linger in the selection; only tags that still exist count.
  const atLimit = chosen.length >= MAX_TAG_SECTIONS;

  const toggle = (id: string) => {
    if (selected.includes(id)) {
      onChange(selected.filter((x) => x !== id));
      return;
    }
    if (atLimit) return;
    // The other boxes go disabled silently, so tell screen reader users why.
    onChange([...selected, id], chosen.length + 1 === MAX_TAG_SECTIONS ? LIMIT_MESSAGE : undefined);
  };

  const move = (id: string, dir: "up" | "down") => {
    const index = selected.indexOf(id);
    const target = dir === "up" ? index - 1 : index + 1;
    if (index < 0 || target < 0 || target >= selected.length) return;
    const next = [...selected];
    [next[index], next[target]] = [next[target], next[index]];
    const name = byId.get(id)?.name ?? "";
    onChange(next, `${name} moved to position ${target + 1} of ${next.length}`);
    setPendingFocus(`${id}|${dir}`);
  };

  return (
    <fieldset
      className="animate-fade-in"
      aria-describedby={atLimit ? `${helpId} ${limitId}` : helpId}
    >
      <legend className="text-sm font-medium text-[var(--text-primary)]">
        Sections from your tags
      </legend>
      <p id={helpId} className="mt-0.5 text-xs text-[var(--text-secondary)]">
        Choose the tags that become sections, in the order you want them.
      </p>
      {atLimit && (
        <p id={limitId} className="mt-1 text-xs font-medium text-[var(--text-primary)]">
          {LIMIT_MESSAGE}
        </p>
      )}
      <ul className="mt-2 space-y-1">
        {ordered.map((tag) => {
          const position = selected.indexOf(tag.id);
          const checked = position >= 0;
          const blocked = !checked && atLimit;
          return (
            <li key={tag.id} className="flex min-h-11 items-center justify-between gap-2">
              <label
                className="flex min-h-11 flex-1 cursor-pointer items-center gap-3 px-1
                  has-[:disabled]:cursor-not-allowed"
              >
                <input
                  type="checkbox"
                  checked={checked}
                  disabled={blocked}
                  onChange={() => toggle(tag.id)}
                  className="h-4 w-4 shrink-0 accent-[var(--accent-default)]"
                />
                <span
                  className="h-2 w-2 shrink-0 rounded-full"
                  style={{ backgroundColor: tag.colour }}
                  aria-hidden="true"
                />
                <span className="text-sm text-[var(--text-primary)]">{tag.name}</span>
              </label>
              {checked && (
                <span className="flex gap-1">
                  <Button
                    ref={(el) => {
                      if (el) buttons.current.set(`${tag.id}|up`, el);
                      else buttons.current.delete(`${tag.id}|up`);
                    }}
                    type="button"
                    variant="ghost"
                    size="sm"
                    disabled={position === 0}
                    aria-label={`Move ${tag.name} up`}
                    onClick={() => move(tag.id, "up")}
                    className="touch:min-h-11"
                  >
                    <ChevronDownIcon
                      width={16}
                      height={16}
                      className="rotate-180"
                      aria-hidden="true"
                    />
                  </Button>
                  <Button
                    ref={(el) => {
                      if (el) buttons.current.set(`${tag.id}|down`, el);
                      else buttons.current.delete(`${tag.id}|down`);
                    }}
                    type="button"
                    variant="ghost"
                    size="sm"
                    disabled={position === selected.length - 1}
                    aria-label={`Move ${tag.name} down`}
                    onClick={() => move(tag.id, "down")}
                    className="touch:min-h-11"
                  >
                    <ChevronDownIcon width={16} height={16} aria-hidden="true" />
                  </Button>
                </span>
              )}
            </li>
          );
        })}
      </ul>
      <p className="mt-2 text-xs text-[var(--text-secondary)]">
        Wins with none of these tags go under &ldquo;Other work&rdquo;. A win with more than one of
        these tags appears under the first one in this list.
      </p>
      {selected.length === 0 && (
        <p className="mt-1 text-xs font-medium text-[var(--text-primary)]">
          Tick at least one tag to create sections.
        </p>
      )}
    </fieldset>
  );
}
