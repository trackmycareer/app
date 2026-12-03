import { Button } from "@/components/Button";
import { plural } from "../styles";
import { MAX_HIGHLIGHTS } from "../builderTypes";

interface BuilderSaveBarProps {
  wins: number;
  certifications: number;
  skills: number;
  highlights: number;
  activeLinks: number;
  isEdit: boolean;
  saving: boolean;
  onCancel: () => void;
}

export function BuilderSaveBar(props: BuilderSaveBarProps) {
  const { wins, certifications, skills, highlights, activeLinks, isEdit, saving, onCancel } = props;
  return (
    <div
      className="sticky bottom-0 z-20 border-t border-[var(--border-default)] bg-[var(--bg-surface)]
        px-4 py-3 lg:px-6 print:hidden [@media(max-height:30rem)]:static"
    >
      <div className="mx-auto flex max-w-7xl flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
        <div className="min-w-0">
          <p className="text-sm tabular-nums text-[var(--text-primary)]">
            {plural(wins, "win", "wins")}
            <span aria-hidden="true"> · </span>
            <span className="sr-only">, </span>
            {plural(certifications, "certification", "certifications")}
            <span aria-hidden="true"> · </span>
            <span className="sr-only">, </span>
            {plural(skills, "skill", "skills")}
            <span aria-hidden="true"> · </span>
            <span className="sr-only">, </span>
            {highlights} of {MAX_HIGHLIGHTS} highlights
          </p>
          <p className="text-xs text-[var(--text-secondary)] max-sm:hidden">
            Compensation, private notes and anything you exclude are never part of a packet.
          </p>
          {isEdit && activeLinks > 0 && (
            <p className="text-xs text-[var(--text-secondary)]">
              Saving updates what your{" "}
              {plural(activeLinks, "active share link", "active share links")} show
              {activeLinks === 1 ? "s" : ""}.
            </p>
          )}
        </div>
        <div className="flex gap-2 max-sm:[&>*]:flex-1">
          <Button type="button" variant="secondary" onClick={onCancel} disabled={saving}>
            Cancel
          </Button>
          <Button type="submit" loading={saving}>
            {isEdit ? "Save changes" : "Save packet"}
          </Button>
        </div>
      </div>
    </div>
  );
}
