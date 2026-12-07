package listenbrainz

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/mbagusaditya/scrobbles-cli/internal/model"
	"github.com/mbagusaditya/scrobbles-cli/internal/provider"
)

const (
	musicBrainzBaseURL = "https://musicbrainz.org/ws/2"
	mbMinRequestGap    = 1100 * time.Millisecond // MusicBrainz anonymous rate limit: max 1 req/sec
)

var (
	_ provider.MetadataProvider = (*Client)(nil)

	mbRateMu    sync.Mutex
	mbLastQuery time.Time
)

// GetTrackInfo retrieves track duration and catalog metadata using ListenBrainz Metadata Lookup
// (when a ListenBrainz token is configured) with MusicBrainz WS/2 recording search fallback.
func (c *Client) GetTrackInfo(ctx context.Context, artist, title string) (model.TrackInfo, error) {
	artist = strings.TrimSpace(artist)
	title = strings.TrimSpace(title)
	if artist == "" || title == "" {
		return model.TrackInfo{}, fmt.Errorf("artist and title are required")
	}

	// 1. Try ListenBrainz metadata lookup when user token is available (requires Authorization header).
	if c.token != "" {
		if info, ok := c.lookupListenBrainzTrack(ctx, artist, title); ok && info.DurationMs > 0 {
			return info, nil
		}
	}

	// 2. Fall back to public MusicBrainz WS/2 recording search (no token or API key required).
	return c.searchMusicBrainzTrack(ctx, artist, title)
}

// GetArtistInfo retrieves artist catalog metadata via MusicBrainz WS/2.
func (c *Client) GetArtistInfo(ctx context.Context, artist string) (model.ArtistInfo, error) {
	artist = strings.TrimSpace(artist)
	if artist == "" {
		return model.ArtistInfo{}, fmt.Errorf("artist is required")
	}

	q := url.Values{}
	q.Set("query", fmt.Sprintf(`artist:"%s"`, buildLuceneTerm(artist)))
	q.Set("limit", "1")
	q.Set("fmt", "json")

	var resp struct {
		Artists []struct {
			Name           string `json:"name"`
			Disambiguation string `json:"disambiguation"`
			Tags           []struct {
				Name string `json:"name"`
			} `json:"tags"`
		} `json:"artists"`
	}

	if err := c.doMusicBrainzGet(ctx, "/artist", q, &resp); err != nil {
		return model.ArtistInfo{}, err
	}
	if len(resp.Artists) == 0 {
		return model.ArtistInfo{}, fmt.Errorf("%w: %s", provider.ErrTrackNotFound, artist)
	}

	top := resp.Artists[0]
	tags := make([]string, 0, len(top.Tags))
	for _, t := range top.Tags {
		if name := strings.TrimSpace(t.Name); name != "" {
			tags = append(tags, name)
		}
	}

	resolvedName := strings.TrimSpace(top.Name)
	if resolvedName == "" {
		resolvedName = artist
	}

	return model.ArtistInfo{
		Name: resolvedName,
		Tags: tags,
		Bio:  strings.TrimSpace(top.Disambiguation),
	}, nil
}

// GetAlbumInfo retrieves album catalog metadata via MusicBrainz WS/2.
func (c *Client) GetAlbumInfo(ctx context.Context, artist, album string) (model.AlbumInfo, error) {
	artist = strings.TrimSpace(artist)
	album = strings.TrimSpace(album)
	if artist == "" || album == "" {
		return model.AlbumInfo{}, fmt.Errorf("artist and album are required")
	}

	q := url.Values{}
	q.Set("query", fmt.Sprintf(`release:"%s" AND artist:"%s"`, buildLuceneTerm(album), buildLuceneTerm(artist)))
	q.Set("limit", "1")
	q.Set("fmt", "json")

	var resp struct {
		Releases []struct {
			Title        string `json:"title"`
			ArtistCredit []struct {
				Name string `json:"name"`
			} `json:"artist-credit"`
			Tags []struct {
				Name string `json:"name"`
			} `json:"tags"`
		} `json:"releases"`
	}

	if err := c.doMusicBrainzGet(ctx, "/release", q, &resp); err != nil {
		return model.AlbumInfo{}, err
	}
	if len(resp.Releases) == 0 {
		return model.AlbumInfo{}, fmt.Errorf("%w: %s - %s", provider.ErrTrackNotFound, artist, album)
	}

	top := resp.Releases[0]
	resolvedArtist := artist
	if len(top.ArtistCredit) > 0 && strings.TrimSpace(top.ArtistCredit[0].Name) != "" {
		resolvedArtist = strings.TrimSpace(top.ArtistCredit[0].Name)
	}

	tags := make([]string, 0, len(top.Tags))
	for _, t := range top.Tags {
		if name := strings.TrimSpace(t.Name); name != "" {
			tags = append(tags, name)
		}
	}

	resolvedTitle := strings.TrimSpace(top.Title)
	if resolvedTitle == "" {
		resolvedTitle = album
	}

	return model.AlbumInfo{
		Artist: resolvedArtist,
		Title:  resolvedTitle,
		Tags:   tags,
	}, nil
}

func (c *Client) lookupListenBrainzTrack(ctx context.Context, artist, title string) (model.TrackInfo, bool) {
	endpoint := fmt.Sprintf("%s/1/metadata/lookup/", strings.TrimRight(c.baseURL, "/"))
	u, err := url.Parse(endpoint)
	if err != nil {
		return model.TrackInfo{}, false
	}

	q := u.Query()
	q.Set("artist_name", artist)
	q.Set("recording_name", title)
	q.Set("metadata", "true")
	u.RawQuery = q.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return model.TrackInfo{}, false
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", userAgent)
	if c.token != "" {
		req.Header.Set("Authorization", "Token "+c.token)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return model.TrackInfo{}, false
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return model.TrackInfo{}, false
	}

	var payload struct {
		ArtistCreditName string `json:"artist_credit_name"`
		RecordingName    string `json:"recording_name"`
		ReleaseName      string `json:"release_name"`
		Metadata         struct {
			Recording struct {
				Length int64 `json:"length"`
			} `json:"recording"`
			Tag struct {
				Recording []struct {
					Tag string `json:"tag"`
				} `json:"recording"`
			} `json:"tag"`
		} `json:"metadata"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return model.TrackInfo{}, false
	}
	if payload.Metadata.Recording.Length <= 0 {
		return model.TrackInfo{}, false
	}

	resolvedArtist := strings.TrimSpace(payload.ArtistCreditName)
	if resolvedArtist == "" {
		resolvedArtist = artist
	}
	resolvedTitle := strings.TrimSpace(payload.RecordingName)
	if resolvedTitle == "" {
		resolvedTitle = title
	}

	tags := make([]string, 0, len(payload.Metadata.Tag.Recording))
	for _, t := range payload.Metadata.Tag.Recording {
		if name := strings.TrimSpace(t.Tag); name != "" {
			tags = append(tags, name)
		}
	}

	return model.TrackInfo{
		Artist:     resolvedArtist,
		Title:      resolvedTitle,
		Album:      strings.TrimSpace(payload.ReleaseName),
		DurationMs: payload.Metadata.Recording.Length,
		Tags:       tags,
	}, true
}

func (c *Client) searchMusicBrainzTrack(ctx context.Context, artist, title string) (model.TrackInfo, error) {
	q := url.Values{}
	q.Set("query", fmt.Sprintf(`recording:"%s" AND artist:"%s"`, buildLuceneTerm(title), buildLuceneTerm(artist)))
	q.Set("limit", "5")
	q.Set("fmt", "json")

	var resp struct {
		Recordings []struct {
			Title        string `json:"title"`
			Length       int64  `json:"length"`
			ArtistCredit []struct {
				Name string `json:"name"`
			} `json:"artist-credit"`
			Releases []struct {
				Title string `json:"title"`
			} `json:"releases"`
			Tags []struct {
				Name string `json:"name"`
			} `json:"tags"`
		} `json:"recordings"`
	}

	if err := c.doMusicBrainzGet(ctx, "/recording", q, &resp); err != nil {
		return model.TrackInfo{}, err
	}
	if len(resp.Recordings) == 0 {
		return model.TrackInfo{}, fmt.Errorf("%w: %s - %s", provider.ErrTrackNotFound, artist, title)
	}

	chosen := resp.Recordings[0]
	for _, rec := range resp.Recordings {
		if rec.Length > 0 {
			chosen = rec
			break
		}
	}

	resolvedArtist := artist
	if len(chosen.ArtistCredit) > 0 && strings.TrimSpace(chosen.ArtistCredit[0].Name) != "" {
		resolvedArtist = strings.TrimSpace(chosen.ArtistCredit[0].Name)
	}
	resolvedTitle := strings.TrimSpace(chosen.Title)
	if resolvedTitle == "" {
		resolvedTitle = title
	}

	var album string
	if len(chosen.Releases) > 0 {
		album = strings.TrimSpace(chosen.Releases[0].Title)
	}

	tags := make([]string, 0, len(chosen.Tags))
	for _, t := range chosen.Tags {
		if name := strings.TrimSpace(t.Name); name != "" {
			tags = append(tags, name)
		}
	}

	return model.TrackInfo{
		Artist:     resolvedArtist,
		Title:      resolvedTitle,
		Album:      album,
		DurationMs: chosen.Length,
		Tags:       tags,
	}, nil
}

func (c *Client) doMusicBrainzGet(ctx context.Context, path string, q url.Values, dest any) error {
	mbRateMu.Lock()
	if !mbLastQuery.IsZero() {
		if wait := mbMinRequestGap - time.Since(mbLastQuery); wait > 0 {
			select {
			case <-time.After(wait):
			case <-ctx.Done():
				mbRateMu.Unlock()
				return ctx.Err()
			}
		}
	}
	mbLastQuery = time.Now()
	mbRateMu.Unlock()

	reqURL := fmt.Sprintf("%s%s?%s", musicBrainzBaseURL, path, q.Encode())
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, reqURL, nil)
	if err != nil {
		return fmt.Errorf("create musicbrainz request: %w", err)
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", userAgent)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("musicbrainz request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return fmt.Errorf("musicbrainz API error (status %d): %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}

	return json.NewDecoder(resp.Body).Decode(dest)
}

func buildLuceneTerm(s string) string {
	// Strip trailing repeated exclamation marks (e.g., "MyGO!!!!!" -> "MyGO")
	// so MusicBrainz's Lucene analyzer matches the indexed artist/title cleanly.
	cleaned := strings.TrimRight(strings.TrimSpace(s), "!")
	if cleaned == "" {
		cleaned = strings.TrimSpace(s)
	}

	replacer := strings.NewReplacer(
		`\`, `\\`,
		`"`, `\"`,
		`+`, `\+`,
		`-`, `\-`,
		`!`, `\!`,
		`(`, `\(`,
		`)`, `\)`,
		`{`, `\{`,
		`}`, `\}`,
		`[`, `\[`,
		`]`, `\]`,
		`^`, `\^`,
		`~`, `\~`,
		`*`, `\*`,
		`?`, `\?`,
		`:`, `\:`,
		`/`, `\/`,
	)
	return replacer.Replace(cleaned)
}
