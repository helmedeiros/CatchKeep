package domain

import (
	"cmp"
	"math"
	"slices"
	"time"
)

// How much history insights look at.
const (
	InsightWeeks = 12
	PaceWeeks    = 4
	topSpikes    = 3
	topSpecies   = 5
)

// Insights sum up a trainer's history (spec §13): what came in and went out
// each week, how fast storage fills, and the patterns worth knowing.
type Insights struct {
	// Weeks are the last InsightWeeks weeks, oldest first, each starting on
	// a Monday.
	Weeks []WeekFlow
	// NetPerWeek is the average net change over the last PaceWeeks weeks.
	NetPerWeek float64
	// Filling is set when storage grows at that pace and the trainer has a
	// setup; WeeksToLimit is then the weeks left before the limit, 0 when
	// already over it.
	Filling      bool
	WeeksToLimit int
	// Spikes are the imports that brought in the most, largest first.
	Spikes []Spike
	// MostTransferred are the species transferred most, not counting undone
	// transfers.
	MostTransferred []SpeciesCount
}

// WeekFlow is what came in and went out in the week starting Start.
type WeekFlow struct {
	Start   time.Time
	In, Out int
}

// Spike is an import and how many Pokémon it brought in.
type Spike struct {
	At    time.Time
	Added int
}

// SpeciesCount is how many of a species something counts.
type SpeciesCount struct {
	Species string
	Count   int
}

// SummarizeHistory works out insights from entries, newest first as the
// history lists them, as of now. use is how full storage is now, or nil without a setup. The first
// import is the collection CatchKeep started with, so it is not counted
// as coming in.
func SummarizeHistory(entries []HistoryEntry, use *Use, now time.Time) Insights {
	sorted := slices.Clone(entries)
	slices.Reverse(sorted)
	slices.SortStableFunc(sorted, func(a, b HistoryEntry) int { return a.At.Compare(b.At) })
	first := weekStart(now).AddDate(0, 0, -7*(InsightWeeks-1))
	out := Insights{Weeks: make([]WeekFlow, InsightWeeks)}
	for i := range out.Weeks {
		out.Weeks[i].Start = first.AddDate(0, 0, 7*i)
	}
	week := func(at time.Time) *WeekFlow {
		at = at.In(now.Location())
		i := int(weekStart(at).Sub(first).Hours()/24) / 7
		if at.Before(first) || i >= InsightWeeks {
			return nil
		}
		return &out.Weeks[i]
	}
	species := map[string]int{}
	started := false
	for _, e := range sorted {
		switch e.Kind {
		case "import":
			if !started {
				started = true
				continue
			}
			if w := week(e.At); w != nil {
				w.In += len(e.Pokemon)
			}
			if len(e.Pokemon) > 0 {
				out.Spikes = append(out.Spikes, Spike{At: e.At, Added: len(e.Pokemon)})
			}
		case string(TransferSingle), string(TransferBulk):
			if w := week(e.At); w != nil {
				w.Out += len(e.Pokemon)
			}
			if e.UndoneBy == "" {
				for _, p := range e.Pokemon {
					species[p.Species]++
				}
			}
		case string(TransferUndo):
			if w := week(e.At); w != nil {
				w.Out -= len(e.Pokemon)
			}
		}
	}
	net := 0
	for _, w := range out.Weeks[InsightWeeks-PaceWeeks:] {
		net += w.In - w.Out
	}
	out.NetPerWeek = float64(net) / PaceWeeks
	if use != nil && use.Capacity > 0 {
		room := use.Limit - use.Occupied
		switch {
		case room <= 0:
			out.Filling = true
		case out.NetPerWeek > 0:
			out.Filling, out.WeeksToLimit = true, int(math.Ceil(float64(room)/out.NetPerWeek))
		}
	}
	slices.SortStableFunc(out.Spikes, func(a, b Spike) int { return cmp.Compare(b.Added, a.Added) })
	out.Spikes = out.Spikes[:min(len(out.Spikes), topSpikes)]
	for s, n := range species {
		out.MostTransferred = append(out.MostTransferred, SpeciesCount{Species: s, Count: n})
	}
	slices.SortFunc(out.MostTransferred, func(a, b SpeciesCount) int {
		return cmp.Or(cmp.Compare(b.Count, a.Count), cmp.Compare(a.Species, b.Species))
	})
	out.MostTransferred = out.MostTransferred[:min(len(out.MostTransferred), topSpecies)]
	return out
}

// weekStart is midnight on the Monday starting at's week, in at's zone.
func weekStart(at time.Time) time.Time {
	day := time.Date(at.Year(), at.Month(), at.Day(), 0, 0, 0, 0, at.Location())
	return day.AddDate(0, 0, -((int(day.Weekday()) + 6) % 7))
}
