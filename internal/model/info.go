package model

import "time"

// EntityInfoResult holds combined local master metadata and personal listening statistics.
type EntityInfoResult struct {
	// Entity Identity
	Type   string // "Artist", "Album", or "Track"
	Name   string
	Artist string // Populated for Album and Track
	Album  string // Populated for Track when available

	// Local Master Metadata (from artists / tracks tables)
	MBID        string
	ImageURL    string
	CoverURL    string
	DurationSec int // Track duration in seconds

	// Personal Statistics (from scrobble_logs)
	PeriodLabel     string
	UserPlaycount   int
	TotalLibrary    int     // Total scrobbles in the database within the selected period
	ShareRatio      float64 // Percentage of total library scrobbles
	ActiveDays      int     // Distinct local calendar days played
	ResolvedCount   int     // Matched rows linked to tracks (track_id IS NOT NULL)
	UnresolvedCount int     // Matched rows without a track link (track_id IS NULL)
	FirstHeard      time.Time
	LastHeard       time.Time
	AliasVariants   []string // Raw alias variants merged into this entity
}

// InfoFilter holds query and date range parameters for local entity inspection.
type InfoFilter struct {
	Query  string
	Artist string // Optional disambiguation for track/album
	From   time.Time
	To     time.Time
}
