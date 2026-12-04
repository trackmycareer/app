import type { Ref } from "react";
import { JobOptionGroups } from "@/components/JobOptionGroups";
import { Select } from "@/components/Select";
import { groupJobs } from "@/lib/jobs";
import type { Job } from "@/types";
import type { RoleMode } from "../builderTypes";
import { RADIO_CLASS, ROW } from "../styles";

interface WinsScopePickerProps {
  mode: RoleMode;
  jobId: string;
  /** Roles whose dates overlap the period. */
  roles: Job[];
  error?: string;
  selectRef?: Ref<HTMLSelectElement>;
  onChange: (mode: RoleMode, jobId?: string) => void;
}

export function WinsScopePicker({
  mode,
  jobId,
  roles,
  error,
  selectRef,
  onChange,
}: WinsScopePickerProps) {
  // Empty under "one" only when the saved role was deleted.
  const missing = mode === "one" && !jobId;

  const chooseOne = () => {
    if (mode === "one") return;
    if (roles.some((r) => r.id === jobId)) return onChange("one", jobId);
    const { current, past } = groupJobs(roles);
    onChange("one", (current[0] ?? past[0])?.id ?? "");
  };

  return (
    <fieldset className="space-y-1">
      <legend className="mb-2 text-sm font-medium text-[var(--text-secondary)]">
        Wins to include
      </legend>

      <label className={ROW}>
        <input
          type="radio"
          name="packet-wins-scope"
          value="all"
          checked={mode === "all"}
          onChange={() => onChange("all")}
          className={RADIO_CLASS}
        />
        <span className="py-1.5 text-sm text-[var(--text-primary)]">All wins in this period</span>
      </label>

      <div>
        <label className={ROW}>
          <input
            type="radio"
            name="packet-wins-scope"
            value="one"
            checked={mode === "one"}
            onChange={chooseOne}
            className={RADIO_CLASS}
          />
          <span className="py-1.5 text-sm text-[var(--text-primary)]">Only wins from one role</span>
        </label>
        {mode === "one" && (
          <div className="ml-10 mt-2 max-w-sm">
            <Select
              ref={selectRef}
              label="Role"
              hint="Certifications are not linked to roles, so all certifications in this period are still listed."
              value={missing ? "" : jobId}
              error={error}
              onChange={(e) => onChange("one", e.target.value)}
            >
              {missing && (
                <option value="" disabled>
                  Deleted role
                </option>
              )}
              <JobOptionGroups jobs={roles} />
            </Select>
          </div>
        )}
      </div>
    </fieldset>
  );
}
