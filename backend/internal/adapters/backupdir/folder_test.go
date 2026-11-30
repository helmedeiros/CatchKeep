package backupdir_test

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/helmedeiros/catchkeep/backend/internal/adapters/backupdir"
)

func TestFolder_SavesPrivateFilesListsAndDeletesThem(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "backups")
	folder := backupdir.New(dir)

	for _, name := range []string{"catchkeep-daily-2026-11-30.catchkeep", "catchkeep-daily-2026-11-29.catchkeep"} {
		if err := folder.Save(name, func(w io.Writer) error { _, err := io.WriteString(w, name); return err }); err != nil {
			t.Fatal(err)
		}
	}
	if err := folder.Save("broken.catchkeep", func(io.Writer) error { return errors.New("disk full") }); err == nil {
		t.Fatal("a failed write was saved")
	}

	names, err := folder.List()
	if err != nil || !slices.Equal(names, []string{"catchkeep-daily-2026-11-29.catchkeep", "catchkeep-daily-2026-11-30.catchkeep"}) {
		t.Fatalf("List = %v, %v; want both, oldest first, and nothing half-written", names, err)
	}
	for _, path := range []string{dir, filepath.Join(dir, names[0])} {
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		if perm := info.Mode().Perm(); perm&0o077 != 0 {
			t.Errorf("%s is %v; only the owner may read it", path, perm)
		}
	}
	if err := folder.Delete(names[0]); err != nil {
		t.Fatal(err)
	}
	if names, _ := folder.List(); len(names) != 1 {
		t.Fatalf("after delete: %v", names)
	}
	if names, err := backupdir.New(filepath.Join(t.TempDir(), "none")).List(); err != nil || len(names) != 0 {
		t.Fatalf("a missing folder: %v, %v", names, err)
	}
}
