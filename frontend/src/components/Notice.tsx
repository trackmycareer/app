import { forwardRef } from "react";
import type { ReactNode } from "react";
import { AlertTriangleIcon, CheckCircleIcon } from "@/components/icons";

interface NoticeProps {
  tone: "warning" | "info";
  children: ReactNode;
  action?: ReactNode;
  /** Adds role="status" for notices that appear in response to an action. */
  announce?: boolean;
  /** Lets callers move focus to the notice. */
  focusable?: boolean;
  className?: string;
}

const TONE = {
  warning: "border-[var(--color-warning)]/40 bg-[var(--color-warning)]/10",
  info: "border-[var(--border-default)] bg-[var(--bg-elevated)]",
};

export const Notice = forwardRef<HTMLDivElement, NoticeProps>(
  ({ tone, children, action, announce = false, focusable = false, className = "" }, ref) => {
    const Icon = tone === "warning" ? AlertTriangleIcon : CheckCircleIcon;
    return (
      <div
        ref={ref}
        role={announce ? "status" : undefined}
        tabIndex={focusable ? -1 : undefined}
        className={`flex flex-col gap-3 rounded-[var(--radius-lg)] border p-3 text-sm
          text-[var(--text-primary)] focus:outline-hidden focus-visible:ring-2
          focus-visible:ring-[var(--accent-default)] sm:flex-row sm:items-start ${TONE[tone]} ${className}`}
      >
        <div className="flex min-w-0 flex-1 gap-3">
          <Icon
            width={16}
            height={16}
            className={`mt-0.5 shrink-0 ${
              tone === "warning" ? "text-[var(--accent-warm-text)]" : "text-[var(--accent-text)]"
            }`}
            aria-hidden="true"
          />
          <div className="min-w-0 flex-1">{children}</div>
        </div>
        {action && <div className="shrink-0 pl-7 sm:pl-0">{action}</div>}
      </div>
    );
  },
);

Notice.displayName = "Notice";
