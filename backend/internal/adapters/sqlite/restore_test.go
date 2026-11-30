package sqlite_test

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/helmedeiros/catchkeep/backend/internal/adapters/sqlite"
	"github.com/helmedeiros/catchkeep/backend/internal/domain"
)

func exported(t *testing.T, store *sqlite.Store, only domain.TrainerID) []byte {
	t.Helper()
	var out bytes.Buffer
	if _, err := sqlite.NewBackups(store).Export(t.Context(), &out, only, domain.BackupManifest{AppVersion: "v1.0.0", CreatedAt: at}); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

// archive packs db into a backup with the given manifest fields and the
// database's real checksum.
func archive(t *testing.T, fields map[string]any, db []byte) []byte {
	t.Helper()
	sum := sha256.Sum256(db)
	m := map[string]any{"format": 1, "appVersion": "old", "createdAt": at, "profiles": []any{}, "files": map[string]string{"catchkeep.db": hex.EncodeToString(sum[:])}}
	for k, v := range fields {
		m[k] = v
	}
	head, _ := json.Marshal(m)
	var out bytes.Buffer
	zw := zip.NewWriter(&out)
	for name, data := range map[string][]byte{"manifest.json": head, "catchkeep.db": db} {
		w, _ := zw.Create(name)
		_, _ = w.Write(data)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

// addPokemon commits one more import for trainer, adding id.
func addPokemon(t *testing.T, store *sqlite.Store, trainer domain.TrainerID, id domain.PokemonID) {
	t.Helper()
	coll := sqlite.NewCollection(store)
	b := stagedBatch()
	b.ID, b.TrainerID = "B-"+string(id), trainer
	if err := coll.Save(t.Context(), b); err != nil {
		t.Fatal(err)
	}
	b.Status = domain.ImportCommitted
	if err := coll.Commit(t.Context(), b, []domain.Pokemon{{ID: id, TrainerID: trainer, Observations: b.Parsed.Rows[0].Observations}}, nil, imported(b)); err != nil {
		t.Fatal(err)
	}
}

func activeIDs(t *testing.T, store *sqlite.Store, trainer domain.TrainerID) []domain.PokemonID {
	t.Helper()
	list, err := sqlite.NewCollection(store).ListPokemon(t.Context(), trainer)
	if err != nil {
		t.Fatal(err)
	}
	var ids []domain.PokemonID
	for _, p := range list {
		ids = append(ids, p.ID)
	}
	return ids
}

func TestRestore_PutsAProfileBackAsItWasAndLeavesOthersAlone(t *testing.T) {
	store := backupFixture(t)
	backup := exported(t, store, "ash")
	addPokemon(t, store, "ash", "P2")
	addPokemon(t, store, "misty", "M2")
	ctx := t.Context()
	revision, _ := sqlite.NewCollection(store).Revision(ctx, "ash")
	backups := sqlite.NewBackups(store)

	preview, err := backups.Preview(ctx, backup)
	if err != nil {
		t.Fatal(err)
	}
	if len(preview.Profiles) != 1 || preview.Profiles[0].ID != "ash" || !preview.Profiles[0].Replaces || preview.Profiles[0].Pokemon != 1 || preview.Profiles[0].CurrentPokemon != 2 {
		t.Fatalf("preview = %+v; Ash goes from 2 Pokémon back to 1", preview.Profiles)
	}
	if ids := activeIDs(t, store, "ash"); len(ids) != 2 {
		t.Fatalf("previewing changed Ash: %v", ids)
	}

	if _, err := backups.Restore(ctx, backup); err != nil {
		t.Fatal(err)
	}

	if ids := activeIDs(t, store, "ash"); !slices.Equal(ids, []domain.PokemonID{"P1"}) {
		t.Fatalf("Ash after restore = %v, want P1 only", ids)
	}
	if ids := activeIDs(t, store, "misty"); len(ids) != 2 {
		t.Fatalf("Misty after restore = %v, want both of hers", ids)
	}
	if now, _ := sqlite.NewCollection(store).Revision(ctx, "ash"); now <= revision {
		t.Fatalf("revision %d → %d; plans made before the restore must go stale", revision, now)
	}
	if _, err := sqlite.NewSessions(store).Get(ctx, "token-ash"); !errors.Is(err, domain.ErrNoSession) {
		t.Fatalf("Ash's session: err = %v, want signed out", err)
	}
	if _, err := sqlite.NewSessions(store).Get(ctx, "token-misty"); err != nil {
		t.Fatalf("Misty's session: %v", err)
	}
	if log, _ := sqlite.NewSignInLog(store).List(ctx, 10); len(log) != 2 {
		t.Fatalf("sign-in log = %+v, want it kept", log)
	}
	if n := count(t, store.DB(), `SELECT count(*) FROM history_events WHERE trainer_id = 'ash'`); n != 1 {
		t.Fatalf("Ash's history = %d entries, want the one backed up", n)
	}
}

func TestRestore_BringsEveryProfileIntoAnEmptyCatchKeep(t *testing.T) {
	backup := exported(t, backupFixture(t), "")
	fresh, _ := openTemp(t)

	preview, err := sqlite.NewBackups(fresh).Restore(t.Context(), backup)
	if err != nil {
		t.Fatal(err)
	}

	if len(preview.Profiles) != 2 || preview.Profiles[0].Replaces {
		t.Fatalf("preview = %+v", preview.Profiles)
	}
	if ids := activeIDs(t, fresh, "misty"); !slices.Equal(ids, []domain.PokemonID{"M1"}) {
		t.Fatalf("Misty = %v", ids)
	}
	if n := count(t, fresh.DB(), `SELECT count(*) FROM observations`); n != 2 {
		t.Fatalf("observations = %d, want both Pokémon's", n)
	}
}

func TestRestore_UpgradesABackupFromAnOlderVersion(t *testing.T) {
	path := filepath.Join(t.TempDir(), "old.db")
	db, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatal(err)
	}
	if err := sqlite.MigrateTo(t.Context(), db, 14); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`INSERT INTO trainers (id, display_name, pin_hash, created_at) VALUES ('ash', 'Ash', 'h', '2026-11-01T10:00:00Z')`,
		`INSERT INTO transfer_events (id, trainer_id, kind, pokemon, created_at)
			VALUES ('E1', 'ash', 'single', '[{"id":"P1","species":"Pidgey"}]', '2026-11-01T10:00:00Z')`,
	} {
		if _, err := db.ExecContext(t.Context(), q); err != nil {
			t.Fatal(err)
		}
	}
	_ = db.Close()
	old, _ := os.ReadFile(path) //nolint:gosec // the test's own temporary file
	fresh, _ := openTemp(t)

	if _, err := sqlite.NewBackups(fresh).Restore(t.Context(), archive(t, map[string]any{"schemaVersion": 14}, old)); err != nil {
		t.Fatal(err)
	}

	if history, _ := sqlite.NewTransfers(fresh).ListTransfers(t.Context(), "ash", 10); len(history) != 1 || history[0].ID != "E1" {
		t.Fatalf("transfers after the upgrade = %+v", history)
	}
}

func TestRestore_RefusesBackupsItCannotTrustAndChangesNothing(t *testing.T) {
	store := backupFixture(t)
	good := exported(t, store, "")
	other, _ := openTemp(t)
	withTrainers(t, other, "someone")
	if _, err := other.DB().ExecContext(t.Context(), `UPDATE trainers SET display_name = 'ash'`); err != nil {
		t.Fatal(err)
	}
	db := []byte("SQLite format 3\x00 but not really")

	for name, c := range map[string]struct {
		store  *sqlite.Store
		backup []byte
		want   error
	}{
		"not a zip":        {store, []byte("hello"), domain.ErrBackupInvalid},
		"changed database": {store, archive(t, map[string]any{"schemaVersion": 17, "files": map[string]string{"catchkeep.db": "00"}}, db), domain.ErrBackupInvalid},
		"damaged database": {store, archive(t, map[string]any{"schemaVersion": 17}, db), domain.ErrBackupInvalid},
		"newer schema":     {store, archive(t, map[string]any{"schemaVersion": sqlite.LatestSchemaVersion() + 1}, db), domain.ErrBackupTooNew},
		"newer format":     {store, archive(t, map[string]any{"format": 2, "schemaVersion": 17}, db), domain.ErrBackupTooNew},
	} {
		if _, err := sqlite.NewBackups(c.store).Restore(t.Context(), c.backup); !errors.Is(err, c.want) {
			t.Errorf("%s: err = %v, want %v", name, err, c.want)
		}
	}
	var taken *domain.ProfileNameTakenError
	if _, err := sqlite.NewBackups(other).Restore(t.Context(), good); !errors.As(err, &taken) || taken.DisplayName != "ash" {
		t.Errorf("a name in use: err = %v", err)
	}
	if n := count(t, other.DB(), `SELECT count(*) FROM trainers`); n != 1 {
		t.Errorf("a refused restore left %d profiles", n)
	}
	if ids := activeIDs(t, store, "ash"); len(ids) != 1 {
		t.Errorf("a refused restore changed Ash: %v", ids)
	}
}

func TestRestore_KnowsWhatToDoWithEveryTable(t *testing.T) {
	store, _ := openTemp(t)
	rows, err := store.DB().QueryContext(t.Context(), `SELECT name FROM sqlite_master WHERE type = 'table'`)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			t.Fatal(err)
		}
		if !slices.Contains(sqlite.RestoreTables, name) && !slices.Contains(sqlite.LeftOutTables, name) {
			t.Errorf("table %s is neither restored nor left out; add it to restoreTables or leftOutTables", name)
		}
	}
}
