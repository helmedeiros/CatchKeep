package app

import (
	"context"

	"github.com/helmedeiros/catchkeep/backend/internal/domain"
	"github.com/helmedeiros/catchkeep/backend/internal/ports"
)

// timelinePage is how many history entries the timeline shows at a time.
const timelinePage = 50

// insightEntries bounds the history insights read.
const insightEntries = 100_000

// History shows a trainer what came in, went out and changed (spec §13).
type History struct {
	history ports.History
	keep    *Keep
	clock   ports.Clock
}

// NewHistory wires the history use cases.
func NewHistory(history ports.History, keep *Keep, clock ports.Clock) *History {
	return &History{history: history, keep: keep, clock: clock}
}

// Insights sums up the trainer's history and how fast storage fills.
func (h *History) Insights(ctx context.Context, trainer domain.TrainerID) (domain.Insights, error) {
	entries, err := h.history.ListHistory(ctx, trainer, "", insightEntries)
	if err != nil {
		return domain.Insights{}, err
	}
	snapshot, err := h.keep.Storage(ctx, trainer)
	if err != nil {
		return domain.Insights{}, err
	}
	var use *domain.Use
	if snapshot.HasSetup {
		u := domain.StorageUse(domain.Setup{Capacity: snapshot.Capacity, InGameCount: snapshot.InGameCount, Limit: snapshot.Limit}, snapshot.Active)
		use = &u
	}
	return domain.SummarizeHistory(entries, use, h.clock.Now()), nil
}

// Timeline returns a page of the trainer's history, newest first, starting
// after the entry before ("" for the newest), and the entry to start the
// next page after, or "" at the end.
func (h *History) Timeline(ctx context.Context, trainer domain.TrainerID, before string) ([]domain.HistoryEntry, string, error) {
	entries, err := h.history.ListHistory(ctx, trainer, before, timelinePage+1)
	if err != nil || len(entries) <= timelinePage {
		return entries, "", err
	}
	entries = entries[:timelinePage]
	return entries, entries[timelinePage-1].ID, nil
}
