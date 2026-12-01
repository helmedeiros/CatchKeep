package domain_test

import (
	"slices"
	"testing"
	"time"

	"github.com/helmedeiros/catchkeep/backend/internal/domain"
)

func pokemon(species ...string) []domain.Transferred {
	var out []domain.Transferred
	for i, s := range species {
		out = append(out, domain.Transferred{ID: domain.PokemonID(s + string(rune('a'+i))), Species: s})
	}
	return out
}

func many(n int) []domain.Transferred {
	out := make([]domain.Transferred, n)
	for i := range out {
		out[i] = domain.Transferred{Species: "Pidgey"}
	}
	return out
}

func TestSummarizeHistory_WeeksPaceSpikesAndSpecies(t *testing.T) {
	now := time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC) // a Wednesday
	weeksAgo := func(w int) time.Time { return now.AddDate(0, 0, -7*w) }
	entries := []domain.HistoryEntry{
		{Kind: "import", At: weeksAgo(10), Pokemon: many(2000)},
		{Kind: "import", At: weeksAgo(3), Pokemon: many(100)},
		{Kind: "import", At: weeksAgo(1), Pokemon: many(350)},
		{Kind: "import", At: now, Pokemon: many(50)},
		{Kind: "bulk", At: weeksAgo(1), Pokemon: pokemon("Pidgey", "Pidgey", "Rattata")},
		{Kind: "bulk", At: now, Pokemon: pokemon("Zubat", "Zubat"), UndoneBy: "U1"},
		{Kind: "undo", At: now, Pokemon: pokemon("Zubat", "Zubat")},
		{Kind: "single", At: now, Pokemon: pokemon("Rattata")},
	}
	use := domain.Use{Capacity: 1000, Occupied: 700, Limit: 800}

	got := domain.SummarizeHistory(entries, &use, now)

	if len(got.Weeks) != domain.InsightWeeks || got.Weeks[11].Start != time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC) {
		t.Fatalf("weeks = %+v; the last one starts this Monday", got.Weeks)
	}
	if w := got.Weeks[11]; w.In != 50 || w.Out != 1 {
		t.Errorf("this week = %+v, want 50 in and 1 out after the undo", w)
	}
	if w := got.Weeks[10]; w.In != 350 || w.Out != 3 {
		t.Errorf("last week = %+v", w)
	}
	if got.Weeks[1].In != 0 {
		t.Errorf("the first import counted as coming in: %+v", got.Weeks[1])
	}
	if want := float64(100+350+50-3-1) / 4; got.NetPerWeek != want || !got.Filling || got.WeeksToLimit != 1 {
		t.Errorf("pace = %v, filling %v in %d weeks; want %v a week, 100 slots left: 1 week", got.NetPerWeek, got.Filling, got.WeeksToLimit, want)
	}
	if len(got.Spikes) != 3 || got.Spikes[0].Added != 350 || got.Spikes[2].Added != 50 {
		t.Errorf("spikes = %+v", got.Spikes)
	}
	if want := []domain.SpeciesCount{{"Pidgey", 2}, {"Rattata", 2}}; !slices.Equal(got.MostTransferred, want) {
		t.Errorf("most transferred = %+v, want %+v by name on ties, undone Zubat left out", got.MostTransferred, want)
	}
}

func TestSummarizeHistory_WhenStorageIsNotFillingOrUnknown(t *testing.T) {
	now := time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)
	shrinking := []domain.HistoryEntry{{Kind: "bulk", At: now, Pokemon: many(40)}}
	room := domain.Use{Capacity: 1000, Occupied: 500, Limit: 800}
	full := domain.Use{Capacity: 1000, Occupied: 900, Limit: 800}

	if got := domain.SummarizeHistory(shrinking, &room, now); got.Filling || got.NetPerWeek != -10 {
		t.Errorf("shrinking = %+v", got)
	}
	if got := domain.SummarizeHistory(shrinking, &full, now); !got.Filling || got.WeeksToLimit != 0 {
		t.Errorf("over the limit = %+v, want filling, 0 weeks left", got)
	}
	if got := domain.SummarizeHistory(nil, nil, now); got.Filling || len(got.Weeks) != domain.InsightWeeks || got.Spikes != nil {
		t.Errorf("no history, no setup = %+v", got)
	}
}
