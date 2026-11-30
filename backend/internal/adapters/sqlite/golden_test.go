package sqlite_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/helmedeiros/catchkeep/backend/internal/adapters/sqlite"
)

// Each release adds the backup it made from the demo sample to
// testdata/golden; every later release must still restore all of them
// (spec §13, §15.10).
func TestRestore_EveryReleasesGoldenBackup(t *testing.T) {
	paths, err := filepath.Glob(filepath.Join("testdata", "golden", "*.catchkeep"))
	if err != nil || len(paths) == 0 {
		t.Fatalf("golden backups = %v, %v", paths, err)
	}
	for _, path := range paths {
		t.Run(filepath.Base(path), func(t *testing.T) {
			backup, err := os.ReadFile(path) //nolint:gosec // a committed test fixture
			if err != nil {
				t.Fatal(err)
			}
			fresh, _ := openTemp(t)

			preview, err := sqlite.NewBackups(fresh).Restore(t.Context(), backup)
			if err != nil {
				t.Fatal(err)
			}

			if len(preview.Profiles) != 1 || preview.Profiles[0].DisplayName != "Ash" || preview.Profiles[0].Pokemon != 40 {
				t.Fatalf("profiles = %+v, want Ash with 40 active Pokémon", preview.Profiles)
			}
			if n := count(t, fresh.DB(), `SELECT count(DISTINCT kind) FROM history_events`); n < 6 {
				t.Fatalf("history kinds = %d, want import, transfer, protection, team, rules and setup", n)
			}
			if err := fresh.Ping(t.Context()); err != nil {
				t.Fatal(err)
			}
		})
	}
}
