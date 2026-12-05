import { useState } from "react";
import type { ReactNode, RefObject } from "react";
import { Button } from "@/components/Button";
import { Notice } from "@/components/Notice";
import { RoleBackfillDialog } from "@/components/RoleBackfillDialog";
import { useRoleBackfillPreviewQuery } from "@/hooks/queries/useWinsQuery";
import { jobLabel } from "@/lib/jobs";
import type { Job, PacketSource, PacketTemplate, PeriodPreset, Tag } from "@/types";
import type { RoleMode } from "../builderTypes";
import type { CustomErrors, DateRange } from "../periods";
import { multiJobMessage } from "../periods";
import { BuilderStepCard } from "./BuilderStepCard";
import { NewTabLink } from "./NewTabLink";
import { PeriodPicker } from "./PeriodPicker";
import { TagSectionPicker } from "./TagSectionPicker";
import { TemplatePicker } from "./TemplatePicker";
import { WinsScopePicker } from "./WinsScopePicker";

interface BuilderPeriodCardProps {
  preset: PeriodPreset;
  jobId: string;
  customFrom: string;
  customTo: string;
  errors: CustomErrors;
  jobs: Job[];
  tags: Tag[];
  today: string;
  range: DateRange | null;
  counts: PacketSource["counts"] | null;
  counting: boolean;
  /** The last change was a change of role, which announces its own result. */
  countsQuiet: boolean;
  roleMode: RoleMode;
  roleJobId: string;
  /** Roles that can be chosen under "Wins to include". */
  roles: Job[];
  /** The saved role was deleted and no new choice has been made. */
  roleDeleted: boolean;
  roleError: string;
  roleSelectRef: RefObject<HTMLSelectElement | null>;
  /** Wins in the period with no role, while filtering by one. Null otherwise. */
  unlinkedCount: number | null;
  template: PacketTemplate;
  tagSectionIds: string[];
  onPeriodChange: (patch: {
    preset?: PeriodPreset;
    jobId?: string;
    customFrom?: string;
    customTo?: string;
  }) => void;
  onRoleChange: (mode: RoleMode, jobId?: string) => void;
  onWinsLinked: () => void;
  onTemplateChange: (template: PacketTemplate) => void;
  onTagSectionsChange: (ids: string[], message?: string) => void;
  customFromRef: React.Ref<HTMLInputElement>;
  customToRef: React.Ref<HTMLInputElement>;
  /** Shown first in the step, such as the review prefill explanation. */
  notice?: ReactNode;
}

export function BuilderPeriodCard(props: BuilderPeriodCardProps) {
  const overlapping = props.range ? props.roles : [];
  const companies = new Set(overlapping.map((j) => j.company));
  const unlinked = props.unlinkedCount ?? 0;
  const backfillQuery = useRoleBackfillPreviewQuery(unlinked > 0);
  const linkable = backfillQuery.data?.linkable ?? 0;
  const [backfillOpen, setBackfillOpen] = useState(false);
  const countedRole =
    props.roleMode === "one" ? props.roles.find((r) => r.id === props.roleJobId) : undefined;

  return (
    <BuilderStepCard step={1} title="Period and template">
      {props.notice}
      <PeriodPicker
        preset={props.preset}
        jobId={props.jobId}
        customFrom={props.customFrom}
        customTo={props.customTo}
        errors={props.errors}
        jobs={props.jobs}
        today={props.today}
        range={props.range}
        counts={props.counts}
        counting={props.counting}
        roleLabel={countedRole ? jobLabel(countedRole) : undefined}
        quiet={props.countsQuiet}
        onChange={props.onPeriodChange}
        customFromRef={props.customFromRef}
        customToRef={props.customToRef}
      />
      {(props.roles.length > 0 || props.roleDeleted) && (
        <WinsScopePicker
          mode={props.roleMode}
          jobId={props.roleJobId}
          roles={props.roles}
          error={props.roleError}
          selectRef={props.roleSelectRef}
          onChange={props.onRoleChange}
        />
      )}
      {unlinked > 0 && (
        <Notice tone="info">
          {unlinked === 1
            ? "1 win in this period has no role, so it is not included."
            : `${unlinked} wins in this period have no role, so they are not included.`}
          <div className="mt-2 flex flex-wrap items-center gap-x-4 gap-y-2">
            {linkable > 0 && (
              <Button
                type="button"
                variant="secondary"
                size="sm"
                className="touch:min-h-11"
                onClick={() => setBackfillOpen(true)}
              >
                {unlinked === 1 ? "Link it to a role" : "Link them to roles"}
              </Button>
            )}
            <NewTabLink to="/wins?job=none">Review on the wins list</NewTabLink>
          </div>
        </Notice>
      )}
      {props.roleDeleted && (
        <Notice tone="warning" focusable>
          The role this packet was limited to has been deleted. Choose a role or include all wins.
        </Notice>
      )}
      {props.roleMode === "all" && companies.size > 1 && (
        <Notice tone="warning">{multiJobMessage(overlapping)}</Notice>
      )}
      <TemplatePicker value={props.template} onChange={props.onTemplateChange} />
      {props.template === "by_tag" && (
        <TagSectionPicker
          tags={props.tags}
          selected={props.tagSectionIds}
          onChange={props.onTagSectionsChange}
        />
      )}
      <RoleBackfillDialog
        open={backfillOpen}
        onClose={() => setBackfillOpen(false)}
        preview={backfillQuery.data}
        fallbackFocusRef={props.roleSelectRef}
        onLinked={props.onWinsLinked}
      />
    </BuilderStepCard>
  );
}
