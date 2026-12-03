import type { Ref } from "react";
import { Button } from "@/components/Button";
import { Notice } from "@/components/Notice";
import { SectionError } from "@/components/SectionError";
import { SectionLoader } from "@/components/SectionLoader";
import { ExternalLinkIcon } from "@/components/icons";
import { formatDateRange, formatLongDate } from "@/lib/dates";
import { categoryLabel, certStatusLabel } from "@/lib/packetFormat";
import type { PacketSource, PacketTemplate } from "@/types";
import type { BuilderCert, BuilderSkill, BuilderWin } from "../builderTypes";
import { MAX_HIGHLIGHTS } from "../builderTypes";
import type { DateRange } from "../periods";
import { startOfMonth } from "../periods";
import { compareCerts, compareSkills, groupWins, skillEvidenceTitles } from "../templates";
import { plural } from "../styles";
import { BuilderStepCard } from "./BuilderStepCard";
import { BulkExcludeBar } from "./BulkExcludeBar";
import { CurationItem } from "./CurationItem";
import { CurationSection } from "./CurationSection";
import { MetaLine } from "./MetaLine";

interface BuilderCurationCardProps {
  template: PacketTemplate;
  tagSectionIds: string[];
  tagName: (id: string) => string;
  wins: BuilderWin[];
  certs: BuilderCert[];
  skills: BuilderSkill[];
  highlights: string[];
  highlightLimitHit: boolean;
  range: DateRange | null;
  source: PacketSource | undefined;
  loading: boolean;
  /**
   * Show the load error in place of the list. The caller also sets this when the
   * list on screen belongs to another period, so stale wins never pass for this one.
   */
  error: boolean;
  retrying: boolean;
  /** Why the last save attempt was refused, while that reason still holds. */
  saveBlocked: "loading" | "error" | null;
  blockedRef: Ref<HTMLDivElement>;
  headingRef: Ref<HTMLHeadingElement>;
  onRetry: () => void;
  onSetIncluded: (keys: string[], included: boolean, message?: string) => void;
  onToggleHighlight: (key: string) => void;
  onNoteChange: (key: string, note: string) => void;
  onStartFrom: (from: string) => void;
}

const NEW_TAB_LINK =
  "inline-flex items-center gap-1 text-sm font-medium text-[var(--text-primary)] underline underline-offset-2";

function NewTabLink({ to, children }: { to: string; children: string }) {
  return (
    <a href={to} target="_blank" rel="noopener noreferrer" className={NEW_TAB_LINK}>
      {children}
      <ExternalLinkIcon width={12} height={12} aria-hidden="true" />
      <span className="sr-only">(opens in a new tab)</span>
    </a>
  );
}

function sectionMessage(included: boolean, count: number, title: string): string {
  return `${included ? "Included" : "Excluded"} ${plural(count, "item", "items")} in ${title}.`;
}

export function BuilderCurationCard(props: BuilderCurationCardProps) {
  const { wins, certs, skills, highlights, onSetIncluded } = props;
  const includedWins = wins.filter((w) => w.included);
  const includedCerts = certs.filter((c) => c.included);
  const limitReached = highlights.length >= MAX_HIGHLIGHTS;
  const noDescription = includedWins.filter((w) => !w.content.description?.trim()).length;

  const groups = groupWins(props.template, wins, props.tagSectionIds, props.tagName);
  const earnedCerts = certs
    .filter((c) => c.content.status === "passed" || c.content.status === "expired")
    .sort(compareCerts);
  const progressCerts = certs
    .filter((c) => c.content.status !== "passed" && c.content.status !== "expired")
    .sort(compareCerts);
  const visibleSkills = skills
    .filter((s) => skillEvidenceTitles(s, includedWins, includedCerts).length > 0)
    .sort(compareSkills);

  const setAll = (items: { key: string }[], title: string) => (included: boolean) =>
    onSetIncluded(
      items.map((i) => i.key),
      included,
      sectionMessage(included, items.length, title),
    );

  const certItem = (c: BuilderCert) => (
    <CurationItem
      key={c.key}
      title={c.content.name}
      meta={
        <MetaLine
          parts={[
            c.content.provider,
            c.content.earned_date &&
            (c.content.status === "passed" || c.content.status === "expired")
              ? `Earned ${formatLongDate(c.content.earned_date)}`
              : certStatusLabel(c.content.status),
          ]}
        />
      }
      included={c.included}
      flag={c.flag}
      onToggle={() => onSetIncluded([c.key], !c.included)}
    />
  );

  let body;
  if (props.error) {
    body = (
      <div
        ref={props.saveBlocked === "error" ? props.blockedRef : undefined}
        tabIndex={-1}
        className="space-y-3 rounded-[var(--radius-lg)] focus:outline-hidden focus-visible:ring-2
          focus-visible:ring-[var(--accent-default)]"
      >
        <SectionError
          live={props.saveBlocked !== "error"}
          message={
            props.saveBlocked === "error"
              ? "Could not load your wins for this period, so the packet cannot be saved yet."
              : "Could not load your wins for this period."
          }
        />
        <Button
          type="button"
          variant="secondary"
          size="sm"
          className="touch:min-h-11"
          loading={props.retrying}
          onClick={props.onRetry}
        >
          Try again
        </Button>
      </div>
    );
  } else if (props.loading && wins.length === 0 && certs.length === 0) {
    body = <SectionLoader label="wins for this period" />;
  } else {
    body = (
      <div className="space-y-4">
        {includedWins.length > 0 && includedWins.length < 5 && (
          <Notice tone="warning" action={<NewTabLink to="/wins">Record a win</NewTabLink>}>
            Only {plural(includedWins.length, "win is", "wins are")} included. A short packet is
            fine, but you may want to record anything you missed first.
          </Notice>
        )}
        {noDescription > 0 && (
          <Notice tone="warning" action={<NewTabLink to="/wins">Edit these wins</NewTabLink>}>
            {noDescription} included {noDescription === 1 ? "win has" : "wins have"} no description.
            Your manager will only see {noDescription === 1 ? "its title" : "their titles"}.
          </Notice>
        )}

        <BulkExcludeBar wins={wins} onSetIncluded={onSetIncluded} />
        {props.highlightLimitHit && (
          <p className="text-sm text-[var(--text-primary)]">
            You can highlight up to five items. Remove a star to add another.
          </p>
        )}

        {wins.length === 0 && props.range && (
          <div className="rounded-[var(--radius-lg)] border border-[var(--border-subtle)] p-4 text-sm">
            <p className="text-[var(--text-primary)]">
              No wins between {formatDateRange(props.range.from, props.range.to)}.
            </p>
            {props.source?.latest_win_before && (
              <>
                <p className="mt-1 text-[var(--text-secondary)]">
                  Your most recent earlier win is from{" "}
                  {formatLongDate(props.source.latest_win_before)}.
                </p>
                <Button
                  type="button"
                  variant="secondary"
                  size="sm"
                  className="mt-3 touch:min-h-11"
                  onClick={() => props.onStartFrom(startOfMonth(props.source!.latest_win_before!))}
                >
                  Start the period from{" "}
                  {formatLongDate(startOfMonth(props.source.latest_win_before))}
                </Button>
              </>
            )}
          </div>
        )}

        {groups.map((g) => (
          <CurationSection
            key={g.key}
            title={g.title}
            included={g.wins.filter((w) => w.included).length}
            total={g.wins.length}
            onSetAll={setAll(g.wins, g.title)}
          >
            <ul className="divide-y divide-[var(--border-subtle)]">
              {g.wins.map((w) => (
                <CurationItem
                  key={w.key}
                  title={w.content.title}
                  meta={
                    <MetaLine
                      parts={[
                        formatLongDate(w.content.occurred_on),
                        categoryLabel(w.content.category),
                        w.content.tags.map((t) => t.name).join(", "),
                      ]}
                    />
                  }
                  description={w.content.description}
                  included={w.included}
                  flag={w.flag}
                  onToggle={() => onSetIncluded([w.key], !w.included)}
                  highlight={{
                    pressed: highlights.includes(w.key),
                    limitReached,
                    onToggle: () => props.onToggleHighlight(w.key),
                  }}
                  note={{ value: w.note, onChange: (v) => props.onNoteChange(w.key, v) }}
                />
              ))}
            </ul>
          </CurationSection>
        ))}

        <CurationSection
          title="Certifications"
          included={includedCerts.length}
          total={certs.length}
          onSetAll={setAll(certs, "Certifications")}
        >
          {earnedCerts.length === 0 && (
            <p className="py-3 text-sm text-[var(--text-secondary)]">
              No certifications earned in this period.
            </p>
          )}
          {earnedCerts.length > 0 && (
            <ul className="divide-y divide-[var(--border-subtle)]">{earnedCerts.map(certItem)}</ul>
          )}
          {progressCerts.length > 0 && (
            <>
              <h4 className="pt-3 text-xs font-semibold uppercase tracking-wider text-[var(--text-secondary)]">
                In progress
              </h4>
              <ul className="divide-y divide-[var(--border-subtle)]">
                {progressCerts.map(certItem)}
              </ul>
            </>
          )}
        </CurationSection>

        <CurationSection
          title="Skills"
          included={visibleSkills.filter((s) => s.included).length}
          total={visibleSkills.length}
          onSetAll={setAll(visibleSkills, "Skills")}
          intro="Skills are left out unless you tick them. Each one shows only the evidence that is in this packet."
        >
          {visibleSkills.length === 0 ? (
            <p className="py-3 text-sm text-[var(--text-secondary)]">
              No skills have evidence among the items you have included.
            </p>
          ) : (
            <ul className="divide-y divide-[var(--border-subtle)]">
              {visibleSkills.map((s) => (
                <CurationItem
                  key={s.key}
                  title={s.content.name}
                  meta={`Evidence in this packet: ${skillEvidenceTitles(s, includedWins, includedCerts).join(", ")}`}
                  included={s.included}
                  flag={s.flag}
                  onToggle={() => onSetIncluded([s.key], !s.included)}
                />
              ))}
            </ul>
          )}
        </CurationSection>
      </div>
    );
  }

  return (
    <BuilderStepCard step={2} title="Choose what goes in" headingRef={props.headingRef}>
      <p className="-mt-2 text-sm text-[var(--text-secondary)]">
        Everything in the period is included to start with. Untick what you want to leave out and
        star up to five highlights for the top of the packet.
      </p>
      {props.saveBlocked === "loading" && (
        <Notice ref={props.blockedRef} tone="warning" focusable>
          Your wins for this period are still loading. Save again once they have loaded.
        </Notice>
      )}
      {body}
    </BuilderStepCard>
  );
}
