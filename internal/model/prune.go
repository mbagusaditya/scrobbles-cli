package model

// OrphanTrack represents a master track row not referenced by any scrobble_logs entry.
type OrphanTrack struct {
	ID         string
	ArtistName string
	Title      string
}

// OrphanArtist represents a master artist row with no remaining active tracks.
type OrphanArtist struct {
	ID   string
	Name string
}

// PruneOptions controls dry-run/apply behavior and selective targeting for db prune.
type PruneOptions struct {
	Apply       bool
	TracksOnly  bool
	ArtistsOnly bool
}

// PruneReport summarizes detected and deleted orphan records.
type PruneReport struct {
	Tracks         []OrphanTrack
	Artists        []OrphanArtist
	DeletedTracks  int64
	DeletedArtists int64
	Applied        bool
}

// Total returns the total number of detected orphan tracks and artists.
func (r *PruneReport) Total() int {
	return len(r.Tracks) + len(r.Artists)
}
