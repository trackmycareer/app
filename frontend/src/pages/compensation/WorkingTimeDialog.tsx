import { useRef, useState } from "react";
import { isAxiosError } from "axios";
import { Modal } from "@/components/Modal";
import { Button } from "@/components/Button";
import { TextInput } from "@/components/TextInput";
import { LiveRegion } from "@/components/LiveRegion";
import { useUpdateWorkingTimeMutation } from "@/hooks/queries/useWorkingTimeQuery";
import { DEFAULT_ASSUMPTIONS } from "@/lib/annualise";
import type { WorkingTime } from "@/types";

type Field = "days" | "hours" | "weeks";
type Values = Record<Field, string>;
type Errors = Partial<Record<Field, string>>;

const FIELDS: Field[] = ["days", "hours", "weeks"];

const REQUIRED: Record<Field, string> = {
  days: "Enter the number of working days a year.",
  hours: "Enter the number of working hours a year.",
  weeks: "Enter the number of paid weeks a year.",
};

function toValues(wt: WorkingTime): Values {
  return {
    days: String(wt.days_per_year),
    hours: String(wt.hours_per_year),
    weeks: String(wt.weeks_per_year),
  };
}

// Accepts pasted "1,950" or "1 950".
function clean(value: string): string {
  return value.replace(/[,\s]/g, "");
}

function validate(field: Field, raw: string): string | undefined {
  const value = clean(raw);
  if (value === "") return REQUIRED[field];
  if (field === "hours") {
    const n = Number(value);
    if (!/^\d+(\.\d)?$/.test(value) || n < 1 || n > 8784) {
      return "Enter hours between 1 and 8,784, with no more than one decimal place.";
    }
    return undefined;
  }
  const n = Number(value);
  const [max, message] =
    field === "days"
      ? [366, "Enter a whole number of days between 1 and 366."]
      : [53, "Enter a whole number of weeks between 1 and 53."];
  if (!/^\d+$/.test(value) || n < 1 || n > max) return message;
  return undefined;
}

interface WorkingTimeDialogProps {
  open: boolean;
  onClose: () => void;
  saved: WorkingTime;
  onSaved: () => void;
}

// Rendered only while open, so every opening starts from the saved values.
export function WorkingTimeDialog({ open, onClose, saved, onSaved }: WorkingTimeDialogProps) {
  const mutation = useUpdateWorkingTimeMutation();
  const [values, setValues] = useState<Values>(() => toValues(saved));
  const [errors, setErrors] = useState<Errors>({});
  const [saveError, setSaveError] = useState("");
  const [announcement, setAnnouncement] = useState("");
  const refs = {
    days: useRef<HTMLInputElement>(null),
    hours: useRef<HTMLInputElement>(null),
    weeks: useRef<HTMLInputElement>(null),
  };

  const setField = (field: Field, value: string) => {
    setValues((v) => ({ ...v, [field]: value }));
    if (errors[field]) setErrors((e) => ({ ...e, [field]: undefined }));
  };

  const blur = (field: Field) =>
    setErrors((e) => ({ ...e, [field]: validate(field, values[field]) }));

  const hoursHint = (() => {
    if (validate("hours", values.hours) || validate("weeks", values.weeks)) {
      return "Between 1 and 8,784. UK full time is 1,950.";
    }
    const hours = Number(clean(values.hours));
    const weeks = Number(clean(values.weeks));
    const perWeek = (hours / weeks).toLocaleString("en-GB", { maximumFractionDigits: 1 });
    return `That is ${perWeek} hours a week over ${weeks} weeks.`;
  })();

  const reset = () => {
    setValues(toValues(DEFAULT_ASSUMPTIONS));
    setErrors({});
    // Toggle so the same message is announced again on a second press.
    setAnnouncement((a) =>
      a === "Defaults restored. Save to apply them."
        ? "Defaults restored. Save to apply them. "
        : "Defaults restored. Save to apply them.",
    );
  };

  const save = () => {
    const next: Errors = {};
    for (const f of FIELDS) next[f] = validate(f, values[f]);
    setErrors(next);
    const firstInvalid = FIELDS.find((f) => next[f]);
    if (firstInvalid) {
      refs[firstInvalid].current?.focus();
      return;
    }
    setSaveError("");
    mutation.mutate(
      {
        days_per_year: Number(clean(values.days)),
        hours_per_year: Number(clean(values.hours)),
        weeks_per_year: Number(clean(values.weeks)),
      },
      {
        onSuccess: () => {
          onClose();
          onSaved();
        },
        onError: (err) => {
          const message =
            isAxiosError(err) && err.response?.status === 400
              ? (err.response.data as { message?: string } | undefined)?.message
              : undefined;
          setSaveError(
            message || "Your assumptions could not be saved. Check your connection and try again.",
          );
        },
      },
    );
  };

  return (
    <Modal
      open={open}
      onClose={onClose}
      title="Working time assumptions"
      initialFocusRef={refs.days}
    >
      <form
        noValidate
        onSubmit={(e) => {
          e.preventDefault();
          save();
        }}
      >
        <p className="mb-4 text-sm text-[var(--text-secondary)]">
          Used to turn day, hour and week rates into yearly figures on the chart and in the list.
          Annual and monthly pay are not affected.
        </p>

        {saveError && (
          <div
            className="mb-4 rounded-[var(--radius-lg)] border border-[var(--color-error)]/30
              bg-[var(--color-error)]/5 p-3 text-sm text-[var(--color-error-text)]"
            role="alert"
          >
            {saveError}
          </div>
        )}

        <div className="space-y-4">
          <TextInput
            ref={refs.days}
            label="Working days a year"
            type="text"
            inputMode="numeric"
            value={values.days}
            onChange={(e) => setField("days", e.target.value)}
            onBlur={() => blur("days")}
            hint="Between 1 and 366. UK full time is 260."
            error={errors.days}
          />
          <TextInput
            ref={refs.hours}
            label="Working hours a year"
            type="text"
            inputMode="decimal"
            value={values.hours}
            onChange={(e) => setField("hours", e.target.value)}
            onBlur={() => blur("hours")}
            hint={hoursHint}
            error={errors.hours}
          />
          <TextInput
            ref={refs.weeks}
            label="Paid weeks a year"
            type="text"
            inputMode="numeric"
            value={values.weeks}
            onChange={(e) => setField("weeks", e.target.value)}
            onBlur={() => blur("weeks")}
            hint="Between 1 and 53. UK full time is 52."
            error={errors.weeks}
          />
        </div>

        <div className="mt-6 flex flex-wrap items-center justify-between gap-3">
          <Button type="button" variant="ghost" size="sm" onClick={reset}>
            Reset to UK full time defaults
          </Button>
          <div className="ml-auto flex gap-3">
            <Button type="button" variant="secondary" onClick={onClose}>
              Cancel
            </Button>
            <Button type="submit" loading={mutation.isPending}>
              Save
            </Button>
          </div>
        </div>
        <LiveRegion message={announcement} />
      </form>
    </Modal>
  );
}
