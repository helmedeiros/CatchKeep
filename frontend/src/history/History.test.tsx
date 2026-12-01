import { screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it } from "vitest";
import { jsonResponse, renderWithApi } from "../test/render";
import { InsightsCard } from "./InsightsCard";
import { Timeline } from "./Timeline";
import type { HistoryEntry, Insights } from "./useHistory";
import { describe as entryText, pace } from "./words";

const weeks = Array.from({ length: 12 }, (_, i) => ({
  start: `2026-09-${String(7 + i).padStart(2, "0")}`,
  in: i === 11 ? 350 : 0,
  out: i === 10 ? 40 : 0,
}));

const insights: Insights = {
  weeks,
  netPerWeek: 77.5,
  filling: true,
  weeksToLimit: 3,
  spikes: [{ at: "2026-11-20T21:24:18Z", added: 350 }],
  mostTransferred: [{ species: "Pidgey", count: 12 }],
};

const entry = (e: Partial<HistoryEntry>): HistoryEntry => ({
  id: "E1",
  kind: "import",
  at: "2026-11-20T21:24:18Z",
  pokemonCount: 0,
  pokemon: [],
  ...e,
});

describe("History", () => {
  it("says how fast storage fills in plain words", () => {
    expect(pace(insights)).toBe(
      "At 78 more a week, storage reaches your limit in about 3 weeks.",
    );
    expect(pace({ ...insights, weeksToLimit: 0 })).toMatch(/at or over/);
    expect(pace({ ...insights, filling: false })).toMatch(
      /Set your storage in Rules/,
    );
    expect(pace({ ...insights, filling: false, netPerWeek: -5 })).toBe(
      "Storage shrinks by about 5 a week.",
    );
  });

  it("describes each kind of entry", () => {
    const three = [
      { id: "a", species: "Pidgey", cp: 120 },
      { id: "b", species: "Rattata" },
      { id: "c", species: "Zubat" },
    ];
    expect(
      entryText(
        entry({ pokemonCount: 1817, changedCount: 23, backfilled: true }),
      ),
    ).toBe(
      "Imported 1,817 Pokémon new to CatchKeep, 23 updated (filled in from an earlier import)",
    );
    expect(
      entryText(
        entry({
          kind: "bulk",
          pokemonCount: 5,
          pokemon: three,
          undoneBy: "U1",
        }),
      ),
    ).toBe("Transferred Pidgey CP 120, Rattata, Zubat and 2 more (undone)");
    expect(
      entryText(
        entry({
          kind: "protection",
          pokemonCount: 1,
          pokemon: three.slice(0, 1),
          protected: false,
        }),
      ),
    ).toBe("Stopped protecting Pidgey CP 120");
    expect(
      entryText(entry({ kind: "team", teamName: "Raid", teamDeleted: true })),
    ).toBe("Deleted the team Raid");
    expect(
      entryText(
        entry({
          kind: "setup",
          setup: { capacity: 4000, goals: ["collecting"], inGameCount: 3300 },
        }),
      ),
    ).toBe("Set storage to 4,000 slots, 3,300 in the game");
  });

  it("shows the insights with a table of the weekly numbers", async () => {
    const user = userEvent.setup();
    renderWithApi(<InsightsCard />, async () => jsonResponse(200, insights));

    expect(await screen.findByText(/in about 3 weeks/)).toBeInTheDocument();
    expect(
      screen.getByRole("img", { name: /in and out each week/ }),
    ).toBeInTheDocument();
    await user.click(screen.getByText("Show the numbers"));
    const rows = within(screen.getByRole("table")).getAllByRole("row");
    expect(rows).toHaveLength(13);
    expect(rows[12]).toHaveTextContent("350");
    expect(screen.getByText("Pidgey: 12")).toBeInTheDocument();
  });

  it("pages through the timeline", async () => {
    const user = userEvent.setup();
    const asked: string[] = [];
    renderWithApi(<Timeline />, async (input) => {
      const url = new URL(new Request(input).url);
      asked.push(url.search);
      return url.searchParams.get("before")
        ? jsonResponse(200, { entries: [entry({ id: "E2", kind: "rules" })] })
        : jsonResponse(200, {
            entries: [entry({ pokemonCount: 41 })],
            next: "E1",
          });
    });

    expect(
      await screen.findByText("Imported 41 Pokémon new to CatchKeep"),
    ).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Show older" }));
    expect(
      await screen.findByText("Changed your keep rules"),
    ).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Show older" })).toBeNull();
    expect(asked).toEqual(["", "?before=E1"]);
  });
});
