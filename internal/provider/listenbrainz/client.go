package listenbrainz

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
	defaultBaseURL   = "https://api.listenbrainz.org"
	defaultPageLimit = 200
	maxPageLimit     = 1000
	userAgent        = "scrobbles-cli/2.0.0 (https://github.com/mbagusaditya/scrobbles-cli)"
)

var _ provider.ScrobbleProvider = (*Client)(nil)

// Client implements provider.ScrobbleProvider for the ListenBrainz public API.
type Client struct {
	baseURL    string
	username   string
	token      string
	httpClient *http.Client
}

// NewClient constructs a ListenBrainz provider client.
func NewClient(username, token string, httpClient *http.Client) *Client {
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 20 * time.Second}
	}
	return &Client{
		baseURL:    defaultBaseURL,
		username:   strings.TrimSpace(username),
		token:      strings.TrimSpace(token),
		httpClient: httpClient,
	}
}

// Name returns the canonical identifier for ListenBrainz.
func (c *Client) Name() string {
	return provider.SourceListenBrainz
}

// FetchRecent retrieves a paginated batch of listens using max_ts cursor pagination.
func (c *Client) FetchRecent(ctx context.Context, opts model.FetchOptions) (model.ScrobblePage, error) {
	if c.username == "" {
		return model.ScrobblePage{}, fmt.Errorf("%w: ListenBrainz username is required", provider.ErrInvalidConfig)
	}

	limit := opts.Limit
	if limit <= 0 {
		limit = defaultPageLimit
	} else if limit > maxPageLimit {
		limit = maxPageLimit
	}

	endpoint := fmt.Sprintf("%s/1/user/%s/listens", strings.TrimRight(c.baseURL, "/"), url.PathEscape(c.username))
	u, err := url.Parse(endpoint)
	if err != nil {
		return model.ScrobblePage{}, fmt.Errorf("parse listenbrainz url: %w", err)
	}

	q := u.Query()
	q.Set("count", strconv.Itoa(limit))
	if opts.Cursor != "" {
		if _, parseErr := strconv.ParseInt(opts.Cursor, 10, 64); parseErr != nil {
			return model.ScrobblePage{}, fmt.Errorf("invalid listenbrainz cursor %q: %w", opts.Cursor, parseErr)
		}
		q.Set("max_ts", opts.Cursor)
	} else if opts.To > 0 {
		// ListenBrainz max_ts is strictly exclusive, so add 1 second to include opts.To.
		q.Set("max_ts", strconv.FormatInt(opts.To+1, 10))
	}
	u.RawQuery = q.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return model.ScrobblePage{}, fmt.Errorf("create listenbrainz request: %w", err)
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", userAgent)
	if c.token != "" {
		req.Header.Set("Authorization", "Token "+c.token)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return model.ScrobblePage{}, fmt.Errorf("listenbrainz request failed: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return model.ScrobblePage{}, fmt.Errorf("read listenbrainz response: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		return model.ScrobblePage{}, fmt.Errorf("listenbrainz API error (status %d): %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}

	var payload listensResponse
	if err := json.Unmarshal(body, &payload); err != nil {
		return model.ScrobblePage{}, fmt.Errorf("decode listenbrainz response: %w", err)
	}

	rawListens := payload.Payload.Listens
	if len(rawListens) == 0 {
		return model.ScrobblePage{
			Items:      nil,
			NextCursor: "",
			HasMore:    false,
		}, nil
	}

	items := make([]model.ScrobbleItem, 0, len(rawListens))
	var oldestTS int64
	reachedLowerBound := false

	for _, entry := range rawListens {
		if opts.To > 0 && entry.ListenedAt > opts.To {
			continue
		}
		if opts.From > 0 && entry.ListenedAt <= opts.From {
			reachedLowerBound = true
			break
		}

		if oldestTS == 0 || entry.ListenedAt < oldestTS {
			oldestTS = entry.ListenedAt
		}

		artist := strings.TrimSpace(entry.TrackMetadata.ArtistName)
		track := strings.TrimSpace(entry.TrackMetadata.TrackName)
		if artist == "" || track == "" {
			continue
		}

		durationMs := entry.TrackMetadata.AdditionalInfo.DurationMs
		if durationMs <= 0 && entry.TrackMetadata.AdditionalInfo.Duration > 0 {
			durationMs = entry.TrackMetadata.AdditionalInfo.Duration * 1000
		}

		items = append(items, model.ScrobbleItem{
			Artist:     artist,
			Track:      track,
			Album:      strings.TrimSpace(entry.TrackMetadata.ReleaseName),
			PlayedAt:   entry.ListenedAt,
			DurationMs: durationMs,
			NowPlaying: false,
		})
	}

	if reachedLowerBound || oldestTS == 0 {
		return model.ScrobblePage{
			Items:      items,
			NextCursor: "",
			HasMore:    false,
		}, nil
	}

	return model.ScrobblePage{
		Items:      items,
		NextCursor: strconv.FormatInt(oldestTS, 10),
		HasMore:    true,
	}, nil
}

type listensResponse struct {
	Payload struct {
		Count   int           `json:"count"`
		Listens []listenEntry `json:"listens"`
	} `json:"payload"`
}

type listenEntry struct {
	ListenedAt    int64 `json:"listened_at"`
	TrackMetadata struct {
		ArtistName     string `json:"artist_name"`
		TrackName      string `json:"track_name"`
		ReleaseName    string `json:"release_name"`
		AdditionalInfo struct {
			DurationMs int64 `json:"duration_ms"`
			Duration   int64 `json:"duration"`
		} `json:"additional_info"`
	} `json:"track_metadata"`
}
