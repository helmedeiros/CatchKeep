package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"

	"github.com/helmedeiros/catchkeep/backend/internal/domain"
)

// entryDetail reads the detail of any kind of entry; each kind sets only
// its own fields.
type entryDetail struct {
	importDetail
	protectionDetail
	TeamName string `json:"name"`
	Deleted  bool   `json:"deleted"`
	setupDetail
	Storage *storageDetail `json:"storage"`
}

// ListHistory implements ports.History.
func (r *Transfers) ListHistory(ctx context.Context, trainer domain.TrainerID, before string, limit int) ([]domain.HistoryEntry, error) {
	query := `
		SELECT h.id, h.kind, h.pokemon, COALESCE(h.detail, '{}'), COALESCE(h.undoes, ''), COALESCE(h.undone_by, ''), h.created_at
		FROM history_events h WHERE h.trainer_id = ?`
	args := []any{string(trainer)}
	if before != "" {
		query += ` AND (julianday(h.created_at), h.rowid) < (SELECT julianday(created_at), rowid FROM history_events WHERE id = ? AND trainer_id = ?)`
		args = append(args, before, string(trainer))
	}
	rows, err := r.db.QueryContext(ctx, query+` ORDER BY julianday(h.created_at) DESC, h.rowid DESC LIMIT ?`, append(args, limit)...)
	if err != nil {
		return nil, fmt.Errorf("list history: %w", err)
	}
	defer func() { _ = rows.Close() }()
	out := []domain.HistoryEntry{}
	for rows.Next() {
		e, err := scanEntry(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

func scanEntry(rows *sql.Rows) (domain.HistoryEntry, error) {
	var (
		e                        domain.HistoryEntry
		pokemon, detail, created string
	)
	if err := rows.Scan(&e.ID, &e.Kind, &pokemon, &detail, &e.Undoes, &e.UndoneBy, &created); err != nil {
		return e, fmt.Errorf("scan history: %w", err)
	}
	var list []transferred
	if err := json.Unmarshal([]byte(pokemon), &list); err != nil {
		return e, fmt.Errorf("decode history %s: %w", e.ID, err)
	}
	for _, p := range list {
		e.Pokemon = append(e.Pokemon, domain.Transferred{ID: domain.PokemonID(p.ID), Species: p.Species, CP: p.CP, HasCP: p.HasCP})
	}
	var d entryDetail
	if err := json.Unmarshal([]byte(detail), &d); err != nil {
		return e, fmt.Errorf("decode history %s: %w", e.ID, err)
	}
	e.Changed, e.Backfilled, e.Protected = len(d.Changed), d.Backfilled, d.Protected
	e.TeamName, e.TeamDeleted = d.TeamName, d.Deleted
	if e.Kind == string(domain.ChangeSetup) {
		e.Setup = &domain.Setup{Capacity: d.Capacity, Goals: d.Goals, InGameCount: d.InGameCount, Limit: d.Limit}
	}
	if d.Storage != nil {
		s := domain.StorageSnapshot(*d.Storage)
		e.Storage = &s
	}
	var err error
	e.At, err = parseTime(created)
	return e, err
}
