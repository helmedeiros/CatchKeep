package domain

import "time"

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
