package lastfm

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/mbagusaditya/scrobbles-cli/internal/model"
	"github.com/mbagusaditya/scrobbles-cli/internal/provider"
)

const (
	defaultBaseURL   = "https://ws.audioscrobbler.com/2.0/"
	defaultPageLimit = 200
	userAgent        = "scrobbles-cli/2.0.0 (https://github.com/mbagusaditya/scrobbles-cli)"
)

var (
	_ provider.ScrobbleProvider = (*Client)(nil)
	_ provider.MetadataProvider = (*Client)(nil)
)

// Client implements both legacy ScrobbleProvider (Pro-only recent tracks)
// and active MetadataProvider (public catalog info endpoints) for Last.fm.
type Client struct {
	baseURL    string
	apiKey     string
	username   string
	httpClient *http.Client
}

// NewClient constructs a Last.fm provider client.
func NewClient(apiKey, username string, httpClient *http.Client) *Client {
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 20 * time.Second}
	}
	return &Client{
		baseURL:    defaultBaseURL,
		apiKey:     strings.TrimSpace(apiKey),
		username:   strings.TrimSpace(username),
		httpClient: httpClient,
	}
}

// Name returns the canonical identifier for Last.fm.
func (c *Client) Name() string {
	return provider.SourceLastFM
}

// FetchRecent retrieves a page of recent tracks via user.getRecentTracks (requires Last.fm Pro).
func (c *Client) FetchRecent(ctx context.Context, opts model.FetchOptions) (model.ScrobblePage, error) {
	if c.apiKey == "" || c.username == "" {
		return model.ScrobblePage{}, fmt.Errorf("%w: LASTFM_API_KEY and LASTFM_USERNAME are required", provider.ErrInvalidConfig)
	}

	page := 1
	if opts.Cursor != "" {
		parsed, err := strconv.Atoi(opts.Cursor)
		if err != nil || parsed < 1 {
			return model.ScrobblePage{}, fmt.Errorf("invalid last.fm page cursor %q", opts.Cursor)
		}
		page = parsed
	}

	limit := opts.Limit
	if limit <= 0 {
		limit = defaultPageLimit
	}

	q := url.Values{}
	q.Set("method", "user.getRecentTracks")
	q.Set("user", c.username)
	q.Set("api_key", c.apiKey)
	q.Set("format", "json")
	q.Set("limit", strconv.Itoa(limit))
	q.Set("page", strconv.Itoa(page))
	if opts.From > 0 {
		q.Set("from", strconv.FormatInt(opts.From, 10))
	}
	if opts.To > 0 {
		q.Set("to", strconv.FormatInt(opts.To, 10))
	}

	body, err := c.doGet(ctx, q)
	if err != nil {
		return model.ScrobblePage{}, err
	}

	var apiErr errorResponse
	if err := json.Unmarshal(body, &apiErr); err == nil && apiErr.Error != 0 {
		if apiErr.Error == 33 {
			return model.ScrobblePage{}, fmt.Errorf("%w: Last.fm error 33 (%s)", provider.ErrProRequired, apiErr.Message)
		}
		return model.ScrobblePage{}, fmt.Errorf("last.fm API error %d: %s", apiErr.Error, apiErr.Message)
	}

	var payload recentTracksResponse
	if err := json.Unmarshal(body, &payload); err != nil {
		return model.ScrobblePage{}, fmt.Errorf("decode last.fm recent tracks: %w", err)
	}

	rawTracks := payload.RecentTracks.Track
	items := make([]model.ScrobbleItem, 0, len(rawTracks))
	for _, t := range rawTracks {
		nowPlaying := strings.EqualFold(t.Attr.NowPlaying, "true")
		var playedAt int64
		if t.Date.UTS != "" {
			playedAt, _ = strconv.ParseInt(t.Date.UTS, 10, 64)
		}

		if !nowPlaying && playedAt <= 0 {
			continue
		}

		items = append(items, model.ScrobbleItem{
			Artist:     strings.TrimSpace(t.Artist.Text),
			Track:      strings.TrimSpace(t.Name),
			Album:      strings.TrimSpace(t.Album.Text),
			PlayedAt:   playedAt,
			DurationMs: 0,
			NowPlaying: nowPlaying,
		})
	}

	totalPages, _ := strconv.Atoi(payload.RecentTracks.Attr.TotalPages)
	hasMore := page < totalPages && len(rawTracks) > 0
	nextCursor := ""
	if hasMore {
		nextCursor = strconv.Itoa(page + 1)
	}

	return model.ScrobblePage{
		Items:      items,
		NextCursor: nextCursor,
		HasMore:    hasMore,
	}, nil
}

// GetArtistInfo retrieves artist metadata using the public artist.getInfo endpoint.
func (c *Client) GetArtistInfo(ctx context.Context, artist string) (model.ArtistInfo, error) {
	if c.apiKey == "" {
		return model.ArtistInfo{}, fmt.Errorf("%w: LASTFM_API_KEY is required for metadata lookup", provider.ErrInvalidConfig)
	}

	q := url.Values{}
	q.Set("method", "artist.getInfo")
	q.Set("api_key", c.apiKey)
	q.Set("artist", artist)
	q.Set("format", "json")

	body, err := c.doGet(ctx, q)
	if err != nil {
		return model.ArtistInfo{}, err
	}

	var apiErr errorResponse
	if err := json.Unmarshal(body, &apiErr); err == nil && apiErr.Error != 0 {
		if apiErr.Error == 6 {
			return model.ArtistInfo{}, fmt.Errorf("%w: %s", provider.ErrTrackNotFound, artist)
		}
		return model.ArtistInfo{}, fmt.Errorf("last.fm artist.getInfo error %d: %s", apiErr.Error, apiErr.Message)
	}

	var payload artistInfoResponse
	if err := json.Unmarshal(body, &payload); err != nil {
		return model.ArtistInfo{}, fmt.Errorf("decode last.fm artist info: %w", err)
	}

	listeners, _ := strconv.ParseInt(payload.Artist.Stats.Listeners, 10, 64)
	playcount, _ := strconv.ParseInt(payload.Artist.Stats.Playcount, 10, 64)

	tags := make([]string, 0, len(payload.Artist.Tags.Tag))
	for _, tag := range payload.Artist.Tags.Tag {
		if name := strings.TrimSpace(tag.Name); name != "" {
			tags = append(tags, name)
		}
	}

	resolvedName := strings.TrimSpace(payload.Artist.Name)
	if resolvedName == "" {
		resolvedName = artist
	}

	return model.ArtistInfo{
		Name:      resolvedName,
		Listeners: listeners,
		Playcount: playcount,
		Tags:      tags,
		Bio:       strings.TrimSpace(payload.Artist.Bio.Summary),
	}, nil
}

// GetTrackInfo retrieves track metadata and duration using the public track.getInfo endpoint.
func (c *Client) GetTrackInfo(ctx context.Context, artist, title string) (model.TrackInfo, error) {
	if c.apiKey == "" {
		return model.TrackInfo{}, fmt.Errorf("%w: LASTFM_API_KEY is required for metadata lookup", provider.ErrInvalidConfig)
	}

	q := url.Values{}
	q.Set("method", "track.getInfo")
	q.Set("api_key", c.apiKey)
	q.Set("artist", artist)
	q.Set("track", title)
	q.Set("format", "json")

	body, err := c.doGet(ctx, q)
	if err != nil {
		return model.TrackInfo{}, err
	}

	var apiErr errorResponse
	if err := json.Unmarshal(body, &apiErr); err == nil && apiErr.Error != 0 {
		if apiErr.Error == 6 {
			return model.TrackInfo{}, fmt.Errorf("%w: %s - %s", provider.ErrTrackNotFound, artist, title)
		}
		return model.TrackInfo{}, fmt.Errorf("last.fm track.getInfo error %d: %s", apiErr.Error, apiErr.Message)
	}

	var payload trackInfoResponse
	if err := json.Unmarshal(body, &payload); err != nil {
		return model.TrackInfo{}, fmt.Errorf("decode last.fm track info: %w", err)
	}

	durationMs, _ := strconv.ParseInt(payload.Track.Duration, 10, 64)
	listeners, _ := strconv.ParseInt(payload.Track.Listeners, 10, 64)
	playcount, _ := strconv.ParseInt(payload.Track.Playcount, 10, 64)

	tags := make([]string, 0, len(payload.Track.TopTags.Tag))
	for _, tag := range payload.Track.TopTags.Tag {
		if name := strings.TrimSpace(tag.Name); name != "" {
			tags = append(tags, name)
		}
	}

	resolvedArtist := strings.TrimSpace(payload.Track.Artist.Name)
	if resolvedArtist == "" {
		resolvedArtist = artist
	}
	resolvedTitle := strings.TrimSpace(payload.Track.Name)
	if resolvedTitle == "" {
		resolvedTitle = title
	}

	return model.TrackInfo{
		Artist:     resolvedArtist,
		Title:      resolvedTitle,
		Album:      strings.TrimSpace(payload.Track.Album.Title),
		DurationMs: durationMs,
		Listeners:  listeners,
		Playcount:  playcount,
		Tags:       tags,
		Summary:    strings.TrimSpace(payload.Track.Wiki.Summary),
	}, nil
}

// GetAlbumInfo retrieves album metadata using the public album.getInfo endpoint.
func (c *Client) GetAlbumInfo(ctx context.Context, artist, album string) (model.AlbumInfo, error) {
	if c.apiKey == "" {
		return model.AlbumInfo{}, fmt.Errorf("%w: LASTFM_API_KEY is required for metadata lookup", provider.ErrInvalidConfig)
	}

	q := url.Values{}
	q.Set("method", "album.getInfo")
	q.Set("api_key", c.apiKey)
	q.Set("artist", artist)
	q.Set("album", album)
	q.Set("format", "json")

	body, err := c.doGet(ctx, q)
	if err != nil {
		return model.AlbumInfo{}, err
	}

	var apiErr errorResponse
	if err := json.Unmarshal(body, &apiErr); err == nil && apiErr.Error != 0 {
		if apiErr.Error == 6 {
			return model.AlbumInfo{}, fmt.Errorf("%w: %s - %s", provider.ErrTrackNotFound, artist, album)
		}
		return model.AlbumInfo{}, fmt.Errorf("last.fm album.getInfo error %d: %s", apiErr.Error, apiErr.Message)
	}

	var payload albumInfoResponse
	if err := json.Unmarshal(body, &payload); err != nil {
		return model.AlbumInfo{}, fmt.Errorf("decode last.fm album info: %w", err)
	}

	listeners, _ := strconv.ParseInt(payload.Album.Listeners, 10, 64)
	playcount, _ := strconv.ParseInt(payload.Album.Playcount, 10, 64)

	tags := make([]string, 0, len(payload.Album.Tags.Tag))
	for _, tag := range payload.Album.Tags.Tag {
		if name := strings.TrimSpace(tag.Name); name != "" {
			tags = append(tags, name)
		}
	}

	resolvedArtist := strings.TrimSpace(payload.Album.Artist)
	if resolvedArtist == "" {
		resolvedArtist = artist
	}
	resolvedTitle := strings.TrimSpace(payload.Album.Name)
	if resolvedTitle == "" {
		resolvedTitle = album
	}

	return model.AlbumInfo{
		Artist:    resolvedArtist,
		Title:     resolvedTitle,
		Listeners: listeners,
		Playcount: playcount,
		Tags:      tags,
		Summary:   strings.TrimSpace(payload.Album.Wiki.Summary),
	}, nil
}

func (c *Client) doGet(ctx context.Context, q url.Values) ([]byte, error) {
	u, err := url.Parse(c.baseURL)
	if err != nil {
		return nil, fmt.Errorf("parse last.fm url: %w", err)
	}
	u.RawQuery = q.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, fmt.Errorf("create last.fm request: %w", err)
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", userAgent)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("last.fm request failed: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("read last.fm response: %w", err)
	}

	if resp.StatusCode >= 500 {
		return nil, fmt.Errorf("last.fm server error (status %d): %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}

	return body, nil
}

type errorResponse struct {
	Error   int    `json:"error"`
	Message string `json:"message"`
}

type recentTracksResponse struct {
	RecentTracks struct {
		Track []struct {
			Artist struct {
				Text string `json:"#text"`
			} `json:"artist"`
			Name  string `json:"name"`
			Album struct {
				Text string `json:"#text"`
			} `json:"album"`
			Date struct {
				UTS string `json:"uts"`
			} `json:"date"`
			Attr struct {
				NowPlaying string `json:"nowplaying"`
			} `json:"@attr"`
		} `json:"track"`
		Attr struct {
			Page       string `json:"page"`
			TotalPages string `json:"totalPages"`
		} `json:"@attr"`
	} `json:"recenttracks"`
}

type artistInfoResponse struct {
	Artist struct {
		Name  string `json:"name"`
		Stats struct {
			Listeners string `json:"listeners"`
			Playcount string `json:"playcount"`
		} `json:"stats"`
		Tags struct {
			Tag []struct {
				Name string `json:"name"`
			} `json:"tag"`
		} `json:"tags"`
		Bio struct {
			Summary string `json:"summary"`
		} `json:"bio"`
	} `json:"artist"`
}

type trackInfoResponse struct {
	Track struct {
		Name      string `json:"name"`
		Duration  string `json:"duration"`
		Listeners string `json:"listeners"`
		Playcount string `json:"playcount"`
		Artist    struct {
			Name string `json:"name"`
		} `json:"artist"`
		Album struct {
			Title string `json:"title"`
		} `json:"album"`
		TopTags struct {
			Tag []struct {
				Name string `json:"name"`
			} `json:"tag"`
		} `json:"toptags"`
		Wiki struct {
			Summary string `json:"summary"`
		} `json:"wiki"`
	} `json:"track"`
}

type albumInfoResponse struct {
	Album struct {
		Name      string `json:"name"`
		Artist    string `json:"artist"`
		Listeners string `json:"listeners"`
		Playcount string `json:"playcount"`
		Tags      struct {
			Tag []struct {
				Name string `json:"name"`
			} `json:"tag"`
		} `json:"tags"`
		Wiki struct {
			Summary string `json:"summary"`
		} `json:"wiki"`
	} `json:"album"`
}
