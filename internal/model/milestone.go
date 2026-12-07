package model

import "time"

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
	Step           int64
	Entries        []MilestoneEntry
}
