package model

import "time"

// DedupeRecord represents a single scrobble_logs row inspected during deduplication.
type DedupeRecord struct {
	ID        string
	TrackID   string
	RawArtist string
	RawTitle  string
	RawAlbum  string
	PlayedAt  int64
	CreatedAt int64
}

// DedupeCluster groups a retained primary scrobble with one or more duplicate records.
type DedupeCluster struct {
	Artist          string
	CanonicalTitle  string
	Kept            DedupeRecord
	Duplicates      []DedupeRecord
	MaxDriftSeconds int64
}

// DedupeOptions configures duplicate detection and cleanup behavior.
type DedupeOptions struct {
	Window time.Duration
	Apply  bool
	Artist string
	Title  string
	From   *time.Time
	To     *time.Time
	IDs    []string // Direct target mode: match/delete any row by ID prefix regardless of KEEP/REMOVE
}

// DedupeResult summarizes scanned rows, matched duplicate clusters, and deleted records.
type DedupeResult struct {
	TotalScanned   int
	DuplicateCount int
	DeletedCount   int
	Applied        bool
	Window         time.Duration
	Clusters       []DedupeCluster
	MatchedRecords []DedupeRecord // Populated when DedupeOptions.IDs is used
}
