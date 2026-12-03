import { useMemo } from "react";
import { groupJobs, jobLabel } from "@/lib/jobs";
import type { Job } from "@/types";

// Option groups for a role <select>. Callers supply their own leading option.
export function JobOptionGroups({ jobs }: { jobs: Job[] }) {
  const { current, past } = useMemo(() => groupJobs(jobs), [jobs]);

  return (
    <>
      {current.length > 0 && (
        <optgroup label="Current roles">
          {current.map((job) => (
            <option key={job.id} value={job.id}>
              {jobLabel(job)}
            </option>
          ))}
        </optgroup>
      )}
      {past.length > 0 && (
        <optgroup label="Past roles">
          {past.map((job) => (
            <option key={job.id} value={job.id}>
              {jobLabel(job)}
            </option>
          ))}
        </optgroup>
      )}
    </>
  );
}
