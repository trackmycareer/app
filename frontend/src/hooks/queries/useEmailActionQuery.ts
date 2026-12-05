import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { apiClient } from "@/lib/api";
import type { EmailAction } from "@/types";

export const emailActionKeys = {
  all: ["email-actions"] as const,
  status: (token: string) => [...emailActionKeys.all, token] as const,
};

// Read only: the GET never changes anything, so link scanners opening the page
// cannot turn the prompt off.
export function useEmailActionStatusQuery(token: string) {
  return useQuery({
    queryKey: emailActionKeys.status(token),
    queryFn: () => apiClient.emailActions.status(token).then((res) => res.data.data),
    enabled: !!token,
    retry: false,
    staleTime: Infinity,
    refetchOnWindowFocus: false,
  });
}

export function useEmailActionMutation(token: string) {
  const queryClient = useQueryClient();

  return useMutation({
    mutationFn: (action: EmailAction) =>
      apiClient.emailActions.act(token, action).then((res) => res.data.data),
    retry: false,
    onSuccess: (data) => {
      queryClient.setQueryData(emailActionKeys.status(token), data);
    },
  });
}
