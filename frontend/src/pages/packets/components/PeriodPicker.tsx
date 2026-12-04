import { Link } from "react-router";
import { Select } from "@/components/Select";
import { TextInput } from "@/components/TextInput";
import { formatDateRange, formatLongDate } from "@/lib/dates";
import type { Job, PacketSource, PeriodPreset } from "@/types";
import {
  currentJobRange,
  currentJobs,
  lastQuarterRange,
  lastSixMonthsRange,
  pickCurrentJob,
} from "../periods";
import type { CustomErrors, DateRange } from "../periods";
import { RADIO_CLASS, ROW, plural } from "../styles";

interface PeriodPickerProps {
  preset: PeriodPreset;
  jobId: string;
  customFrom: string;
  customTo: string;
  errors: CustomErrors;
  jobs: Job[];
  today: string;
  range: DateRange | null;
  counts: PacketSource["counts"] | null;
  counting: boolean;
  /** "Title, Company" when only one role's wins are counted. */
  roleLabel?: string;
  /**
   * Keeps the summary out of the live region after a change of role, which
   * announces its own result, so the change is not read out twice.
   */
  quiet?: boolean;
  onChange: (patch: {
    preset?: PeriodPreset;
    jobId?: string;
    customFrom?: string;
    customTo?: string;
  }) => void;
  customFromRef?: React.Ref<HTMLInputElement>;
  customToRef?: React.Ref<HTMLInputElement>;
}

function Hint({ children }: { children: React.ReactNode }) {
  return <span className="text-xs text-[var(--text-secondary)]">{children}</span>;
}

export function PeriodPicker(props: PeriodPickerProps) {
  const { preset, jobs, today, range, counts, counting, errors, onChange } = props;
  const current = currentJobs(jobs, today);
  const job = pickCurrentJob(jobs, props.jobId, today);
  const jobRange = job ? currentJobRange(job, today) : null;
  // An open job that has not started yet cannot give a period, but the user
  // already has one, so explain that instead of asking them to add a job.
  const upcoming = job
    ? undefined
    : jobs
        .filter((j) => !j.end_date && j.start_date > today)
        .sort((a, b) => a.start_date.localeCompare(b.start_date))[0];
  const quarter = lastQuarterRange(today);
  const six = lastSixMonthsRange(today);

  let summary = "";
  if (range) {
    // Nothing is counted while a deleted role waits for a new choice, so the
    // dates stand alone rather than claiming a count is on its way.
    summary = counting
      ? "Counting wins in this period..."
      : !counts
        ? `${formatDateRange(range.from, range.to)}.`
        : `${formatDateRange(range.from, range.to)}. ${plural(counts.wins, "win", "wins")}` +
          `${props.roleLabel ? ` from ${props.roleLabel}` : ""}, ` +
          `${plural(counts.certifications, "certification", "certifications")} and ` +
          `${plural(counts.skills, "skill", "skills")} with evidence in this period.`;
  }

  const radio = (value: PeriodPreset, disabled = false) => (
    <input
      type="radio"
      name="packet-period"
      value={value}
      checked={preset === value}
      disabled={disabled}
      onChange={() => onChange({ preset: value })}
      className={RADIO_CLASS}
    />
  );

  return (
    <fieldset className="space-y-1">
      <legend className="mb-2 text-sm font-medium text-[var(--text-secondary)]">Period</legend>

      <div>
        <label className={ROW}>
          {radio("current_job", !job)}
          <span className="flex flex-col py-1.5 sm:flex-row sm:items-baseline sm:gap-2">
            <span className="text-sm text-[var(--text-primary)]">Current role</span>
            <Hint>
              {job
                ? `${job.company}, started ${formatLongDate(job.start_date)}`
                : upcoming
                  ? `Your current job starts on ${formatLongDate(upcoming.start_date)}.`
                  : "Add a current job to use this"}
            </Hint>
          </span>
        </label>
        {!job && !upcoming && (
          <Link
            to="/jobs/new"
            className="ml-10 inline-flex min-h-6 items-center text-xs font-medium text-[var(--text-primary)]
              underline underline-offset-2 touch:min-h-11"
          >
            Add a job
          </Link>
        )}
        {preset === "current_job" && jobRange?.capped && (
          <p className="ml-10 text-xs text-[var(--text-secondary)]">
            Covers the last 12 months. Use Custom for a longer period.
          </p>
        )}
        {preset === "current_job" && current.length > 1 && (
          <div className="ml-10 mt-2 max-w-sm">
            <Select
              label="Which role"
              value={job?.id ?? ""}
              onChange={(e) => onChange({ jobId: e.target.value })}
            >
              {current.map((j) => (
                <option key={j.id} value={j.id}>
                  {j.title}, {j.company}
                </option>
              ))}
            </Select>
          </div>
        )}
      </div>

      <label className={ROW}>
        {radio("last_quarter")}
        <span className="flex flex-col py-1.5 sm:flex-row sm:items-baseline sm:gap-2">
          <span className="text-sm text-[var(--text-primary)]">Last quarter</span>
          <Hint>{formatDateRange(quarter.from, quarter.to)}</Hint>
        </span>
      </label>

      <label className={ROW}>
        {radio("last_6_months")}
        <span className="flex flex-col py-1.5 sm:flex-row sm:items-baseline sm:gap-2">
          <span className="text-sm text-[var(--text-primary)]">Last 6 months</span>
          <Hint>{formatDateRange(six.from, six.to)}</Hint>
        </span>
      </label>

      <label className={ROW}>
        {radio("custom")}
        <span className="text-sm text-[var(--text-primary)]">Custom</span>
      </label>
      {preset === "custom" && (
        <div className="animate-fade-in grid grid-cols-1 gap-3 pl-3 pt-1 sm:grid-cols-2">
          <TextInput
            ref={props.customFromRef}
            type="date"
            label="From"
            value={props.customFrom}
            max={today}
            error={errors.from}
            onChange={(e) => onChange({ customFrom: e.target.value })}
          />
          <TextInput
            ref={props.customToRef}
            type="date"
            label="To"
            value={props.customTo}
            error={errors.to}
            onChange={(e) => onChange({ customTo: e.target.value })}
          />
        </div>
      )}

      <p
        role={props.quiet ? undefined : "status"}
        aria-live={props.quiet ? "off" : "polite"}
        className="pt-2 text-sm text-[var(--text-secondary)]"
      >
        {summary}
      </p>
    </fieldset>
  );
}
