import { useState, useEffect, useCallback, useMemo } from "react";
import type { FormEvent } from "react";
import { useParams, useNavigate } from "react-router";
import { Topbar } from "@/components/Topbar";
import { TextInput } from "@/components/TextInput";
import { Select } from "@/components/Select";
import { JobOptionGroups } from "@/components/JobOptionGroups";
import { Notice } from "@/components/Notice";
import { SavingFields } from "@/components/SavingFields";
import { SpinnerIcon } from "@/components/icons";
import { FormActionBar } from "@/components/FormActionBar";
import { UnsavedChangesModal } from "@/components/UnsavedChangesModal";
import { RecordLoadError, isNotFoundError } from "@/components/search/ItemGoneNotice";
import { CATEGORY_OPTIONS } from "@/components/CategoryBadge";
import {
  useWinQuery,
  useCreateWinMutation,
  useUpdateWinMutation,
} from "@/hooks/queries/useWinsQuery";
import { useTagsQuery } from "@/hooks/queries/useTagsQuery";
import { useJobsQuery } from "@/hooks/queries/useJobsQuery";
import { useSavingFields } from "@/hooks/useSavingFields";
import { idSet, useFormSnapshot } from "@/hooks/useFormSnapshot";
import { useUnsavedChangesGuard } from "@/hooks/useUnsavedChangesGuard";
import { findCoveringJob } from "@/lib/jobs";

const SAVING_REMOVAL_MESSAGE = "The saving will be removed when you save.";

function todayISO(): string {
  return new Date().toISOString().slice(0, 10);
}

export default function WinForm() {
  const { id } = useParams();
  const navigate = useNavigate();
  const isEditing = !!id;

  const {
    data: existingWin,
    isLoading: isLoadingWin,
    error: winError,
    refetch: refetchWin,
  } = useWinQuery(id ?? "");
  // A record that no longer exists replaces the form, so it must not hold the page.
  const recordGone = isEditing && isNotFoundError(winError);
  const { data: tags } = useTagsQuery();
  const { data: jobs, isError: jobsFailed } = useJobsQuery();
  const createMutation = useCreateWinMutation();
  const updateMutation = useUpdateWinMutation();

  const [title, setTitle] = useState("");
  const [description, setDescription] = useState("");
  const [occurredOn, setOccurredOn] = useState(todayISO);
  const [category, setCategory] = useState("general");
  const [selectedTagIds, setSelectedTagIds] = useState<string[]>([]);
  const [titleError, setTitleError] = useState("");
  const [jobId, setJobId] = useState("");
  const [jobChosenManually, setJobChosenManually] = useState(false);
  const saving = useSavingFields("win-form");
  const { populate: populateSaving, validate: validateSaving, reset: resetSaving } = saving;
  const [populated, setPopulated] = useState(false);

  // New wins follow the date to a role until the user picks one themselves.
  // Existing wins keep whatever role they were saved with.
  const suggestedJobId = useMemo(
    () => (jobs ? (findCoveringJob(jobs, occurredOn)?.id ?? "") : ""),
    [jobs, occurredOn],
  );
  const chosenJobId = isEditing || jobChosenManually ? jobId : suggestedJobId;
  // A role deleted since the win was cached would otherwise be sent back and rejected.
  const effectiveJobId = jobs && !jobs.some((j) => j.id === chosenJobId) ? "" : chosenJobId;

  const isCostSaving = category === "cost_saving";
  // Gated on populated so the warning cannot flash before the saved category loads.
  const savingWillBeRemoved =
    isEditing && populated && !isCostSaving && existingWin?.saving_minor != null;

  // The role suggested from the date is not an edit, only a choice that differs
  // from it. Wrapping the choice keeps an explicit "None" distinct from no choice.
  const { dirty } = useFormSnapshot(
    {
      title,
      description,
      occurredOn,
      category,
      tagIds: idSet(selectedTagIds),
      jobId: isEditing
        ? effectiveJobId
        : effectiveJobId === suggestedJobId
          ? null
          : { chosen: effectiveJobId },
      saving: isCostSaving
        ? {
            amount: saving.fieldProps.amount,
            currency: saving.fieldProps.currency,
            period: saving.fieldProps.period,
          }
        : null,
    },
    // A failed role list must not switch the guard off for the rest of the form.
    isEditing ? populated && (!!jobs || jobsFailed) : true,
  );
  const { blocker, allowLeave } = useUnsavedChangesGuard(dirty && !recordGone);

  const handleDiscard = useCallback(() => {
    setTitleError("");
    resetSaving();
    setPopulated(false);
  }, [resetSaving]);

  // Populate form when editing an existing win
  useEffect(() => {
    if (isEditing && existingWin && !populated) {
      setTitle(existingWin.title);
      setDescription(existingWin.description ?? "");
      setOccurredOn(existingWin.occurred_on.slice(0, 10));
      setCategory(existingWin.category);
      setSelectedTagIds(existingWin.tags.map((t) => t.id));
      setJobId(existingWin.job_id ?? "");
      populateSaving(existingWin);
      setPopulated(true);
    }
  }, [isEditing, existingWin, populated, populateSaving]);

  const handleTagToggle = useCallback((tagId: string) => {
    setSelectedTagIds((prev) =>
      prev.includes(tagId) ? prev.filter((tid) => tid !== tagId) : [...prev, tagId],
    );
  }, []);

  const handleSubmit = useCallback(
    (e: FormEvent) => {
      e.preventDefault();
      const trimmed = title.trim();
      if (!trimmed) {
        setTitleError("Title is required");
        return;
      }
      setTitleError("");

      const savingResult = validateSaving(isCostSaving);
      if (!savingResult.ok) {
        document.getElementById(savingResult.focusId)?.focus();
        return;
      }

      const payload = {
        title: trimmed,
        // Sent even when empty so that clearing the box on edit clears the stored description.
        description: description.trim(),
        occurred_on: occurredOn,
        category,
        // Always sent so that deselecting every tag on edit clears them.
        tag_ids: selectedTagIds,
        job_id: effectiveJobId || null,
        ...savingResult.payload,
      };

      const onSuccess = () => {
        allowLeave();
        navigate("/wins");
      };
      if (isEditing && id) {
        updateMutation.mutate({ id, data: payload }, { onSuccess });
      } else {
        createMutation.mutate(payload, { onSuccess });
      }
    },
    [
      title,
      description,
      occurredOn,
      category,
      selectedTagIds,
      validateSaving,
      isCostSaving,
      effectiveJobId,
      isEditing,
      id,
      createMutation,
      updateMutation,
      navigate,
      allowLeave,
    ],
  );

  const isPending = createMutation.isPending || updateMutation.isPending;

  if (isEditing && isLoadingWin) {
    return (
      <>
        <Topbar title="Edit Win" />
        <div className="flex items-center justify-center py-16" role="status">
          <SpinnerIcon
            width={28}
            height={28}
            className="animate-spin text-[var(--accent-default)]"
            aria-hidden="true"
          />
          <span className="sr-only">Loading win...</span>
        </div>
      </>
    );
  }

  if (isEditing && winError && (recordGone || !existingWin)) {
    return (
      <>
        <Topbar title="Edit Win" />
        <div className="mx-auto max-w-2xl p-4 lg:p-6">
          <RecordLoadError
            error={winError}
            typeLabel="win"
            listPath="/wins"
            onRetry={() => void refetchWin()}
          />
        </div>
      </>
    );
  }

  return (
    <>
      <Topbar title={isEditing ? "Edit Win" : "New Win"} />
      <div className="mx-auto max-w-2xl p-4 lg:p-6">
        <form onSubmit={handleSubmit} noValidate className="space-y-5">
          <TextInput
            label="Title"
            placeholder="What did you achieve?"
            value={title}
            onChange={(e) => {
              setTitle(e.target.value);
              if (titleError) setTitleError("");
            }}
            error={titleError}
            required
          />

          <div className="flex flex-col gap-1.5">
            <label
              htmlFor="win-description"
              className="text-sm font-medium text-[var(--text-secondary)]"
            >
              Description
            </label>
            <textarea
              id="win-description"
              value={description}
              onChange={(e) => setDescription(e.target.value)}
              placeholder="Provide more detail about this achievement..."
              rows={4}
              className="w-full resize-y rounded-[var(--radius-md)] border
                border-[var(--border-default)] bg-[var(--bg-surface)] px-3 py-2 text-sm
                text-[var(--text-primary)] placeholder:text-[var(--text-tertiary)]
                transition-colors focus:outline-none focus:ring-2 focus:ring-[var(--accent-default)]
                focus:ring-offset-1 focus:ring-offset-[var(--bg-base)]"
            />
          </div>

          <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
            <TextInput
              label="Date"
              type="date"
              value={occurredOn}
              onChange={(e) => setOccurredOn(e.target.value)}
            />
            <Select label="Category" value={category} onChange={(e) => setCategory(e.target.value)}>
              {CATEGORY_OPTIONS.map((opt) => (
                <option key={opt.value} value={opt.value}>
                  {opt.label}
                </option>
              ))}
            </Select>
          </div>

          {isCostSaving && <SavingFields {...saving.fieldProps} />}

          {/* One always-mounted status region, so the warning is announced once when it appears. */}
          <div role="status" aria-live="polite" aria-atomic="true">
            {savingWillBeRemoved && <Notice tone="warning">{SAVING_REMOVAL_MESSAGE}</Notice>}
          </div>

          {jobs && jobs.length > 0 && (
            <Select
              label="Role"
              hint={
                isEditing
                  ? "The role this happened in."
                  : "Suggested from the date. Change it if this happened in a different role."
              }
              value={effectiveJobId}
              onChange={(e) => {
                setJobId(e.target.value);
                setJobChosenManually(true);
              }}
            >
              <option value="">None</option>
              <JobOptionGroups jobs={jobs} />
            </Select>
          )}

          {tags && tags.length > 0 && (
            <fieldset>
              <legend className="mb-1.5 text-sm font-medium text-[var(--text-secondary)]">
                Tags
              </legend>
              <div className="flex flex-wrap gap-2" role="group" aria-label="Select tags">
                {tags.map((tag) => (
                  <button
                    key={tag.id}
                    type="button"
                    onClick={() => handleTagToggle(tag.id)}
                    className={`inline-flex items-center rounded-full px-3 py-1.5 text-xs
                      font-medium transition-all ${
                        selectedTagIds.includes(tag.id)
                          ? "ring-2 ring-offset-1 ring-offset-[var(--bg-base)]"
                          : "opacity-60 hover:opacity-100"
                      }`}
                    style={{
                      backgroundColor: tag.colour + "20",
                      color: tag.colour,
                      ...(selectedTagIds.includes(tag.id) ? { ringColor: tag.colour } : {}),
                    }}
                    aria-pressed={selectedTagIds.includes(tag.id)}
                  >
                    {tag.name}
                  </button>
                ))}
              </div>
            </fieldset>
          )}

          <FormActionBar
            dirty={dirty}
            saving={isPending}
            mode={isEditing ? "edit" : "create"}
            submitLabel="Create win"
            onDiscard={handleDiscard}
            onCancel={() => navigate("/wins")}
          />
        </form>
      </div>
      <UnsavedChangesModal blocker={blocker} />
    </>
  );
}
