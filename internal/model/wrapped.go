package model

import "time"

// WrappedFilter defines the parameters for the retrospective period.
type WrappedFilter struct {
	From        time.Time
	To          time.Time
	PeriodLabel string // e.g. "2026" or "February 2026"
	IsMonthly   bool   // True if the filter uses a specific --month (monthly mode)
	Limit       int    // Number of items on Top Artists/Tracks/Albums podiums (default 10)
}

// RankedShareItem stores a ranked item along with its percentage share of total scrobbles.
type RankedShareItem struct {
	Name     string
	Detail   string
	Count    int
	SharePct float64
}

// BingeRecord stores the record of the most repeated track on a single calendar day.
type BingeRecord struct {
	Title  string
	Artist string
	Date   string // YYYY-MM-DD
	Count  int
}

// MonthlyBucket stores the total scrobbles for a single calendar month (1-12).
type MonthlyBucket struct {
	Month int // 1 = Jan .. 12 = Dec
	Label string
	Count int
}

// LongestStreakInfo represents the longest consecutive days with scrobbles during the period.
type LongestStreakInfo struct {
	Days      int    // number of consecutive days
	StartDate string // first day of the streak (YYYY-MM-DD)
}

// WrappedReport summarizes all retrospective narratives and metrics for `scrobbles wrapped`.
type WrappedReport struct {
	PeriodLabel string
	IsMonthly   bool

	// Volume & Time Summary (derived from StatsResult)
	Stats *StatsResult

	// Dominance Highlights & Records
	TopArtistShare RankedShareItem // #1 Artist and their dominance %
	SingleDayBinge BingeRecord     // Most played track in a single day

	// Podium Top N
	TopArtists []RankedShareItem
	TopTracks  []RankedShareItem
	TopAlbums  []RankedShareItem

	// Monthly Trend (populated only when IsMonthly == false)
	MonthlyTrend []MonthlyBucket

	// Longest Consecutive Playing Streak
	LongestStreak LongestStreakInfo // longest streak of days with at least one scrobble
}
