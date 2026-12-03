import { useEffect, useRef, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { isAxiosError } from "axios";
import { apiClient } from "@/lib/api";
import { useAuthStore } from "@/stores/auth";

export type SharedPacketError = "unavailable" | "failed";

// The access token lives in memory only, so an owner opening their own link in
// a new tab has none. If the persisted session says they are signed in, try one
// silent refresh first so the backend can recognise the owner and not count the
// open. Any failure is ignored and the page loads as an anonymous reader.
function useOwnerSessionReady(): boolean {
  const isAuthenticated = useAuthStore((s) => s.isAuthenticated);
  const hasToken = useAuthStore((s) => !!s.accessToken);
  const [ready, setReady] = useState(() => !isAuthenticated || hasToken);
  const started = useRef(false);

  useEffect(() => {
    if (ready || started.current) return;
    started.current = true;
    apiClient.auth
      .refreshSilently()
      .then((res) => useAuthStore.getState().setAccessToken(res.data.data.access_token))
      .catch(() => undefined)
      .finally(() => setReady(true));
  }, [ready]);

  return ready;
}

export function useSharedPacketQuery(token: string) {
  const sessionReady = useOwnerSessionReady();

  const query = useQuery({
    queryKey: ["shared-packet", token],
    queryFn: () => apiClient.shared.get(token).then((res) => res.data.data),
    enabled: !!token && sessionReady,
    retry: false,
    staleTime: Infinity,
    refetchOnWindowFocus: false,
  });

  let errorKind: SharedPacketError | null = null;
  if (query.isError) {
    const status = isAxiosError(query.error) ? query.error.response?.status : undefined;
    errorKind = status === 404 ? "unavailable" : "failed";
  }

  // isPending, not isLoading: the query is briefly idle right after it is enabled.
  return { ...query, isLoading: query.isPending || !sessionReady, errorKind };
}

// Records one open after the document has rendered. Guarded so StrictMode's
// double effects and later refetches never count twice.
export function useMarkSharedPacketOpened(token: string, rendered: boolean) {
  const sent = useRef(false);

  useEffect(() => {
    if (!rendered || sent.current || !token) return;
    sent.current = true;
    apiClient.shared.markOpened(token).catch(() => undefined);
  }, [rendered, token]);
}
