import { useId } from "react";
import { BuilderStepCard } from "./BuilderStepCard";
import { TEXTAREA_CLASS } from "../styles";

const TEXT_MAX = 4000;

function LongText({
  label,
  helper,
  placeholder,
  value,
  onChange,
}: {
  label: string;
  helper: string;
  placeholder: string;
  value: string;
  onChange: (value: string) => void;
}) {
  const id = useId();
  return (
    <div className="flex flex-col gap-1.5">
      <label htmlFor={id} className="text-sm font-medium text-[var(--text-secondary)]">
        {label}
      </label>
      <textarea
        id={id}
        rows={5}
        maxLength={TEXT_MAX}
        value={value}
        placeholder={placeholder}
        onChange={(e) => onChange(e.target.value)}
        aria-describedby={`${id}-help ${id}-count`}
        className={TEXTAREA_CLASS}
      />
      <p className="flex justify-between gap-3 text-xs text-[var(--text-secondary)]">
        <span id={`${id}-help`}>{helper}</span>
        <span id={`${id}-count`} className="shrink-0 tabular-nums">
          {value.length} of {TEXT_MAX}
        </span>
      </p>
    </div>
  );
}

export function BuilderIntroCard({
  intro,
  goals,
  onChange,
}: {
  intro: string;
  goals: string;
  onChange: (field: "intro" | "goals", value: string) => void;
}) {
  return (
    <BuilderStepCard step={3} title="Intro and goals">
      <LongText
        label="Intro (optional)"
        helper="Appears at the top, before your highlights. One to three short paragraphs works well."
        placeholder="In this period I focused on... The work I am proudest of is... Next period I want to..."
        value={intro}
        onChange={(v) => onChange("intro", v)}
      />
      <LongText
        label="Goals for next period (optional)"
        helper="Appears at the end of the packet."
        placeholder="Over the next six months I want to..."
        value={goals}
        onChange={(v) => onChange("goals", v)}
      />
    </BuilderStepCard>
  );
}
