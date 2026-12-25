package model

import "time"

// ReplicaDirection defines the data transfer direction between local SQLite and Turso Cloud.
type ReplicaDirection string

const (
	DirectionPush ReplicaDirection = "push" // Local SQLite -> Turso Cloud
	DirectionPull ReplicaDirection = "pull" // Turso Cloud -> Local SQLite
)

// ReplicaOptions configures database synchronization behavior.
type ReplicaOptions struct {
	Full             bool // Transfer all rows without watermark truncation
	Backfill         bool // Diff fingerprints and transfer only missing records across any time range
	AliasesOnly      bool // Sync only artist_aliases and track_aliases without touching scrobble_logs
	BatchSize        int  // Transaction batch size per stage (default 500)
	WithoutDurations bool // Push: skip overwriting duration_ms on Turso Cloud
	WithDurations    bool // Pull: overwrite local duration_ms from Turso Cloud
}

// ReplicaProgress reports stage/batch progress to the CLI layer.
type ReplicaProgress struct {
	Stage     string // "fingerprints", "artists", "tracks", "scrobble_logs", "artist_aliases", or "track_aliases"
	Processed int
	Total     int
}

// ReplicaResult summarizes the outcome of a push or pull execution.
type ReplicaResult struct {
	Direction              ReplicaDirection
	MissingDetected        int
	ArtistsProcessed       int
	ArtistsInserted        int
	TracksProcessed        int
	TracksInserted         int
	LogsProcessed          int
	LogsInserted           int
	ArtistAliasesProcessed int
	ArtistAliasesSynced    int
	TrackAliasesProcessed  int
	TrackAliasesSynced     int
	Duration               time.Duration
	DurationsSkipped       int // Pull default: count of tracks with remote duration not applied locally
}

// ScrobbleFingerprint uniquely identifies a scrobble event across databases
// without relying on local UUID primary keys.
type ScrobbleFingerprint struct {
	PlayedAt  int64
	RawArtist string
	RawTitle  string
}

// DBStatsSummary holds row counts and the latest timestamp for a database instance.
type DBStatsSummary struct {
	ArtistsCount       int
	TracksCount        int
	LogsCount          int
	ArtistAliasesCount int
	TrackAliasesCount  int
	LatestPlayed       time.Time
}

// ReplicaArtist represents a master artists row for replication.
type ReplicaArtist struct {
	ID        string
	Name      string
	MBID      string
	ImageURL  string
	CreatedAt int64
}

// ReplicaTrack represents a master tracks row for replication.
type ReplicaTrack struct {
	ID         string
	ArtistID   string
	Title      string
	AlbumName  string
	DurationMs int64
	HasDur     bool
	CreatedAt  int64
	CoverURL   string
}

// ReplicaScrobbleLog represents a scrobble_logs row for replication.
type ReplicaScrobbleLog struct {
	ID        string
	TrackID   string
	RawTitle  string
	RawArtist string
	RawAlbum  string
	PlayedAt  int64
	CreatedAt int64
}

// TrackNaturalKey matches tracks uniquely across databases even when UUID primary keys differ.
type TrackNaturalKey struct {
	ArtistID string
	Title    string
	Album    string
}

// ArtistAliasNaturalKey matches artist_aliases uniquely across databases (lowercased, trimmed).
type ArtistAliasNaturalKey struct {
	Alias string
}

// TrackAliasNaturalKey matches track_aliases uniquely across databases (lowercased, trimmed).
type TrackAliasNaturalKey struct {
	Artist string
	Alias  string
}
