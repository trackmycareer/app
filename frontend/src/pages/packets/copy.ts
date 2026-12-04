import { isAxiosError } from "axios";
import { joinNames } from "./periods";
import type { PacketDrift } from "@/types";
import type { BuilderState } from "./builderTypes";

export function driftMessage(drift: PacketDrift): string {
  const clauses: string[] = [];
  if (drift.edited > 0)
    clauses.push(`${drift.edited} ${drift.edited === 1 ? "item was" : "items were"} edited`);
  if (drift.added > 0)
    clauses.push(
      `${drift.added} new ${drift.added === 1 ? "win falls" : "wins fall"} in this period`,
    );
  if (drift.deleted > 0)
    clauses.push(`${drift.deleted} ${drift.deleted === 1 ? "win was" : "wins were"} deleted`);
  return (
    `Your wins have changed since you saved this packet. ${capitalise(joinNames(clauses))}. ` +
    "Your packet and its share links still show the saved version."
  );
}

export function refreshMessage(result: NonNullable<BuilderState["refreshResult"]>): string {
  const { cause, updated, added, removed } = result;
  const clauses: string[] = [];
  if (updated > 0) clauses.push(`${updated} ${updated === 1 ? "item" : "items"} updated`);
  if (added > 0) clauses.push(`${added} new ${added === 1 ? "win" : "wins"} added unticked`);
  if (cause === "role_moved") {
    return `${removed} ${removed === 1 ? "item was" : "items were"} removed because ${
      removed === 1 ? "it is" : "they are"
    } no longer linked to this packet's role. Nothing is shared until you save.`;
  }
  if (cause === "role") {
    const changes = clauses.length > 0 ? `${capitalise(joinNames(clauses))}. ` : "";
    const roleRemoved =
      removed > 0
        ? `${removed} ${removed === 1 ? "item was" : "items were"} removed because ${
            removed === 1 ? "it is" : "they are"
          } not linked to this role. `
        : "";
    return `Wins to include changed. ${changes}${roleRemoved}Nothing is shared until you save.`;
  }
  // Deletion in another tab and re-dating outside the period look the same here.
  const removedText =
    removed === 1
      ? "1 item was removed because it was deleted or is no longer in this period. "
      : removed > 1
        ? `${removed} items were removed because they were deleted or are no longer in this period. `
        : "";
  if (cause === "period") {
    const changes = clauses.length > 0 ? `${capitalise(joinNames(clauses))}. ` : "";
    return `Period changed. ${changes}${removedText}Nothing is shared until you save.`;
  }
  if (clauses.length === 0 && !removedText) {
    return "Pulled in your latest changes. Nothing has changed since you saved. Nothing is shared until you save.";
  }
  const lead =
    clauses.length > 0
      ? `Pulled in your latest changes: ${joinNames(clauses)}.`
      : "Pulled in your latest changes.";
  return `${lead} ${removedText}Nothing is shared until you save.`;
}

/**
 * The server's 422 message as a sentence, so save and link errors say why they
 * failed. Null for anything else, so callers keep their generic text.
 */
export function validationReason(error: unknown): string | null {
  if (!isAxiosError(error) || error.response?.status !== 422) return null;
  const message = (error.response.data as { message?: unknown } | undefined)?.message;
  if (typeof message !== "string" || !message.trim()) return null;
  const text = capitalise(message.trim());
  return /[.!?]$/.test(text) ? text : `${text}.`;
}

export function hasDrift(drift: PacketDrift | undefined): boolean {
  return !!drift && drift.edited + drift.added + drift.deleted > 0;
}

function capitalise(value: string): string {
  return value.charAt(0).toUpperCase() + value.slice(1);
}
