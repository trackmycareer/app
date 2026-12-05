import { useState, useEffect, useCallback } from "react";
import { flushSync } from "react-dom";
import type { FormEvent } from "react";
import { useParams, useNavigate, useLocation } from "react-router";
import { useQueryClient } from "@tanstack/react-query";
import { toast } from "sonner";
import { Topbar } from "@/components/Topbar";
import { TextInput } from "@/components/TextInput";
import { CompanyAutocomplete } from "@/components/CompanyAutocomplete";
import { JobTitleAutocomplete } from "@/components/JobTitleAutocomplete";
import { LocationAutocomplete } from "@/components/LocationAutocomplete";
import { Select } from "@/components/Select";
import { SpinnerIcon } from "@/components/icons";
import { FormActionBar } from "@/components/FormActionBar";
import { UnsavedChangesModal } from "@/components/UnsavedChangesModal";
import { RecordLoadError, isNotFoundError } from "@/components/search/ItemGoneNotice";
import { useFormSnapshot } from "@/hooks/useFormSnapshot";
import { useUnsavedChangesGuard } from "@/hooks/useUnsavedChangesGuard";
import {
  useJobQuery,
  useCreateJobMutation,
  useUpdateJobMutation,
} from "@/hooks/queries/useJobsQuery";
import { useCompensationQuery, compensationKeys } from "@/hooks/queries/useCompensationQuery";
import { useReminderPreferencesQuery } from "@/hooks/queries/useNotificationsQuery";
import { apiClient } from "@/lib/api";
import { JobCompensationSection } from "./JobCompensationSection";
import { FIRST_MONTH_ID, ReviewCycleFields } from "./components/ReviewCycleFields";
import type { ReviewDraft } from "./components/ReviewCycleFields";
import { addMonths, todayISO as localTodayISO } from "@/lib/dates";
import {
  draftFromCompensation,
  draftToPayload,
  isBlankNewDraft,
  parseDraftAmounts,
} from "@/lib/compensationDraft";
import type { CompensationDraft } from "@/lib/compensationDraft";

const EMPLOYMENT_TYPE_OPTIONS = [
  { value: "full_time", label: "Full-time" },
  { value: "part_time", label: "Part-time" },
  { value: "contract", label: "Contract" },
  { value: "freelance", label: "Freelance" },
  { value: "internship", label: "Internship" },
  { value: "education", label: "Education" },
  { value: "volunteer", label: "Volunteer" },
];

const TRANSITION_TYPE_OPTIONS = [
  { value: "", label: "None" },
  { value: "promotion", label: "Promotion" },
  { value: "lateral_move", label: "Lateral move" },
  { value: "company_change", label: "Company change" },
  { value: "first_role", label: "First role" },
];

function todayISO(): string {
  return new Date().toISOString().slice(0, 10);
}

// Most contract, freelance and internship roles have no review cycle.
const REVIEW_DEFAULT_ON = new Set(["full_time", "part_time"]);

export default function JobForm() {
  const { id } = useParams();
  const navigate = useNavigate();
  const routerLocation = useLocation();
  const isEditing = !!id;

  // When creating, an accepted application can pass company/title to prefill.
  const prefill = (routerLocation.state ?? null) as { company?: string; title?: string } | null;

  const {
    data: existingJob,
    isLoading: isLoadingJob,
    error: jobError,
    refetch: refetchJob,
  } = useJobQuery(id ?? "");
  // A record that no longer exists replaces the form, so it must not hold the page.
  const recordGone = isEditing && isNotFoundError(jobError);
  const { data: existingComp, isError: compFailed } = useCompensationQuery({
    enabled: isEditing,
  });
  const createMutation = useCreateJobMutation();
  const updateMutation = useUpdateJobMutation();
  const queryClient = useQueryClient();

  const [company, setCompany] = useState(() => (!isEditing && prefill?.company) || "");
  const [title, setTitle] = useState(() => (!isEditing && prefill?.title) || "");
  const [startDate, setStartDate] = useState(todayISO);
  const [endDate, setEndDate] = useState("");
  const [currentlyWorking, setCurrentlyWorking] = useState(true);
  const [employmentType, setEmploymentType] = useState("full_time");
  const [transitionType, setTransitionType] = useState("");
  const [location, setLocation] = useState("");
  const [workMode, setWorkMode] = useState("onsite");
  const [responsibilities, setResponsibilities] = useState("");
  const [notes, setNotes] = useState("");
  const [review, setReview] = useState<ReviewDraft>({
    reminders: true,
    months: [],
    nextDate: "",
  });
  // In a new form the reminder follows the employment type until the user
  // ticks or unticks it themselves.
  const [reviewTouched, setReviewTouched] = useState(false);
  const [monthsError, setMonthsError] = useState("");
  const [nextDateError, setNextDateError] = useState("");
  const { data: reminderPrefs } = useReminderPreferencesQuery();

  const [companyError, setCompanyError] = useState("");
  const [titleError, setTitleError] = useState("");
  const [startDateError, setStartDateError] = useState("");
  const [populated, setPopulated] = useState(false);

  const [compEntries, setCompEntries] = useState<CompensationDraft[]>([]);
  const [originalCompIds, setOriginalCompIds] = useState<string[]>([]);
  const [compPopulated, setCompPopulated] = useState(false);
  const [compErrorKeys, setCompErrorKeys] = useState<string[]>([]);
  const [submitting, setSubmitting] = useState(false);

  // Editing any compensation row clears its validation error.
  const handleCompChange = useCallback((next: CompensationDraft[]) => {
    setCompEntries(next);
    setCompErrorKeys((prev) => (prev.length ? [] : prev));
  }, []);

  // Blank new pay rows are skipped on save, so adding one is not an edit.
  // Row keys are React identities, not values.
  const { dirty } = useFormSnapshot(
    {
      company,
      title,
      startDate,
      endDate: currentlyWorking ? "" : endDate,
      currentlyWorking,
      employmentType,
      transitionType,
      location,
      workMode,
      responsibilities,
      notes,
      review: currentlyWorking ? review : null,
      comp: compEntries.filter((d) => !isBlankNewDraft(d)).map((d) => ({ ...d, key: "" })),
    },
    isEditing ? populated && compPopulated : true,
  );
  const { blocker, allowLeave } = useUnsavedChangesGuard(dirty && !recordGone);

  const handleDiscard = useCallback(() => {
    setCompanyError("");
    setTitleError("");
    setStartDateError("");
    setMonthsError("");
    setNextDateError("");
    setCompErrorKeys([]);
    setPopulated(false);
    setCompPopulated(false);
  }, []);

  // Populate form when editing
  useEffect(() => {
    if (isEditing && existingJob && !populated) {
      setCompany(existingJob.company);
      setTitle(existingJob.title);
      setStartDate(existingJob.start_date.slice(0, 10));
      if (existingJob.end_date) {
        setEndDate(existingJob.end_date.slice(0, 10));
        setCurrentlyWorking(false);
      } else {
        setEndDate("");
        setCurrentlyWorking(true);
      }
      setEmploymentType(existingJob.employment_type);
      setTransitionType(existingJob.transition_type ?? "");
      setLocation(existingJob.location ?? "");
      setWorkMode(existingJob.work_mode || "onsite");
      setResponsibilities(existingJob.responsibilities ?? "");
      setNotes(existingJob.notes ?? "");
      setReview({
        reminders: existingJob.review?.reminders ?? false,
        months: existingJob.review?.months ?? [],
        nextDate: existingJob.review?.next_date ?? "",
      });
      setReviewTouched(true);
      setPopulated(true);
    }
  }, [isEditing, existingJob, populated]);

  // Load this role's existing compensation history once, when editing. If it
  // fails to load, the section starts empty so the rest of the form is still guarded.
  useEffect(() => {
    if (isEditing && !compPopulated && (existingComp || compFailed)) {
      const mine = existingComp?.filter((c) => c.job_id === id) ?? [];
      setCompEntries(mine.map(draftFromCompensation));
      setOriginalCompIds(mine.map((c) => c.id));
      setCompPopulated(true);
    }
  }, [isEditing, existingComp, compFailed, id, compPopulated]);

  // After the job is saved, reconcile its compensation entries: update existing
  // rows, create new ones, and delete rows the user removed. The job is already
  // persisted, so a failed entry is surfaced via a toast rather than blocking.
  const syncCompensation = useCallback(
    async (jobId: string) => {
      const currentIds = new Set(compEntries.filter((e) => e.id).map((e) => e.id as string));
      const toDelete = originalCompIds.filter((cid) => !currentIds.has(cid));

      const ops: Promise<unknown>[] = [];
      for (const draft of compEntries) {
        const payload = draftToPayload(draft, jobId);
        if (draft.id) {
          if (payload) ops.push(apiClient.compensation.update(draft.id, payload));
        } else if (!isBlankNewDraft(draft) && payload) {
          ops.push(apiClient.compensation.create(payload));
        }
      }
      for (const delId of toDelete) ops.push(apiClient.compensation.delete(delId));

      if (ops.length === 0) return;

      const results = await Promise.allSettled(ops);
      queryClient.invalidateQueries({ queryKey: compensationKeys.lists() });

      const failed = results.filter((r) => r.status === "rejected").length;
      if (failed > 0) {
        toast.error(
          `${failed} compensation ${failed === 1 ? "entry" : "entries"} could not be saved`,
        );
      }
    },
    [compEntries, originalCompIds, queryClient],
  );

  const handleSubmit = useCallback(
    async (e: FormEvent) => {
      e.preventDefault();

      const trimmedCompany = company.trim();
      const trimmedTitle = title.trim();
      let hasError = false;

      if (!trimmedCompany) {
        setCompanyError("Company is required");
        hasError = true;
      } else {
        setCompanyError("");
      }

      if (!trimmedTitle) {
        setTitleError("Title is required");
        hasError = true;
      } else {
        setTitleError("");
      }

      if (!startDate) {
        setStartDateError("Start date is required");
        hasError = true;
      } else {
        setStartDateError("");
      }

      if (hasError) return;

      if (currentlyWorking && review.reminders) {
        const monthsMissing = review.months.length === 0;
        const tooFar = !!review.nextDate && review.nextDate > addMonths(localTodayISO(), 36);
        // Render the error text before moving focus, so it is read with the field.
        flushSync(() => {
          setMonthsError(monthsMissing ? "Choose at least one month, or untick the reminder." : "");
          setNextDateError(tooFar ? "Next review date must be within 3 years." : "");
        });
        if (monthsMissing || tooFar) {
          document.getElementById(monthsMissing ? FIRST_MONTH_ID : "review-next-date")?.focus();
          return;
        }
      } else {
        setMonthsError("");
        setNextDateError("");
      }

      // Validate the compensation rows before persisting anything.
      const invalidKeys = compEntries
        .filter((d) => parseDraftAmounts(d) === null)
        .map((d) => d.key);
      if (invalidKeys.length > 0) {
        setCompErrorKeys(invalidKeys);
        requestAnimationFrame(() => {
          document.getElementById(`job-comp-${invalidKeys[0]}-base`)?.focus();
        });
        return;
      }
      setCompErrorKeys([]);

      const payload = {
        company: trimmedCompany,
        title: trimmedTitle,
        start_date: startDate,
        end_date: currentlyWorking ? null : endDate || null,
        employment_type: employmentType,
        transition_type: transitionType || null,
        location: location.trim() || null,
        work_mode: workMode,
        responsibilities: responsibilities.trim() || null,
        notes: notes.trim() || null,
        // Ended roles keep whatever review cycle they had; nothing is sent for them.
        ...(currentlyWorking
          ? {
              review: {
                reminders: review.reminders,
                months: review.reminders ? review.months : [],
                next_date: review.reminders ? review.nextDate || null : null,
              },
            }
          : {}),
      };

      setSubmitting(true);
      try {
        let jobId: string;
        if (isEditing && id) {
          await updateMutation.mutateAsync({ id, data: payload });
          jobId = id;
        } else {
          const created = await createMutation.mutateAsync(payload);
          jobId = created.id;
        }
        await syncCompensation(jobId);
        allowLeave();
        navigate("/jobs");
      } catch {
        // Job mutation failures are surfaced by the axios response interceptor.
      } finally {
        setSubmitting(false);
      }
    },
    [
      company,
      title,
      startDate,
      endDate,
      currentlyWorking,
      employmentType,
      transitionType,
      location,
      workMode,
      responsibilities,
      notes,
      review,
      isEditing,
      id,
      createMutation,
      updateMutation,
      navigate,
      compEntries,
      syncCompensation,
      allowLeave,
    ],
  );

  const isPending = createMutation.isPending || updateMutation.isPending || submitting;

  if (isEditing && isLoadingJob) {
    return (
      <>
        <Topbar title="Edit Role" />
        <div className="flex items-center justify-center py-16" role="status">
          <SpinnerIcon
            width={28}
            height={28}
            className="animate-spin text-[var(--accent-default)]"
            aria-hidden="true"
          />
          <span className="sr-only">Loading role...</span>
        </div>
      </>
    );
  }

  if (isEditing && jobError && (recordGone || !existingJob)) {
    return (
      <>
        <Topbar title="Edit Role" />
        <div className="mx-auto max-w-2xl p-4 lg:p-6">
          <RecordLoadError
            error={jobError}
            typeLabel="job"
            listPath="/jobs"
            onRetry={() => void refetchJob()}
          />
        </div>
      </>
    );
  }

  return (
    <>
      <Topbar title={isEditing ? "Edit Role" : "New Role"} />
      <div className="mx-auto max-w-2xl p-4 lg:p-6">
        <form onSubmit={handleSubmit} className="space-y-5">
          <CompanyAutocomplete
            label="Company"
            placeholder="Company name"
            value={company}
            onChange={(value) => {
              setCompany(value);
              if (companyError) setCompanyError("");
            }}
            error={companyError}
            required
          />

          <JobTitleAutocomplete
            label="Job title"
            placeholder="Your role or position"
            value={title}
            onChange={(value) => {
              setTitle(value);
              if (titleError) setTitleError("");
            }}
            error={titleError}
            required
          />

          <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
            <TextInput
              label="Start date"
              type="date"
              value={startDate}
              onChange={(e) => {
                setStartDate(e.target.value);
                if (startDateError) setStartDateError("");
              }}
              error={startDateError}
              required
            />
            <div className="flex flex-col gap-1.5">
              {!currentlyWorking && (
                <TextInput
                  label="End date"
                  type="date"
                  value={endDate}
                  onChange={(e) => setEndDate(e.target.value)}
                />
              )}
              <label className="flex items-center gap-2 text-sm text-[var(--text-secondary)]">
                <input
                  type="checkbox"
                  checked={currentlyWorking}
                  onChange={(e) => {
                    setCurrentlyWorking(e.target.checked);
                    if (e.target.checked) setEndDate("");
                  }}
                  className="h-4 w-4 rounded border-[var(--border-default)]
                    text-[var(--accent-default)] focus:ring-[var(--accent-default)]"
                />
                I currently work here
              </label>
            </div>
          </div>

          <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
            <Select
              label="Employment type"
              value={employmentType}
              onChange={(e) => {
                setEmploymentType(e.target.value);
                if (!isEditing && !reviewTouched) {
                  setReview((prev) => ({
                    ...prev,
                    reminders: REVIEW_DEFAULT_ON.has(e.target.value),
                  }));
                }
              }}
            >
              {EMPLOYMENT_TYPE_OPTIONS.map((opt) => (
                <option key={opt.value} value={opt.value}>
                  {opt.label}
                </option>
              ))}
            </Select>

            <Select
              label="Transition type"
              value={transitionType}
              onChange={(e) => setTransitionType(e.target.value)}
            >
              {TRANSITION_TYPE_OPTIONS.map((opt) => (
                <option key={opt.value} value={opt.value}>
                  {opt.label}
                </option>
              ))}
            </Select>
          </div>

          <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
            <LocationAutocomplete
              label="Location"
              placeholder="e.g. London, UK"
              value={location}
              onChange={(value) => setLocation(value)}
            />
            <Select
              label="Work mode"
              value={workMode}
              onChange={(e) => setWorkMode(e.target.value)}
            >
              <option value="onsite">On-site</option>
              <option value="hybrid">Hybrid</option>
              <option value="remote">Remote</option>
            </Select>
          </div>

          <div className="flex flex-col gap-1.5">
            <label
              htmlFor="job-responsibilities"
              className="text-sm font-medium text-[var(--text-secondary)]"
            >
              Responsibilities
            </label>
            <textarea
              id="job-responsibilities"
              value={responsibilities}
              onChange={(e) => setResponsibilities(e.target.value)}
              placeholder="Describe your key responsibilities..."
              rows={4}
              className="w-full resize-y rounded-[var(--radius-md)] border
                border-[var(--border-default)] bg-[var(--bg-surface)] px-3 py-2 text-sm
                text-[var(--text-primary)] placeholder:text-[var(--text-tertiary)]
                transition-colors focus:outline-none focus:ring-2
                focus:ring-[var(--accent-default)] focus:ring-offset-1
                focus:ring-offset-[var(--bg-base)]"
            />
          </div>

          <div className="flex flex-col gap-1.5">
            <label htmlFor="job-notes" className="text-sm font-medium text-[var(--text-secondary)]">
              Notes
            </label>
            <textarea
              id="job-notes"
              value={notes}
              onChange={(e) => setNotes(e.target.value)}
              placeholder="Any additional notes about this role..."
              rows={3}
              className="w-full resize-y rounded-[var(--radius-md)] border
                border-[var(--border-default)] bg-[var(--bg-surface)] px-3 py-2 text-sm
                text-[var(--text-primary)] placeholder:text-[var(--text-tertiary)]
                transition-colors focus:outline-none focus:ring-2
                focus:ring-[var(--accent-default)] focus:ring-offset-1
                focus:ring-offset-[var(--bg-base)]"
            />
          </div>

          <ReviewCycleFields
            value={review}
            onChange={(next) => {
              if (next.reminders !== review.reminders) setReviewTouched(true);
              if (next.months.length > 0 || !next.reminders) setMonthsError("");
              if (next.nextDate !== review.nextDate) setNextDateError("");
              setReview(next);
            }}
            current={currentlyWorking}
            leadWeeks={reminderPrefs?.review_lead_weeks ?? 4}
            monthsError={monthsError}
            nextDateError={nextDateError}
            ready={!isEditing || populated}
          />

          <div className="border-t border-[var(--border-subtle)] pt-5">
            <JobCompensationSection
              entries={compEntries}
              onChange={handleCompChange}
              errorKeys={compErrorKeys}
            />
          </div>

          <FormActionBar
            dirty={dirty}
            saving={isPending}
            mode={isEditing ? "edit" : "create"}
            submitLabel="Add role"
            onDiscard={handleDiscard}
            onCancel={() => navigate("/jobs")}
          />
        </form>
      </div>
      <UnsavedChangesModal blocker={blocker} />
    </>
  );
}
