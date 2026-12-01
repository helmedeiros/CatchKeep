package app_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/helmedeiros/catchkeep/backend/internal/app"
	"github.com/helmedeiros/catchkeep/backend/internal/app/apptest"
	"github.com/helmedeiros/catchkeep/backend/internal/domain"
)

func TestTimeline_PagesThroughTheHistory(t *testing.T) {
	f := newImportsFixture()
	preview, _ := f.imports.Stage(t.Context(), ash, strings.NewReader("Pidgey,1,2,3,100\n"))
	if _, err := f.imports.Commit(t.Context(), ash, preview.ID); err != nil {
		t.Fatal(err)
	}
	list, _ := f.collection.List(t.Context(), ash)
	for i := range 60 {
		f.clock.Advance(1)
		if err := f.collection.Protect(t.Context(), ash, list[0].ID, i%2 == 0); err != nil {
			t.Fatal(err)
		}
	}
	history := app.NewHistory(f.store, newKeep(apptest.NewSetups(), f.store, apptest.SpeciesCategories{}, apptest.NewTeams(f.store)), f.clock)

	page, next, err := history.Timeline(t.Context(), ash, "")
	if err != nil || len(page) != 50 || next != page[49].ID || page[0].Kind != string(domain.ChangeProtection) {
		t.Fatalf("first page: %d entries, next %q, %v", len(page), next, err)
	}
	rest, end, err := history.Timeline(t.Context(), ash, next)
	if err != nil || len(rest) != 11 || end != "" || rest[10].Kind != "import" {
		t.Fatalf("second page: %d entries, next %q, %v; want the last 10 changes and the import", len(rest), end, err)
	}
	if theirs, _, _ := history.Timeline(t.Context(), "misty", ""); len(theirs) != 0 {
		t.Fatalf("Misty sees %s", fmt.Sprint(theirs))
	}
}

func TestInsights_UseTheHistoryAndTheStorageNow(t *testing.T) {
	f := newImportsFixture()
	for _, csv := range []string{"Pidgey,1,2,3,100\n", "Rattata,1,2,3,100\nZubat,1,2,3,90\n"} {
		preview, _ := f.imports.Stage(t.Context(), ash, strings.NewReader(csv))
		if _, err := f.imports.Commit(t.Context(), ash, preview.ID); err != nil {
			t.Fatal(err)
		}
	}
	setups := apptest.NewSetups()
	keep := newKeep(setups, f.store, apptest.SpeciesCategories{}, apptest.NewTeams(f.store))
	history := app.NewHistory(f.store, keep, f.clock)

	before, err := history.Insights(t.Context(), ash)
	if err != nil || before.Filling {
		t.Fatalf("without a setup = %+v, %v", before, err)
	}
	if err := keep.SaveSetup(t.Context(), ash, domain.Setup{Capacity: 4, Goals: []domain.Goal{domain.GoalCollecting}}); err != nil {
		t.Fatal(err)
	}
	got, err := history.Insights(t.Context(), ash)
	if err != nil {
		t.Fatal(err)
	}

	if this := got.Weeks[len(got.Weeks)-1]; this.In != 2 {
		t.Fatalf("this week = %+v, want the second import's 2; the first is where CatchKeep started", this)
	}
	if !got.Filling || got.WeeksToLimit != 0 {
		t.Fatalf("insights = %+v; 3 of 4 slots is over the 80%% limit", got)
	}
}
