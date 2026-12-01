import { card } from "../ui/styles";
import { type Insights, useInsights } from "./useHistory";
import { n, pace } from "./words";

const day = (date: string) =>
  new Date(`${date}T00:00:00`).toLocaleDateString(undefined, {
    month: "short",
    day: "numeric",
  });

function Flow({ weeks }: { weeks: Insights["weeks"] }) {
  const top = Math.max(1, ...weeks.flatMap((w) => [w.in, Math.max(0, w.out)]));
  const height = (v: number) =>
    v > 0 ? `max(2px, ${(v / top) * 100}%)` : "0px";
  return (
    <figure className="flex flex-col gap-2">
      <figcaption className="flex items-center gap-4 text-xs text-muted">
        <span className="flex items-center gap-1">
          <span className="inline-block size-3 rounded-sm bg-flow-in" />
          In: imported
        </span>
        <span className="flex items-center gap-1">
          <span className="inline-block size-3 rounded-sm bg-flow-out" />
          Out: transferred
        </span>
      </figcaption>
      <div
        role="img"
        aria-label="Pokémon in and out each week for the last 12 weeks"
        className="flex h-28 items-end gap-1 border-b border-line"
      >
        {weeks.map((w) => (
          <div
            key={w.start}
            title={`Week of ${day(w.start)}: ${n(w.in)} in, ${n(w.out)} out`}
            className="flex h-full flex-1 items-end justify-center gap-0.5"
          >
            <span
              className="w-1/2 max-w-3 rounded-t-sm bg-flow-in"
              style={{ height: height(w.in) }}
            />
            <span
              className="w-1/2 max-w-3 rounded-t-sm bg-flow-out"
              style={{ height: height(w.out) }}
            />
          </div>
        ))}
      </div>
      <div className="flex justify-between text-xs text-muted">
        <span>{weeks[0] && day(weeks[0].start)}</span>
        <span>This week</span>
      </div>
      <details className="text-xs">
        <summary className="cursor-pointer text-muted">
          Show the numbers
        </summary>
        <table className="mt-2 w-full tabular-nums">
          <thead className="text-left text-muted">
            <tr>
              <th className="font-normal">Week of</th>
              <th className="text-right font-normal">In</th>
              <th className="text-right font-normal">Out</th>
            </tr>
          </thead>
          <tbody>
            {weeks.map((w) => (
              <tr key={w.start}>
                <td>{day(w.start)}</td>
                <td className="text-right">{n(w.in)}</td>
                <td className="text-right">{n(w.out)}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </details>
    </figure>
  );
}

/** What the history shows: pace, weekly flow, big imports, top transfers. */
export function InsightsCard() {
  const insights = useInsights();
  const i = insights.data;
  if (!i) return null;
  return (
    <section aria-label="Insights" className={`${card} flex flex-col gap-4`}>
      <p className="text-lg font-semibold">{pace(i)}</p>
      <Flow weeks={i.weeks} />
      {i.spikes.length > 0 && (
        <div className="flex flex-col gap-1 text-sm">
          <h3 className="font-semibold">Imports that brought in the most</h3>
          <ul>
            {i.spikes.map((s) => (
              <li key={s.at}>
                {new Date(s.at).toLocaleDateString(undefined, {
                  dateStyle: "medium",
                })}
                : {n(s.added)} new
              </li>
            ))}
          </ul>
        </div>
      )}
      {i.mostTransferred.length > 0 && (
        <div className="flex flex-col gap-1 text-sm">
          <h3 className="font-semibold">What you transfer most</h3>
          <ul>
            {i.mostTransferred.map((s) => (
              <li key={s.species}>
                {s.species}: {n(s.count)}
              </li>
            ))}
          </ul>
        </div>
      )}
      <p className="text-xs text-muted">
        "In" counts Pokémon new to CatchKeep at each import, so it includes any
        your earlier exports missed. Your first import is where CatchKeep
        started and is not counted.
      </p>
    </section>
  );
}
