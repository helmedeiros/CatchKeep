import { card, secondaryButton } from "../ui/styles";
import { type HistoryEntry, useTimeline } from "./useHistory";
import { describe, n, pokemon } from "./words";

const when = (at: string) =>
  new Date(at).toLocaleString(undefined, {
    dateStyle: "medium",
    timeStyle: "short",
  });

function storage(e: HistoryEntry): string | undefined {
  const s = e.storage;
  if (!s) return undefined;
  if (!s.hasSetup) return `${pokemon(s.active)} in CatchKeep afterwards`;
  const used = s.inGameCount || s.active;
  return `Afterwards: ${n(used)} of ${n(s.capacity ?? 0)} slots used`;
}

/** Everything that came in, went out and changed, newest first. */
export function Timeline() {
  const timeline = useTimeline();
  const entries = timeline.data?.pages.flatMap((p) => p.entries) ?? [];

  return (
    <section aria-label="Timeline" className={`${card} flex flex-col gap-3`}>
      <h3 className="font-semibold">Everything that happened</h3>
      {timeline.isError && (
        <p className="text-sm text-muted">Couldn't load your history.</p>
      )}
      {timeline.isSuccess && entries.length === 0 && (
        <p className="text-sm text-muted">Nothing yet. Import to begin.</p>
      )}
      <ol className="flex flex-col gap-3 text-sm">
        {entries.map((e) => (
          <li key={e.id} className="flex flex-col border-l-2 border-line pl-3">
            <span>{describe(e)}</span>
            <span className="text-xs text-muted">
              {when(e.at)}
              {storage(e) && ` · ${storage(e)}`}
            </span>
          </li>
        ))}
      </ol>
      {timeline.hasNextPage && (
        <button
          type="button"
          className={`${secondaryButton} self-start`}
          disabled={timeline.isFetchingNextPage}
          onClick={() => void timeline.fetchNextPage()}
        >
          Show older
        </button>
      )}
    </section>
  );
}
