import type {
  PacketCertificationContent,
  PacketEvidenceRef,
  PacketTemplate,
  PeriodPreset,
  Tag,
} from "@/types";

/** Flags shown on curation rows. */
export type ItemFlag = "updated" | "new" | "deleted" | null;

interface BuilderItemBase {
  /** `${source_type}:${source_id}` */
  key: string;
  sourceId: string;
  included: boolean;
  flag: ItemFlag;
}

export interface BuilderWinContent {
  title: string;
  description: string | null;
  occurred_on: string;
  category: string;
  tags: Pick<Tag, "id" | "name">[];
}

export interface BuilderWin extends BuilderItemBase {
  sourceType: "win";
  note: string;
  content: BuilderWinContent;
}

export interface BuilderCert extends BuilderItemBase {
  sourceType: "certification";
  content: PacketCertificationContent;
}

export interface BuilderSkill extends BuilderItemBase {
  sourceType: "skill";
  content: { name: string; evidence: PacketEvidenceRef[] };
}

export type BuilderItem = BuilderWin | BuilderCert | BuilderSkill;

export interface BuilderState {
  title: string;
  titleTouched: boolean;
  preset: PeriodPreset;
  jobId: string;
  customFrom: string;
  customTo: string;
  /** "all" includes every win in the period, "one" only wins linked to roleJobId. */
  roleMode: RoleMode;
  /**
   * Kept while on "all" so choosing one role again restores it. Empty under
   * "one" when the saved role was deleted and the user has to choose again.
   */
  roleJobId: string;
  template: PacketTemplate;
  tagSectionIds: string[];
  intro: string;
  goals: string;
  /** Every item seen in this session, so notes survive a period change. */
  items: Record<string, BuilderItem>;
  /** Items that make up the current curation, in no particular order. */
  activeKeys: string[];
  /** Keys of items stored in the saved packet (edit mode). */
  savedKeys: string[];
  /** Highlighted win keys in the order they were starred. */
  highlights: string[];
  refreshContent: boolean;
  dirty: boolean;
  /** sourceKey() of the source last merged into the curation. */
  mergedRange: string | null;
  highlightLimitHit: boolean;
  /**
   * False until a packet limited to a role has been checked against that role's
   * current wins, so wins moved to another role since the save cannot be saved
   * as if they still belonged.
   */
  roleChecked: boolean;
  announcement: { seq: number; text: string } | null;
  refreshResult: {
    seq: number;
    /** What triggered the merge: the refresh button (or refresh on load), or a period change. */
    cause: RefreshCause;
    updated: number;
    added: number;
    removed: number;
  } | null;
}

export type RefreshCause = "refresh" | "period" | "role" | "role_moved";

export type RoleMode = "all" | "one";

/** Marks the role part of a source key while a deleted role awaits a new choice. */
export const ROLE_PENDING = "?";

/**
 * Identifies the source a curation came from: the dates plus "" for all wins,
 * a role id, or ROLE_PENDING.
 */
export function sourceKey(from: string, to: string, role: string): string {
  return `${from}|${to}|${role}`;
}

export function splitSourceKey(key: string): { dates: string; role: string } {
  const [from = "", to = "", role = ""] = key.split("|");
  return { dates: `${from}|${to}`, role };
}

export const MAX_HIGHLIGHTS = 5;

export function itemKey(sourceType: string, sourceId: string): string {
  return `${sourceType}:${sourceId}`;
}
