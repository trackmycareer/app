import type { PacketDetail, PacketSource, PacketTemplate, PeriodPreset } from "@/types";
import { refreshMessage } from "./copy";
import { MAX_HIGHLIGHTS, ROLE_PENDING, itemKey, sourceKey, splitSourceKey } from "./builderTypes";
import type {
  BuilderCert,
  BuilderItem,
  BuilderSkill,
  BuilderState,
  BuilderWin,
  BuilderWinContent,
  RefreshCause,
  RoleMode,
} from "./builderTypes";

export type BuilderAction =
  | {
      type: "init_new";
      preset: PeriodPreset;
      jobId: string;
      customFrom: string;
      customTo: string;
      roleMode: RoleMode;
      roleJobId: string;
    }
  | { type: "init_edit"; packet: PacketDetail; preset: PeriodPreset }
  | {
      type: "merge_source";
      source: PacketSource;
      range: string;
      mode: "auto" | "refresh" | "reconcile";
      cause?: RefreshCause;
      /** Announce wins that joined the list, e.g. after linking wins to roles. */
      announceAdded?: boolean;
    }
  | { type: "set_text"; field: "title" | "intro" | "goals"; value: string }
  | {
      type: "set_period";
      patch: Partial<
        Pick<BuilderState, "preset" | "jobId" | "customFrom" | "customTo" | "roleJobId">
      >;
    }
  | { type: "set_role"; mode: RoleMode; jobId?: string; message?: string }
  | { type: "set_template"; template: PacketTemplate }
  | { type: "set_tag_sections"; ids: string[]; message?: string }
  | { type: "set_included"; keys: string[]; included: boolean; message?: string }
  | { type: "toggle_highlight"; key: string }
  | { type: "set_note"; key: string; note: string }
  | { type: "saved" };

export const initialBuilderState: BuilderState = {
  title: "",
  titleTouched: false,
  preset: "last_6_months",
  jobId: "",
  customFrom: "",
  customTo: "",
  roleMode: "all",
  roleJobId: "",
  template: "brag_doc",
  tagSectionIds: [],
  intro: "",
  goals: "",
  items: {},
  activeKeys: [],
  savedKeys: [],
  highlights: [],
  refreshContent: false,
  dirty: false,
  mergedRange: null,
  highlightLimitHit: false,
  announcement: null,
  refreshResult: null,
  roleChecked: true,
};

function announce(state: BuilderState, text: string): BuilderState["announcement"] {
  if (!text) return state.announcement;
  return { seq: (state.announcement?.seq ?? 0) + 1, text };
}

function sameWin(a: BuilderWinContent, b: BuilderWinContent): boolean {
  const tags = (t: BuilderWinContent["tags"]) =>
    t
      .map((x) => `${x.id}=${x.name}`)
      .sort()
      .join(",");
  return (
    a.title === b.title &&
    (a.description ?? "") === (b.description ?? "") &&
    a.occurred_on === b.occurred_on &&
    a.category === b.category &&
    tags(a.tags) === tags(b.tags)
  );
}

function sameContent(a: BuilderItem, b: BuilderItem): boolean {
  if (a.sourceType === "win" && b.sourceType === "win") return sameWin(a.content, b.content);
  if (a.sourceType === "certification" && b.sourceType === "certification") {
    return (
      a.content.name === b.content.name &&
      a.content.provider === b.content.provider &&
      a.content.status === b.content.status &&
      a.content.earned_date === b.content.earned_date
    );
  }
  if (a.sourceType === "skill" && b.sourceType === "skill") {
    return a.content.name === b.content.name;
  }
  return false;
}

/** Items from a source response, with default inclusion. */
function sourceItems(source: PacketSource): BuilderItem[] {
  const wins: BuilderWin[] = source.wins.map((w) => ({
    key: itemKey("win", w.id),
    sourceType: "win",
    sourceId: w.id,
    included: true,
    flag: null,
    note: "",
    content: {
      title: w.title,
      description: w.description,
      occurred_on: w.occurred_on,
      category: w.category,
      tags: w.tags.map((t) => ({ id: t.id, name: t.name })),
    },
  }));
  const certs: BuilderCert[] = source.certifications.map((c) => ({
    key: itemKey("certification", c.id),
    sourceType: "certification",
    sourceId: c.id,
    included: c.status === "passed" || c.status === "expired",
    flag: null,
    content: { name: c.name, provider: c.provider, status: c.status, earned_date: c.earned_date },
  }));
  const skills: BuilderSkill[] = source.skills.map((s) => ({
    key: itemKey("skill", s.id),
    sourceType: "skill",
    sourceId: s.id,
    included: false,
    flag: null,
    content: { name: s.name, evidence: s.evidence },
  }));
  return [...wins, ...certs, ...skills];
}

/**
 * Unticks included skills that no longer have any included evidence, and drops
 * highlights that are no longer included. Returns the names of removed skills.
 */
function prune(state: BuilderState): { state: BuilderState; removedSkills: string[] } {
  const active = new Set(state.activeKeys);
  const includedKeys = new Set(
    state.activeKeys.filter((k) => {
      const item = state.items[k];
      return item && item.included && item.sourceType !== "skill";
    }),
  );
  const removedSkills: string[] = [];
  let items = state.items;
  for (const key of state.activeKeys) {
    const item = items[key];
    if (item?.sourceType !== "skill" || !item.included) continue;
    const hasEvidence = item.content.evidence.some((e) =>
      includedKeys.has(itemKey(e.source_type, e.source_id)),
    );
    if (!hasEvidence) {
      if (items === state.items) items = { ...items };
      items[key] = { ...item, included: false };
      removedSkills.push(item.content.name);
    }
  }
  const highlights = state.highlights.filter((k) => active.has(k) && includedKeys.has(k));
  return { state: { ...state, items, highlights }, removedSkills };
}

function skillMessage(names: string[]): string {
  return names.map((n) => `${n} removed because none of its evidence is included.`).join(" ");
}

function wins(count: number): string {
  return `${count} ${count === 1 ? "win" : "wins"}`;
}

function activeWinKeys(state: BuilderState): string[] {
  return state.activeKeys.filter((k) => state.items[k]?.sourceType === "win");
}

/**
 * What a change of "Wins to include" did to the list, for screen reader users.
 * `noRole` is how many of the removed wins had no role: the source counts them,
 * and they were only in the list if it showed every win.
 */
function roleChangeMessage(
  before: BuilderState,
  after: BuilderState,
  role: string,
  noRole: number,
): string {
  const prev = new Set(activeWinKeys(before));
  const next = activeWinKeys(after);
  if (role) {
    const kept = new Set(next);
    const removed = [...prev].filter((k) => !kept.has(k)).length;
    const remain = `${wins(next.length)} ${next.length === 1 ? "remains" : "remain"}.`;
    if (removed === 0) return remain;
    const verb = removed === 1 ? "was" : "were";
    const unlinked = Math.min(noRole, removed);
    if (unlinked === 0) return `${wins(removed)} from other roles ${verb} removed. ${remain}`;
    if (unlinked === removed) return `${wins(removed)} with no role ${verb} removed. ${remain}`;
    return `${wins(removed)} ${verb} removed, including ${unlinked} with no role. ${remain}`;
  }
  const addedKeys = next.filter((k) => !prev.has(k));
  const added = addedKeys.length;
  if (added === 0) return "No wins were added.";
  // When editing, wins the packet never had arrive unticked, so say so.
  const unticked = addedKeys.filter((k) => !after.items[k]?.included).length;
  const verb = added === 1 ? "was" : "were";
  if (unticked === 0) return `${wins(added)} ${verb} added back.`;
  if (unticked === added) return `${wins(added)} ${verb} added unticked.`;
  return `${wins(added)} ${verb} added back, ${unticked} of them unticked.`;
}

function addedMessage(before: BuilderState, after: BuilderState): string {
  const prev = new Set(activeWinKeys(before));
  const added = activeWinKeys(after).filter((k) => !prev.has(k));
  if (added.length === 0) return "";
  const verb = added.length === 1 ? "was" : "were";
  // Editing adds wins unticked, so they are in the list but not yet the packet.
  if (added.some((k) => !after.items[k]?.included)) {
    return `${wins(added.length)} ${verb} added to the list, unticked.`;
  }
  return `${wins(added.length)} ${verb} added to this packet.`;
}

function mergeAuto(state: BuilderState, source: PacketSource, range: string): BuilderState {
  const items = { ...state.items };
  const activeKeys: string[] = [];
  for (const fresh of sourceItems(source)) {
    const existing = items[fresh.key];
    items[fresh.key] = existing ? ({ ...existing, content: fresh.content } as BuilderItem) : fresh;
    activeKeys.push(fresh.key);
  }
  return { ...state, items, activeKeys, mergedRange: range };
}

function mergeRefresh(
  state: BuilderState,
  source: PacketSource,
  range: string,
  cause: RefreshCause,
): BuilderState {
  const items = { ...state.items };
  const saved = new Set(state.savedKeys);
  const wasActive = new Set(state.activeKeys);
  const activeKeys: string[] = [];
  const inSource = new Set<string>();
  let updated = 0;
  let added = 0;

  for (const fresh of sourceItems(source)) {
    inSource.add(fresh.key);
    activeKeys.push(fresh.key);
    const existing = items[fresh.key];
    if (existing && wasActive.has(fresh.key)) {
      const changed = !sameContent(existing, fresh);
      if (changed) updated += 1;
      items[fresh.key] = {
        ...existing,
        content: fresh.content,
        flag: changed ? "updated" : existing.flag,
      } as BuilderItem;
    } else if (existing) {
      items[fresh.key] = {
        ...existing,
        content: fresh.content,
        flag: saved.has(fresh.key) ? existing.flag : "new",
      } as BuilderItem;
    } else {
      items[fresh.key] = { ...fresh, included: false, flag: "new" };
      if (fresh.sourceType === "win") added += 1;
    }
  }

  // Deleted wins stay as they were until the user unticks them and saves.
  for (const key of state.activeKeys) {
    if (!inSource.has(key) && items[key]?.flag === "deleted") activeKeys.push(key);
  }

  // Included items that fell out of the period are dropped (contract rule 6), so
  // the notice has to say so rather than claim nothing changed.
  const stillActive = new Set(activeKeys);
  const removed = state.activeKeys.filter(
    (key) => state.items[key]?.included && !stillActive.has(key),
  ).length;

  return {
    ...state,
    items,
    activeKeys,
    mergedRange: range,
    refreshContent: true,
    dirty: true,
    refreshResult: { seq: (state.refreshResult?.seq ?? 0) + 1, cause, updated, added, removed },
  };
}

/**
 * Drops saved items that are no longer in the role's source, without pulling in
 * new wins or refreshing content. Leaves the state untouched when nothing moved,
 * so opening a packet does not make it look edited.
 */
function reconcileRole(state: BuilderState, source: PacketSource): BuilderState {
  const inSource = new Set(sourceItems(source).map((i) => i.key));
  const activeKeys = state.activeKeys.filter(
    (k) => inSource.has(k) || state.items[k]?.flag === "deleted",
  );
  if (activeKeys.length === state.activeKeys.length) return { ...state, roleChecked: true };
  const removed = state.activeKeys.length - activeKeys.length;
  return {
    ...state,
    activeKeys,
    dirty: true,
    roleChecked: true,
    refreshResult: {
      seq: (state.refreshResult?.seq ?? 0) + 1,
      cause: "role_moved",
      updated: 0,
      added: 0,
      removed,
    },
  };
}

function roleFromPacket(packet: PacketDetail): Pick<BuilderState, "roleMode" | "roleJobId"> {
  // A deleted role keeps the packet limited, with no role chosen, so the list
  // never widens without the user deciding to include all wins.
  if (packet.role_deleted) return { roleMode: "one", roleJobId: "" };
  if (packet.role_job_id) return { roleMode: "one", roleJobId: packet.role_job_id };
  return { roleMode: "all", roleJobId: "" };
}

/** The role part of the source key for the current choice. */
export function roleKey(state: Pick<BuilderState, "roleMode" | "roleJobId">): string {
  if (state.roleMode === "all") return "";
  return state.roleJobId || ROLE_PENDING;
}

function initEdit(packet: PacketDetail, preset: PeriodPreset): BuilderState {
  const items: Record<string, BuilderItem> = {};
  const ranked: { key: string; rank: number }[] = [];
  for (const it of packet.items) {
    const key = itemKey(it.source_type, it.source_id);
    const base = {
      key,
      sourceId: it.source_id,
      included: it.included,
      flag: it.source_status === "deleted" ? ("deleted" as const) : null,
    };
    if (it.source_type === "win") {
      items[key] = { ...base, sourceType: "win", note: it.note ?? "", content: it.win };
      if (it.highlight_rank) ranked.push({ key, rank: it.highlight_rank });
    } else if (it.source_type === "certification") {
      items[key] = { ...base, sourceType: "certification", content: it.certification };
    } else {
      items[key] = { ...base, sourceType: "skill", content: it.skill };
    }
  }
  const keys = Object.keys(items);
  const role = roleFromPacket(packet);
  return {
    ...initialBuilderState,
    ...role,
    title: packet.title,
    titleTouched: true,
    preset,
    customFrom: packet.period_start,
    customTo: packet.period_end,
    template: packet.template,
    tagSectionIds: packet.tag_section_ids,
    intro: packet.intro,
    goals: packet.goals,
    items,
    activeKeys: keys,
    savedKeys: keys,
    highlights: ranked.sort((a, b) => a.rank - b.rank).map((r) => r.key),
    mergedRange: sourceKey(packet.period_start, packet.period_end, roleKey(role)),
    roleChecked: !packet.role_job_id,
  };
}

function setIncluded(
  state: BuilderState,
  keys: string[],
  included: boolean,
  message?: string,
): BuilderState {
  const items = { ...state.items };
  for (const key of keys) {
    const item = items[key];
    if (item) items[key] = { ...item, included } as BuilderItem;
  }
  const highlights = included
    ? state.highlights
    : state.highlights.filter((k) => !keys.includes(k));
  const pruned = prune({ ...state, items, highlights, dirty: true });
  const text = [message ?? "", skillMessage(pruned.removedSkills)].filter(Boolean).join(" ");
  return {
    ...pruned.state,
    highlightLimitHit: included ? pruned.state.highlightLimitHit : false,
    announcement: announce(state, text),
  };
}

function toggleHighlight(state: BuilderState, key: string): BuilderState {
  const item = state.items[key];
  if (!item || item.sourceType !== "win") return state;
  if (state.highlights.includes(key)) {
    return {
      ...state,
      highlights: state.highlights.filter((k) => k !== key),
      highlightLimitHit: false,
      dirty: true,
    };
  }
  if (state.highlights.length >= MAX_HIGHLIGHTS) {
    return {
      ...state,
      highlightLimitHit: true,
      announcement: announce(
        state,
        "You can highlight up to five items. Remove a star to add another.",
      ),
    };
  }
  return {
    ...state,
    items: item.included ? state.items : { ...state.items, [key]: { ...item, included: true } },
    highlights: [...state.highlights, key],
    highlightLimitHit: false,
    dirty: true,
  };
}

export function builderReducer(state: BuilderState, action: BuilderAction): BuilderState {
  switch (action.type) {
    case "init_new":
      return {
        ...initialBuilderState,
        preset: action.preset,
        jobId: action.jobId,
        customFrom: action.customFrom,
        customTo: action.customTo,
        roleMode: action.roleMode,
        roleJobId: action.roleJobId,
      };
    case "init_edit":
      return initEdit(action.packet, action.preset);
    case "merge_source": {
      if (action.mode === "reconcile") {
        const checked = reconcileRole(state, action.source);
        if (checked.activeKeys === state.activeKeys) return checked;
        const pruned = prune(checked);
        const text = [
          refreshMessage(pruned.state.refreshResult!),
          skillMessage(pruned.removedSkills),
        ]
          .filter(Boolean)
          .join(" ");
        return { ...pruned.state, announcement: announce(state, text) };
      }
      // Same dates with a different role means the user changed "Wins to include".
      const prev = state.mergedRange ? splitSourceKey(state.mergedRange) : null;
      const next = splitSourceKey(action.range);
      const roleChanged =
        action.cause === "period" && !!prev && prev.dates === next.dates && prev.role !== next.role;
      const cause: RefreshCause = roleChanged ? "role" : (action.cause ?? "refresh");
      const merged =
        action.mode === "auto"
          ? mergeAuto(state, action.source, action.range)
          : mergeRefresh(state, action.source, action.range, cause);
      const pruned = prune(merged);
      // Neither change moves focus to the notice, so what left or joined the list
      // would otherwise go unannounced.
      const result = pruned.state.refreshResult;
      const changeText = roleChanged
        ? roleChangeMessage(
            state,
            pruned.state,
            next.role,
            prev?.role === "" ? (action.source.unlinked_win_count ?? 0) : 0,
          )
        : action.announceAdded
          ? addedMessage(state, pruned.state)
          : action.mode === "refresh" && result?.cause === "period" && result.removed > 0
            ? refreshMessage(result)
            : "";
      const text = [changeText, skillMessage(pruned.removedSkills)].filter(Boolean).join(" ");
      return {
        ...pruned.state,
        // Any merge brings the list up to date with its source.
        roleChecked: true,
        announcement: announce(state, text),
      };
    }
    case "set_text":
      return {
        ...state,
        [action.field]: action.value,
        titleTouched: action.field === "title" ? true : state.titleTouched,
        dirty: true,
      };
    case "set_period":
      return { ...state, ...action.patch, dirty: true };
    case "set_role":
      return {
        ...state,
        roleMode: action.mode,
        roleJobId: action.jobId ?? state.roleJobId,
        dirty: true,
        announcement: announce(state, action.message ?? ""),
      };
    case "set_template":
      return { ...state, template: action.template, dirty: true };
    case "set_tag_sections":
      return {
        ...state,
        tagSectionIds: action.ids,
        dirty: true,
        announcement: announce(state, action.message ?? ""),
      };
    case "set_included":
      return setIncluded(state, action.keys, action.included, action.message);
    case "toggle_highlight":
      return toggleHighlight(state, action.key);
    case "set_note": {
      const item = state.items[action.key];
      if (!item || item.sourceType !== "win") return state;
      return {
        ...state,
        items: { ...state.items, [action.key]: { ...item, note: action.note } },
        dirty: true,
      };
    }
    case "saved":
      return { ...state, dirty: false };
  }
}

/** Active items split by type. */
export function activeItems(state: BuilderState) {
  const wins: BuilderWin[] = [];
  const certs: BuilderCert[] = [];
  const skills: BuilderSkill[] = [];
  for (const key of state.activeKeys) {
    const item = state.items[key];
    if (!item) continue;
    if (item.sourceType === "win") wins.push(item);
    else if (item.sourceType === "certification") certs.push(item);
    else skills.push(item);
  }
  return { wins, certs, skills };
}

/** Skills with at least one evidence item among the included wins and certifications. */
export function eligibleSkills(
  skills: BuilderSkill[],
  wins: BuilderWin[],
  certs: BuilderCert[],
): BuilderSkill[] {
  const included = new Set([
    ...wins.filter((w) => w.included).map((w) => w.key),
    ...certs.filter((c) => c.included).map((c) => c.key),
  ]);
  return skills.filter((s) =>
    s.content.evidence.some((e) => included.has(itemKey(e.source_type, e.source_id))),
  );
}

export function bulkMessage(included: boolean, count: number, label: string): string {
  return `${included ? "Included" : "Excluded"} ${count} ${label} ${count === 1 ? "win" : "wins"}.`;
}
