package app

import (
	"context"

	"github.com/helmedeiros/catchkeep/backend/internal/domain"
	"github.com/helmedeiros/catchkeep/backend/internal/ports"
)

// timelinePage is how many history entries the timeline shows at a time.
const timelinePage = 50

// History shows a trainer what came in, went out and changed (spec §13).
type History struct {
	history ports.History
}

// NewHistory wires the history use cases.
func NewHistory(history ports.History) *History {
	return &History{history: history}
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
