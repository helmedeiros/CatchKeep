package sqlite_test

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/helmedeiros/catchkeep/backend/internal/adapters/sqlite"
	"github.com/helmedeiros/catchkeep/backend/internal/domain"
)

// backupFixture has Ash and Misty, each with a Pokémon, a session and a
// sign-in, and an import Ash has not finished.
func backupFixture(t *testing.T) *sqlite.Store {
	t.Helper()
	store, _ := openTemp(t)
	withTrainers(t, store, "ash", "misty")
	withPokemon(t, store, "ash", "P1")
	withPokemon(t, store, "misty", "M1")
	ctx := t.Context()
	log, sessions := sqlite.NewSignInLog(store), sqlite.NewSessions(store)
	for _, trainer := range []domain.TrainerID{"ash", "misty"} {
		if err := sessions.Create(ctx, domain.Session{TokenHash: "token-" + string(trainer), TrainerID: trainer, CreatedAt: at, LastSeenAt: at}); err != nil {
			t.Fatal(err)
		}
		if err := log.Record(ctx, domain.SignInEntry{Kind: domain.SignedIn, TrainerID: trainer, Device: "192.168.1.20", At: at}); err != nil {
			t.Fatal(err)
		}
	}
	staged := stagedBatch()
	staged.ID = "unfinished"
	if err := sqlite.NewCollection(store).Save(ctx, staged); err != nil {
		t.Fatal(err)
	}
	return store
}

// opened reads a backup: its manifest, its raw database and the database
// opened.
func opened(t *testing.T, backup []byte) (map[string]any, []byte, *sql.DB) {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(backup), int64(len(backup)))
	if err != nil {
		t.Fatal(err)
	}
	files := map[string][]byte{}
	for _, f := range zr.File {
		r, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		files[f.Name], _ = io.ReadAll(r)
		_ = r.Close()
	}
	var m map[string]any
	if err := json.Unmarshal(files["manifest.json"], &m); err != nil {
		t.Fatalf("manifest: %v", err)
	}
	path := filepath.Join(t.TempDir(), "restored.db")
	if err := os.WriteFile(path, files["catchkeep.db"], 0o600); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return m, files["catchkeep.db"], db
}

func count(t *testing.T, db *sql.DB, query string) int {
	t.Helper()
	var n int
	if err := db.QueryRowContext(t.Context(), query).Scan(&n); err != nil {
		t.Fatalf("%s: %v", query, err)
	}
	return n
}

func TestBackups_ExportEveryProfileWithoutSessionsOrTheSignInLog(t *testing.T) {
	store := backupFixture(t)
	var out bytes.Buffer

	m, err := sqlite.NewBackups(store).Export(t.Context(), &out, "", domain.BackupManifest{AppVersion: "v1.0.0", CreatedAt: at})
	if err != nil {
		t.Fatal(err)
	}

	if m.Format != domain.BackupFormat || m.SchemaVersion != sqlite.LatestSchemaVersion() || len(m.Profiles) != 2 || m.Profiles[0].DisplayName != "ash" {
		t.Fatalf("manifest = %+v", m)
	}
	stored, raw, db := opened(t, out.Bytes())
	sum := sha256.Sum256(raw)
	files, _ := stored["files"].(map[string]any)
	if files["catchkeep.db"] != hex.EncodeToString(sum[:]) || stored["appVersion"] != "v1.0.0" || stored["schemaVersion"] != float64(m.SchemaVersion) {
		t.Fatalf("stored manifest = %v", stored)
	}
	for query, want := range map[string]int{
		`SELECT count(*) FROM trainers`:                               2,
		`SELECT count(*) FROM pokemon`:                                2,
		`SELECT count(*) FROM sessions`:                               0,
		`SELECT count(*) FROM sign_in_log`:                            0,
		`SELECT count(*) FROM import_batches WHERE status = 'staged'`: 0,
		`SELECT count(*) FROM history_events WHERE kind = 'import'`:   2,
	} {
		if got := count(t, db, query); got != want {
			t.Errorf("%s = %d, want %d", query, got, want)
		}
	}
	if bytes.Contains(raw, []byte("token-ash")) || bytes.Contains(raw, []byte("192.168.1.20")) {
		t.Error("the backup file still holds a removed session or sign-in")
	}
}

func TestBackups_ExportOneProfileLeavesTheOthersOut(t *testing.T) {
	store := backupFixture(t)
	var out bytes.Buffer

	m, err := sqlite.NewBackups(store).Export(t.Context(), &out, "ash", domain.BackupManifest{AppVersion: "v1.0.0", CreatedAt: at})
	if err != nil {
		t.Fatal(err)
	}

	if len(m.Profiles) != 1 || m.Profiles[0].ID != "ash" {
		t.Fatalf("profiles = %+v", m.Profiles)
	}
	_, raw, db := opened(t, out.Bytes())
	if n := count(t, db, `SELECT count(*) FROM pokemon WHERE trainer_id <> 'ash'`) + count(t, db, `SELECT count(*) FROM history_events WHERE trainer_id <> 'ash'`); n != 0 {
		t.Fatalf("%d rows of Misty's are in Ash's backup", n)
	}
	if bytes.Contains(raw, []byte("misty")) {
		t.Error("the backup file still holds Misty's data")
	}
	if live := count(t, store.DB(), `SELECT count(*) FROM sessions`); live != 2 {
		t.Fatalf("exporting changed the live database: %d sessions", live)
	}
}
