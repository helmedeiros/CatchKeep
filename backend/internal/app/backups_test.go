package app_test

import (
	"bytes"
	"testing"
	"time"

	"github.com/helmedeiros/catchkeep/backend/internal/app"
	"github.com/helmedeiros/catchkeep/backend/internal/app/apptest"
)

func TestBackups_ExportNamesTheFileAndStampsTheBuild(t *testing.T) {
	store := &apptest.Backups{}
	backups := app.NewBackups(store, "v1.0.0", apptest.NewFixedClock(time.Date(2026, 11, 30, 9, 0, 0, 0, time.UTC)))
	var out bytes.Buffer

	mine, m, err := backups.Export(t.Context(), &out, ash)
	if err != nil {
		t.Fatal(err)
	}
	all, _, _ := backups.Export(t.Context(), &out, "")

	if mine != "catchkeep-mine-2026-11-30.catchkeep" || all != "catchkeep-all-2026-11-30.catchkeep" {
		t.Fatalf("names = %q, %q", mine, all)
	}
	if m.AppVersion != "v1.0.0" || m.CreatedAt.IsZero() || store.Only[0] != ash || store.Only[1] != "" {
		t.Fatalf("manifest = %+v, asked for %v", m, store.Only)
	}
}
