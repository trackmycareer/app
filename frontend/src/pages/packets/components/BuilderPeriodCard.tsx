import { Notice } from "@/components/Notice";
import type { Job, PacketSource, PacketTemplate, PeriodPreset, Tag } from "@/types";
import type { CustomErrors, DateRange } from "../periods";
import { multiJobMessage, overlappingJobs } from "../periods";
import { BuilderStepCard } from "./BuilderStepCard";
import { PeriodPicker } from "./PeriodPicker";
import { TagSectionPicker } from "./TagSectionPicker";
import { TemplatePicker } from "./TemplatePicker";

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
  template: PacketTemplate;
  tagSectionIds: string[];
  onPeriodChange: (patch: {
    preset?: PeriodPreset;
    jobId?: string;
    customFrom?: string;
    customTo?: string;
  }) => void;
  onTemplateChange: (template: PacketTemplate) => void;
  onTagSectionsChange: (ids: string[], message?: string) => void;
  customFromRef: React.Ref<HTMLInputElement>;
  customToRef: React.Ref<HTMLInputElement>;
}

export function BuilderPeriodCard(props: BuilderPeriodCardProps) {
  const overlapping = props.range ? overlappingJobs(props.jobs, props.range) : [];
  const companies = new Set(overlapping.map((j) => j.company));

  return (
    <BuilderStepCard step={1} title="Period and template">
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
        onChange={props.onPeriodChange}
        customFromRef={props.customFromRef}
        customToRef={props.customToRef}
      />
      {companies.size > 1 && <Notice tone="warning">{multiJobMessage(overlapping)}</Notice>}
      <TemplatePicker value={props.template} onChange={props.onTemplateChange} />
      {props.template === "by_tag" && (
        <TagSectionPicker
          tags={props.tags}
          selected={props.tagSectionIds}
          onChange={props.onTagSectionsChange}
        />
      )}
    </BuilderStepCard>
  );
}
