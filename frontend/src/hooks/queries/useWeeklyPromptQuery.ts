import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { apiClient } from "@/lib/api";
import type { WeeklyPrompt, WeeklyPromptSummary, WeeklyPromptUpdate } from "@/types";

export const weeklyPromptKeys = {
  all: ["weekly-prompt"] as const,
  settings: () => [...weeklyPromptKeys.all, "settings"] as const,
  summary: () => [...weeklyPromptKeys.all, "summary"] as const,
};

export function useWeeklyPromptQuery() {
  return useQuery({
    queryKey: weeklyPromptKeys.settings(),
    queryFn: () => apiClient.weeklyPrompt.get().then((res) => res.data.data),
  });
}

export function useWeeklyPromptSummaryQuery(enabled = true) {
  return useQuery({
    queryKey: weeklyPromptKeys.summary(),
    queryFn: () => apiClient.weeklyPrompt.summary().then((res) => res.data.data),
    enabled,
  });
}

// Optimistic, like the renewal preferences, but with no toast on error: the
// card reverts the control and shows an inline alert with "Try again".
export function useUpdateWeeklyPromptMutation() {
  const queryClient = useQueryClient();

  return useMutation({
    mutationFn: (data: WeeklyPromptUpdate) =>
      apiClient.weeklyPrompt.update(data).then((res) => res.data.data),
    onMutate: async (patch) => {
      await queryClient.cancelQueries({ queryKey: weeklyPromptKeys.settings() });
      const previous = queryClient.getQueryData<WeeklyPrompt>(weeklyPromptKeys.settings());
      if (previous) {
        const next: WeeklyPrompt = { ...previous, ...patch };
        if (patch.enabled !== undefined) {
          next.status = patch.enabled ? "active" : "off";
          next.paused_at = null;
        }
        queryClient.setQueryData(weeklyPromptKeys.settings(), next);
      }
      return { previous };
    },
    onError: (_err, _patch, context) => {
      if (context?.previous) {
        queryClient.setQueryData(weeklyPromptKeys.settings(), context.previous);
      }
    },
    onSuccess: (data) => {
      queryClient.setQueryData(weeklyPromptKeys.settings(), data);
      queryClient.invalidateQueries({ queryKey: weeklyPromptKeys.summary() });
    },
  });
}

export function useResumeWeeklyPromptMutation() {
  const queryClient = useQueryClient();

  return useMutation({
    mutationFn: () => apiClient.weeklyPrompt.resume().then((res) => res.data.data),
    onSuccess: (data) => {
      queryClient.setQueryData(weeklyPromptKeys.settings(), data);
      queryClient.invalidateQueries({ queryKey: weeklyPromptKeys.summary() });
    },
  });
}

export function useDismissWeeklyPromptCardMutation() {
  const queryClient = useQueryClient();

  return useMutation({
    mutationFn: () => apiClient.weeklyPrompt.dismissCard().then((res) => res.data.data),
    onSuccess: (data) => {
      queryClient.setQueryData<WeeklyPromptSummary>(weeklyPromptKeys.summary(), (prev) =>
        prev
          ? { ...prev, card: { ...prev.card, show: false, hidden_until: data.hidden_until } }
          : prev,
      );
    },
  });
}

export function useDismissWeeklyPromptOfferMutation() {
  const queryClient = useQueryClient();

  return useMutation({
    mutationFn: () => apiClient.weeklyPrompt.dismissOffer(),
    onMutate: () => {
      queryClient.setQueryData<WeeklyPrompt>(weeklyPromptKeys.settings(), (prev) =>
        prev ? { ...prev, offer_eligible: false } : prev,
      );
    },
  });
}
