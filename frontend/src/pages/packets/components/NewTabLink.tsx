import { ExternalLinkIcon } from "@/components/icons";

const NEW_TAB_LINK =
  "inline-flex items-center gap-1 text-sm font-medium text-[var(--text-primary)] underline underline-offset-2";

/** Opens another page in a new tab, so unsaved builder work stays where it is. */
export function NewTabLink({ to, children }: { to: string; children: string }) {
  return (
    <a href={to} target="_blank" rel="noopener noreferrer" className={NEW_TAB_LINK}>
      {children}
      <ExternalLinkIcon width={12} height={12} aria-hidden="true" />
      <span className="sr-only">(opens in a new tab)</span>
    </a>
  );
}
