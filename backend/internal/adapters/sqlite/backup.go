package sqlite

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/helmedeiros/catchkeep/backend/internal/domain"
	"github.com/helmedeiros/catchkeep/backend/internal/ports"
)

// The files in a .catchkeep backup.
const (
	manifestFile = "manifest.json"
	databaseFile = "catchkeep.db"
)

// Backups is the SQLite ports.Backups. A .catchkeep file is a zip of
// manifest.json and catchkeep.db, a copy of the database, so restoring
// runs the same migrations as opening it.
type Backups struct {
	store *Store
}

var _ ports.Backups = (*Backups)(nil)

// NewBackups returns a backup writer for store.
func NewBackups(store *Store) *Backups {
	return &Backups{store: store}
}

// manifest is the stored form of a domain.BackupManifest.
type manifest struct {
	Format        int               `json:"format"`
	SchemaVersion int64             `json:"schemaVersion"`
	AppVersion    string            `json:"appVersion"`
	CreatedAt     time.Time         `json:"createdAt"`
	Profiles      []backupProfile   `json:"profiles"`
	Files         map[string]string `json:"files"`
}

type backupProfile struct {
	ID          string `json:"id"`
	DisplayName string `json:"displayName"`
}

// Export implements ports.Backups. The copy is made in a folder only the
// owner can read and removed afterwards.
func (b *Backups) Export(ctx context.Context, w io.Writer, only domain.TrainerID, m domain.BackupManifest) (domain.BackupManifest, error) {
	dir, err := os.MkdirTemp("", "catchkeep-backup-")
	if err != nil {
		return m, fmt.Errorf("backup folder: %w", err)
	}
	defer func() { _ = os.RemoveAll(dir) }()
	path := filepath.Join(dir, databaseFile)
	if _, err := b.store.db.ExecContext(ctx, `VACUUM INTO ?`, path); err != nil {
		return m, fmt.Errorf("copy database: %w", err)
	}
	if m.Profiles, err = trim(ctx, path, only); err != nil {
		return m, err
	}
	if m.SchemaVersion, err = b.store.SchemaVersion(ctx); err != nil {
		return m, err
	}
	db, err := os.ReadFile(path) //nolint:gosec // our own temporary copy
	if err != nil {
		return m, fmt.Errorf("read copy: %w", err)
	}
	sum := sha256.Sum256(db)
	m.Format, m.Files = domain.BackupFormat, map[string]string{databaseFile: hex.EncodeToString(sum[:])}
	return m, writeArchive(w, m, db)
}

// trim removes from the copy at path what a backup leaves out, and every
// profile but only when it is set, then rewrites the file so nothing
// removed stays in it. It returns the profiles left.
func trim(ctx context.Context, path string, only domain.TrainerID) (_ []domain.BackupProfile, err error) {
	db, err := sql.Open("sqlite", "file:"+path+"?_pragma=foreign_keys(1)")
	if err != nil {
		return nil, fmt.Errorf("open copy: %w", err)
	}
	defer func() {
		if cerr := db.Close(); err == nil && cerr != nil {
			err = fmt.Errorf("close copy: %w", cerr)
		}
	}()
	for _, q := range []string{`DELETE FROM sessions`, `DELETE FROM sign_in_log`, `DELETE FROM import_batches WHERE status = 'staged'`} {
		if _, err := db.ExecContext(ctx, q); err != nil {
			return nil, fmt.Errorf("trim copy: %w", err)
		}
	}
	if only != "" {
		if _, err := db.ExecContext(ctx, `DELETE FROM trainers WHERE id <> ?`, string(only)); err != nil {
			return nil, fmt.Errorf("trim copy: %w", err)
		}
	}
	if _, err := db.ExecContext(ctx, `VACUUM`); err != nil {
		return nil, fmt.Errorf("compact copy: %w", err)
	}
	rows, err := db.QueryContext(ctx, `SELECT id, display_name FROM trainers ORDER BY display_name COLLATE NOCASE`)
	if err != nil {
		return nil, fmt.Errorf("list profiles: %w", err)
	}
	defer func() { _ = rows.Close() }()
	profiles := []domain.BackupProfile{}
	for rows.Next() {
		var id, name string
		if err := rows.Scan(&id, &name); err != nil {
			return nil, fmt.Errorf("scan profile: %w", err)
		}
		profiles = append(profiles, domain.BackupProfile{ID: domain.TrainerID(id), DisplayName: name})
	}
	return profiles, rows.Err()
}

func writeArchive(w io.Writer, m domain.BackupManifest, db []byte) error {
	stored := manifest{Format: m.Format, SchemaVersion: m.SchemaVersion, AppVersion: m.AppVersion, CreatedAt: m.CreatedAt.UTC(), Files: m.Files}
	for _, p := range m.Profiles {
		stored.Profiles = append(stored.Profiles, backupProfile{ID: string(p.ID), DisplayName: p.DisplayName})
	}
	head, err := json.MarshalIndent(stored, "", "  ")
	if err != nil {
		return fmt.Errorf("encode manifest: %w", err)
	}
	zw := zip.NewWriter(w)
	for _, f := range []struct {
		name string
		data []byte
	}{{manifestFile, head}, {databaseFile, db}} {
		fw, err := zw.CreateHeader(&zip.FileHeader{Name: f.name, Method: zip.Deflate, Modified: m.CreatedAt})
		if err != nil {
			return fmt.Errorf("write %s: %w", f.name, err)
		}
		if _, err := fw.Write(f.data); err != nil {
			return fmt.Errorf("write %s: %w", f.name, err)
		}
	}
	if err := zw.Close(); err != nil {
		return fmt.Errorf("finish backup: %w", err)
	}
	return nil
}
