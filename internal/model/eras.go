package model

import "time"

// EraGranularity controls how listening history is bucketed before era merging.
type EraGranularity string

const (
	EraByMonth EraGranularity = "month"
	EraByWeek  EraGranularity = "week"
)

// EraFilter configures era detection and output sizing.
type EraFilter struct {
	From        time.Time
	To          time.Time
	Granularity EraGranularity
	MinPlays    int
	Top         int
}

// EraTrackStat represents a track's play stats within a single era.
type EraTrackStat struct {
	Title       string
	Artist      string
	Plays       int
	SharePct    float64
	AllTimeLift float64 // Ratio of era share to all-time share (>1.0 means over-indexed in this era)
}

// Era represents a contiguous listening phase with similar dominant tracks.
type Era struct {
	Index           int
	StartLabel      string
	EndLabel        string
	StartDate       time.Time
	EndDate         time.Time
	PeriodCount     int
	TotalPlays      int
	TopArtist       string
	TopArtistPlays  int
	TopArtistPct    float64
	TopTracks       []EraTrackStat
	SignatureTracks []EraTrackStat
}

// ErasResult holds the chronologically ordered eras and global summary.
type ErasResult struct {
	Granularity  EraGranularity
	MinPlays     int
	TotalPlays   int
	PeriodCount  int
	SkippedCount int
	Eras         []Era
}
