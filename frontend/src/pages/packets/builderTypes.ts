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
  /** "from|to" of the source last merged into the curation. */
  mergedRange: string | null;
  highlightLimitHit: boolean;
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

export type RefreshCause = "refresh" | "period";

export const MAX_HIGHLIGHTS = 5;

export function itemKey(sourceType: string, sourceId: string): string {
  return `${sourceType}:${sourceId}`;
}
