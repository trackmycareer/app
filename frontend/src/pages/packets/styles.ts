export const CARD_CLASS =
  "rounded-[var(--radius-xl)] border border-[var(--border-default)] bg-[var(--bg-surface)]";

export const TEXTAREA_CLASS =
  "w-full resize-y rounded-[var(--radius-md)] border border-[var(--border-default)] " +
  "bg-[var(--bg-surface)] px-3 py-2 text-sm text-[var(--text-primary)] " +
  "placeholder:text-[var(--text-tertiary)] transition-colors focus:outline-none focus:ring-2 " +
  "focus:ring-[var(--accent-default)] focus:ring-offset-1 focus:ring-offset-[var(--bg-base)]";

export const FOCUS_RING =
  "focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-[var(--accent-default)] " +
  "focus-visible:ring-offset-2 focus-visible:ring-offset-[var(--bg-base)]";

export const RADIO_CLASS = "h-4 w-4 shrink-0 accent-[var(--accent-default)]";

/** A radio option row in the builder's step 1 pickers. */
export const ROW =
  "flex min-h-11 cursor-pointer items-center gap-3 rounded-[var(--radius-md)] px-3 " +
  "hover:bg-[var(--bg-hover)] has-[:disabled]:cursor-not-allowed has-[:disabled]:hover:bg-transparent";

export function plural(count: number, one: string, many: string): string {
  return `${count} ${count === 1 ? one : many}`;
}
