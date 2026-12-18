package model

// ArtistPlayCount holds a raw artist name and its total playcount in scrobble_logs.
type ArtistPlayCount struct {
	Name  string
	Plays int
}

// TrackPlayCount holds a raw artist/title pair, total playcount, and known duration.
type TrackPlayCount struct {
	Artist     string
	Title      string
	Plays      int
	DurationMs int64
}

// AliasSuggestion represents a candidate canonical merge rule discovered from local data.
type AliasSuggestion struct {
	Kind       string  // "artist" or "track"
	Artist     string  // Populated when Kind == "track"
	From       string  // Variant to merge
	To         string  // Recommended canonical target
	FromPlays  int     // Playcount of the variant
	ToPlays    int     // Playcount of the canonical target
	Reason     string  // Detection signal label
	Confidence float64 // Score in range [0.0, 1.0]
}

// AliasSuggestOptions configures local alias duplicate detection.
type AliasSuggestOptions struct {
	Type          string  // "all", "artist", or "track"
	Artist        string  // Optional artist filter for track suggestions
	MinPlays      int     // Ignore variants with plays < MinPlays (default 1)
	MinConfidence float64 // Minimum confidence score in [0.0, 1.0] (default 0.75)
	Limit         int     // Maximum suggestions returned (0 = all, default 20)
}
