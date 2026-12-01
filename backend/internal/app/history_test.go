package app_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/helmedeiros/catchkeep/backend/internal/app"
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
	history := app.NewHistory(f.store)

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
