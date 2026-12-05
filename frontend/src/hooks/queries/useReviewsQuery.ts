import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { apiClient } from "@/lib/api";
import type { ReviewsUpcoming } from "@/types";

export const reviewKeys = {
  all: ["reviews"] as const,
  upcoming: () => [...reviewKeys.all, "upcoming"] as const,
};

export function useUpcomingReviewsQuery() {
  return useQuery({
    queryKey: reviewKeys.upcoming(),
    queryFn: () => apiClient.reviews.upcoming().then((res) => res.data.data),
  });
}

export function useDismissReviewDiscoveryMutation() {
  const queryClient = useQueryClient();

  return useMutation({
    mutationFn: (jobId: string) => apiClient.jobs.dismissReviewDiscovery(jobId),
    onMutate: (jobId) => {
      queryClient.setQueryData<ReviewsUpcoming>(reviewKeys.upcoming(), (prev) =>
        prev ? { ...prev, discovery: prev.discovery.filter((d) => d.job_id !== jobId) } : prev,
      );
    },
    onSettled: () => {
      queryClient.invalidateQueries({ queryKey: reviewKeys.all });
    },
  });
}
