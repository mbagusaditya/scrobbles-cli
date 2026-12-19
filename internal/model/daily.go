package model

import "time"

// DailyDiscovery represents a track or artist first played on the target MM-DD in a prior year.
type DailyDiscovery struct {
	Name       string
	Detail     string // Artist name for tracks; empty for artists
	FirstPlay  time.Time
	YearsAgo   int
	TotalPlays int
}

// DailyYearSnapshot summarizes playback activity on the target MM-DD for a single prior year.
type DailyYearSnapshot struct {
	Year      int
	Plays     int
	TopTrack  string
	TopArtist string
	TopCount  int
}

// DailyResult holds both Discovery Birthday and On This Day sections for a target MM-DD.
type DailyResult struct {
	Month             time.Month
	Day               int
	RefYear           int
	TrackDiscoveries  []DailyDiscovery
	ArtistDiscoveries []DailyDiscovery
	Snapshots         []DailyYearSnapshot
}
