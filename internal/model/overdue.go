package model

import "time"

// OverdueTarget defines whether overdue analyzes tracks or artists.
type OverdueTarget string

const (
	OverdueTargetTrack  OverdueTarget = "track"
	OverdueTargetArtist OverdueTarget = "artist"
)

// OverdueFilter configures cooldown window, minimum plays, and result limit.
type OverdueFilter struct {
	Target   OverdueTarget
	MinDays  int
	MinPlays int
	Limit    int
	Now      time.Time
}

// OverdueItem represents a forgotten favorite ranked by total_plays * days_since_last_play.
type OverdueItem struct {
	Name       string
	Detail     string // Artist name for tracks; empty for artists
	TotalPlays int
	LastPlayed time.Time
	DaysAgo    int
	Score      int64
}
