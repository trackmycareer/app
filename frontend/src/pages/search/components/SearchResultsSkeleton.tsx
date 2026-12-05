import { Skeleton } from "@/components/skeletons/Skeleton";

/** First load and filter changes only; "Load more" keeps the list and shows no skeleton. */
export function SearchResultsSkeleton() {
  return (
    <div>
      <p role="status" className="sr-only">
        Loading results
      </p>
      <div aria-hidden="true" className="space-y-3">
        {[0, 1, 2].map((i) => (
          <div
            key={i}
            className="space-y-2.5 rounded-[var(--radius-lg)] border border-[var(--border-default)]
              bg-[var(--bg-surface)] px-[18px] py-4"
          >
            <Skeleton className="h-5 w-2/3" />
            <Skeleton className="h-4 w-full" />
            <Skeleton className="h-4 w-5/6" />
          </div>
        ))}
      </div>
    </div>
  );
}
