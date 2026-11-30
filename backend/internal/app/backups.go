package app

import (
	"context"
	"fmt"
	"io"

	"github.com/helmedeiros/catchkeep/backend/internal/domain"
	"github.com/helmedeiros/catchkeep/backend/internal/ports"
)

// Backups makes .catchkeep backups (spec §13).
type Backups struct {
	backups ports.Backups
	version string
	clock   ports.Clock
}

// NewBackups wires the backup use cases for the given build version.
func NewBackups(backups ports.Backups, version string, clock ports.Clock) *Backups {
	return &Backups{backups: backups, version: version, clock: clock}
}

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
