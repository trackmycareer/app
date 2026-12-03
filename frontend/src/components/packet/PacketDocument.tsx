import { useId, useRef, useState } from "react";
import type { ReactNode } from "react";
import { Button } from "@/components/Button";
import { formatDateRange, formatLongDate } from "@/lib/dates";
import {
  certificationLine,
  documentIsEmpty,
  hasWhatILearned,
  itemDateLine,
} from "@/lib/packetFormat";
import type { PacketDocument as PacketDocumentData, PacketDocumentItem } from "@/types";

type HeadingLevel = 1 | 2 | 3;
type Density = "reading" | "compact";

interface PacketDocumentProps {
  packet: PacketDocumentData;
  headingLevel: HeadingLevel;
  density: Density;
  /** Viewer only: on phones, long sections show five items until expanded. */
  collapseLongSections?: boolean;
  /** False on the detail page, where the page header already shows the title. Still printed. */
  showTitle?: boolean;
  /** Shown in the header row, for example the viewer's Print button. */
  headerAction?: ReactNode;
  /** Print only footer line. */
  printFooter?: string;
}

const COLLAPSE_AFTER = 5;

function Heading({
  level,
  className,
  children,
  id,
}: {
  level: number;
  className: string;
  children: ReactNode;
  id?: string;
}) {
  const Tag = `h${Math.min(level, 6)}` as "h1" | "h2" | "h3" | "h4" | "h5" | "h6";
  return (
    <Tag id={id} className={className}>
      {children}
    </Tag>
  );
}

function Paragraphs({ text, className = "" }: { text: string; className?: string }) {
  const parts = text
    .split(/\n\s*\n/)
    .map((p) => p.trim())
    .filter(Boolean);
  return (
    <>
      {parts.map((p, i) => (
        <p key={i} className={`whitespace-pre-line ${className}`}>
          {p}
        </p>
      ))}
    </>
  );
}

function styles(density: Density) {
  const reading = density === "reading";
  return {
    article: reading
      ? "text-base leading-7 max-w-[68ch]"
      : "text-sm leading-6 print:text-[11pt] print:leading-relaxed",
    title: reading ? "text-2xl font-bold tracking-[-0.5px]" : "text-xl font-bold tracking-[-0.5px]",
    section: reading
      ? "mt-10 border-t border-[var(--border-subtle)] pt-6"
      : "mt-8 border-t border-[var(--border-subtle)] pt-5",
    sectionHeading: reading
      ? "text-lg font-semibold tracking-[-0.3px] break-after-avoid"
      : "text-base font-semibold break-after-avoid",
    subHeading:
      "mt-5 text-sm font-semibold uppercase tracking-wider text-[var(--text-secondary)] break-after-avoid",
    list: reading ? "mt-4 space-y-6" : "mt-3 space-y-4",
    date: reading
      ? "text-sm text-[var(--text-secondary)] tabular-nums"
      : "text-xs text-[var(--text-secondary)] tabular-nums",
    meta: reading ? "text-sm text-[var(--text-secondary)]" : "text-xs text-[var(--text-secondary)]",
  };
}

function DocumentItem({
  item,
  density,
  withCategory,
}: {
  item: PacketDocumentItem;
  density: Density;
  withCategory: boolean;
}) {
  const s = styles(density);
  return (
    <>
      <div className="flex flex-col sm:flex-row sm:items-baseline sm:justify-between sm:gap-4">
        <p className="font-semibold">{item.title}</p>
        <p className={`${s.date} shrink-0 sm:text-right`}>{itemDateLine(item, withCategory)}</p>
      </div>
      {item.description && <p className="mt-1 whitespace-pre-line">{item.description}</p>}
      {item.note && (
        <p className="mt-1 whitespace-pre-line">
          <span className="font-medium">Context: </span>
          {item.note}
        </p>
      )}
      {item.tags.length > 0 && <p className={`mt-1 ${s.meta}`}>Tags: {item.tags.join(", ")}</p>}
    </>
  );
}

function CollapsibleList({
  items,
  title,
  density,
  withCategory,
  collapse,
}: {
  items: PacketDocumentItem[];
  title: string;
  density: Density;
  withCategory: boolean;
  collapse: boolean;
}) {
  const s = styles(density);
  const listId = useId();
  const [expanded, setExpanded] = useState(false);
  const firstHiddenRef = useRef<HTMLLIElement>(null);
  const canCollapse = collapse && items.length > COLLAPSE_AFTER;
  const collapsed = canCollapse && !expanded;

  return (
    <>
      <ul id={listId} className={s.list}>
        {items.map((item, index) => {
          const hidden = collapsed && index >= COLLAPSE_AFTER;
          return (
            <li
              key={item.id}
              ref={index === COLLAPSE_AFTER ? firstHiddenRef : undefined}
              tabIndex={canCollapse && index === COLLAPSE_AFTER ? -1 : undefined}
              className={`break-inside-avoid focus:outline-none ${
                hidden ? "max-sm:hidden sm:block print:block" : ""
              }`}
            >
              <DocumentItem item={item} density={density} withCategory={withCategory} />
            </li>
          );
        })}
      </ul>
      {canCollapse && (
        <Button
          variant="secondary"
          size="sm"
          className="mt-4 w-full touch:min-h-11 sm:hidden print:hidden"
          aria-expanded={expanded}
          aria-controls={listId}
          onClick={() => {
            const next = !expanded;
            setExpanded(next);
            if (next) requestAnimationFrame(() => firstHiddenRef.current?.focus());
          }}
        >
          {expanded ? "Show fewer" : `Show all ${items.length} in ${title}`}
        </Button>
      )}
    </>
  );
}

export function PacketDocument({
  packet,
  headingLevel,
  density,
  collapseLongSections = false,
  showTitle = true,
  headerAction,
  printFooter,
}: PacketDocumentProps) {
  const s = styles(density);
  const titleId = useId();
  const sectionLevel = headingLevel + 1;
  const chrono = packet.template === "chronological";
  const empty = documentIsEmpty(packet);

  return (
    <article
      aria-labelledby={showTitle ? titleId : undefined}
      aria-label={showTitle ? undefined : packet.title}
      className={`text-[var(--text-primary)] ${s.article}`}
    >
      <header className={showTitle ? "" : "hidden print:block"}>
        <p className="text-xs font-semibold uppercase tracking-wider text-[var(--text-secondary)]">
          Review packet
        </p>
        <div className="mt-1 flex flex-col gap-3 sm:flex-row sm:items-start sm:justify-between">
          <div className="min-w-0">
            <Heading level={headingLevel} id={showTitle ? titleId : undefined} className={s.title}>
              {packet.title}
            </Heading>
            <p className="mt-1 text-sm text-[var(--text-secondary)]">
              {packet.sender_name}
              <span aria-hidden="true"> · </span>
              <span className="sr-only">, </span>
              {formatDateRange(packet.period_start, packet.period_end)}
            </p>
            {packet.updated_on && (
              <p className="text-sm text-[var(--text-secondary)]">
                Updated on {formatLongDate(packet.updated_on)}
              </p>
            )}
          </div>
          {headerAction && <div className="shrink-0">{headerAction}</div>}
        </div>
      </header>

      {packet.intro.trim() && (
        <div className={`${showTitle ? "mt-6" : "print:mt-6"} space-y-4`}>
          <Paragraphs text={packet.intro} />
        </div>
      )}

      {empty && (
        <p className="mt-8 text-center text-sm text-[var(--text-secondary)]">
          Nothing is included yet.
        </p>
      )}

      {packet.highlights.length > 0 && (
        <section
          className={`${s.section} ${packet.highlights.length <= 3 ? "break-inside-avoid" : ""}`}
        >
          <Heading level={sectionLevel} className={s.sectionHeading}>
            Highlights
          </Heading>
          <ol className={s.list}>
            {packet.highlights.map((item) => (
              <li key={item.id} className="break-inside-avoid">
                <DocumentItem item={item} density={density} withCategory={chrono} />
              </li>
            ))}
          </ol>
        </section>
      )}

      {packet.sections.map((section) => (
        <section key={section.key} className={s.section}>
          <Heading level={sectionLevel} className={s.sectionHeading}>
            {section.title}
          </Heading>
          <CollapsibleList
            items={section.items}
            title={section.title}
            density={density}
            withCategory={chrono}
            collapse={collapseLongSections}
          />
        </section>
      ))}

      {hasWhatILearned(packet) && (
        <section className={s.section}>
          <Heading level={sectionLevel} className={s.sectionHeading}>
            What I learned
          </Heading>
          {packet.certifications.length > 0 && (
            <>
              <Heading level={sectionLevel + 1} className={s.subHeading}>
                Certifications
              </Heading>
              <ul className={s.list}>
                {packet.certifications.map((cert) => (
                  <li key={cert.id} className="break-inside-avoid">
                    <p className="font-semibold">{cert.name}</p>
                    <p className={s.meta}>{certificationLine(cert)}</p>
                  </li>
                ))}
              </ul>
            </>
          )}
          {packet.skills.length > 0 && (
            <>
              <Heading level={sectionLevel + 1} className={s.subHeading}>
                Skills
              </Heading>
              <ul className={s.list}>
                {packet.skills.map((skill) => (
                  <li key={skill.id} className="break-inside-avoid">
                    <p className="font-semibold">{skill.name}</p>
                    <p className={s.meta}>Evidence: {skill.evidence.join(", ")}.</p>
                  </li>
                ))}
              </ul>
            </>
          )}
        </section>
      )}

      {packet.goals.trim() && (
        <section className={s.section}>
          <Heading level={sectionLevel} className={s.sectionHeading}>
            Goals for next period
          </Heading>
          <div className="mt-3 space-y-4">
            <Paragraphs text={packet.goals} />
          </div>
        </section>
      )}

      {printFooter && (
        <p
          className="mt-10 hidden border-t border-[var(--border-subtle)] pt-3 text-xs
            text-[var(--text-secondary)] print:block"
        >
          {printFooter}
        </p>
      )}
    </article>
  );
}
