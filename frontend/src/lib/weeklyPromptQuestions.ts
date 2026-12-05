import { CATEGORY_OPTIONS } from "@/components/CategoryBadge";

// Mirrors the server pool in internal/weeklyprompt/questions.go. The email and
// dashboard card link to /wins?new=1&category=<category>, and quick add shows
// the matching question above the title field.
export const WEEKLY_PROMPT_QUESTIONS: Record<string, string> = {
  positive_feedback: "Did someone thank you?",
  shipped_feature: "What did you ship?",
  process_improvement: "Did you fix a process?",
  leadership_moment: "Did you help someone get unstuck?",
  cost_saving: "Did you save time or money?",
  project: "What did you finish?",
};

export function isWinCategory(value: string | null): value is string {
  return !!value && CATEGORY_OPTIONS.some((o) => o.value === value);
}

export function categoryLabel(value: string): string | null {
  return CATEGORY_OPTIONS.find((o) => o.value === value)?.label ?? null;
}

export function quickAddPath(category: string): string {
  return `/wins?${new URLSearchParams({ new: "1", category }).toString()}`;
}
