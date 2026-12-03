import { useQuery, useMutation, useQueryClient } from "@tanstack/react-query";
import { apiClient } from "@/lib/api";
import { packetKeys } from "@/hooks/queries/usePacketsQuery";
import type { ShareLinkExpiryDays } from "@/types";

export const shareLinkKeys = {
  all: ["share-links"] as const,
  list: (packetId: string) => [...shareLinkKeys.all, packetId] as const,
};

export function useShareLinksQuery(packetId: string) {
  return useQuery({
    queryKey: shareLinkKeys.list(packetId),
    queryFn: () => apiClient.packets.links.list(packetId).then((res) => res.data.data),
    enabled: !!packetId,
    staleTime: 30 * 1000,
  });
}

function useInvalidateLinks(packetId: string) {
  const queryClient = useQueryClient();
  return () => {
    queryClient.invalidateQueries({ queryKey: shareLinkKeys.list(packetId) });
    // The list and detail carry link counts (share pill, delete warning).
    queryClient.invalidateQueries({ queryKey: packetKeys.lists() });
    queryClient.invalidateQueries({ queryKey: packetKeys.detail(packetId) });
  };
}

export function useCreateShareLinkMutation(packetId: string) {
  const invalidate = useInvalidateLinks(packetId);

  return useMutation({
    mutationFn: (data: { label: string; expires_in_days: ShareLinkExpiryDays }) =>
      apiClient.packets.links.create(packetId, data).then((res) => res.data.data),
    retry: false,
    onSuccess: invalidate,
  });
}

export function useExtendShareLinkMutation(packetId: string) {
  const invalidate = useInvalidateLinks(packetId);

  return useMutation({
    mutationFn: ({ linkId, days }: { linkId: string; days: ShareLinkExpiryDays }) =>
      apiClient.packets.links.extend(packetId, linkId, days).then((res) => res.data.data),
    retry: false,
    onSuccess: invalidate,
  });
}

export function useRevokeShareLinkMutation(packetId: string) {
  const invalidate = useInvalidateLinks(packetId);

  return useMutation({
    mutationFn: (linkId: string) =>
      apiClient.packets.links.revoke(packetId, linkId).then((res) => res.data.data),
    retry: false,
    onSuccess: invalidate,
  });
}
