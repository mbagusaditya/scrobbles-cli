package tealfm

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
	collectionV1      = "fm.teal.feed.play"
	collectionAlpha   = "fm.teal.alpha.feed.play"
	cursorPrefixV1    = "v1:"
	cursorPrefixAlpha = "alpha:"
	defaultPageLimit  = 100
	maxPageLimit      = 100
)

var _ provider.ScrobbleProvider = (*Client)(nil)

// Client implements provider.ScrobbleProvider by reading public ATProto records from a user's PDS.
type Client struct {
	identifier string
	resolver   *atproto.IdentityResolver
}

// NewClient constructs a teal.fm ATProto provider client.
func NewClient(identifier, pdsURL string, httpClient *http.Client) *Client {
	return &Client{
		identifier: strings.TrimSpace(identifier),
		resolver:   atproto.NewIdentityResolver(identifier, pdsURL, httpClient),
	}
}

// Name returns the canonical identifier for teal.fm.
func (c *Client) Name() string {
	return provider.SourceTealFM
}

// FetchRecent retrieves a paginated batch of teal.fm play records across v1 and legacy alpha collections.
func (c *Client) FetchRecent(ctx context.Context, opts model.FetchOptions) (model.ScrobblePage, error) {
	if c.identifier == "" {
		return model.ScrobblePage{}, fmt.Errorf("%w: teal.fm handle or DID identifier is required", provider.ErrInvalidConfig)
	}

	collection, rawCursor := parseCursor(opts.Cursor)
	if rawCursor == "" && opts.To > 0 {
		rawCursor = atproto.SyntheticCursorForTime(opts.To)
	}

	limit := opts.Limit
	if limit <= 0 || limit > maxPageLimit {
		limit = defaultPageLimit
	}

	statusCode, body, err := c.resolver.ListRecords(ctx, collection, rawCursor, limit)
	if err != nil {
		return model.ScrobblePage{}, fmt.Errorf("teal.fm %w", err)
	}

	if statusCode != http.StatusOK {
		if statusCode == http.StatusBadRequest && collection == collectionAlpha {
			return model.ScrobblePage{Items: nil, NextCursor: "", HasMore: false}, nil
		}
		return model.ScrobblePage{}, fmt.Errorf("teal.fm PDS error (status %d): %s", statusCode, strings.TrimSpace(string(body)))
	}

	var payload listRecordsResponse
	if err := json.Unmarshal(body, &payload); err != nil {
		return model.ScrobblePage{}, fmt.Errorf("decode teal.fm listRecords response: %w", err)
	}

	items := make([]model.ScrobbleItem, 0, len(payload.Records))
	olderCount := 0

	for _, rec := range payload.Records {
		playedAt := atproto.ParseTimestamp(rec.Value.PlayedTime, rec.Value.CreatedAt)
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

		artist := formatArtists(rec.Value.Artists, rec.Value.ArtistName)
		track := strings.TrimSpace(rec.Value.TrackName)
		if artist == "" || track == "" {
			continue
		}

		var durationMs int64
		if rec.Value.Duration > 0 {
			durationMs = rec.Value.Duration * 1000
		}

		items = append(items, model.ScrobbleItem{
			Artist:     artist,
			Track:      track,
			Album:      strings.TrimSpace(rec.Value.ReleaseName),
			PlayedAt:   playedAt,
			DurationMs: durationMs,
			NowPlaying: false,
		})
	}

	// Stop paginating this collection only when an entire page falls strictly before opts.From.
	if opts.From > 0 && len(payload.Records) > 0 && olderCount == len(payload.Records) {
		nextCursor, hasMore := buildNextCursor(collection, "")
		return model.ScrobblePage{
			Items:      items,
			NextCursor: nextCursor,
			HasMore:    hasMore,
		}, nil
	}

	nextCursor, hasMore := buildNextCursor(collection, payload.Cursor)
	return model.ScrobblePage{
		Items:      items,
		NextCursor: nextCursor,
		HasMore:    hasMore,
	}, nil
}

func parseCursor(cursor string) (collection, rawCursor string) {
	switch {
	case strings.HasPrefix(cursor, cursorPrefixAlpha):
		return collectionAlpha, strings.TrimPrefix(cursor, cursorPrefixAlpha)
	case strings.HasPrefix(cursor, cursorPrefixV1):
		return collectionV1, strings.TrimPrefix(cursor, cursorPrefixV1)
	default:
		return collectionV1, cursor
	}
}

func buildNextCursor(collection, apiCursor string) (string, bool) {
	if collection == collectionV1 {
		if apiCursor != "" {
			return cursorPrefixV1 + apiCursor, true
		}
		return cursorPrefixAlpha, true
	}

	if apiCursor != "" {
		return cursorPrefixAlpha + apiCursor, true
	}
	return "", false
}

func formatArtists(artists []playArtist, legacyArtist string) string {
	if len(artists) > 0 {
		names := make([]string, 0, len(artists))
		for _, a := range artists {
			name := strings.TrimSpace(a.ArtistName)
			if name != "" {
				names = append(names, name)
			}
		}
		if len(names) > 0 {
			return strings.Join(names, ", ")
		}
	}
	return strings.TrimSpace(legacyArtist)
}

type listRecordsResponse struct {
	Cursor  string       `json:"cursor"`
	Records []playRecord `json:"records"`
}

type playRecord struct {
	URI   string    `json:"uri"`
	CID   string    `json:"cid"`
	Value playValue `json:"value"`
}

type playValue struct {
	TrackName   string       `json:"trackName"`
	Artists     []playArtist `json:"artists"`
	ArtistName  string       `json:"artistName"`
	ReleaseName string       `json:"releaseName"`
	Duration    int64        `json:"duration"`
	PlayedTime  string       `json:"playedTime"`
	CreatedAt   string       `json:"createdAt"`
}

type playArtist struct {
	ArtistName string `json:"artistName"`
	ArtistMbID string `json:"artistMbId"`
}
