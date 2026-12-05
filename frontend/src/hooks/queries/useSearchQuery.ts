import { keepPreviousData, useInfiniteQuery, useQuery } from "@tanstack/react-query";
import { apiClient } from "@/lib/api";
import { codePointLength, SEARCH_MIN_LENGTH } from "@/lib/search";
import type { SearchPaletteResult, SearchResultsParams, SearchType } from "@/types";

type SearchPageParam = { offset: number; type?: SearchType };

export const searchKeys = {
  all: ["search"] as const,
  palette: (q: string) => [...searchKeys.all, "palette", q] as const,
  results: (params: Omit<SearchResultsParams, "offset">) =>
    [...searchKeys.all, "results", params] as const,
};

/**
 * Palette results for an already debounced and trimmed query. The previous
 * response stays on screen while the next one loads, and a superseded request
 * is aborted through the query's signal.
 */
export function useSearchPaletteQuery(q: string) {
  return useQuery({
    queryKey: searchKeys.palette(q),
    queryFn: ({ signal }): Promise<SearchPaletteResult> =>
      apiClient.search.palette(q, signal).then((res) => res.data.data),
    enabled: codePointLength(q) >= SEARCH_MIN_LENGTH,
    placeholderData: keepPreviousData,
    staleTime: 30_000,
  });
}

/**
 * Results page, one page of 20 at a time. No placeholder data, so a filter
 * change shows the skeleton, and staleTime 0 so coming back to the page drops
 * anything deleted in the meantime.
 */
export function useSearchResultsQuery(
  params: Omit<SearchResultsParams, "offset">,
  options: { enabled?: boolean } = {},
) {
  const enabled = (options.enabled ?? true) && codePointLength(params.q) >= SEARCH_MIN_LENGTH;
  return useInfiniteQuery({
    queryKey: searchKeys.results(params),
    // Later pages pin the type the first page settled on. If the URL has no
    // type the server picks one from the counts, and counts can change between
    // pages, so leaving it out could load more of a different type.
    queryFn: ({ pageParam, signal }) =>
      apiClient.search
        .results({ ...params, type: pageParam.type, offset: pageParam.offset }, signal)
        .then((res) => res.data.data),
    initialPageParam: { offset: 0, type: params.type } as SearchPageParam,
    getNextPageParam: (last): SearchPageParam | undefined =>
      last.next_offset == null ? undefined : { offset: last.next_offset, type: last.type },
    enabled,
    staleTime: 0,
  });
}
