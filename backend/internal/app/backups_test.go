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
	backups := app.NewBackups(store, &apptest.BackupFolder{}, "v1.0.0", apptest.NewFixedClock(time.Date(2026, 11, 30, 9, 0, 0, 0, time.UTC)))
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

func TestBackups_DailyKeepsOnePerDayForTwoWeeks(t *testing.T) {
	folder := &apptest.BackupFolder{}
	clock := apptest.NewFixedClock(time.Date(2026, 11, 1, 9, 0, 0, 0, time.UTC))
	backups := app.NewBackups(&apptest.Backups{}, folder, "v1.0.0", clock)

	for day := range 20 {
		for range 2 {
			if _, err := backups.Daily(t.Context()); err != nil {
				t.Fatal(err)
			}
		}
		if day < 19 {
			clock.Advance(24 * time.Hour)
		}
	}

	names, _ := folder.List()
	if len(names) != 14 || names[0] != "catchkeep-daily-2026-11-07.catchkeep" || names[13] != "catchkeep-daily-2026-11-20.catchkeep" {
		t.Fatalf("folder = %v, want the last 14 days, one each", names)
	}
	if saved, _ := backups.Daily(t.Context()); saved {
		t.Fatal("saved a second backup on the same day")
	}
}

func TestBackups_RestoreSavesEveryProfileFirst(t *testing.T) {
	folder := &apptest.BackupFolder{}
	store := &apptest.Backups{}
	backups := app.NewBackups(store, folder, "v1.0.0", apptest.NewFixedClock(time.Date(2026, 11, 30, 9, 0, 0, 0, time.UTC)))

	if _, err := backups.Restore(t.Context(), []byte("junk")); err == nil {
		t.Fatal("restored junk")
	}
	if names, _ := folder.List(); len(names) != 0 || store.Restored != 0 {
		t.Fatalf("a refused restore saved %v", names)
	}
	if _, err := backups.Restore(t.Context(), []byte("backup of v0.9")); err != nil {
		t.Fatal(err)
	}

	names, _ := folder.List()
	if len(names) != 1 || names[0] != "catchkeep-before-restore-2026-11-30T090000.catchkeep" || store.Only[0] != "" || store.Restored != 1 {
		t.Fatalf("folder = %v, asked for %v; every profile is saved before restoring", names, store.Only)
	}
}
