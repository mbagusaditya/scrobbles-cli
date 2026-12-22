package rocksky

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"github.com/mbagusaditya/scrobbles-cli/internal/model"
	"github.com/mbagusaditya/scrobbles-cli/internal/provider"
	"github.com/mbagusaditya/scrobbles-cli/internal/provider/atproto"
)

const (
	collectionScrobble = "app.rocksky.scrobble"
	defaultPageLimit   = 100
	maxPageLimit       = 100
)

var _ provider.ScrobbleProvider = (*Client)(nil)

// Client implements provider.ScrobbleProvider by reading public `app.rocksky.scrobble`
// AT Protocol records directly from the user's PDS.
type Client struct {
	identifier string
	resolver   *atproto.IdentityResolver
}

// NewClient constructs a Rocksky ATProto provider client.
func NewClient(identifier, pdsURL string, httpClient *http.Client) *Client {
	return &Client{
		identifier: strings.TrimSpace(identifier),
		resolver:   atproto.NewIdentityResolver(identifier, pdsURL, httpClient),
	}
}

// Name returns the canonical identifier for Rocksky.
func (c *Client) Name() string {
	return provider.SourceRocksky
}

// FetchRecent retrieves a paginated batch of Rocksky scrobble records from the user's PDS.
func (c *Client) FetchRecent(ctx context.Context, opts model.FetchOptions) (model.ScrobblePage, error) {
	if c.identifier == "" {
		return model.ScrobblePage{}, fmt.Errorf("%w: rocksky handle or DID identifier is required", provider.ErrInvalidConfig)
	}

	limit := opts.Limit
	if limit <= 0 || limit > maxPageLimit {
		limit = defaultPageLimit
	}

	cursor := opts.Cursor
	if cursor == "" && opts.To > 0 {
		cursor = atproto.SyntheticCursorForTime(opts.To)
	}

	statusCode, body, err := c.resolver.ListRecords(ctx, collectionScrobble, cursor, limit)
	if err != nil {
		return model.ScrobblePage{}, fmt.Errorf("rocksky %w", err)
	}

	if statusCode != http.StatusOK {
		return model.ScrobblePage{}, fmt.Errorf("rocksky PDS error (status %d): %s", statusCode, strings.TrimSpace(string(body)))
	}

	var payload listRecordsResponse
	if err := json.Unmarshal(body, &payload); err != nil {
		return model.ScrobblePage{}, fmt.Errorf("decode rocksky listRecords response: %w", err)
	}

	items := make([]model.ScrobbleItem, 0, len(payload.Records))
	olderCount := 0

	for _, rec := range payload.Records {
		playedAt := atproto.ParseTimestamp(rec.Value.PlayedAt, rec.Value.CreatedAt)
		if playedAt <= 0 {
			continue
		}

		if opts.To > 0 && playedAt > opts.To {
			continue
		}
		if opts.From > 0 && playedAt < opts.From {
			olderCount++
			continue
		}

		artist := firstNonEmpty(rec.Value.Artist, rec.Value.AlbumArtist)
		track := strings.TrimSpace(rec.Value.Title)
		if artist == "" || track == "" {
			continue
		}

		items = append(items, model.ScrobbleItem{
			Artist:     artist,
			Track:      track,
			Album:      strings.TrimSpace(rec.Value.Album),
			PlayedAt:   playedAt,
			DurationMs: normalizeDurationMs(rec.Value.Duration),
			NowPlaying: false,
		})
	}

	if (opts.From > 0 && len(payload.Records) > 0 && olderCount == len(payload.Records)) || payload.Cursor == "" {
		return model.ScrobblePage{
			Items:      items,
			NextCursor: "",
			HasMore:    false,
		}, nil
	}

	return model.ScrobblePage{
		Items:      items,
		NextCursor: payload.Cursor,
		HasMore:    true,
	}, nil
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if trimmed := strings.TrimSpace(v); trimmed != "" {
			return trimmed
		}
	}
	return ""
}

// normalizeDurationMs handles Rocksky duration values whether expressed in seconds or milliseconds.
func normalizeDurationMs(raw int64) int64 {
	if raw <= 0 {
		return 0
	}
	// Values >= 10,000 are already in milliseconds (10s+), otherwise seconds.
	if raw >= 10_000 {
		return raw
	}
	return raw * 1000
}

type listRecordsResponse struct {
	Cursor  string           `json:"cursor"`
	Records []scrobbleRecord `json:"records"`
}

type scrobbleRecord struct {
	URI   string        `json:"uri"`
	CID   string        `json:"cid"`
	Value scrobbleValue `json:"value"`
}

type scrobbleValue struct {
	Title       string `json:"title"`
	Artist      string `json:"artist"`
	AlbumArtist string `json:"albumArtist"`
	Album       string `json:"album"`
	Duration    int64  `json:"duration"`
	PlayedAt    string `json:"playedAt"`
	CreatedAt   string `json:"createdAt"`
}
