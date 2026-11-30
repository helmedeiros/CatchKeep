// Package backupdir keeps .catchkeep files in a folder only the owner of
// the computer running CatchKeep can read.
package backupdir

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/helmedeiros/catchkeep/backend/internal/ports"
)

// Folder is the ports.BackupFolder on disk.
type Folder struct {
	dir string
}

var _ ports.BackupFolder = (*Folder)(nil)

// New keeps backups in dir, creating it when first needed.
func New(dir string) *Folder {
	return &Folder{dir: dir}
}

// Save implements ports.BackupFolder. The file appears under its name only
// once it is complete.
func (f *Folder) Save(name string, write func(io.Writer) error) (err error) {
	if err := os.MkdirAll(f.dir, 0o700); err != nil {
		return fmt.Errorf("create backup folder: %w", err)
	}
	if err := os.Chmod(f.dir, 0o700); err != nil { //nolint:gosec // a folder needs x to be opened; still owner-only
		return fmt.Errorf("make backup folder private: %w", err)
	}
	tmp, err := os.CreateTemp(f.dir, ".partial-*")
	if err != nil {
		return fmt.Errorf("create backup: %w", err)
	}
	defer func() {
		if err != nil {
			_ = tmp.Close()
			_ = os.Remove(tmp.Name())
		}
	}()
	if err = write(tmp); err != nil {
		return err
	}
	if err = tmp.Sync(); err != nil {
		return fmt.Errorf("save backup: %w", err)
	}
	if err = tmp.Close(); err != nil {
		return fmt.Errorf("save backup: %w", err)
	}
	if err = os.Rename(tmp.Name(), filepath.Join(f.dir, filepath.Base(name))); err != nil {
		return fmt.Errorf("save backup: %w", err)
	}
	return nil
}

// List implements ports.BackupFolder.
func (f *Folder) List() ([]string, error) {
	entries, err := os.ReadDir(f.dir)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("list backups: %w", err)
	}
	var names []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".catchkeep") {
			names = append(names, e.Name())
		}
	}
	slices.Sort(names)
	return names, nil
}

// Delete implements ports.BackupFolder.
func (f *Folder) Delete(name string) error {
	if err := os.Remove(filepath.Join(f.dir, filepath.Base(name))); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("delete backup: %w", err)
	}
	return nil
}
