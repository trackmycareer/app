import type { ReactNode } from "react";

export interface ChoiceOption<T extends string | number> {
  value: T;
  label: ReactNode;
}

interface ChoiceChipsProps<T extends string | number> {
  legend: string;
  name: string;
  options: ChoiceOption<T>[];
  value: T;
  onChange: (value: T) => void;
  disabled?: boolean;
  /** Visually hides the legend when a nearby heading already names the group. */
  hideLegend?: boolean;
}

// A radio group drawn as chips. The native radio stays visible so the choice is
// never shown by colour alone, and each chip is at least 44px tall.
export function ChoiceChips<T extends string | number>({
  legend,
  name,
  options,
  value,
  onChange,
  disabled = false,
  hideLegend = false,
}: ChoiceChipsProps<T>) {
  return (
    <fieldset className="min-w-0" disabled={disabled}>
      <legend
        className={hideLegend ? "sr-only" : "mb-2 text-sm font-medium text-[var(--text-secondary)]"}
      >
        {legend}
      </legend>
      <div className="flex flex-wrap gap-2">
        {options.map((opt) => {
          const selected = opt.value === value;
          return (
            <label
              key={String(opt.value)}
              className={[
                "inline-flex min-h-11 cursor-pointer items-center gap-2 rounded-[var(--radius-md)]",
                "border px-3.5 text-sm text-[var(--text-primary)] transition-colors",
                "has-[:focus-visible]:ring-2 has-[:focus-visible]:ring-[var(--accent-default)]",
                "has-[:focus-visible]:ring-offset-1 has-[:focus-visible]:ring-offset-[var(--bg-base)]",
                "has-[:disabled]:cursor-not-allowed has-[:disabled]:opacity-60",
                selected
                  ? "border-[var(--accent-default)] bg-[var(--accent-subtle)] font-semibold"
                  : "border-[var(--border-default)] bg-[var(--bg-base)] font-medium hover:bg-[var(--bg-hover)]",
              ].join(" ")}
            >
              <input
                type="radio"
                name={name}
                value={String(opt.value)}
                checked={selected}
                onChange={() => onChange(opt.value)}
                className="h-4 w-4 accent-[var(--accent-muted)] focus:outline-none"
              />
              {opt.label}
            </label>
          );
        })}
      </div>
    </fieldset>
  );
}
