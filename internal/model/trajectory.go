package model

import "time"

// TrajectoryTarget defines whether trajectory analyzes an artist or a track.
type TrajectoryTarget string

const (
	TrajectoryTargetArtist TrajectoryTarget = "artist"
	TrajectoryTargetTrack  TrajectoryTarget = "track"
)

// TrajectoryGranularity controls timeline bucketing.
type TrajectoryGranularity string

const (
	TrajectoryByMonth TrajectoryGranularity = "month"
	TrajectoryByWeek  TrajectoryGranularity = "week"
)

// TrajectoryStatus classifies the current momentum of an artist or track.
type TrajectoryStatus string

const (
	StatusRising      TrajectoryStatus = "Rising"
	StatusPeak        TrajectoryStatus = "Peak"
	StatusSteady      TrajectoryStatus = "Steady"
	StatusCoolingDown TrajectoryStatus = "Cooling Down"
	StatusResurging   TrajectoryStatus = "Resurging"
	StatusDormant     TrajectoryStatus = "Dormant"
)

// TrajectoryBucket represents play activity for a single month or ISO week.
type TrajectoryBucket struct {
	Label      string
	Plays      int
	Cumulative int
}

// TrajectorySuggestion represents a fuzzy-matched candidate or ambiguous conflict.
type TrajectorySuggestion struct {
	Name   string
	Detail string // Artist name for tracks; empty for artists
}

// TrajectoryFilter configures a trajectory lookup.
type TrajectoryFilter struct {
	Target      TrajectoryTarget
	Query       string
	ArtistHint  string
	Granularity TrajectoryGranularity
	From        time.Time // Optional lower cutoff date (inclusive)
	AsOf        time.Time // Optional upper cutoff date (inclusive); zero means current time
	Now         time.Time
}

// TrajectoryResult contains lifecycle metrics, momentum status, and timeline buckets.
type TrajectoryResult struct {
	Found              bool
	Target             TrajectoryTarget
	Name               string
	Detail             string
	Granularity        TrajectoryGranularity
	AsOf               time.Time
	FirstPlay          time.Time
	LastPlay           time.Time
	DaysSinceLast      int
	TotalPlays         int
	PeakLabel          string
	PeakPlays          int
	PeakMonthPlays     int
	PeakRolling30Plays int
	LongestStreakDays  int
	StreakStart        time.Time
	StreakEnd          time.Time
	Last30Plays        int
	Prev30Plays        int
	Status             TrajectoryStatus
	Buckets            []TrajectoryBucket
	Ambiguous          []TrajectorySuggestion
	Suggestions        []TrajectorySuggestion
}
