// Template definitions, section mapping and ordering. The backend builds the
// stored snapshot with the same rules (see the API contract), so keep the two
// in step: what the builder previews must be what the manager receives.
import type {
  PacketDocument,
  PacketDocumentCertification,
  PacketDocumentItem,
  PacketTemplate,
} from "@/types";
import type { BuilderCert, BuilderSkill, BuilderWin } from "./builderTypes";

export interface TemplateDefinition {
  value: PacketTemplate;
  name: string;
  description: string;
  outline: string[];
}

export const TEMPLATES: TemplateDefinition[] = [
  {
    value: "brag_doc",
    name: "Brag doc",
    description: "Grouped by the kind of work. Good for most self reviews.",
    outline: [
      "Highlights",
      "Projects and delivery",
      "Collaboration and leadership",
      "Recognition and feedback",
      "Improving how we work",
      "Writing, talks and community",
      "Other work",
      "What I learned",
      "Goals",
    ],
  },
  {
    value: "by_tag",
    name: "By tag",
    description: "One section per tag you choose. Good if your tags track projects or goals.",
    outline: ["Highlights", "{your chosen tags}", "Other work", "What I learned", "Goals"],
  },
  {
    value: "chronological",
    name: "Chronological",
    description: "Everything in date order, newest first. Good for a new manager.",
    outline: ["Highlights", "All work", "What I learned", "Goals"],
  },
];

export function templateName(value: PacketTemplate): string {
  return TEMPLATES.find((t) => t.value === value)?.name ?? value;
}

const BRAG_SECTIONS: { key: string; title: string; categories: string[] }[] = [
  { key: "projects", title: "Projects and delivery", categories: ["shipped_feature", "project"] },
  {
    key: "collaboration",
    title: "Collaboration and leadership",
    categories: ["leadership_moment"],
  },
  { key: "recognition", title: "Recognition and feedback", categories: ["positive_feedback"] },
  {
    key: "improving",
    title: "Improving how we work",
    categories: ["process_improvement", "cost_saving"],
  },
  {
    key: "writing",
    title: "Writing, talks and community",
    categories: ["publication", "membership"],
  },
];

const OTHER = { key: "other", title: "Other work" };

export interface WinGroup {
  key: string;
  title: string;
  wins: BuilderWin[];
}

function byteCompare(a: string, b: string): number {
  return a < b ? -1 : a > b ? 1 : 0;
}

export function compareWins(a: BuilderWin, b: BuilderWin): number {
  if (a.content.occurred_on !== b.content.occurred_on) {
    return a.content.occurred_on < b.content.occurred_on ? 1 : -1;
  }
  return byteCompare(a.sourceId, b.sourceId);
}

export function compareCerts(a: BuilderCert, b: BuilderCert): number {
  const ad = a.content.earned_date;
  const bd = b.content.earned_date;
  if (ad && bd && ad !== bd) return ad < bd ? 1 : -1;
  if (ad && !bd) return -1;
  if (!ad && bd) return 1;
  if (!ad && !bd && a.content.name !== b.content.name) {
    return byteCompare(a.content.name, b.content.name);
  }
  return byteCompare(a.sourceId, b.sourceId);
}

export function compareSkills(a: BuilderSkill, b: BuilderSkill): number {
  return byteCompare(a.content.name, b.content.name) || byteCompare(a.sourceId, b.sourceId);
}

/**
 * Groups wins into the template's sections, in document order, omitting empty
 * sections. `tagName` resolves a chosen tag id to its current name.
 */
export function groupWins(
  template: PacketTemplate,
  wins: BuilderWin[],
  tagSectionIds: string[],
  tagName: (id: string) => string,
): WinGroup[] {
  const sorted = [...wins].sort(compareWins);

  if (template === "chronological") {
    return sorted.length > 0 ? [{ key: "all", title: "All work", wins: sorted }] : [];
  }

  const groups: WinGroup[] =
    template === "brag_doc"
      ? BRAG_SECTIONS.map((s) => ({ key: s.key, title: s.title, wins: [] }))
      : tagSectionIds.map((id) => ({ key: `tag:${id}`, title: tagName(id), wins: [] }));
  const other: WinGroup = { ...OTHER, wins: [] };

  for (const win of sorted) {
    let target: WinGroup | undefined;
    if (template === "brag_doc") {
      const index = BRAG_SECTIONS.findIndex((s) => s.categories.includes(win.content.category));
      target = index >= 0 ? groups[index] : undefined;
    } else {
      const tagIds = new Set(win.content.tags.map((t) => t.id));
      const index = tagSectionIds.findIndex((id) => tagIds.has(id));
      target = index >= 0 ? groups[index] : undefined;
    }
    (target ?? other).wins.push(win);
  }

  return [...groups, other].filter((g) => g.wins.length > 0);
}

/** Skill evidence among the included items, as titles in document order. */
export function skillEvidenceTitles(
  skill: BuilderSkill,
  includedWins: BuilderWin[],
  includedCerts: BuilderCert[],
): string[] {
  const refs = new Set(skill.content.evidence.map((e) => `${e.source_type}:${e.source_id}`));
  return [
    ...[...includedWins]
      .sort(compareWins)
      .filter((w) => refs.has(w.key))
      .map((w) => w.content.title),
    ...[...includedCerts]
      .sort(compareCerts)
      .filter((c) => refs.has(c.key))
      .map((c) => c.content.name),
  ];
}

function toDocItem(win: BuilderWin): PacketDocumentItem {
  return {
    id: win.key,
    title: win.content.title,
    description: win.content.description,
    occurred_on: win.content.occurred_on,
    category: win.content.category,
    tags: win.content.tags.map((t) => t.name).sort(byteCompare),
    note: win.note.trim() || null,
  };
}

function toDocCert(cert: BuilderCert): PacketDocumentCertification {
  return {
    id: cert.key,
    name: cert.content.name,
    provider: cert.content.provider,
    status: cert.content.status,
    earned_date: cert.content.earned_date,
  };
}

export interface BuildDocumentInput {
  title: string;
  senderName: string;
  range: { from: string; to: string };
  template: PacketTemplate;
  tagSectionIds: string[];
  tagName: (id: string) => string;
  intro: string;
  goals: string;
  updatedOn: string | null;
  wins: BuilderWin[];
  certs: BuilderCert[];
  skills: BuilderSkill[];
  highlightKeys: string[];
}

/** Builds the document from builder state, matching the server's snapshot rules. */
export function buildDocument(input: BuildDocumentInput): PacketDocument {
  const includedWins = input.wins.filter((w) => w.included);
  const includedCerts = input.certs.filter((c) => c.included).sort(compareCerts);
  const winsByKey = new Map(includedWins.map((w) => [w.key, w]));

  const highlights = input.highlightKeys
    .map((key) => winsByKey.get(key))
    .filter((w): w is BuilderWin => !!w)
    .map(toDocItem);

  const sections = groupWins(input.template, includedWins, input.tagSectionIds, input.tagName).map(
    (g) => ({ key: g.key, title: g.title, items: g.wins.map(toDocItem) }),
  );

  const skills = input.skills
    .filter((s) => s.included)
    .sort(compareSkills)
    .map((s) => ({
      id: s.key,
      name: s.content.name,
      evidence: skillEvidenceTitles(s, includedWins, includedCerts),
    }))
    .filter((s) => s.evidence.length > 0);

  return {
    title: input.title.trim(),
    sender_name: input.senderName,
    period_start: input.range.from,
    period_end: input.range.to,
    template: input.template,
    intro: input.intro,
    goals: input.goals,
    updated_on: input.updatedOn,
    highlights,
    sections,
    certifications: includedCerts.map(toDocCert),
    skills,
  };
}
