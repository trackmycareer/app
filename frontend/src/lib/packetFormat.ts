import { CATEGORY_OPTIONS } from "@/components/CategoryBadge";
import { formatDateRange, formatLongDate } from "@/lib/dates";
import type {
  PacketDocument,
  PacketDocumentCertification,
  PacketDocumentItem,
  CertificationStatus,
} from "@/types";

const CERT_STATUS_LABELS: Record<CertificationStatus, string> = {
  passed: "Passed",
  expired: "Expired",
  planning: "Planning",
  studying: "Studying",
  scheduled: "Exam scheduled",
};

export function categoryLabel(value: string): string {
  return (
    CATEGORY_OPTIONS.find((o) => o.value === value)?.label ??
    value.replace(/_/g, " ").replace(/^\w/, (c) => c.toUpperCase())
  );
}

export function certStatusLabel(status: CertificationStatus): string {
  return CERT_STATUS_LABELS[status] ?? status;
}

/** "Amazon. Earned 2 May 2026." or "Amazon. Studying." */
export function certificationLine(cert: PacketDocumentCertification): string {
  const tail =
    cert.earned_date && (cert.status === "passed" || cert.status === "expired")
      ? `Earned ${formatLongDate(cert.earned_date)}`
      : certStatusLabel(cert.status);
  return `${cert.provider}. ${tail}.`;
}

/** Date line for an item, with the category in Chronological. */
export function itemDateLine(item: PacketDocumentItem, withCategory: boolean): string {
  const date = formatLongDate(item.occurred_on);
  return withCategory ? `${date} · ${categoryLabel(item.category)}` : date;
}

export function hasWhatILearned(doc: PacketDocument): boolean {
  return doc.certifications.length > 0 || doc.skills.length > 0;
}

export function documentIsEmpty(doc: PacketDocument): boolean {
  return (
    !doc.intro.trim() &&
    !doc.goals.trim() &&
    doc.highlights.length === 0 &&
    doc.sections.length === 0 &&
    !hasWhatILearned(doc)
  );
}

function paragraphs(text: string): string[] {
  return text
    .split(/\n\s*\n/)
    .map((p) => p.trim())
    .filter(Boolean);
}

function escapeHtml(value: string): string {
  return value
    .replace(/&/g, "&amp;")
    .replace(/</g, "&lt;")
    .replace(/>/g, "&gt;")
    .replace(/"/g, "&quot;")
    .replace(/'/g, "&#39;");
}

function htmlText(value: string): string {
  return escapeHtml(value).replace(/\n/g, "<br>");
}

function escapeMarkdown(value: string): string {
  return value.replace(/([\\`*_[\]#<>|])/g, "\\$1");
}

/* ------------------------------------------------------------------ */
/*  HTML: semantic tags only, no classes, styles or colours            */
/* ------------------------------------------------------------------ */

function itemHtml(item: PacketDocumentItem, withCategory: boolean): string {
  const parts = [
    `<strong>${escapeHtml(item.title)}</strong> (${escapeHtml(itemDateLine(item, withCategory))})`,
  ];
  if (item.description) parts.push(`<p>${htmlText(item.description)}</p>`);
  if (item.note) parts.push(`<p><strong>Context:</strong> ${htmlText(item.note)}</p>`);
  if (item.tags.length > 0) parts.push(`<p>Tags: ${escapeHtml(item.tags.join(", "))}</p>`);
  return `<li>${parts.join("")}</li>`;
}

export function packetToHtml(doc: PacketDocument): string {
  const chrono = doc.template === "chronological";
  const out: string[] = [];
  out.push(`<h1>${escapeHtml(doc.title)}</h1>`);
  out.push(
    `<p>${escapeHtml(doc.sender_name)} · ${escapeHtml(formatDateRange(doc.period_start, doc.period_end))}</p>`,
  );
  if (doc.updated_on) out.push(`<p>Updated on ${escapeHtml(formatLongDate(doc.updated_on))}</p>`);
  for (const p of paragraphs(doc.intro)) out.push(`<p>${htmlText(p)}</p>`);

  if (doc.highlights.length > 0) {
    out.push("<h2>Highlights</h2>");
    out.push(`<ol>${doc.highlights.map((i) => itemHtml(i, chrono)).join("")}</ol>`);
  }
  for (const section of doc.sections) {
    out.push(`<h2>${escapeHtml(section.title)}</h2>`);
    out.push(`<ul>${section.items.map((i) => itemHtml(i, chrono)).join("")}</ul>`);
  }
  if (hasWhatILearned(doc)) {
    out.push("<h2>What I learned</h2>");
    if (doc.certifications.length > 0) {
      out.push("<h3>Certifications</h3>");
      out.push(
        `<ul>${doc.certifications
          .map(
            (c) =>
              `<li><strong>${escapeHtml(c.name)}</strong><br>${escapeHtml(certificationLine(c))}</li>`,
          )
          .join("")}</ul>`,
      );
    }
    if (doc.skills.length > 0) {
      out.push("<h3>Skills</h3>");
      out.push(
        `<ul>${doc.skills
          .map(
            (s) =>
              `<li><strong>${escapeHtml(s.name)}</strong><br>Evidence: ${escapeHtml(s.evidence.join(", "))}.</li>`,
          )
          .join("")}</ul>`,
      );
    }
  }
  if (doc.goals.trim()) {
    out.push("<h2>Goals for next period</h2>");
    for (const p of paragraphs(doc.goals)) out.push(`<p>${htmlText(p)}</p>`);
  }
  return out.join("\n");
}

/* ------------------------------------------------------------------ */
/*  Markdown                                                           */
/* ------------------------------------------------------------------ */

function indent(text: string): string {
  return text
    .split("\n")
    .map((line) => (line.trim() ? `   ${line}` : ""))
    .join("\n");
}

function itemMarkdown(
  item: PacketDocumentItem,
  bullet: string,
  withCategory: boolean,
  escape: (v: string) => string,
  bold: (v: string) => string,
): string {
  const lines = [`${bullet} ${bold(escape(item.title))} (${itemDateLine(item, withCategory)})`];
  if (item.description) lines.push(indent(escape(item.description)));
  if (item.note) lines.push(indent(`${bold("Context:")} ${escape(item.note)}`));
  if (item.tags.length > 0) lines.push(indent(`Tags: ${escape(item.tags.join(", "))}`));
  return lines.join("\n\n");
}

interface TextStyle {
  h1: (v: string) => string;
  h2: (v: string) => string;
  h3: (v: string) => string;
  bold: (v: string) => string;
  escape: (v: string) => string;
}

function renderText(doc: PacketDocument, style: TextStyle): string {
  const chrono = doc.template === "chronological";
  const out: string[] = [];
  out.push(style.h1(style.escape(doc.title)));
  out.push(
    `${style.escape(doc.sender_name)} · ${formatDateRange(doc.period_start, doc.period_end)}`,
  );
  if (doc.updated_on) out.push(`Updated on ${formatLongDate(doc.updated_on)}`);
  for (const p of paragraphs(doc.intro)) out.push(style.escape(p));

  if (doc.highlights.length > 0) {
    out.push(style.h2("Highlights"));
    doc.highlights.forEach((item, i) =>
      out.push(itemMarkdown(item, `${i + 1}.`, chrono, style.escape, style.bold)),
    );
  }
  for (const section of doc.sections) {
    out.push(style.h2(style.escape(section.title)));
    for (const item of section.items) {
      out.push(itemMarkdown(item, "-", chrono, style.escape, style.bold));
    }
  }
  if (hasWhatILearned(doc)) {
    out.push(style.h2("What I learned"));
    if (doc.certifications.length > 0) {
      out.push(style.h3("Certifications"));
      for (const c of doc.certifications) {
        out.push(
          `- ${style.bold(style.escape(c.name))}\n\n${indent(style.escape(certificationLine(c)))}`,
        );
      }
    }
    if (doc.skills.length > 0) {
      out.push(style.h3("Skills"));
      for (const s of doc.skills) {
        out.push(
          `- ${style.bold(style.escape(s.name))}\n\n${indent(`Evidence: ${style.escape(s.evidence.join(", "))}.`)}`,
        );
      }
    }
  }
  if (doc.goals.trim()) {
    out.push(style.h2("Goals for next period"));
    for (const p of paragraphs(doc.goals)) out.push(style.escape(p));
  }
  return `${out.join("\n\n")}\n`;
}

export function packetToMarkdown(doc: PacketDocument): string {
  return renderText(doc, {
    h1: (v) => `# ${v}`,
    h2: (v) => `## ${v}`,
    h3: (v) => `### ${v}`,
    bold: (v) => `**${v}**`,
    escape: escapeMarkdown,
  });
}

export function packetToPlainText(doc: PacketDocument): string {
  return renderText(doc, {
    h1: (v) => v.toUpperCase(),
    h2: (v) => v.toUpperCase(),
    h3: (v) => v,
    bold: (v) => v,
    escape: (v) => v,
  });
}

export function packetFilename(title: string): string {
  const slug =
    title
      .toLowerCase()
      .normalize("NFKD")
      .replace(/[^a-z0-9]+/g, "-")
      .replace(/^-+|-+$/g, "")
      .slice(0, 60) || "packet";
  const today = new Date().toISOString().slice(0, 10);
  return `review-packet-${slug}-${today}.md`;
}
