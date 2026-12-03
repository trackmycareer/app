import { useState, useEffect, useCallback, useMemo } from "react";
import type { FormEvent } from "react";
import { useParams, useNavigate } from "react-router";
import { Topbar } from "@/components/Topbar";
import { Button } from "@/components/Button";
import { TextInput } from "@/components/TextInput";
import { Select } from "@/components/Select";
import { CurrencyAutocomplete } from "@/components/CurrencyAutocomplete";
import { JobOptionGroups } from "@/components/JobOptionGroups";
import { Notice } from "@/components/Notice";
import { SpinnerIcon } from "@/components/icons";
import { CATEGORY_OPTIONS } from "@/components/CategoryBadge";
import {
  useWinQuery,
  useCreateWinMutation,
  useUpdateWinMutation,
} from "@/hooks/queries/useWinsQuery";
import { useTagsQuery } from "@/hooks/queries/useTagsQuery";
import { useJobsQuery } from "@/hooks/queries/useJobsQuery";
import { findCoveringJob } from "@/lib/jobs";
import { minorToMajor } from "@/lib/money";
import type { SavingPeriod } from "@/types";

const SAVING_REMOVAL_MESSAGE = "The saving will be removed when you save.";
const SAVING_AMOUNT_ID = "saving-amount";
const SAVING_CURRENCY_ID = "saving-currency";
// 100,000,000,000 in major units, the largest saving the form accepts.
const MAX_SAVING_MINOR = 100_000_000_000 * 100;
const CURRENCY_PATTERN = /^[A-Za-z]{3}$/;

// Accepts "12000", "12,000" and "12,000.50". Parsed from the string rather than
// through floating point so that "1.005" cannot drift by a penny.
const AMOUNT_PATTERN = /^(\d+|\d{1,3}(,\d{3})+)(\.\d{1,2})?$/;

function parseAmountToMinor(text: string): number | null {
  if (!AMOUNT_PATTERN.test(text)) return null;
  const [whole, fraction = ""] = text.replace(/,/g, "").split(".");
  const minor = Number(whole) * 100 + Number(fraction.padEnd(2, "0"));
  return Number.isSafeInteger(minor) ? minor : null;
}

function todayISO(): string {
  return new Date().toISOString().slice(0, 10);
}

export default function WinForm() {
  const { id } = useParams();
  const navigate = useNavigate();
  const isEditing = !!id;

  const { data: existingWin, isLoading: isLoadingWin } = useWinQuery(id ?? "");
  const { data: tags } = useTagsQuery();
  const { data: jobs } = useJobsQuery();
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
  const [savingAmount, setSavingAmount] = useState("");
  const [savingCurrency, setSavingCurrency] = useState("GBP");
  const [savingPeriod, setSavingPeriod] = useState<SavingPeriod>("one_off");
  const [savingError, setSavingError] = useState("");
  const [currencyError, setCurrencyError] = useState("");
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

  // Populate form when editing an existing win
  useEffect(() => {
    if (isEditing && existingWin && !populated) {
      setTitle(existingWin.title);
      setDescription(existingWin.description ?? "");
      setOccurredOn(existingWin.occurred_on.slice(0, 10));
      setCategory(existingWin.category);
      setSelectedTagIds(existingWin.tags.map((t) => t.id));
      setJobId(existingWin.job_id ?? "");
      if (existingWin.saving_minor != null) {
        setSavingAmount(String(minorToMajor(existingWin.saving_minor)));
      }
      setSavingCurrency(existingWin.saving_currency ?? "GBP");
      setSavingPeriod(existingWin.saving_period ?? "one_off");
      setPopulated(true);
    }
  }, [isEditing, existingWin, populated]);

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

      // The amount is optional, but anything entered must be a valid figure above zero.
      // The currency only matters once there is an amount to attach it to.
      const amountText = savingAmount.trim();
      const currencyText = savingCurrency.trim();
      let savingMinor: number | null = null;
      let amountProblem = "";
      let currencyProblem = "";
      if (isCostSaving && amountText) {
        savingMinor = parseAmountToMinor(amountText);
        if (savingMinor === null) {
          amountProblem = "Enter an amount such as 12000 or 12,000.50.";
        } else if (savingMinor < 1) {
          amountProblem = "Enter an amount greater than 0.";
        } else if (savingMinor > MAX_SAVING_MINOR) {
          amountProblem = "Enter an amount of 100,000,000,000 or less.";
        }
        if (!CURRENCY_PATTERN.test(currencyText)) {
          currencyProblem = "Enter a 3-letter currency code, such as GBP.";
        }
      }
      setSavingError(amountProblem);
      setCurrencyError(currencyProblem);
      if (amountProblem || currencyProblem) {
        document.getElementById(amountProblem ? SAVING_AMOUNT_ID : SAVING_CURRENCY_ID)?.focus();
        return;
      }
      const hasSaving = savingMinor !== null;

      const payload = {
        title: trimmed,
        // Sent even when empty so that clearing the box on edit clears the stored description.
        description: description.trim(),
        occurred_on: occurredOn,
        category,
        // Always sent so that deselecting every tag on edit clears them.
        tag_ids: selectedTagIds,
        job_id: effectiveJobId || null,
        saving_minor: savingMinor,
        saving_currency: hasSaving ? currencyText.toUpperCase() : null,
        saving_period: hasSaving ? savingPeriod : null,
      };

      if (isEditing && id) {
        updateMutation.mutate({ id, data: payload }, { onSuccess: () => navigate("/wins") });
      } else {
        createMutation.mutate(payload, {
          onSuccess: () => navigate("/wins"),
        });
      }
    },
    [
      title,
      description,
      occurredOn,
      category,
      selectedTagIds,
      savingAmount,
      savingCurrency,
      savingPeriod,
      isCostSaving,
      effectiveJobId,
      isEditing,
      id,
      createMutation,
      updateMutation,
      navigate,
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

          {isCostSaving && (
            <fieldset>
              <legend className="mb-1.5 text-sm font-medium text-[var(--text-secondary)]">
                Cost saving
              </legend>
              <p id="saving-hint" className="mb-3 text-xs text-[var(--text-secondary)]">
                Optional. Use the figure you would quote in a review.
              </p>
              <div className="grid grid-cols-1 gap-4 sm:grid-cols-3 sm:items-start">
                <TextInput
                  id={SAVING_AMOUNT_ID}
                  label="Amount saved"
                  type="text"
                  inputMode="decimal"
                  aria-describedby="saving-hint"
                  value={savingAmount}
                  onChange={(e) => {
                    setSavingAmount(e.target.value);
                    if (savingError) setSavingError("");
                  }}
                  error={savingError}
                />
                <CurrencyAutocomplete
                  id={SAVING_CURRENCY_ID}
                  label="Currency"
                  value={savingCurrency}
                  onChange={(value) => {
                    setSavingCurrency(value);
                    if (currencyError) setCurrencyError("");
                  }}
                  error={currencyError}
                />
                <Select
                  label="How often"
                  value={savingPeriod}
                  onChange={(e) => setSavingPeriod(e.target.value as SavingPeriod)}
                >
                  <option value="one_off">One-off</option>
                  <option value="annual">Per year</option>
                </Select>
              </div>
            </fieldset>
          )}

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

          <div className="flex items-center justify-end gap-3 pt-2">
            <Button
              type="button"
              variant="secondary"
              onClick={() => navigate("/wins")}
              disabled={isPending}
            >
              Cancel
            </Button>
            <Button type="submit" loading={isPending}>
              {isEditing ? "Save changes" : "Create win"}
            </Button>
          </div>
        </form>
      </div>
    </>
  );
}
