import { CheckIcon } from "@/components/icons";
import type { PacketTemplate } from "@/types";
import { TEMPLATES } from "../templates";

interface TemplatePickerProps {
  value: PacketTemplate;
  onChange: (value: PacketTemplate) => void;
}

export function TemplatePicker({ value, onChange }: TemplatePickerProps) {
  return (
    <fieldset>
      <legend className="mb-2 text-sm font-medium text-[var(--text-secondary)]">Template</legend>
      <div className="grid gap-3 sm:grid-cols-3">
        {TEMPLATES.map((t) => (
          <label
            key={t.value}
            className="relative cursor-pointer rounded-[var(--radius-lg)] border border-[var(--border-default)]
              p-3 transition-colors hover:bg-[var(--bg-hover)]
              has-[:checked]:border-[var(--accent-default)] has-[:checked]:bg-[var(--accent-subtle)]
              has-[:focus-visible]:ring-2 has-[:focus-visible]:ring-[var(--accent-default)]
              has-[:focus-visible]:ring-offset-2 has-[:focus-visible]:ring-offset-[var(--bg-surface)]"
          >
            <input
              type="radio"
              name="packet-template"
              value={t.value}
              checked={value === t.value}
              onChange={() => onChange(t.value)}
              className="peer sr-only"
              aria-describedby={`template-${t.value}-desc`}
            />
            {value === t.value && (
              <CheckIcon
                width={14}
                height={14}
                className="absolute right-3 top-3 text-[var(--accent-text)]"
                aria-hidden="true"
              />
            )}
            <span className="block pr-5 text-sm font-semibold text-[var(--text-primary)]">
              {t.name}
            </span>
            <span id={`template-${t.value}-desc`} className="mt-1 block">
              <span className="block text-xs text-[var(--text-secondary)]">{t.description}</span>
              <ol className="mt-2 list-decimal space-y-0.5 pl-4 text-xs text-[var(--text-secondary)]">
                {t.outline.map((s) => (
                  <li key={s}>{s}</li>
                ))}
              </ol>
            </span>
          </label>
        ))}
      </div>
    </fieldset>
  );
}
