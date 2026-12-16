package model

import "time"

// MilestoneFilter defines query parameters for listing chronological scrobble milestones.
type MilestoneFilter struct {
	Step    int64
	Min     int64
	Max     int64
	Limit   int
	Reverse bool
}

// MilestoneTopFilter defines query parameters for ranking tracks or artists across scrobble milestones.
type MilestoneTopFilter struct {
	Step    int64
	Min     int64
	Max     int64
	Limit   int
	Reverse bool
}

// MilestoneEntry represents a single chronological scrobble milestone (e.g., 100th, 1,000th, 25,000th play).
type MilestoneEntry struct {
	Number   int64
	Title    string
	Artist   string
	Album    string
	PlayedAt time.Time
}

// MilestoneReport holds the chronological milestone list and total library scrobble count.
type MilestoneReport struct {
	TotalScrobbles int64
	TotalMatched   int
	Step           int64
	Entries        []MilestoneEntry
}

// MilestoneTopEntry represents a ranked track or artist by how many times it appeared on a milestone.
type MilestoneTopEntry struct {
	Name       string
	Detail     string
	Count      int
	Milestones []int64
}

// MilestoneTopReport holds the ranked milestone leaderboard and evaluation metadata.
type MilestoneTopReport struct {
	TotalScrobbles  int64
	TotalMilestones int
	Step            int64
	Entries         []MilestoneTopEntry
}
