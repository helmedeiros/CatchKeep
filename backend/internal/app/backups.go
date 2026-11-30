package app

import (
	"context"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/helmedeiros/catchkeep/backend/internal/domain"
	"github.com/helmedeiros/catchkeep/backend/internal/ports"
)

// Backups makes .catchkeep backups (spec §13).
type Backups struct {
	backups ports.Backups
	folder  ports.BackupFolder
	version string
	clock   ports.Clock
}

// NewBackups wires the backup use cases for the given build version,
// keeping automatic backups in folder.
func NewBackups(backups ports.Backups, folder ports.BackupFolder, version string, clock ports.Clock) *Backups {
	return &Backups{backups: backups, folder: folder, version: version, clock: clock}
}

// How many automatic backups of each kind are kept, newest first.
const (
	dailyKept         = 14
	beforeRestoreKept = 5
)

// Export writes a backup of the trainer's own data to w, or of every
// profile when trainer is "", which only the host admin may ask for. It
// returns the backup's name and manifest.
func (b *Backups) Export(ctx context.Context, w io.Writer, trainer domain.TrainerID) (string, domain.BackupManifest, error) {
	now := b.clock.Now()
	m, err := b.backups.Export(ctx, w, trainer, domain.BackupManifest{AppVersion: b.version, CreatedAt: now})
	if err != nil {
		return "", m, fmt.Errorf("export backup: %w", err)
	}
	scope := "all"
	if trainer != "" {
		scope = "mine"
	}
	return fmt.Sprintf("catchkeep-%s-%s.catchkeep", scope, now.Format("2006-01-02")), m, nil
}

// Preview checks a backup and says what restoring it would do.
func (b *Backups) Preview(ctx context.Context, backup []byte) (domain.RestorePreview, error) {
	return b.backups.Preview(ctx, backup)
}

// Restore replaces the profiles in the backup with their backed-up data,
// after saving every profile as it is now in the backup folder. Only the
// host admin may call it.
func (b *Backups) Restore(ctx context.Context, backup []byte) (domain.RestorePreview, error) {
	if _, err := b.backups.Preview(ctx, backup); err != nil {
		return domain.RestorePreview{}, err
	}
	name := "catchkeep-before-restore-" + b.clock.Now().Format("2006-01-02T150405") + ".catchkeep"
	if err := b.save(ctx, name, "catchkeep-before-restore-", beforeRestoreKept); err != nil {
		return domain.RestorePreview{}, fmt.Errorf("back up before restoring: %w", err)
	}
	return b.backups.Restore(ctx, backup)
}

// Daily saves a backup of every profile once a day, keeping the last 14,
// and reports whether it saved one.
func (b *Backups) Daily(ctx context.Context) (bool, error) {
	name := "catchkeep-daily-" + b.clock.Now().Format("2006-01-02") + ".catchkeep"
	names, err := b.folder.List()
	if err != nil {
		return false, err
	}
	if slices.Contains(names, name) {
		return false, nil
	}
	if err := b.save(ctx, name, "catchkeep-daily-", dailyKept); err != nil {
		return false, err
	}
	return true, nil
}

// save writes a backup of every profile under name, then deletes the
// oldest backups starting with prefix beyond keep.
func (b *Backups) save(ctx context.Context, name, prefix string, keep int) error {
	err := b.folder.Save(name, func(w io.Writer) error {
		_, err := b.backups.Export(ctx, w, "", domain.BackupManifest{AppVersion: b.version, CreatedAt: b.clock.Now()})
		return err
	})
	if err != nil {
		return err
	}
	names, err := b.folder.List()
	if err != nil {
		return err
	}
	var kind []string
	for _, n := range names {
		if strings.HasPrefix(n, prefix) {
			kind = append(kind, n)
		}
	}
	for _, old := range kind[:max(len(kind)-keep, 0)] {
		if err := b.folder.Delete(old); err != nil {
			return err
		}
	}
	return nil
}
