import { useQuery, useMutation, useQueryClient, keepPreviousData } from "@tanstack/react-query";
import { apiClient } from "@/lib/api";
import type { PacketWrite } from "@/types";
import { reviewKeys } from "./useReviewsQuery";
import { notificationKeys } from "./useNotificationsQuery";

// A saved role packet hides the upcoming review card and its reminder.
function invalidateReviewState(queryClient: ReturnType<typeof useQueryClient>) {
  queryClient.invalidateQueries({ queryKey: reviewKeys.all });
  queryClient.invalidateQueries({ queryKey: notificationKeys.all });
}

export const packetKeys = {
  all: ["packets"] as const,
  lists: () => [...packetKeys.all, "list"] as const,
  details: () => [...packetKeys.all, "detail"] as const,
  detail: (id: string) => [...packetKeys.details(), id] as const,
  sources: () => [...packetKeys.all, "source"] as const,
  source: (from: string, to: string, jobId: string) =>
    [...packetKeys.sources(), from, to, jobId] as const,
};

export function usePacketsQuery() {
  return useQuery({
    queryKey: packetKeys.lists(),
    queryFn: () => apiClient.packets.list().then((res) => res.data.data),
  });
}

export function usePacketQuery(id: string, options: { refetchOnWindowFocus?: boolean } = {}) {
  return useQuery({
    queryKey: packetKeys.detail(id),
    queryFn: () => apiClient.packets.getById(id).then((res) => res.data.data),
    enabled: !!id,
    // Drift is computed at request time, so a stale copy would hide changes.
    staleTime: 0,
    ...options,
  });
}

// Wins, certifications and skills available for a date range, optionally only
// the wins linked to one role. Disabled until the range is valid. Keeps the
// previous range's data while a new one loads so the builder does not flash
// empty while the user adjusts dates.
export function usePacketSourceQuery(range: { from: string; to: string; jobId: string } | null) {
  return useQuery({
    queryKey: packetKeys.source(range?.from ?? "", range?.to ?? "", range?.jobId ?? ""),
    queryFn: () =>
      apiClient.packets
        .source(range!.from, range!.to, range!.jobId || undefined)
        .then((res) => res.data.data),
    enabled: !!range,
    staleTime: 0,
    placeholderData: keepPreviousData,
  });
}

export function useCreatePacketMutation() {
  const queryClient = useQueryClient();

  return useMutation({
    mutationFn: (data: PacketWrite) => apiClient.packets.create(data).then((res) => res.data.data),
    retry: false,
    onSuccess: (packet) => {
      queryClient.setQueryData(packetKeys.detail(packet.id), packet);
      queryClient.invalidateQueries({ queryKey: packetKeys.lists() });
      invalidateReviewState(queryClient);
    },
  });
}

export function useUpdatePacketMutation() {
  const queryClient = useQueryClient();

  return useMutation({
    mutationFn: ({ id, data }: { id: string; data: PacketWrite }) =>
      apiClient.packets.update(id, data).then((res) => res.data.data),
    retry: false,
    onSuccess: (packet) => {
      queryClient.setQueryData(packetKeys.detail(packet.id), packet);
      queryClient.invalidateQueries({ queryKey: packetKeys.lists() });
      invalidateReviewState(queryClient);
    },
  });
}

export function useDeletePacketMutation() {
  const queryClient = useQueryClient();

  return useMutation({
    mutationFn: (id: string) => apiClient.packets.delete(id),
    retry: false,
    onSuccess: (_data, id) => {
      queryClient.removeQueries({ queryKey: packetKeys.detail(id) });
      queryClient.invalidateQueries({ queryKey: packetKeys.lists() });
      invalidateReviewState(queryClient);
    },
  });
}
