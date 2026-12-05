import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { apiClient } from "@/lib/api";
import { useAuthStore } from "@/stores/auth";

export const userKeys = {
  all: ["user"] as const,
  me: () => [...userKeys.all, "me"] as const,
};

export const useCurrentUserQuery = () => {
  const isAuthenticated = useAuthStore((s) => s.isAuthenticated);

  return useQuery({
    queryKey: userKeys.me(),
    queryFn: () => apiClient.user.getCurrent().then((res) => res.data.data),
    enabled: isAuthenticated,
  });
};

export function useSetTimezoneMutation() {
  const queryClient = useQueryClient();

  return useMutation({
    mutationFn: (data: { timezone: string; only_if_unset?: boolean }) =>
      apiClient.user.setTimezone(data).then((res) => res.data.data),
    retry: false,
    onSuccess: (data) => {
      const stored = useAuthStore.getState().user;
      if (stored && stored.timezone !== data.timezone) {
        useAuthStore.getState().updateUser({ timezone: data.timezone });
      }
      queryClient.invalidateQueries({ queryKey: userKeys.all });
    },
  });
}
