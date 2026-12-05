/**
 * `live={false}` drops role="alert" for callers that move focus to the message
 * themselves, so it is not read twice.
 */
export function SectionError({ message, live = true }: { message: string; live?: boolean }) {
  return (
    <div
      className="rounded-[var(--radius-lg)] border border-[var(--color-error)]/30
        bg-[var(--color-error)]/5 p-3 text-center text-sm text-[var(--color-error-text)]"
      role={live ? "alert" : undefined}
    >
      {message}
    </div>
  );
}
