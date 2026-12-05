package tealfm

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
	defaultFallbackPDS = "https://bsky.social"
	plcDirectoryURL    = "https://plc.directory"
	collectionV1       = "fm.teal.feed.play"
	collectionAlpha    = "fm.teal.alpha.feed.play"
	cursorPrefixV1     = "v1:"
	cursorPrefixAlpha  = "alpha:"
	defaultPageLimit   = 100
	maxPageLimit       = 100
	userAgent          = "scrobbles-cli/2.0.0 (https://github.com/mbagusaditya/scrobbles-cli)"
)

var _ provider.ScrobbleProvider = (*Client)(nil)

// Client implements provider.ScrobbleProvider by reading public ATProto records from a user's PDS.
type Client struct {
	identifier    string
	configuredPDS string
	httpClient    *http.Client

	mu          sync.Mutex
	resolvedDID string
	resolvedPDS string
}

// NewClient constructs a teal.fm ATProto provider client.
func NewClient(identifier, pdsURL string, httpClient *http.Client) *Client {
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 20 * time.Second}
	}
	return &Client{
		identifier:    strings.TrimSpace(identifier),
		configuredPDS: strings.TrimRight(strings.TrimSpace(pdsURL), "/"),
		httpClient:    httpClient,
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

	did, pdsURL, err := c.resolveIdentity(ctx)
	if err != nil {
		return model.ScrobblePage{}, err
	}

	collection, rawCursor := parseCursor(opts.Cursor)

	limit := opts.Limit
	if limit <= 0 || limit > maxPageLimit {
		limit = defaultPageLimit
	}

	u, err := url.Parse(pdsURL + "/xrpc/com.atproto.repo.listRecords")
	if err != nil {
		return model.ScrobblePage{}, fmt.Errorf("parse teal.fm PDS url: %w", err)
	}

	q := u.Query()
	q.Set("repo", did)
	q.Set("collection", collection)
	q.Set("limit", fmt.Sprintf("%d", limit))
	if rawCursor != "" {
		q.Set("cursor", rawCursor)
	}
	u.RawQuery = q.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return model.ScrobblePage{}, fmt.Errorf("create teal.fm listRecords request: %w", err)
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", userAgent)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return model.ScrobblePage{}, fmt.Errorf("teal.fm listRecords request failed: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return model.ScrobblePage{}, fmt.Errorf("read teal.fm response: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		if resp.StatusCode == http.StatusBadRequest && collection == collectionAlpha {
			return model.ScrobblePage{Items: nil, NextCursor: "", HasMore: false}, nil
		}
		return model.ScrobblePage{}, fmt.Errorf("teal.fm PDS error (status %d): %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}

	var payload listRecordsResponse
	if err := json.Unmarshal(body, &payload); err != nil {
		return model.ScrobblePage{}, fmt.Errorf("decode teal.fm listRecords response: %w", err)
	}

	items := make([]model.ScrobbleItem, 0, len(payload.Records))
	reachedLowerBound := false

	for _, rec := range payload.Records {
		playedAt := parseRecordTimestamp(rec.Value.PlayedTime, rec.Value.CreatedAt)
		if playedAt <= 0 {
			continue
		}

		if opts.To > 0 && playedAt > opts.To {
			continue
		}
		if opts.From > 0 && playedAt <= opts.From {
			reachedLowerBound = true
			break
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

	if reachedLowerBound {
		return model.ScrobblePage{
			Items:      items,
			NextCursor: "",
			HasMore:    false,
		}, nil
	}

	nextCursor, hasMore := buildNextCursor(collection, payload.Cursor)
	return model.ScrobblePage{
		Items:      items,
		NextCursor: nextCursor,
		HasMore:    hasMore,
	}, nil
}

func (c *Client) resolveIdentity(ctx context.Context) (string, string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.resolvedDID != "" && c.resolvedPDS != "" {
		return c.resolvedDID, c.resolvedPDS, nil
	}

	did := c.identifier
	if !strings.HasPrefix(did, "did:") {
		lookupBase := c.configuredPDS
		if lookupBase == "" {
			lookupBase = defaultFallbackPDS
		}

		u, err := url.Parse(lookupBase + "/xrpc/com.atproto.identity.resolveHandle")
		if err != nil {
			return "", "", fmt.Errorf("parse resolveHandle url: %w", err)
		}
		q := u.Query()
		q.Set("handle", c.identifier)
		u.RawQuery = q.Encode()

		req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
		if err != nil {
			return "", "", fmt.Errorf("create resolveHandle request: %w", err)
		}
		req.Header.Set("Accept", "application/json")
		req.Header.Set("User-Agent", userAgent)

		resp, err := c.httpClient.Do(req)
		if err != nil {
			return "", "", fmt.Errorf("resolveHandle request failed: %w", err)
		}
		defer resp.Body.Close()

		body, err := io.ReadAll(resp.Body)
		if err != nil {
			return "", "", fmt.Errorf("read resolveHandle response: %w", err)
		}
		if resp.StatusCode != http.StatusOK {
			return "", "", fmt.Errorf("failed to resolve ATProto handle %q (status %d): %s", c.identifier, resp.StatusCode, strings.TrimSpace(string(body)))
		}

		var out struct {
			DID string `json:"did"`
		}
		if err := json.Unmarshal(body, &out); err != nil || out.DID == "" {
			return "", "", fmt.Errorf("invalid resolveHandle response for %q", c.identifier)
		}
		did = out.DID
	}

	pds := c.configuredPDS
	if pds == "" {
		discovered, err := c.discoverPDSFromDID(ctx, did)
		if err != nil {
			pds = defaultFallbackPDS
		} else {
			pds = discovered
		}
	}

	c.resolvedDID = did
	c.resolvedPDS = strings.TrimRight(pds, "/")
	return c.resolvedDID, c.resolvedPDS, nil
}

func (c *Client) discoverPDSFromDID(ctx context.Context, did string) (string, error) {
	if !strings.HasPrefix(did, "did:plc:") {
		return "", fmt.Errorf("unsupported DID method for PLC lookup: %s", did)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, plcDirectoryURL+"/"+url.PathEscape(did), nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", userAgent)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("plc directory status %d", resp.StatusCode)
	}

	var doc struct {
		Service []struct {
			ID              string `json:"id"`
			Type            string `json:"type"`
			ServiceEndpoint string `json:"serviceEndpoint"`
		} `json:"service"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&doc); err != nil {
		return "", err
	}

	for _, svc := range doc.Service {
		if svc.ID == "#atproto_pds" || svc.Type == "AtprotoPersonalDataServer" {
			if svc.ServiceEndpoint != "" {
				return svc.ServiceEndpoint, nil
			}
		}
	}

	return "", fmt.Errorf("no #atproto_pds service endpoint found in DID document")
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

func parseRecordTimestamp(playedTime, createdAt string) int64 {
	for _, candidate := range []string{playedTime, createdAt} {
		candidate = strings.TrimSpace(candidate)
		if candidate == "" {
			continue
		}
		if t, err := time.Parse(time.RFC3339Nano, candidate); err == nil {
			return t.Unix()
		}
		if t, err := time.Parse(time.RFC3339, candidate); err == nil {
			return t.Unix()
		}
	}
	return 0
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
