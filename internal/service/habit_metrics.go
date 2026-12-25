package service

import (
	"sort"
	"time"
)

const (
	defaultSessionMaxGap = 30 * time.Minute
)

// StreakSummary summarizes longest and currently active consecutive listening-day streaks.
type StreakSummary struct {
	LongestDays  int
	LongestStart time.Time
	LongestEnd   time.Time

	CurrentDays  int
	CurrentStart time.Time
	CurrentEnd   time.Time
}

// SessionPlay represents a single timestamped play with its resolved or fallback duration.
type SessionPlay struct {
	PlayedAt   time.Time
	DurationMs int64
}

// SessionInfo summarizes a single contiguous listening session.
type SessionInfo struct {
	Start      time.Time
	End        time.Time
	Plays      int
	DurationMs int64
}

// SessionSummary aggregates session counts and the longest contiguous listening session.
type SessionSummary struct {
	Count              int
	Longest            SessionInfo
	AvgPlaysPerSession float64
}

// ComputeStreaks calculates longest and current daily listening streaks in local calendar days.
// Current streak stays active if the latest play occurred today or yesterday relative to now.
func ComputeStreaks(plays []time.Time, now time.Time) StreakSummary {
	if len(plays) == 0 {
		return StreakSummary{}
	}

	loc := time.Local
	daySet := make(map[string]time.Time, len(plays))
	for _, ts := range plays {
		t := ts.In(loc)
		day := time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, loc)
		key := day.Format("2006-01-02")
		if _, exists := daySet[key]; !exists {
			daySet[key] = day
		}
	}

	days := make([]time.Time, 0, len(daySet))
	for _, d := range daySet {
		days = append(days, d)
	}
	sort.Slice(days, func(i, j int) bool {
		return days[i].Before(days[j])
	})

	var res StreakSummary
	curLen := 1
	curStart := days[0]
	curEnd := days[0]

	res.LongestDays = 1
	res.LongestStart = curStart
	res.LongestEnd = curEnd

	for i := 1; i < len(days); i++ {
		if days[i].Sub(days[i-1]) == 24*time.Hour {
			curLen++
			curEnd = days[i]
		} else {
			curLen = 1
			curStart = days[i]
			curEnd = days[i]
		}
		if curLen > res.LongestDays {
			res.LongestDays = curLen
			res.LongestStart = curStart
			res.LongestEnd = curEnd
		}
	}

	// Current streak is active only if the last active day is today or yesterday.
	nowLocal := now.In(loc)
	today := time.Date(nowLocal.Year(), nowLocal.Month(), nowLocal.Day(), 0, 0, 0, 0, loc)
	yesterday := today.AddDate(0, 0, -1)
	if curEnd.Equal(today) || curEnd.Equal(yesterday) {
		res.CurrentDays = curLen
		res.CurrentStart = curStart
		res.CurrentEnd = curEnd
	}

	return res
}

// ComputeSessions groups plays separated by at most maxGap into contiguous sessions.
// If maxGap <= 0, defaultSessionMaxGap (30 minutes) is used.
func ComputeSessions(plays []SessionPlay, maxGap time.Duration) SessionSummary {
	if len(plays) == 0 {
		return SessionSummary{}
	}
	if maxGap <= 0 {
		maxGap = defaultSessionMaxGap
	}

	sorted := make([]SessionPlay, len(plays))
	copy(sorted, plays)
	sort.Slice(sorted, func(i, j int) bool {
		return sorted[i].PlayedAt.Before(sorted[j].PlayedAt)
	})

	var summary SessionSummary
	curStart := sorted[0].PlayedAt
	curEnd := sorted[0].PlayedAt
	curPlays := 1
	curLastDur := sorted[0].DurationMs

	finalize := func() {
		durMs := curEnd.Sub(curStart).Milliseconds() + curLastDur
		if durMs < 0 {
			durMs = curLastDur
		}
		summary.Count++
		if curPlays > summary.Longest.Plays ||
			(curPlays == summary.Longest.Plays && durMs > summary.Longest.DurationMs) {
			summary.Longest = SessionInfo{
				Start:      curStart,
				End:        curEnd,
				Plays:      curPlays,
				DurationMs: durMs,
			}
		}
	}

	for i := 1; i < len(sorted); i++ {
		if sorted[i].PlayedAt.Sub(curEnd) <= maxGap {
			curEnd = sorted[i].PlayedAt
			curPlays++
			curLastDur = sorted[i].DurationMs
		} else {
			finalize()
			curStart = sorted[i].PlayedAt
			curEnd = sorted[i].PlayedAt
			curPlays = 1
			curLastDur = sorted[i].DurationMs
		}
	}
	finalize()

	if summary.Count > 0 {
		summary.AvgPlaysPerSession = float64(len(sorted)) / float64(summary.Count)
	}
	return summary
}
