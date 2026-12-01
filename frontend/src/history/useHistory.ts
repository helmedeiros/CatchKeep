import { useInfiniteQuery, useQuery } from "@tanstack/react-query";
import type { components } from "../api/schema.gen";
import { unwrap } from "../api/errors";
import { useApi } from "../api/useApi";

export type HistoryEntry = components["schemas"]["HistoryEntry"];
export type Insights = components["schemas"]["Insights"];

/** The trainer's history, newest first, a page at a time. */
export function useTimeline() {
  const api = useApi();
  return useInfiniteQuery({
    queryKey: ["history", "timeline"],
    initialPageParam: undefined as string | undefined,
    queryFn: async ({ pageParam }) =>
      unwrap(
        await api.GET("/timeline", {
          params: { query: pageParam ? { before: pageParam } : {} },
        }),
      ),
    getNextPageParam: (page) => page.next,
  });
}

/** What the trainer's history shows. */
export function useInsights() {
  const api = useApi();
  return useQuery({
    queryKey: ["history", "insights"],
    queryFn: async () => unwrap(await api.GET("/insights")),
  });
}
