package model

// FetchOptions defines pagination and filtering parameters passed to a ScrobbleProvider.
type FetchOptions struct {
	// Limit specifies the maximum number of items to fetch per page.
	Limit int
	// Cursor is an opaque pagination token returned by a previous ScrobblePage.
	// An empty string indicates fetching from the most recent page.
	Cursor string
	// From is an optional lower-bound UNIX timestamp (in seconds, exclusive) for incremental sync.
	From int64
	// To is an optional upper-bound UNIX timestamp (in seconds, inclusive) for range sync.
	To int64
}

// ScrobbleItem represents a single normalized scrobble entry returned by any provider.
type ScrobbleItem struct {
	Artist     string
	Track      string
	Album      string
	PlayedAt   int64
	DurationMs int64
	NowPlaying bool
}

// ScrobblePage represents a paginated batch of normalized scrobbles.
type ScrobblePage struct {
	Items      []ScrobbleItem
	NextCursor string
	HasMore    bool
}

// ArtistInfo represents normalized catalog metadata for an artist from a MetadataProvider.
type ArtistInfo struct {
	Name      string
	Listeners int64
	Playcount int64
	Tags      []string
	Bio       string
}

// TrackInfo represents normalized catalog metadata for a track from a MetadataProvider.
type TrackInfo struct {
	Artist     string
	Title      string
	Album      string
	DurationMs int64
	Listeners  int64
	Playcount  int64
	Tags       []string
	Summary    string
}

// AlbumInfo represents normalized catalog metadata for an album from a MetadataProvider.
type AlbumInfo struct {
	Artist    string
	Title     string
	Listeners int64
	Playcount int64
	Tags      []string
	Summary   string
}
