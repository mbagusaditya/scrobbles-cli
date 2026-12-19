package model

// DurationTrack represents a track record for duration inspection and manual edits.
type DurationTrack struct {
	ID         string
	ArtistName string
	Title      string
	AlbumName  string
	DurationMs int64
	HasDur     bool
}

// DurationUpdateResult describes the outcome of a set or clear command.
type DurationUpdateResult struct {
	Track      DurationTrack
	OldDurMs   int64
	HadOldDur  bool
	NewDurMs   int64
	Cleared    bool
	Conflicts  []DurationTrack
	ConflictBy string
	Suggests   []DurationTrack
}
