import { useCallback, useEffect, useMemo, useReducer, useRef, useState } from "react";
import type { FormEvent } from "react";
import { useBlocker, useNavigate } from "react-router";
import { toast } from "sonner";
import { Button } from "@/components/Button";
import { LiveRegion } from "@/components/LiveRegion";
import { Modal } from "@/components/Modal";
import { Notice } from "@/components/Notice";
import { TextInput } from "@/components/TextInput";
import { useAnnouncer } from "@/hooks/useAnnouncer";
import { useDebouncedValue } from "@/hooks/useDebouncedValue";
import {
  useCreatePacketMutation,
  usePacketSourceQuery,
  useUpdatePacketMutation,
} from "@/hooks/queries/usePacketsQuery";
import { formatDateRange, todayISO } from "@/lib/dates";
import { useAuthStore } from "@/stores/auth";
import type { Job, PacketDetail, PacketWrite, PeriodPreset, Tag } from "@/types";
import { activeItems, builderReducer, eligibleSkills, initialBuilderState } from "../builderState";
import type { BuilderState } from "../builderTypes";
import { driftMessage, hasDrift, refreshMessage, validationReason } from "../copy";
import {
  currentJobs,
  lastQuarterRange,
  lastSixMonthsRange,
  pickCurrentJob,
  currentJobRange,
  resolveRange,
} from "../periods";
import { buildDocument } from "../templates";
import { BuilderCurationCard } from "./BuilderCurationCard";
import { BuilderIntroCard } from "./BuilderIntroCard";
import { BuilderPeriodCard } from "./BuilderPeriodCard";
import { BuilderSaveBar } from "./BuilderSaveBar";
import { PacketPreviewPane } from "./PacketPreviewPane";

interface BuilderWorkspaceProps {
  packet?: PacketDetail;
  jobs: Job[];
  tags: Tag[];
  initialFrom?: string | null;
  initialTo?: string | null;
  refreshOnLoad: boolean;
}

/** In edit mode, keep a relative preset only if it still gives the saved dates. */
function editPreset(packet: PacketDetail, jobs: Job[], today: string): PeriodPreset {
  const matches = (r: { from: string; to: string } | null) =>
    !!r && r.from === packet.period_start && r.to === packet.period_end;
  const job = pickCurrentJob(jobs, "", today);
  if (packet.period_preset === "last_quarter" && matches(lastQuarterRange(today)))
    return "last_quarter";
  if (packet.period_preset === "last_6_months" && matches(lastSixMonthsRange(today)))
    return "last_6_months";
  if (packet.period_preset === "current_job" && job && matches(currentJobRange(job, today)))
    return "current_job";
  return "custom";
}

function initState(props: BuilderWorkspaceProps, today: string): BuilderState {
  if (props.packet) {
    return builderReducer(initialBuilderState, {
      type: "init_edit",
      packet: props.packet,
      preset: editPreset(props.packet, props.jobs, today),
    });
  }
  const job = currentJobs(props.jobs, today)[0];
  const hasQuery = !!props.initialFrom && !!props.initialTo;
  return builderReducer(initialBuilderState, {
    type: "init_new",
    preset: hasQuery ? "custom" : job ? "current_job" : "last_6_months",
    jobId: job?.id ?? "",
    customFrom: props.initialFrom ?? "",
    customTo: props.initialTo ?? "",
  });
}

type Tab = "edit" | "preview";

export function BuilderWorkspace(props: BuilderWorkspaceProps) {
  const { packet, jobs, tags } = props;
  const isEdit = !!packet;
  const navigate = useNavigate();
  const senderName = useAuthStore((s) => s.user?.name ?? "");
  const [today] = useState(todayISO);
  const [state, dispatch] = useReducer(builderReducer, undefined, () => initState(props, today));
  const [tab, setTab] = useState<Tab>("edit");
  const [titleError, setTitleError] = useState("");
  const [refreshing, setRefreshing] = useState(false);
  const { message, announce } = useAnnouncer();

  const titleRef = useRef<HTMLInputElement>(null);
  const customFromRef = useRef<HTMLInputElement>(null);
  const customToRef = useRef<HTMLInputElement>(null);
  const refreshNoticeRef = useRef<HTMLDivElement>(null);
  const focusRefreshNotice = useRef(false);
  const allowLeave = useRef(false);
  const refreshedOnLoad = useRef(false);
  const tabRefs = useRef<Record<Tab, HTMLButtonElement | null>>({ edit: null, preview: null });

  const createMutation = useCreatePacketMutation();
  const updateMutation = useUpdatePacketMutation();
  const saving = createMutation.isPending || updateMutation.isPending;

  /* ---------------------------- period and source --------------------------- */

  const { range, errors } = resolveRange(
    {
      preset: state.preset,
      jobId: state.jobId,
      customFrom: state.customFrom,
      customTo: state.customTo,
    },
    jobs,
    today,
  );
  const rangeKey = range ? `${range.from}|${range.to}` : "";
  const debouncedKey = useDebouncedValue(rangeKey, 400);
  const debouncedRange = useMemo(() => {
    if (!debouncedKey) return null;
    const [from, to] = debouncedKey.split("|");
    return { from, to };
  }, [debouncedKey]);
  const sourceQuery = usePacketSourceQuery(debouncedRange);
  const sourceSettled =
    !!sourceQuery.data && !sourceQuery.isPlaceholderData && debouncedKey === rangeKey;
  // The server stores whatever items it is sent, so the curation on screen must
  // belong to the selected dates before a save is allowed.
  const sourceReady = !!rangeKey && state.mergedRange === rangeKey;
  const [retrying, setRetrying] = useState(false);
  // A refetch clears the query's error as soon as it starts, so treat a retry in
  // flight as still failed. That keeps the error block, and the focused Try again
  // button, mounted until the retry settles.
  const sourceFailed = (sourceQuery.isError || retrying) && debouncedKey === rangeKey;
  const [blockedKey, setBlockedKey] = useState<string | null>(null);
  // Forget a refused save once its period has loaded, so returning to that
  // period later does not bring the message back unprompted.
  if (blockedKey !== null && blockedKey === rangeKey && sourceReady) setBlockedKey(null);
  const saveBlocked =
    blockedKey === rangeKey && !sourceReady ? (sourceFailed ? "error" : "loading") : null;
  const blockedRef = useRef<HTMLDivElement>(null);
  const curationHeadingRef = useRef<HTMLHeadingElement>(null);

  const retrySource = async () => {
    setRetrying(true);
    const res = await sourceQuery.refetch();
    setRetrying(false);
    // The error text does not change on a second failure, so its alert stays quiet.
    if (res.isError) announce("Still could not load your wins for this period.");
  };

  // New packets follow the period automatically. In edit mode a period change
  // behaves like a refresh for the new range (new items arrive unticked).
  useEffect(() => {
    if (!sourceQuery.data || sourceQuery.isPlaceholderData || !debouncedKey) return;
    if (debouncedKey === state.mergedRange) return;
    dispatch({
      type: "merge_source",
      source: sourceQuery.data,
      range: debouncedKey,
      mode: isEdit ? "refresh" : "auto",
      cause: "period",
    });
  }, [sourceQuery.data, sourceQuery.isPlaceholderData, debouncedKey, state.mergedRange, isEdit]);

  const runRefresh = useCallback(async () => {
    if (!debouncedKey) return;
    setRefreshing(true);
    try {
      const res = await sourceQuery.refetch();
      if (res.isError || !res.data) throw new Error("refresh failed");
      focusRefreshNotice.current = true;
      dispatch({ type: "merge_source", source: res.data, range: debouncedKey, mode: "refresh" });
    } catch {
      toast.error("Could not refresh from your data. Please try again.");
    } finally {
      setRefreshing(false);
    }
  }, [debouncedKey, sourceQuery]);

  useEffect(() => {
    if (!isEdit || !props.refreshOnLoad || refreshedOnLoad.current || !sourceSettled) return;
    refreshedOnLoad.current = true;
    focusRefreshNotice.current = true;
    dispatch({
      type: "merge_source",
      source: sourceQuery.data!,
      range: debouncedKey,
      mode: "refresh",
    });
  }, [isEdit, props.refreshOnLoad, sourceSettled, sourceQuery.data, debouncedKey]);

  useEffect(() => {
    if (state.refreshResult && focusRefreshNotice.current) {
      focusRefreshNotice.current = false;
      requestAnimationFrame(() => refreshNoticeRef.current?.focus());
    }
  }, [state.refreshResult]);

  useEffect(() => {
    if (state.announcement) announce(state.announcement.text);
  }, [state.announcement, announce]);

  /* ------------------------------ page chrome ------------------------------ */

  // Keep focused controls clear of the sticky save bar while the window scrolls.
  // The bar stacks to about 160px on phones, so it needs more room there.
  useEffect(() => {
    const classes = [
      "scroll-pb-28",
      "max-sm:scroll-pb-44",
      // Keeps messages that receive focus clear of the sticky top bar.
      "scroll-pt-[calc(var(--topbar-height)+1rem)]",
    ];
    document.documentElement.classList.add(...classes);
    return () => document.documentElement.classList.remove(...classes);
  }, []);

  useEffect(() => {
    if (!state.dirty) return;
    const handler = (e: BeforeUnloadEvent) => {
      e.preventDefault();
      e.returnValue = "";
    };
    window.addEventListener("beforeunload", handler);
    return () => window.removeEventListener("beforeunload", handler);
  }, [state.dirty]);

  const blocker = useBlocker(
    ({ currentLocation, nextLocation }) =>
      state.dirty && !allowLeave.current && currentLocation.pathname !== nextLocation.pathname,
  );
  const stayRef = useRef<HTMLButtonElement>(null);

  /* -------------------------------- derived -------------------------------- */

  const { wins, certs, skills } = activeItems(state);

  // Stale wins from another period must not pass for this one when it failed to load.
  const showSourceError = sourceFailed && (wins.length === 0 || !sourceReady);
  const curationStatus = saveBlocked === "loading" ? "loading" : showSourceError ? "error" : null;
  const prevCurationStatus = useRef(curationStatus);

  // When the message (or its Try again button) had focus and is replaced, focus
  // falls to the page. Put it on the error, or on the step heading once the
  // wins have arrived.
  useEffect(() => {
    const prev = prevCurationStatus.current;
    prevCurationStatus.current = curationStatus;
    if (!prev || prev === curationStatus || document.activeElement !== document.body) return;
    if (curationStatus === "error") {
      blockedRef.current?.focus();
    } else if (!curationStatus && sourceSettled) {
      curationHeadingRef.current?.focus();
      announce("Your wins for this period have loaded.");
    }
  }, [curationStatus, sourceSettled, announce]);
  const eligible = eligibleSkills(skills, wins, certs);
  const eligibleKeys = new Set(eligible.map((s) => s.key));
  const tagsById = useMemo(() => new Map(tags.map((t) => [t.id, t.name])), [tags]);
  const tagName = useCallback(
    (id: string) => {
      const known = tagsById.get(id);
      if (known) return known;
      for (const w of wins) {
        const t = w.content.tags.find((x) => x.id === id);
        if (t) return t.name;
      }
      return "Tag";
    },
    [tagsById, wins],
  );

  const defaultTitle = range
    ? `Review packet, ${formatDateRange(range.from, range.to)}`
    : "Review packet";
  const title = state.titleTouched ? state.title : defaultTitle;
  const docRange = range ?? {
    from: packet?.period_start ?? today,
    to: packet?.period_end ?? today,
  };

  const previewDoc = buildDocument({
    title,
    senderName,
    range: docRange,
    template: state.template,
    tagSectionIds: state.template === "by_tag" ? state.tagSectionIds : [],
    tagName,
    intro: state.intro,
    goals: state.goals,
    updatedOn: packet ? today : null,
    wins,
    certs,
    skills,
    highlightKeys: state.highlights,
  });

  const counts = {
    wins: wins.filter((w) => w.included).length,
    certifications: certs.filter((c) => c.included).length,
    skills: skills.filter((s) => s.included && eligibleKeys.has(s.key)).length,
    highlights: state.highlights.length,
  };

  /* --------------------------------- save ---------------------------------- */

  const handleSubmit = (e: FormEvent) => {
    e.preventDefault();
    const trimmed = title.trim();
    if (!trimmed) {
      setTitleError("Give your packet a title.");
      setTab("edit");
      requestAnimationFrame(() => titleRef.current?.focus());
      return;
    }
    if (!range) {
      setTab("edit");
      requestAnimationFrame(() => (errors.from ? customFromRef : customToRef).current?.focus());
      return;
    }
    if (!sourceReady) {
      setBlockedKey(rangeKey);
      setTab("edit");
      requestAnimationFrame(() => blockedRef.current?.focus());
      return;
    }

    const payload: PacketWrite = {
      title: trimmed,
      period_preset: state.preset,
      period_start: range.from,
      period_end: range.to,
      template: state.template,
      tag_section_ids: state.template === "by_tag" ? state.tagSectionIds : [],
      intro: state.intro.trim(),
      goals: state.goals.trim(),
      refresh_content: state.refreshContent,
      items: [...wins, ...certs, ...skills].map((item) => {
        const rank = state.highlights.indexOf(item.key);
        return {
          source_type: item.sourceType,
          source_id: item.sourceId,
          included:
            item.sourceType === "skill"
              ? item.included && eligibleKeys.has(item.key)
              : item.included,
          highlight_rank: item.sourceType === "win" && rank >= 0 ? rank + 1 : null,
          note: item.sourceType === "win" ? item.note.trim() || null : null,
        };
      }),
    };

    const onSuccess = (saved: PacketDetail) => {
      dispatch({ type: "saved" });
      allowLeave.current = true;
      if (isEdit) {
        toast.success(
          saved.links.active > 0
            ? "Packet updated. Your share links now show this version."
            : "Packet updated",
        );
      } else {
        toast.success("Packet saved");
      }
      navigate(`/packets/${saved.id}`, { state: { focusHeading: true } });
    };
    const onError = (err: unknown) => {
      const reason = validationReason(err);
      toast.error(
        reason
          ? `Could not save your packet. ${reason}`
          : "Could not save your packet. Your changes are still here, so try again.",
      );
    };

    if (packet) updateMutation.mutate({ id: packet.id, data: payload }, { onSuccess, onError });
    else createMutation.mutate(payload, { onSuccess, onError });
  };

  /* -------------------------------- render --------------------------------- */

  const showDrift = isEdit && !state.refreshResult && hasDrift(packet?.drift);
  const tabButton = (value: Tab, label: string) => (
    <button
      ref={(el) => {
        tabRefs.current[value] = el;
      }}
      type="button"
      role="tab"
      id={`builder-tab-${value}`}
      aria-selected={tab === value}
      aria-controls={`builder-panel-${value}`}
      tabIndex={tab === value ? 0 : -1}
      onClick={() => setTab(value)}
      onKeyDown={(e) => {
        if (e.key === "ArrowLeft" || e.key === "ArrowRight") {
          e.preventDefault();
          const next: Tab = value === "edit" ? "preview" : "edit";
          setTab(next);
          tabRefs.current[next]?.focus();
        }
      }}
      className={`min-h-9 rounded-[var(--radius-sm)] px-4 text-sm transition-colors touch:min-h-11
        focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-[var(--accent-default)] ${
          tab === value
            ? "bg-[var(--accent-subtle)] font-medium text-[var(--text-primary)]"
            : "text-[var(--text-secondary)] hover:bg-[var(--bg-hover)]"
        }`}
    >
      {label}
    </button>
  );

  return (
    <form onSubmit={handleSubmit} noValidate>
      <LiveRegion message={message} />
      <div className="mx-auto max-w-7xl space-y-6 p-4 lg:p-6">
        {showDrift && packet && (
          <Notice
            tone="info"
            action={
              <Button
                type="button"
                variant="secondary"
                size="sm"
                loading={refreshing}
                onClick={runRefresh}
              >
                Refresh from my data
              </Button>
            }
          >
            {driftMessage(packet.drift)}
          </Notice>
        )}
        {state.refreshResult && (
          <Notice ref={refreshNoticeRef} tone="info" focusable>
            {refreshMessage(state.refreshResult)}
          </Notice>
        )}

        <div className="flex flex-col gap-3 sm:flex-row sm:items-end">
          <div className="flex-1">
            <TextInput
              ref={titleRef}
              label="Packet title"
              required
              maxLength={120}
              value={title}
              error={titleError}
              onChange={(e) => {
                dispatch({ type: "set_text", field: "title", value: e.target.value });
                if (titleError) setTitleError("");
              }}
            />
          </div>
          {isEdit && (
            <Button
              type="button"
              variant="secondary"
              size="sm"
              loading={refreshing}
              onClick={runRefresh}
            >
              Refresh from my data
            </Button>
          )}
        </div>

        <div
          role="tablist"
          aria-label="Builder view"
          className="inline-flex rounded-[var(--radius-md)] border border-[var(--border-default)] p-0.5 xl:hidden"
        >
          {tabButton("edit", "Edit")}
          {tabButton("preview", "Preview")}
        </div>

        <div className="grid gap-6 xl:grid-cols-[minmax(0,1fr)_minmax(0,1fr)]">
          <div
            role="tabpanel"
            id="builder-panel-edit"
            aria-labelledby="builder-tab-edit"
            className={`space-y-6 ${tab === "edit" ? "" : "max-xl:hidden"}`}
          >
            <BuilderPeriodCard
              preset={state.preset}
              jobId={state.jobId}
              customFrom={state.customFrom}
              customTo={state.customTo}
              errors={errors}
              jobs={jobs}
              tags={tags}
              today={today}
              range={range}
              counts={sourceSettled ? sourceQuery.data!.counts : null}
              counting={!sourceSettled && !sourceQuery.isError}
              template={state.template}
              tagSectionIds={state.tagSectionIds}
              onPeriodChange={(patch) => {
                // Custom starts from the dates currently shown, so switching to it is not a jump.
                if (patch.preset === "custom" && range && !state.customFrom && !state.customTo) {
                  patch = { ...patch, customFrom: range.from, customTo: range.to };
                }
                dispatch({ type: "set_period", patch });
              }}
              onTemplateChange={(template) => dispatch({ type: "set_template", template })}
              onTagSectionsChange={(ids, msg) =>
                dispatch({ type: "set_tag_sections", ids, message: msg })
              }
              customFromRef={customFromRef}
              customToRef={customToRef}
            />
            <BuilderCurationCard
              template={state.template}
              tagSectionIds={state.template === "by_tag" ? state.tagSectionIds : []}
              tagName={tagName}
              wins={wins}
              certs={certs}
              skills={skills}
              highlights={state.highlights}
              highlightLimitHit={state.highlightLimitHit}
              range={range}
              source={sourceSettled ? sourceQuery.data : undefined}
              loading={
                sourceQuery.isLoading || (!!rangeKey && debouncedKey !== rangeKey && !isEdit)
              }
              error={showSourceError}
              retrying={retrying}
              saveBlocked={saveBlocked}
              blockedRef={blockedRef}
              headingRef={curationHeadingRef}
              onRetry={retrySource}
              onSetIncluded={(keys, included, msg) =>
                dispatch({ type: "set_included", keys, included, message: msg })
              }
              onToggleHighlight={(key) => dispatch({ type: "toggle_highlight", key })}
              onNoteChange={(key, note) => dispatch({ type: "set_note", key, note })}
              onStartFrom={(from) =>
                dispatch({
                  type: "set_period",
                  patch: { preset: "custom", customFrom: from, customTo: range?.to ?? today },
                })
              }
            />
            <BuilderIntroCard
              intro={state.intro}
              goals={state.goals}
              onChange={(field, value) => dispatch({ type: "set_text", field, value })}
            />
          </div>

          <div
            role="tabpanel"
            id="builder-panel-preview"
            aria-labelledby="builder-tab-preview"
            className={`xl:sticky xl:top-[calc(var(--topbar-height)+1.5rem)] xl:self-start ${
              tab === "preview" ? "" : "max-xl:hidden"
            }`}
          >
            <PacketPreviewPane packet={previewDoc} />
          </div>
        </div>
      </div>

      <BuilderSaveBar
        wins={counts.wins}
        certifications={counts.certifications}
        skills={counts.skills}
        highlights={counts.highlights}
        activeLinks={packet?.links.active ?? 0}
        isEdit={isEdit}
        saving={saving}
        onCancel={() => navigate(packet ? `/packets/${packet.id}` : "/packets")}
      />

      <Modal
        open={blocker.state === "blocked"}
        onClose={() => blocker.reset?.()}
        title="Leave without saving?"
        initialFocusRef={stayRef}
      >
        <p className="mb-6 text-sm text-[var(--text-secondary)]">
          Your changes to this packet have not been saved.
        </p>
        <div className="flex justify-end gap-3">
          <Button ref={stayRef} type="button" variant="secondary" onClick={() => blocker.reset?.()}>
            Stay
          </Button>
          <Button type="button" variant="danger" onClick={() => blocker.proceed?.()}>
            Leave without saving
          </Button>
        </div>
      </Modal>
    </form>
  );
}
