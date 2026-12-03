import { useQuery, useMutation, useQueryClient } from "@tanstack/react-query";
import { apiClient } from "@/lib/api";
import { DEFAULT_ASSUMPTIONS } from "@/lib/annualise";
import type { WorkingTime } from "@/types";

export const workingTimeKeys = {
  all: ["working-time"] as const,
};

// Resolves to the user's saved working time, or to the UK full time defaults
// when the request fails. `workingTime` stays undefined while loading so callers
// can hold off drawing rather than drawing with defaults and redrawing.
export function useWorkingTimeQuery() {
  const query = useQuery({
    queryKey: workingTimeKeys.all,
    queryFn: () => apiClient.user.getWorkingTime().then((res) => res.data.data),
    staleTime: 60 * 60 * 1000,
    retry: false,
  });
  const loadFailed = !query.data && query.isError;
  const workingTime: WorkingTime | undefined =
    query.data ?? (loadFailed ? DEFAULT_ASSUMPTIONS : undefined);
  return { workingTime, loadFailed };
}

export function useUpdateWorkingTimeMutation() {
  const queryClient = useQueryClient();

  return useMutation({
    mutationFn: (data: WorkingTime) =>
      apiClient.user.updateWorkingTime(data).then((res) => res.data.data),
    retry: false,
    onSuccess: (data) => {
      queryClient.setQueryData(workingTimeKeys.all, data);
    },
  });
}
