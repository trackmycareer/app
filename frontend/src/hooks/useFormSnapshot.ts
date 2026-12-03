import { useCallback, useState } from "react";

// Whitespace and empty values are not changes a user would recognise, so
// they compare equal. Arrays keep their order: sort id sets before passing them.
function normalise(value: unknown): unknown {
  if (value === null || value === undefined) return "";
  if (typeof value === "string") return value.trim();
  if (Array.isArray(value)) return value.map(normalise);
  if (typeof value === "object") {
    return Object.fromEntries(
      Object.entries(value as Record<string, unknown>).map(([k, v]) => [k, normalise(v)]),
    );
  }
  return value;
}

// Compares a form's current values with a baseline taken when `source` first
// becomes truthy, so values filled in from loaded data never count as edits.
// Pass the loaded entity, a "populated" flag, or `true` for a blank create form.
// A new truthy source takes a new baseline; a falsy one clears it.
export function useFormSnapshot(values: unknown, source: unknown) {
  const key = JSON.stringify(normalise(values));
  const [snapshot, setSnapshot] = useState<{ source: unknown; key: string } | null>(null);

  if (source && snapshot?.source !== source) {
    setSnapshot({ source, key });
  } else if (!source && snapshot !== null) {
    setSnapshot(null);
  }

  const dirty = !!source && snapshot?.source === source && snapshot.key !== key;

  // Sets a new baseline after a save that stays on the page. Pass the values
  // that were submitted, so anything typed while the save was in flight still
  // counts as unsaved. With no argument the current values become the baseline.
  const rebase = useCallback((saved?: unknown) => {
    setSnapshot((prev) =>
      saved === undefined || prev === null
        ? null
        : { source: prev.source, key: JSON.stringify(normalise(saved)) },
    );
  }, []);

  return { dirty, rebase };
}

// Ids compared as a set, so reordering a selection is not a change.
export function idSet(ids: readonly string[]): string[] {
  return [...ids].sort();
}
