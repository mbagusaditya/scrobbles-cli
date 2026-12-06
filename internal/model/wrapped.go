package model

import "time"

// WrappedFilter defines the parameters for the retrospective period.
type WrappedFilter struct {
	From        time.Time `json:"from"`
	To          time.Time `json:"to"`
	PeriodLabel string    `json:"period_label"` // e.g. "2026" or "February 2026"
	IsMonthly   bool      `json:"is_monthly"`   // True if the filter uses a specific --month (monthly mode)
	Limit       int       `json:"limit"`        // Number of items on Top Artists/Tracks/Albums podiums (default 10)
}

// RankedShareItem stores a ranked item along with its percentage share of total scrobbles.
type RankedShareItem struct {
	Name     string  `json:"name"`
	Detail   string  `json:"detail,omitempty"`
	Count    int     `json:"count"`
	SharePct float64 `json:"share_pct"`
}

// BingeRecord stores the record of the most repeated track on a single calendar day.
type BingeRecord struct {
	Title  string `json:"title"`
	Artist string `json:"artist"`
	Date   string `json:"date"` // YYYY-MM-DD
	Count  int    `json:"count"`
}

// MonthlyBucket stores the total scrobbles for a single calendar month (1-12).
type MonthlyBucket struct {
	Month int    `json:"month"` // 1 = Jan .. 12 = Dec
	Label string `json:"label"`
	Count int    `json:"count"`
}

// LongestStreakInfo represents the longest consecutive days with scrobbles during the period.
type LongestStreakInfo struct {
	Days      int    `json:"days"`       // number of consecutive days
	StartDate string `json:"start_date"` // first day of the streak (YYYY-MM-DD)
}

// WrappedReport summarizes all retrospective narratives and metrics for `scrobbles wrapped`.
type WrappedReport struct {
	PeriodLabel string `json:"period_label"`
	IsMonthly   bool   `json:"is_monthly"`

	// Volume & Time Summary (derived from StatsResult)
	Stats *StatsResult `json:"stats"`

	// Dominance Highlights & Records
	TopArtistShare RankedShareItem `json:"top_artist_share"` // #1 Artist and their dominance %
	SingleDayBinge BingeRecord     `json:"single_day_binge"` // Most played track in a single day

	// Podium Top N
	TopArtists []RankedShareItem `json:"top_artists"`
	TopTracks  []RankedShareItem `json:"top_tracks"`
	TopAlbums  []RankedShareItem `json:"top_albums"`

	// Monthly Trend (populated only when IsMonthly == false)
	MonthlyTrend []MonthlyBucket `json:"monthly_trend,omitempty"`

	// Longest Consecutive Playing Streak
	LongestStreak LongestStreakInfo `json:"longest_streak"` // longest streak of days with at least one scrobble
}
