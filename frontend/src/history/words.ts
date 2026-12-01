import type { HistoryEntry, Insights } from "./useHistory";

export const n = (v: number) => v.toLocaleString();
export const pokemon = (v: number) => `${n(v)} Pokémon`;

function names(e: HistoryEntry): string {
  const listed = e.pokemon
    .slice(0, 3)
    .map((p) => `${p.species}${p.cp === undefined ? "" : ` CP ${p.cp}`}`)
    .join(", ");
  const more = e.pokemonCount - Math.min(3, e.pokemon.length);
  return more > 0 ? `${listed} and ${n(more)} more` : listed;
}

/** One line saying what an entry did, in plain words. */
export function describe(e: HistoryEntry): string {
  switch (e.kind) {
    case "import": {
      const changed = e.changedCount ?? 0;
      const text = `Imported ${pokemon(e.pokemonCount)} new to CatchKeep${changed > 0 ? `, ${n(changed)} updated` : ""}`;
      return e.backfilled ? `${text} (filled in from an earlier import)` : text;
    }
    case "single":
    case "bulk":
      return `Transferred ${names(e)}${e.undoneBy ? " (undone)" : ""}`;
    case "undo":
      return `Undid a transfer: ${pokemon(e.pokemonCount)} back in CatchKeep`;
    case "protection":
      return `${e.protected ? "Protected" : "Stopped protecting"} ${names(e)}`;
    case "team":
      return e.teamDeleted
        ? `Deleted the team ${e.teamName}`
        : `Saved the team ${e.teamName} with ${pokemon(e.pokemonCount)}`;
    case "rules":
      return "Changed your keep rules";
    case "setup": {
      const s = e.setup;
      if (!s) return "Changed your storage and goals";
      const count = s.inGameCount ? `, ${n(s.inGameCount)} in the game` : "";
      return `Set storage to ${n(s.capacity)} slots${count}`;
    }
  }
}

/** The headline: how fast storage fills, in plain words. */
export function pace(i: Insights): string {
  const perWeek = Math.round(i.netPerWeek);
  if (i.filling && i.weeksToLimit === 0) {
    return "You're at or over your storage limit. Make room has suggestions.";
  }
  if (i.filling && i.weeksToLimit !== undefined) {
    const weeks =
      i.weeksToLimit === 1 ? "a week" : `${n(i.weeksToLimit)} weeks`;
    return `At ${n(perWeek)} more a week, storage reaches your limit in about ${weeks}.`;
  }
  if (perWeek > 0) {
    return `Storage grows by about ${n(perWeek)} a week. Set your storage in Rules to see when it fills up.`;
  }
  return perWeek < 0
    ? `Storage shrinks by about ${n(-perWeek)} a week.`
    : "Storage hasn't grown lately.";
}
