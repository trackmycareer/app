import { useEffect, useRef } from "react";
import type { ReactNode } from "react";
import { useLocation } from "react-router";

// Profile settings group that every reminder email footer links to
// (/profile#reminders). Arriving with that hash scrolls to and focuses the heading.
export function ReminderGroup({ children }: { children: ReactNode }) {
  const headingRef = useRef<HTMLHeadingElement>(null);
  const location = useLocation();

  useEffect(() => {
    if (location.hash !== "#reminders") return;
    const heading = headingRef.current;
    if (!heading) return;
    heading.scrollIntoView({ block: "start" });
    heading.focus({ preventScroll: true });
  }, [location.hash]);

  return (
    <section aria-labelledby="reminders" className="space-y-4">
      <div>
        <h2
          id="reminders"
          ref={headingRef}
          tabIndex={-1}
          className="scroll-mt-20 text-xl font-bold tracking-[-0.5px] text-[var(--text-primary)]
            focus:outline-none"
        >
          Reminders
        </h2>
        <p className="mt-1 text-sm text-[var(--text-secondary)]">
          What trackmy.career reminds you about, and how. Certificate renewals are on by default.
          Everything else stays off until you turn it on.
        </p>
      </div>
      {children}
    </section>
  );
}
