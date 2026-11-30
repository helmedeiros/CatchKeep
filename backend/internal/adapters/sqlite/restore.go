package sqlite

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/helmedeiros/catchkeep/backend/internal/domain"
)

// maxRestoredBytes bounds the database a backup unpacks to.
const maxRestoredBytes = 1 << 30

// restoreTables are the tables a restore copies, parents first; each is a
// profile's own. leftOutTables are never in a backup or kept as they are.
var (
	restoreTables = []string{
		"import_batches", "pokemon", "observations", "trainer_setups",
		"teams", "team_members", "column_mappings", "history_events",
	}
	leftOutTables = []string{"goose_db_version", "sqlite_sequence", "host_meta", "trainers", "sessions", "sign_in_log"}
)

// ownedBy deletes what the trainers being restored have now; observations
// and team members go with their Pokémon and teams.
var ownedBy = []string{"history_events", "teams", "trainer_setups", "column_mappings", "pokemon", "import_batches", "sessions"}

// Preview implements ports.Backups.
func (b *Backups) Preview(ctx context.Context, backup []byte) (domain.RestorePreview, error) {
	_, preview, cleanup, err := b.open(ctx, backup)
	if err != nil {
		return domain.RestorePreview{}, err
	}
	cleanup()
	return preview, nil
}

// Restore implements ports.Backups. Each restored profile's revision moves
// past both its current and its backed-up one, so older plans go stale.
func (b *Backups) Restore(ctx context.Context, backup []byte) (_ domain.RestorePreview, err error) {
	path, preview, cleanup, err := b.open(ctx, backup)
	if err != nil {
		return domain.RestorePreview{}, err
	}
	defer cleanup()
	conn, err := b.store.db.Conn(ctx)
	if err != nil {
		return domain.RestorePreview{}, fmt.Errorf("restore: %w", err)
	}
	defer func() { _ = conn.Close() }()
	if _, err := conn.ExecContext(ctx, `ATTACH DATABASE ? AS backup`, "file:"+path+"?mode=ro"); err != nil {
		return domain.RestorePreview{}, fmt.Errorf("open backup: %w", err)
	}
	defer func() { _, _ = conn.ExecContext(context.WithoutCancel(ctx), `DETACH DATABASE backup`) }()
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return domain.RestorePreview{}, fmt.Errorf("begin: %w", err)
	}
	defer func() {
		if err != nil {
			_ = tx.Rollback()
		}
	}()
	if err = replace(ctx, tx); err != nil {
		return domain.RestorePreview{}, err
	}
	if err = tx.Commit(); err != nil {
		return domain.RestorePreview{}, fmt.Errorf("commit: %w", err)
	}
	return preview, nil
}

// replace swaps the restored profiles' data for the attached backup's.
func replace(ctx context.Context, tx *sql.Tx) error {
	const restored = `trainer_id IN (SELECT id FROM backup.trainers)`
	for _, table := range ownedBy {
		if _, err := tx.ExecContext(ctx, `DELETE FROM main.`+table+` WHERE `+restored); err != nil { //nolint:gosec // table from the fixed list above
			return fmt.Errorf("clear %s: %w", table, err)
		}
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO main.trainers (id, display_name, pin_hash, created_at, revision)
		SELECT id, display_name, pin_hash, created_at, revision + 1 FROM backup.trainers WHERE true
		ON CONFLICT (id) DO UPDATE SET display_name = excluded.display_name, pin_hash = excluded.pin_hash,
			created_at = excluded.created_at, revision = max(trainers.revision + 1, excluded.revision)`); err != nil {
		return fmt.Errorf("restore profiles: %w", err)
	}
	for _, table := range restoreTables {
		cols, err := columns(ctx, tx, table)
		if err != nil {
			return err
		}
		list := strings.Join(cols, ", ")
		//nolint:gosec // table from the fixed list above, columns from its schema
		if _, err := tx.ExecContext(ctx, `INSERT INTO main.`+table+` (`+list+`) SELECT `+list+` FROM backup.`+table+` ORDER BY rowid`); err != nil {
			return fmt.Errorf("restore %s: %w", table, err)
		}
	}
	return nil
}

// columns lists a table's columns, leaving out a numbered id the database
// gives each row, so restored rows get new ones.
func columns(ctx context.Context, tx *sql.Tx, table string) ([]string, error) {
	rows, err := tx.QueryContext(ctx, `SELECT name, pk, type FROM pragma_table_info(?, 'main')`, table)
	if err != nil {
		return nil, fmt.Errorf("columns of %s: %w", table, err)
	}
	defer func() { _ = rows.Close() }()
	var cols []string
	for rows.Next() {
		var (
			name, kind string
			pk         int
		)
		if err := rows.Scan(&name, &pk, &kind); err != nil {
			return nil, fmt.Errorf("columns of %s: %w", table, err)
		}
		if pk == 1 && strings.EqualFold(kind, "INTEGER") {
			continue
		}
		cols = append(cols, name)
	}
	return cols, rows.Err()
}

// open checks a backup, unpacks its database into a private folder,
// migrates it to this build's schema and previews it. cleanup removes the
// folder.
func (b *Backups) open(ctx context.Context, backup []byte) (path string, preview domain.RestorePreview, cleanup func(), err error) {
	files, err := unpack(backup)
	if err != nil {
		return "", preview, nil, err
	}
	var m manifest
	if err := json.Unmarshal(files[manifestFile], &m); err != nil || m.Format < 1 || m.SchemaVersion < 1 {
		return "", preview, nil, domain.ErrBackupInvalid
	}
	if m.Format > domain.BackupFormat || m.SchemaVersion > LatestSchemaVersion() {
		return "", preview, nil, domain.ErrBackupTooNew
	}
	db, ok := files[databaseFile]
	sum := sha256.Sum256(db)
	if !ok || m.Files[databaseFile] != hex.EncodeToString(sum[:]) {
		return "", preview, nil, domain.ErrBackupInvalid
	}
	dir, err := os.MkdirTemp("", "catchkeep-restore-")
	if err != nil {
		return "", preview, nil, fmt.Errorf("restore folder: %w", err)
	}
	remove := func() { _ = os.RemoveAll(dir) }
	defer func() {
		if err != nil {
			remove()
		}
	}()
	path = filepath.Join(dir, databaseFile)
	if err := os.WriteFile(path, db, 0o600); err != nil {
		return "", preview, nil, fmt.Errorf("unpack backup: %w", err)
	}
	copied, err := Open(ctx, path)
	if err != nil {
		return "", preview, nil, errors.Join(domain.ErrBackupInvalid, err)
	}
	defer func() { _ = copied.Close() }()
	if err := copied.Ping(ctx); err != nil {
		return "", preview, nil, errors.Join(domain.ErrBackupInvalid, err)
	}
	preview.Manifest = domain.BackupManifest{
		Format: m.Format, SchemaVersion: m.SchemaVersion, AppVersion: m.AppVersion, CreatedAt: m.CreatedAt, Files: m.Files,
	}
	if preview.Profiles, err = b.compare(ctx, copied); err != nil {
		return "", preview, nil, err
	}
	for _, p := range preview.Profiles {
		preview.Manifest.Profiles = append(preview.Manifest.Profiles, p.BackupProfile)
	}
	return path, preview, remove, nil
}

// unpack reads a backup's files, refusing anything that is not one.
func unpack(backup []byte) (map[string][]byte, error) {
	zr, err := zip.NewReader(bytes.NewReader(backup), int64(len(backup)))
	if err != nil {
		return nil, domain.ErrBackupInvalid
	}
	files := map[string][]byte{}
	for _, f := range zr.File {
		if f.Name != manifestFile && f.Name != databaseFile {
			continue
		}
		r, err := f.Open()
		if err != nil {
			return nil, domain.ErrBackupInvalid
		}
		data, err := io.ReadAll(io.LimitReader(r, maxRestoredBytes+1))
		_ = r.Close()
		if err != nil || len(data) > maxRestoredBytes {
			return nil, domain.ErrBackupInvalid
		}
		files[f.Name] = data
	}
	return files, nil
}

// compare lists the backup's profiles against this database's, refusing a
// name another profile here uses.
func (b *Backups) compare(ctx context.Context, backup *Store) ([]domain.RestoreProfile, error) {
	rows, err := backup.db.QueryContext(ctx, `
		SELECT t.id, t.display_name, (SELECT count(*) FROM pokemon p WHERE p.trainer_id = t.id AND p.status = 'active')
		FROM trainers t ORDER BY t.display_name COLLATE NOCASE`)
	if err != nil {
		return nil, fmt.Errorf("read backup: %w", err)
	}
	var out []domain.RestoreProfile
	for rows.Next() {
		var p domain.RestoreProfile
		var id string
		if err := rows.Scan(&id, &p.DisplayName, &p.Pokemon); err != nil {
			_ = rows.Close()
			return nil, fmt.Errorf("read backup: %w", err)
		}
		p.ID = domain.TrainerID(id)
		out = append(out, p)
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	for i := range out {
		p := &out[i]
		var other string
		err := b.store.db.QueryRowContext(ctx, `SELECT id FROM trainers WHERE display_name = ? AND id <> ?`, p.DisplayName, string(p.ID)).Scan(&other)
		if err == nil {
			return nil, &domain.ProfileNameTakenError{DisplayName: p.DisplayName}
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return nil, fmt.Errorf("compare profiles: %w", err)
		}
		err = b.store.db.QueryRowContext(ctx, `
			SELECT (SELECT count(*) FROM pokemon WHERE trainer_id = t.id AND status = 'active') FROM trainers t WHERE t.id = ?`, string(p.ID)).Scan(&p.CurrentPokemon)
		switch {
		case err == nil:
			p.Replaces = true
		case !errors.Is(err, sql.ErrNoRows):
			return nil, fmt.Errorf("compare profiles: %w", err)
		}
	}
	return out, nil
}
