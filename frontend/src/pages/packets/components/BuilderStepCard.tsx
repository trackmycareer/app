import type { ReactNode, Ref } from "react";
import { CARD_CLASS } from "../styles";

export function BuilderStepCard({
  step,
  title,
  children,
  headingRef,
}: {
  step: number;
  title: string;
  children: ReactNode;
  /** Lets callers move focus to the heading when content they had focused goes away. */
  headingRef?: Ref<HTMLHeadingElement>;
}) {
  const id = `builder-step-${step}`;
  return (
    <section aria-labelledby={id} className={`${CARD_CLASS} space-y-5 p-4 lg:p-5`}>
      <h2
        ref={headingRef}
        id={id}
        tabIndex={headingRef ? -1 : undefined}
        className="rounded-[var(--radius-sm)] text-base font-semibold tracking-[-0.3px]
          text-[var(--text-primary)] focus:outline-hidden focus-visible:ring-2
          focus-visible:ring-[var(--accent-default)]"
      >
        <span className="mr-2 tabular-nums text-[var(--text-secondary)]" aria-hidden="true">
          {step}
        </span>
        {title}
      </h2>
      {children}
    </section>
  );
}
