import { useState, useCallback, useEffect, useRef } from "react";
import type { FormEvent } from "react";
import { flushSync } from "react-dom";
import { Link, useNavigate, useSearchParams } from "react-router";
import { Topbar } from "@/components/Topbar";
import { Button } from "@/components/Button";
import { TextInput } from "@/components/TextInput";
import { Select } from "@/components/Select";
import { ConfirmModal } from "@/components/ConfirmModal";
import { RoleBackfillDialog, backfillLabel } from "@/components/RoleBackfillDialog";
import { CategoryBadge, CATEGORY_OPTIONS } from "@/components/CategoryBadge";
import { TagBadge } from "@/components/TagBadge";
import { JobOptionGroups } from "@/components/JobOptionGroups";
import { SavingFields } from "@/components/SavingFields";
import { LiveRegion } from "@/components/LiveRegion";
import { FileTextIcon, SpinnerIcon, TrophyIcon } from "@/components/icons";
import {
  useWinsQuery,
  useCreateWinMutation,
  useDeleteWinMutation,
  useRoleBackfillPreviewQuery,
} from "@/hooks/queries/useWinsQuery";
import type { WinListParams } from "@/hooks/queries/useWinsQuery";
import { useTagsQuery } from "@/hooks/queries/useTagsQuery";
import { useJobsQuery } from "@/hooks/queries/useJobsQuery";
import { useSavingFields } from "@/hooks/useSavingFields";
import { findCoveringJob } from "@/lib/jobs";
import { formatMoney } from "@/lib/money";
import type { Win } from "@/types";

const PAGE_SIZE = 20;

/** Role filter value for wins with no role. */
const NO_ROLE = "none";

function todayISO(): string {
  return new Date().toISOString().slice(0, 10);
}

function savingLabel(win: Win): string | null {
  if (win.saving_minor == null || !win.saving_currency) return null;
  const amount = formatMoney(win.saving_minor, win.saving_currency);
  return win.saving_period === "annual" ? `${amount} a year saved` : `${amount} saved`;
}

export default function WinsList() {
  const navigate = useNavigate();
  const [searchParams, setSearchParams] = useSearchParams();
  const filterJob = searchParams.get("job") ?? "";
  const filterNoRole = filterJob === NO_ROLE;

  // Quick-add form state
  const [title, setTitle] = useState("");
  const [occurredOn, setOccurredOn] = useState(todayISO);
  const [category, setCategory] = useState("general");
  const [showDetails, setShowDetails] = useState(false);
  const [description, setDescription] = useState("");
  const [selectedTagIds, setSelectedTagIds] = useState<string[]>([]);
  const [titleError, setTitleError] = useState("");
  const [quickJobId, setQuickJobId] = useState("");
  const [quickJobChosen, setQuickJobChosen] = useState(false);
  const saving = useSavingFields("quick-add");
  const { reset: resetSaving, validate: validateSaving } = saving;
  const isCostSaving = category === "cost_saving";

  // Filter state
  const [search, setSearch] = useState("");
  const [filterCategory, setFilterCategory] = useState("");
  const [offset, setOffset] = useState(0);

  // The role filter can change from the select or from a role link on a card, so
  // pagination resets whenever the URL value changes rather than in one handler.
  const [lastFilterJob, setLastFilterJob] = useState(filterJob);
  // A role picked in quick-add would otherwise outlive the filter it was picked
  // under, and a new win could land in a role the user is no longer looking at.
  if (lastFilterJob !== filterJob) {
    setLastFilterJob(filterJob);
    setOffset(0);
    setQuickJobChosen(false);
  }

  // Results are only announced once the user has changed a filter, not on first load.
  const filterKey = `${search}\u0000${filterCategory}\u0000${filterJob}`;
  const [lastFilterKey, setLastFilterKey] = useState(filterKey);
  const [filtersChanged, setFiltersChanged] = useState(false);
  if (lastFilterKey !== filterKey) {
    setLastFilterKey(filterKey);
    setFiltersChanged(true);
  }

  const roleFilterRef = useRef<HTMLSelectElement>(null);

  // Delete modal state
  const [deleteTarget, setDeleteTarget] = useState<Win | null>(null);
  const [backfillOpen, setBackfillOpen] = useState(false);

  // Build query params
  const params: WinListParams = {
    limit: PAGE_SIZE,
    offset,
  };
  if (search) params.search = search;
  if (filterCategory) params.category = filterCategory;
  if (filterJob) params.job_id = filterJob;

  const { data: winsData, isLoading, isError, isPlaceholderData } = useWinsQuery(params);
  const { data: tags } = useTagsQuery();
  const { data: jobs } = useJobsQuery();
  const createMutation = useCreateWinMutation();
  const deleteMutation = useDeleteWinMutation();
  const hasJobs = !!jobs && jobs.length > 0;
  const backfillQuery = useRoleBackfillPreviewQuery(hasJobs);
  const linkable = backfillQuery.data?.linkable ?? 0;

  // A win added under a role filter, or under "No role", follows the filter,
  // otherwise it would vanish from the list being viewed. Without a filter it
  // follows the date like the full form until the user picks a role.
  const roleFilterId = filterNoRole ? "" : filterJob;
  const suggestedJobId = filterNoRole
    ? ""
    : roleFilterId || (jobs ? (findCoveringJob(jobs, occurredOn)?.id ?? "") : "");
  const chosenJobId = quickJobChosen ? quickJobId : suggestedJobId;
  const effectiveJobId = jobs && !jobs.some((j) => j.id === chosenJobId) ? "" : chosenJobId;

  const wins = winsData?.wins ?? [];
  const total = winsData?.total ?? wins.length;

  const resetForm = useCallback(() => {
    setTitle("");
    setOccurredOn(todayISO());
    setCategory("general");
    setDescription("");
    setSelectedTagIds([]);
    setShowDetails(false);
    setTitleError("");
    setQuickJobId("");
    setQuickJobChosen(false);
    resetSaving();
  }, [resetSaving]);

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
        // The saving fields live in the details panel, so open it before focusing.
        flushSync(() => setShowDetails(true));
        document.getElementById(savingResult.focusId)?.focus();
        return;
      }

      createMutation.mutate(
        {
          title: trimmed,
          occurred_on: occurredOn,
          category,
          description: description.trim() || undefined,
          tag_ids: selectedTagIds.length > 0 ? selectedTagIds : undefined,
          job_id: effectiveJobId || null,
          ...savingResult.payload,
        },
        { onSuccess: resetForm },
      );
    },
    [
      title,
      occurredOn,
      category,
      description,
      selectedTagIds,
      effectiveJobId,
      isCostSaving,
      validateSaving,
      createMutation,
      resetForm,
    ],
  );

  const handleTagToggle = useCallback((tagId: string) => {
    setSelectedTagIds((prev) =>
      prev.includes(tagId) ? prev.filter((id) => id !== tagId) : [...prev, tagId],
    );
  }, []);

  const handleDelete = useCallback(() => {
    if (!deleteTarget) return;
    deleteMutation.mutate(deleteTarget.id, {
      onSuccess: () => setDeleteTarget(null),
    });
  }, [deleteTarget, deleteMutation]);

  const handleSearchChange = useCallback((value: string) => {
    setSearch(value);
    setOffset(0);
  }, []);

  const handleFilterCategoryChange = useCallback((value: string) => {
    setFilterCategory(value);
    setOffset(0);
  }, []);

  const setFilterJob = useCallback(
    (value: string) => {
      setSearchParams(
        (prev) => {
          const next = new URLSearchParams(prev);
          if (value) next.set("job", value);
          else next.delete("job");
          return next;
        },
        { replace: true },
      );
    },
    [setSearchParams],
  );

  // A stale or hand-edited ?job= (for example a deleted role) would otherwise
  // leave the list silently empty, so drop it once we know the user's roles.
  useEffect(() => {
    if (jobs && filterJob && !filterNoRole && !jobs.some((j) => j.id === filterJob)) {
      setFilterJob("");
    }
  }, [jobs, filterJob, filterNoRole, setFilterJob]);

  // An empty "No role" list only means every win is linked when nothing else narrows it.
  const allLinked = filterNoRole && !search && !filterCategory;

  // Blank while new results load, so the region changes and re-announces even when
  // the count is the same as before.
  let resultsMessage = "";
  if (filtersChanged && winsData && !isLoading && !isError && !isPlaceholderData) {
    if (total === 0) {
      resultsMessage = allLinked
        ? "Every win is linked to a role."
        : filterNoRole
          ? "No wins match these filters."
          : filterJob
            ? "No wins linked to this role yet."
            : "No wins match these filters.";
    } else {
      resultsMessage = total === 1 ? "1 win" : `${total} wins`;
    }
  }

  const hasMore = offset + PAGE_SIZE < total;
  const hasPrevious = offset > 0;

  const submitButton = (
    <Button type="submit" size="sm" loading={createMutation.isPending}>
      Record win
    </Button>
  );

  return (
    <>
      <Topbar title="Wins" />
      <div className="mx-auto max-w-3xl space-y-6 p-4 lg:p-6">
        {/* Quick-add form */}
        <section
          aria-label="Record a new win"
          className="rounded-[var(--radius-xl)] border border-[var(--border-default)]
            bg-[var(--bg-surface)] p-4 lg:p-5"
        >
          <form onSubmit={handleSubmit} className="space-y-3">
            <div className="flex flex-col gap-3 sm:flex-row sm:items-start">
              <div className="flex-1">
                <TextInput
                  placeholder="What did you achieve?"
                  value={title}
                  onChange={(e) => {
                    setTitle(e.target.value);
                    if (titleError) setTitleError("");
                  }}
                  error={titleError}
                  aria-label="Win title"
                  className="!text-base"
                />
              </div>
              <div className="flex gap-2 sm:shrink-0">
                <div className="flex-1 sm:flex-none sm:w-36">
                  <TextInput
                    type="date"
                    value={occurredOn}
                    onChange={(e) => setOccurredOn(e.target.value)}
                    aria-label="Date"
                  />
                </div>
                <div className="flex-1 sm:flex-none sm:w-44">
                  <Select
                    value={category}
                    onChange={(e) => setCategory(e.target.value)}
                    aria-label="Category"
                  >
                    {CATEGORY_OPTIONS.map((opt) => (
                      <option key={opt.value} value={opt.value}>
                        {opt.label}
                      </option>
                    ))}
                  </Select>
                </div>
              </div>
            </div>

            {/* The details panel follows its toggle in the DOM so Tab reaches the new
                fields before the submit button. */}
            <div className="flex items-center justify-between pt-1">
              <button
                type="button"
                onClick={() => setShowDetails(!showDetails)}
                aria-expanded={showDetails}
                aria-controls="quick-add-details"
                className="text-sm text-[var(--text-secondary)] transition-colors
                  hover:text-[var(--text-primary)]"
              >
                {showDetails
                  ? "Hide details"
                  : isCostSaving
                    ? "Add cost saving and details"
                    : "Add details"}
              </button>
              {!showDetails && submitButton}
            </div>

            {/* Expandable details */}
            {showDetails && (
              <div id="quick-add-details" className="space-y-3 pt-1">
                {isCostSaving && <SavingFields {...saving.fieldProps} />}
                <textarea
                  value={description}
                  onChange={(e) => setDescription(e.target.value)}
                  placeholder="Add more details about this win..."
                  rows={3}
                  aria-label="Description"
                  className="w-full resize-y rounded-[var(--radius-md)] border
                    border-[var(--border-default)] bg-[var(--bg-surface)] px-3 py-2 text-sm
                    text-[var(--text-primary)] placeholder:text-[var(--text-tertiary)]
                    transition-colors focus:outline-none focus:ring-2 focus:ring-[var(--accent-default)]
                    focus:ring-offset-1 focus:ring-offset-[var(--bg-base)]"
                />
                {jobs && jobs.length > 0 && (
                  <Select
                    label="Role"
                    hint={
                      roleFilterId
                        ? "Set to the role you are filtering by. Change it if this happened in a different role."
                        : filterNoRole
                          ? "Left empty because you are showing wins with no role. Choose one if this happened in a role."
                          : "Suggested from the date. Change it if this happened in a different role."
                    }
                    value={effectiveJobId}
                    onChange={(e) => {
                      setQuickJobId(e.target.value);
                      setQuickJobChosen(true);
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
                          className={`inline-flex items-center rounded-full px-2.5 py-1 text-xs
                            font-medium transition-all ${
                              selectedTagIds.includes(tag.id)
                                ? "ring-2 ring-offset-1 ring-offset-[var(--bg-surface)]"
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
              </div>
            )}

            {showDetails && <div className="flex justify-end pt-1">{submitButton}</div>}
          </form>
        </section>

        {/* Filters */}
        <section aria-label="Filter wins" className="space-y-3">
          <TextInput
            placeholder="Search wins..."
            value={search}
            onChange={(e) => handleSearchChange(e.target.value)}
            aria-label="Search wins"
          />
          <div className="flex flex-col gap-3 sm:flex-row sm:items-center">
            <div className="w-full sm:w-48">
              <Select
                value={filterCategory}
                onChange={(e) => handleFilterCategoryChange(e.target.value)}
                aria-label="Filter by category"
              >
                <option value="">All categories</option>
                {CATEGORY_OPTIONS.map((opt) => (
                  <option key={opt.value} value={opt.value}>
                    {opt.label}
                  </option>
                ))}
              </Select>
            </div>
            {jobs && jobs.length > 0 && (
              <div className="w-full sm:w-56">
                <Select
                  ref={roleFilterRef}
                  value={filterJob}
                  onChange={(e) => setFilterJob(e.target.value)}
                  aria-label="Filter by role"
                >
                  <option value="">All roles</option>
                  <option value={NO_ROLE}>No role</option>
                  <JobOptionGroups jobs={jobs} />
                </Select>
              </div>
            )}
            {hasJobs && linkable > 0 && (
              <Button
                type="button"
                variant="ghost"
                size="sm"
                className="self-start touch:min-h-11 sm:self-auto"
                onClick={() => setBackfillOpen(true)}
              >
                {backfillLabel(linkable)}
              </Button>
            )}
            <Link
              to="/packets/new"
              className="hidden shrink-0 items-center gap-1.5 rounded-[var(--radius-md)] px-3 py-1.5 text-sm
                font-medium text-[var(--text-secondary)] transition-colors hover:bg-[var(--bg-hover)]
                hover:text-[var(--text-primary)] focus-visible:outline-none focus-visible:ring-2
                focus-visible:ring-[var(--accent-default)] sm:ml-auto sm:inline-flex"
            >
              <FileTextIcon width={16} height={16} aria-hidden="true" />
              Build a review packet
            </Link>
          </div>
          <LiveRegion message={resultsMessage} />
        </section>

        {/* Wins list */}
        <section aria-label="Your wins">
          {isLoading && (
            <div className="flex items-center justify-center py-16" role="status">
              <SpinnerIcon
                width={28}
                height={28}
                className="animate-spin text-[var(--accent-default)]"
                aria-hidden="true"
              />
              <span className="sr-only">Loading wins...</span>
            </div>
          )}

          {isError && (
            <div
              className="rounded-[var(--radius-lg)] border border-[var(--color-error)]/30
                bg-[var(--color-error)]/5 p-4 text-center text-sm text-[var(--color-error)]"
              role="alert"
            >
              Failed to load wins. Please try again later.
            </div>
          )}

          {!isLoading && !isError && wins.length === 0 && filterJob && (
            <div className="py-16 text-center">
              <TrophyIcon
                width={48}
                height={48}
                className="mx-auto mb-4 text-[var(--accent-default)]"
                aria-hidden="true"
              />
              <h2 className="mb-4 text-lg font-semibold text-[var(--text-primary)]">
                {allLinked
                  ? "Every win is linked to a role."
                  : filterNoRole
                    ? "No wins match these filters."
                    : "No wins linked to this role yet."}
              </h2>
              <Button
                variant="secondary"
                size="sm"
                onClick={() => {
                  setFilterJob("");
                  // This button disappears with the empty state, so hand focus to the filter it reset.
                  roleFilterRef.current?.focus();
                }}
              >
                Show all roles
              </Button>
            </div>
          )}

          {!isLoading && !isError && wins.length === 0 && !filterJob && (
            <div className="py-16 text-center">
              <TrophyIcon
                width={48}
                height={48}
                className="mx-auto mb-4 text-[var(--accent-default)]"
                aria-hidden="true"
              />
              <h2 className="mb-1 text-lg font-semibold text-[var(--text-primary)]">
                No wins recorded yet
              </h2>
              <p className="text-sm text-[var(--text-secondary)]">
                Your wins are waiting to be told. Record your first one. Future you will thank you.
              </p>
            </div>
          )}

          {!isLoading && !isError && wins.length > 0 && (
            <ul className="space-y-3" aria-label="Wins list">
              {wins.map((win, index) => (
                <li
                  key={win.id}
                  className="animate-fade-in-up group rounded-[var(--radius-lg)] border
                    border-[var(--border-subtle)] bg-[var(--bg-surface)] p-4 transition-all
                    duration-200 hover:-translate-y-0.5 hover:shadow-lg
                    hover:shadow-stone-900/10 hover:border-[var(--border-default)]"
                  style={{ animationDelay: `${index * 50}ms` }}
                >
                  <div className="flex items-start justify-between gap-3">
                    <div className="min-w-0 flex-1">
                      <div className="mb-1 flex flex-wrap items-center gap-2">
                        <h3 className="font-medium text-[var(--text-primary)]">{win.title}</h3>
                        <CategoryBadge category={win.category} />
                      </div>
                      {savingLabel(win) && (
                        <p className="mb-1 text-sm font-semibold tabular-nums text-[var(--text-primary)]">
                          {savingLabel(win)}
                        </p>
                      )}
                      {win.description && (
                        <p className="mb-2 line-clamp-2 text-sm text-[var(--text-secondary)]">
                          {win.description}
                        </p>
                      )}
                      <div className="flex flex-wrap items-center gap-2">
                        <time
                          dateTime={win.occurred_on}
                          className="text-xs text-[var(--text-tertiary)]"
                        >
                          {new Date(win.occurred_on).toLocaleDateString("en-GB", {
                            day: "numeric",
                            month: "short",
                            year: "numeric",
                          })}
                        </time>
                        {win.job && (
                          <>
                            <span className="text-[var(--text-tertiary)]" aria-hidden="true">
                              &middot;
                            </span>
                            <Link
                              to={`/wins?job=${win.job.id}`}
                              aria-label={`Show wins for ${win.job.title}, ${win.job.company}`}
                              className="min-w-0 max-w-full truncate rounded-sm text-xs
                                text-[var(--text-secondary)] underline underline-offset-2
                                hover:text-[var(--text-primary)]
                                focus-visible:outline-none focus-visible:ring-2
                                focus-visible:ring-[var(--accent-default)]"
                            >
                              {win.job.title}, {win.job.company}
                            </Link>
                          </>
                        )}
                        {win.tags.length > 0 && (
                          <>
                            <span className="text-[var(--text-tertiary)]" aria-hidden="true">
                              &middot;
                            </span>
                            {win.tags.map((tag) => (
                              <TagBadge key={tag.id} tag={tag} />
                            ))}
                          </>
                        )}
                      </div>
                    </div>
                    <div
                      className="flex shrink-0 gap-1 opacity-0 transition-opacity
                        group-hover:opacity-100 group-focus-within:opacity-100 touch:opacity-100"
                    >
                      <Button
                        variant="ghost"
                        size="sm"
                        onClick={() => navigate(`/wins/${win.id}/edit`)}
                        aria-label={`Edit ${win.title}`}
                      >
                        Edit
                      </Button>
                      <Button
                        variant="ghost"
                        size="sm"
                        onClick={() => setDeleteTarget(win)}
                        aria-label={`Delete ${win.title}`}
                      >
                        Delete
                      </Button>
                    </div>
                  </div>
                </li>
              ))}
            </ul>
          )}

          {/* Pagination */}
          {!isLoading && !isError && wins.length > 0 && (hasPrevious || hasMore) && (
            <nav aria-label="Pagination" className="flex items-center justify-between pt-4">
              <Button
                variant="secondary"
                size="sm"
                onClick={() => setOffset(Math.max(0, offset - PAGE_SIZE))}
                disabled={!hasPrevious}
              >
                Previous
              </Button>
              <span className="text-xs text-[var(--text-tertiary)]">
                Showing {offset + 1} to {Math.min(offset + PAGE_SIZE, total)} of {total}
              </span>
              <Button
                variant="secondary"
                size="sm"
                onClick={() => setOffset(offset + PAGE_SIZE)}
                disabled={!hasMore}
              >
                Next
              </Button>
            </nav>
          )}
        </section>
      </div>

      {/* Delete confirmation modal */}
      <ConfirmModal
        open={!!deleteTarget}
        onClose={() => setDeleteTarget(null)}
        onConfirm={handleDelete}
        title="Delete win"
        message={`Are you sure you want to delete "${deleteTarget?.title}"? This action cannot be undone.`}
        confirmLabel="Delete"
        loading={deleteMutation.isPending}
      />
      <RoleBackfillDialog
        open={backfillOpen}
        onClose={() => setBackfillOpen(false)}
        preview={backfillQuery.data}
        fallbackFocusRef={roleFilterRef}
      />
    </>
  );
}
