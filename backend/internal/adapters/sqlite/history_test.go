package sqlite_test

import (
	"slices"
	"testing"
	"time"

	"github.com/helmedeiros/catchkeep/backend/internal/adapters/sqlite"
	"github.com/helmedeiros/catchkeep/backend/internal/domain"
)

func TestHistory_ListsEveryKindNewestFirstAPageAtATime(t *testing.T) {
	store, _ := openTemp(t)
	withTrainers(t, store, "ash", "misty")
	withPokemon(t, store, "ash", "P1", "P2")
	withPokemon(t, store, "misty", "M1")
	ctx := t.Context()
	transfers, coll := sqlite.NewTransfers(store), sqlite.NewCollection(store)
	later := func(minutes int) time.Time { return at.Add(time.Duration(minutes) * time.Minute) }
	change := func(kind domain.ChangeKind, minutes int) domain.Change {
		c := setupChange("ash")
		c.Kind, c.At = kind, later(minutes)
		return c
	}
	if err := coll.SetProtected(ctx, "ash", "P1", true, change(domain.ChangeProtection, 1)); err != nil {
		t.Fatal(err)
	}
	if err := sqlite.NewTeams(store).SaveTeam(ctx, "ash", domain.Team{ID: "T1", Name: "Raid", Members: []domain.PokemonID{"P1"}}, change(domain.ChangeTeam, 2)); err != nil {
		t.Fatal(err)
	}
	if err := sqlite.NewSetups(store).SaveSetup(ctx, "ash", domain.Setup{Capacity: 400, Goals: []domain.Goal{domain.GoalCollecting}, InGameCount: 380}, change(domain.ChangeSetup, 3)); err != nil {
		t.Fatal(err)
	}
	e := event("E1", "r1", "P2")
	e.At = later(4)
	if _, err := transfers.Record(ctx, e, -1); err != nil {
		t.Fatal(err)
	}
	if err := transfers.AttachStorage(ctx, "ash", "E1", domain.StorageSnapshot{HasSetup: true, Capacity: 400, Active: 1}); err != nil {
		t.Fatal(err)
	}
	if _, err := transfers.Undo(ctx, "ash", "E1", domain.TransferEvent{ID: "U1", TrainerID: "ash", Kind: domain.TransferUndo, At: later(5)}); err != nil {
		t.Fatal(err)
	}

	first, err := transfers.ListHistory(ctx, "ash", "", 3)
	if err != nil {
		t.Fatal(err)
	}
	rest, err := transfers.ListHistory(ctx, "ash", first[len(first)-1].ID, 10)
	if err != nil {
		t.Fatal(err)
	}

	var kinds []string
	for _, e := range append(first, rest...) {
		kinds = append(kinds, e.Kind)
	}
	if want := []string{"undo", "bulk", "setup", "team", "protection", "import"}; !slices.Equal(kinds, want) {
		t.Fatalf("kinds = %v, want %v", kinds, want)
	}
	undo, transfer, setup, team, protection, imp := first[0], first[1], first[2], rest[0], rest[1], rest[2]
	if undo.Undoes != "E1" || transfer.UndoneBy != "U1" || len(transfer.Pokemon) != 1 || transfer.Storage == nil || transfer.Storage.Capacity != 400 {
		t.Errorf("transfer = %+v, undo = %+v", transfer, undo)
	}
	if setup.Setup == nil || setup.Setup.InGameCount != 380 || team.TeamName != "Raid" || !protection.Protected {
		t.Errorf("setup = %+v, team = %+v, protection = %+v", setup.Setup, team, protection)
	}
	if imp.ID != "I-B-ash" || len(imp.Pokemon) != 0 || imp.Storage != nil {
		t.Errorf("import = %+v", imp)
	}
	if none, _ := transfers.ListHistory(ctx, "misty", "U1", 10); len(none) != 0 {
		t.Errorf("Misty paging from Ash's entry got %+v", none)
	}
	if hers, _ := transfers.ListHistory(ctx, "misty", "", 10); len(hers) != 1 || hers[0].Kind != "import" {
		t.Errorf("Misty's history = %+v", hers)
	}
}
