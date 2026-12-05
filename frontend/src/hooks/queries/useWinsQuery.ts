import { keepPreviousData, useQuery, useMutation, useQueryClient } from "@tanstack/react-query";
import { toast } from "sonner";
import { apiClient } from "@/lib/api";
import type { WinPayload } from "@/types";
import { packetKeys } from "./usePacketsQuery";
import { weeklyPromptKeys } from "./useWeeklyPromptQuery";

export interface WinListParams {
  search?: string;
  category?: string;
  tag_id?: string;
  /** A role id, or "none" for wins with no role. */
  job_id?: string;
  from?: string;
  to?: string;
  limit?: number;
  offset?: number;
}

export const winKeys = {
  all: ["wins"] as const,
  lists: () => [...winKeys.all, "list"] as const,
  list: (params: WinListParams) => [...winKeys.lists(), params] as const,
  details: () => [...winKeys.all, "detail"] as const,
  detail: (id: string) => [...winKeys.details(), id] as const,
  roleBackfill: () => [...winKeys.all, "role-backfill"] as const,
};

export function useWinsQuery(params: WinListParams = {}) {
  return useQuery({
    queryKey: winKeys.list(params),
    queryFn: () =>
      apiClient.wins.list(params as Record<string, string | number>).then((res) => res.data.data),
    // Keeps the current list mounted while a new filter loads, so keyboard focus
    // on a role link or filter control is not dropped to the document body.
    placeholderData: keepPreviousData,
  });
}

export function useWinQuery(id: string) {
  return useQuery({
    queryKey: winKeys.detail(id),
    queryFn: () => apiClient.wins.getById(id).then((res) => res.data.data),
    enabled: !!id,
  });
}

export function useCreateWinMutation() {
  const queryClient = useQueryClient();

  return useMutation({
    mutationFn: (data: WinPayload & { title: string }) =>
      apiClient.wins.create(data).then((res) => res.data.data),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: winKeys.lists() });
      // Logging a win hides this week's prompt card and can end the offer.
      queryClient.invalidateQueries({ queryKey: weeklyPromptKeys.all });
      toast.success("Win recorded successfully");
    },
  });
}

export function useUpdateWinMutation() {
  const queryClient = useQueryClient();

  return useMutation({
    mutationFn: ({ id, data }: { id: string; data: WinPayload }) =>
      apiClient.wins.update(id, data).then((res) => res.data.data),
    onSuccess: (_data, variables) => {
      queryClient.invalidateQueries({ queryKey: winKeys.lists() });
      queryClient.invalidateQueries({
        queryKey: winKeys.detail(variables.id),
      });
      queryClient.invalidateQueries({ queryKey: weeklyPromptKeys.all });
      toast.success("Win updated successfully");
    },
  });
}

export function useDeleteWinMutation() {
  const queryClient = useQueryClient();

  return useMutation({
    mutationFn: (id: string) => apiClient.wins.delete(id),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: winKeys.lists() });
      queryClient.invalidateQueries({ queryKey: weeklyPromptKeys.all });
      toast.success("Win deleted");
    },
  });
}

// How many unlinked wins a backfill would link. Always fetched fresh, because
// any win edit can change it.
export function useRoleBackfillPreviewQuery(enabled = true) {
  return useQuery({
    queryKey: winKeys.roleBackfill(),
    queryFn: () => apiClient.wins.roleBackfillPreview().then((res) => res.data.data),
    enabled,
    staleTime: 0,
  });
}

export function useRoleBackfillMutation() {
  const queryClient = useQueryClient();

  return useMutation({
    mutationFn: () => apiClient.wins.roleBackfill().then((res) => res.data.data),
    retry: false,
    // Waiting for the refetches keeps the dialog busy until every list on screen
    // shows the new links, so focus can be placed against the final layout.
    onSuccess: () =>
      Promise.all([
        queryClient.invalidateQueries({ queryKey: winKeys.all }),
        queryClient.invalidateQueries({ queryKey: packetKeys.all }),
      ]),
  });
}
