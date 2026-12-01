package httpapi

import (
	"context"
	"errors"

	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/helmedeiros/catchkeep/backend/internal/app"
	"github.com/helmedeiros/catchkeep/backend/internal/domain"
)

func (s *server) ConfirmTransfers(ctx context.Context, req ConfirmTransfersRequestObject) (ConfirmTransfersResponseObject, error) {
	trainer, err := s.trainer(ctx)
	if errors.Is(err, errNotSignedIn) {
		return ConfirmTransfers401JSONResponse{unauthenticated()}, nil
	}
	if err != nil {
		return nil, err
	}
	pokemon := make([]domain.PokemonID, len(req.Body.PokemonIds))
	for i, id := range req.Body.PokemonIds {
		pokemon[i] = domain.PokemonID(id)
	}
	revision := int64(app.AnyRevision)
	if req.Body.PlanRevision != nil {
		revision = *req.Body.PlanRevision
	}
	e, err := s.services.Transfers.Confirm(ctx, trainer, pokemon, req.Body.RequestId, revision)
	var gone *domain.NotActiveError
	switch {
	case errors.As(err, &gone):
		body := errorBody(codeAlreadyTransferred, "Some of these are no longer in your collection; nothing was marked.")
		body.Error.Details = &map[string]any{"pokemonIds": ids(gone.IDs)}
		return ConfirmTransfers409JSONResponse(body), nil
	case errors.Is(err, domain.ErrStaleRevision):
		return ConfirmTransfers409JSONResponse(errorBody(codeStaleRevision, "Your collection changed since this plan was made; look at the new plan first.")), nil
	case errors.Is(err, domain.ErrInvalidTransfer):
		return ConfirmTransfers422JSONResponse(errorBody(codeValidationFailed, err.Error())), nil
	case err != nil:
		return nil, err
	}
	return ConfirmTransfers201JSONResponse(toTransferEvent(e)), nil
}

func (s *server) UndoTransfer(ctx context.Context, req UndoTransferRequestObject) (UndoTransferResponseObject, error) {
	trainer, err := s.trainer(ctx)
	if errors.Is(err, errNotSignedIn) {
		return UndoTransfer401JSONResponse{unauthenticated()}, nil
	}
	if err != nil {
		return nil, err
	}
	e, err := s.services.Transfers.Undo(ctx, trainer, req.EventId)
	switch {
	case errors.Is(err, domain.ErrTransferNotFound):
		return UndoTransfer404JSONResponse(errorBody(codeNotFound, "No such transfer.")), nil
	case errors.Is(err, domain.ErrAlreadyUndone):
		return UndoTransfer409JSONResponse(errorBody(codeAlreadyUndone, err.Error())), nil
	case errors.Is(err, domain.ErrInvalidTransfer):
		return UndoTransfer422JSONResponse(errorBody(codeValidationFailed, err.Error())), nil
	case err != nil:
		return nil, err
	}
	return UndoTransfer201JSONResponse(toTransferEvent(e)), nil
}

func (s *server) GetHistory(ctx context.Context, _ GetHistoryRequestObject) (GetHistoryResponseObject, error) {
	trainer, err := s.trainer(ctx)
	if errors.Is(err, errNotSignedIn) {
		return GetHistory401JSONResponse{unauthenticated()}, nil
	}
	if err != nil {
		return nil, err
	}
	events, err := s.services.Transfers.History(ctx, trainer)
	if err != nil {
		return nil, err
	}
	out := History{Events: make([]TransferEvent, 0, len(events))}
	for _, e := range events {
		out.Events = append(out.Events, toTransferEvent(e))
	}
	return GetHistory200JSONResponse(out), nil
}

func toTransferEvent(e domain.TransferEvent) TransferEvent {
	out := TransferEvent{Id: e.ID, Kind: TransferEventKind(e.Kind), At: e.At, Pokemon: make([]TransferredPokemon, 0, len(e.Pokemon))}
	for _, p := range e.Pokemon {
		tp := TransferredPokemon{Id: string(p.ID), Species: p.Species}
		if p.HasCP {
			cp := p.CP
			tp.Cp = &cp
		}
		out.Pokemon = append(out.Pokemon, tp)
	}
	if e.Undoes != "" {
		out.Undoes = &e.Undoes
	}
	if e.UndoneBy != "" {
		out.UndoneBy = &e.UndoneBy
	}
	return out
}

// timelinePokemon is how many of an entry's Pokémon the timeline lists.
const timelinePokemon = 10

func (s *server) GetTimeline(ctx context.Context, req GetTimelineRequestObject) (GetTimelineResponseObject, error) {
	trainer, err := s.trainer(ctx)
	if errors.Is(err, errNotSignedIn) {
		return GetTimeline401JSONResponse{unauthenticated()}, nil
	}
	if err != nil {
		return nil, err
	}
	before := ""
	if req.Params.Before != nil {
		before = *req.Params.Before
	}
	entries, next, err := s.services.History.Timeline(ctx, trainer, before)
	if err != nil {
		return nil, err
	}
	out := Timeline{Entries: make([]HistoryEntry, 0, len(entries))}
	if next != "" {
		out.Next = &next
	}
	for _, e := range entries {
		out.Entries = append(out.Entries, toHistoryEntry(e))
	}
	return GetTimeline200JSONResponse(out), nil
}

func toHistoryEntry(e domain.HistoryEntry) HistoryEntry {
	shown := e.Pokemon[:min(len(e.Pokemon), timelinePokemon)]
	listed := toTransferEvent(domain.TransferEvent{Pokemon: shown}).Pokemon
	out := HistoryEntry{Id: e.ID, Kind: HistoryEntryKind(e.Kind), At: e.At, PokemonCount: len(e.Pokemon), Pokemon: listed}
	if e.Kind == "import" {
		out.ChangedCount, out.Backfilled = &e.Changed, &e.Backfilled
	}
	if e.Undoes != "" {
		out.Undoes = &e.Undoes
	}
	if e.UndoneBy != "" {
		out.UndoneBy = &e.UndoneBy
	}
	switch domain.ChangeKind(e.Kind) {
	case domain.ChangeProtection:
		out.Protected = &e.Protected
	case domain.ChangeTeam:
		out.TeamName, out.TeamDeleted = &e.TeamName, &e.TeamDeleted
	case domain.ChangeSetup:
		if e.Setup != nil {
			setup := toSetup(*e.Setup)
			out.Setup = &setup
		}
	}
	if s := e.Storage; s != nil {
		snapshot := StorageSnapshot{HasSetup: s.HasSetup, Active: s.Active}
		if s.HasSetup {
			snapshot.Capacity, snapshot.InGameCount, snapshot.Limit = &s.Capacity, &s.InGameCount, &s.Limit
			snapshot.Kept, snapshot.PossibleTransfers, snapshot.NeedsConfirmation = &s.Kept, &s.PossibleTransfers, &s.NeedsConfirmation
		}
		out.Storage = &snapshot
	}
	return out
}

func (s *server) GetInsights(ctx context.Context, _ GetInsightsRequestObject) (GetInsightsResponseObject, error) {
	trainer, err := s.trainer(ctx)
	if errors.Is(err, errNotSignedIn) {
		return GetInsights401JSONResponse{unauthenticated()}, nil
	}
	if err != nil {
		return nil, err
	}
	in, err := s.services.History.Insights(ctx, trainer)
	if err != nil {
		return nil, err
	}
	out := GetInsights200JSONResponse{
		NetPerWeek: float32(in.NetPerWeek), Filling: in.Filling,
		Weeks:  make([]WeekFlow, 0, len(in.Weeks)),
		Spikes: make([]Spike, 0, len(in.Spikes)), MostTransferred: make([]SpeciesCount, 0, len(in.MostTransferred)),
	}
	if in.Filling {
		out.WeeksToLimit = &in.WeeksToLimit
	}
	for _, w := range in.Weeks {
		out.Weeks = append(out.Weeks, WeekFlow{Start: openapi_types.Date{Time: w.Start}, In: w.In, Out: w.Out})
	}
	for _, sp := range in.Spikes {
		out.Spikes = append(out.Spikes, Spike{At: sp.At, Added: sp.Added})
	}
	for _, c := range in.MostTransferred {
		out.MostTransferred = append(out.MostTransferred, SpeciesCount{Species: c.Species, Count: c.Count})
	}
	return out, nil
}
