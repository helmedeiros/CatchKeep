package domain

import (
	"errors"
	"time"
)

// BackupFormat is the version of the .catchkeep layout this build writes.
const BackupFormat = 1

// BackupManifest describes a backup (spec §13): which layout and schema it
// uses, the build and time that made it, whose data it holds and a sha256
// for each file in it.
type BackupManifest struct {
	Format        int
	SchemaVersion int64
	AppVersion    string
	CreatedAt     time.Time
	Profiles      []BackupProfile
	Files         map[string]string
}

// BackupProfile is a profile a backup holds.
type BackupProfile struct {
	ID          TrainerID
	DisplayName string
}

// Reasons a backup cannot be restored; nothing changes.
var (
	// ErrBackupInvalid is a file that is not a .catchkeep backup, is
	// damaged, or was changed after it was made.
	ErrBackupInvalid = errors.New("not a CatchKeep backup, or a damaged one")
	// ErrBackupTooNew is a backup from a newer CatchKeep.
	ErrBackupTooNew = errors.New("backup made by a newer CatchKeep")
)

// ProfileNameTakenError is a profile in the backup whose name another
// profile here already uses.
type ProfileNameTakenError struct {
	DisplayName string
}

func (e *ProfileNameTakenError) Error() string {
	return "another profile is already called " + e.DisplayName
}

// RestorePreview is what restoring a backup would do, or did: its manifest
// and, for each profile in it, how many Pokémon it brings and whether it
// replaces a profile here.
type RestorePreview struct {
	Manifest BackupManifest
	Profiles []RestoreProfile
}

// RestoreProfile is one profile a restore brings in.
type RestoreProfile struct {
	BackupProfile
	Pokemon int
	// Replaces is set when the profile is here now, with CurrentPokemon.
	Replaces       bool
	CurrentPokemon int
}
