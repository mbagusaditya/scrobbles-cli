package provider

import (
	"context"
	"errors"

	"github.com/mbagusaditya/scrobbles-cli/internal/model"
)

// Supported scrobble source identifiers.
const (
	SourceListenBrainz = "LISTENBRAINZ"
	SourceTealFM       = "TEALFM"
	SourceRocksky      = "ROCKSKY"
	SourceLastFM       = "LASTFM"
)

// Sentinel errors returned by provider implementations.
var (
	// ErrProRequired indicates that the upstream endpoint requires a paid subscription (e.g., Last.fm error 33).
	ErrProRequired = errors.New("provider requires a paid subscription to access recent tracks")
	// ErrTrackNotFound indicates that the requested entity does not exist in the metadata catalog.
	ErrTrackNotFound = errors.New("entity not found in metadata catalog")
	// ErrInvalidConfig indicates missing or malformed provider credentials/identifiers.
	ErrInvalidConfig = errors.New("invalid or incomplete provider configuration")
)

// ScrobbleProvider abstracts fetching paginated scrobble histories from external services.
type ScrobbleProvider interface {
	// Name returns the canonical identifier of the provider (e.g., LISTENBRAINZ, TEALFM, ROCKSKY, LASTFM).
	Name() string
	// FetchRecent retrieves a single page of normalized scrobbles using cursor-based pagination.
	FetchRecent(ctx context.Context, opts model.FetchOptions) (model.ScrobblePage, error)
}

// MetadataProvider abstracts fetching canonical artist, track, and album metadata.
type MetadataProvider interface {
	// GetArtistInfo retrieves normalized catalog metadata for a given artist.
	GetArtistInfo(ctx context.Context, artist string) (model.ArtistInfo, error)
	// GetTrackInfo retrieves normalized catalog metadata for a given artist and track title.
	GetTrackInfo(ctx context.Context, artist, title string) (model.TrackInfo, error)
	// GetAlbumInfo retrieves normalized catalog metadata for a given artist and album title.
	GetAlbumInfo(ctx context.Context, artist, album string) (model.AlbumInfo, error)
}
