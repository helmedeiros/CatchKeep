package ports

import (
	"context"
	"io"
	"time"

	"github.com/helmedeiros/catchkeep/backend/internal/domain"
)

// Trainers persists trainer profiles.
type Trainers interface {
	// Create stores a new trainer. It returns domain.ErrDisplayNameTaken if
	// another trainer has the same display name, ignoring case.
	Create(ctx context.Context, t domain.Trainer) error
	// Get returns domain.ErrTrainerNotFound if no trainer has the id.
	Get(ctx context.Context, id domain.TrainerID) (domain.Trainer, error)
	// List returns every trainer.
	List(ctx context.Context) ([]domain.Trainer, error)
	// SetPINHash replaces a trainer's PIN hash, or returns
	// domain.ErrTrainerNotFound.
	SetPINHash(ctx context.Context, id domain.TrainerID, hash string) error
}

// PINHasher hashes and verifies PINs.
type PINHasher interface {
	Hash(pin string) (string, error)
	Verify(hash, pin string) (bool, error)
}

// IDs generates new unique identifiers.
type IDs interface {
	NewID() string
}

// Clock tells the current time.
type Clock interface {
	Now() time.Time
}

// Sessions persists sign-in sessions keyed by the hash of their token.
type Sessions interface {
	Create(ctx context.Context, s domain.Session) error
	// Get returns domain.ErrNoSession if no session has the token hash.
	Get(ctx context.Context, tokenHash string) (domain.Session, error)
	Touch(ctx context.Context, tokenHash string, at time.Time) error
	Delete(ctx context.Context, tokenHash string) error
	// DeleteForTrainer ends every session of the trainer.
	DeleteForTrainer(ctx context.Context, trainer domain.TrainerID) error
	// DeleteIdleSince removes sessions last used before cutoff, and returns
	// how many.
	DeleteIdleSince(ctx context.Context, cutoff time.Time) (int, error)
}

// SignInLog keeps the sign-in log, apart from the history so backups
// leave it out.
type SignInLog interface {
	Record(ctx context.Context, e domain.SignInEntry) error
	// List returns up to limit entries, newest first.
	List(ctx context.Context, limit int) ([]domain.SignInEntry, error)
	// DeleteBefore removes entries older than cutoff and returns how many.
	DeleteBefore(ctx context.Context, cutoff time.Time) (int, error)
}

// Backups writes .catchkeep backups.
type Backups interface {
	// Export writes a backup of every profile, or of only one when only is
	// set, to w. It leaves out sessions, the sign-in log and unfinished
	// imports.
	Export(ctx context.Context, w io.Writer, only domain.TrainerID, m domain.BackupManifest) (domain.BackupManifest, error)
	// Preview checks a backup and says what restoring it would do. It
	// returns domain.ErrBackupInvalid, domain.ErrBackupTooNew or
	// *domain.ProfileNameTakenError for a backup that cannot be restored.
	Preview(ctx context.Context, backup []byte) (domain.RestorePreview, error)
	// Restore replaces the profiles in the backup with their backed-up
	// data in one transaction, signing them out; other profiles stay. It
	// fails as Preview does, changing nothing.
	Restore(ctx context.Context, backup []byte) (domain.RestorePreview, error)
}

// BackupFolder keeps backup files on the computer running CatchKeep.
type BackupFolder interface {
	// Save stores what write writes under name, only once it is complete.
	Save(name string, write func(io.Writer) error) error
	// List returns the backup names, oldest first.
	List() ([]string, error)
	Delete(name string) error
}

// Tokens generates unguessable session tokens.
type Tokens interface {
	NewToken() string
}

// Autostart starts CatchKeep when the user logs in to this computer.
type Autostart interface {
	Enabled() (bool, error)
	Enable() error
	Disable() error
}
