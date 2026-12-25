package model

import "time"

// DiversityFilter configures the target period and new-discovery display limit.
type DiversityFilter struct {
	From  time.Time
	To    time.Time
	Limit int
}

// DiversityDiscovery represents a newly discovered track or artist whose first-ever
// play in the library occurred inside the requested period.
type DiversityDiscovery struct {
	Name       string    `json:"name"`
	Artist     string    `json:"artist,omitempty"`
	FirstHeard time.Time `json:"first_heard"`
	TotalPlays int       `json:"total_plays"` // All-time plays up to now
}

// DiversityResult holds diversity, concentration, and discovery metrics for a period.
type DiversityResult struct {
	PeriodLabel        string               `json:"period_label,omitempty"`
	IsAllTime          bool                 `json:"is_all_time"`
	TotalScrobbles     int                  `json:"total_scrobbles"`
	UniqueTracks       int                  `json:"unique_tracks"`
	UniqueArtists      int                  `json:"unique_artists"`
	TrackDiversityPct  float64              `json:"track_diversity_pct"`
	ArtistDiversityPct float64              `json:"artist_diversity_pct"`
	TopArtistName      string               `json:"top_artist_name,omitempty"`
	TopArtistPlays     int                  `json:"top_artist_plays"`
	TopArtistSharePct  float64              `json:"top_artist_share_pct"`
	NewTracks          int                  `json:"new_tracks"`
	NewTracksPct       float64              `json:"new_tracks_pct"`
	NewArtists         int                  `json:"new_artists"`
	NewArtistsPct      float64              `json:"new_artists_pct"`
	TopNewArtists      []DiversityDiscovery `json:"top_new_artists,omitempty"`
	TopNewTracks       []DiversityDiscovery `json:"top_new_tracks,omitempty"`
}
