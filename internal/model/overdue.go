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

// OverdueItem represents a forgotten favorite ranked by normalized overdue score.
type OverdueItem struct {
	Name            string
	Detail          string // Artist name for tracks; empty for artists
	TotalPlays      int
	FirstPlayed     time.Time
	LastPlayed      time.Time
	DaysAgo         int
	AvgIntervalDays float64
	OverdueRatio    float64
	NormalizedScore float64 // 0.00 - 1.00 (1 - 1/ratio when ratio > 1.0)
	Score           int64   // Legacy decay score (total_plays * days_ago)
}
