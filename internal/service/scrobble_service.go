package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/mbagusaditya/scrobbles-cli/internal/model"
	"github.com/mbagusaditya/scrobbles-cli/internal/provider"
	"github.com/mbagusaditya/scrobbles-cli/internal/repository"
)

const (
	MaxCustomRangeDays     = 7
	syncPageRateLimitDelay = 500 * time.Millisecond
	defaultSyncBatchLimit  = 200
)

type ListFilter struct {
	Artist  string
	Album   string
	From    time.Time
	To      time.Time
	Limit   int
	Page    int
	Reverse bool
}

type ProgressFunc func(p model.PageProgress)

// ScrobbleService orchestrates fetching scrobbles from an active ScrobbleProvider,
// normalizing artist names and track titles via aliases, storing scrobble logs, and querying history.
type ScrobbleService struct {
	repo      repository.ScrobbleRepository
	trackRepo repository.TrackRepository
	provider  provider.ScrobbleProvider
	alias     *AliasService
}

func NewScrobbleService(
	repo repository.ScrobbleRepository,
	trackRepo repository.TrackRepository,
	scrobbleProvider provider.ScrobbleProvider,
	alias *AliasService,
) *ScrobbleService {
	return &ScrobbleService{
		repo:      repo,
		trackRepo: trackRepo,
		provider:  scrobbleProvider,
		alias:     alias,
	}
}

// ProviderName returns the canonical identifier of the active ScrobbleProvider.
func (s *ScrobbleService) ProviderName() string {
	if s.provider == nil {
		return ""
	}
	return s.provider.Name()
}

// LastPlayedAt returns the timestamp of the most recent scrobble stored locally.
// Returns the zero time if the database is empty.
func (s *ScrobbleService) LastPlayedAt(ctx context.Context) (time.Time, error) {
	return s.repo.GetLastPlayedAt(ctx)
}

func (s *ScrobbleService) SyncLatest(ctx context.Context, onProgress ProgressFunc) (*model.SyncResult, error) {
	lastPlayedAt, err := s.repo.GetLastPlayedAt(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch last scrobble timestamp: %w", err)
	}

	return s.FetchRange(ctx, lastPlayedAt, time.Now(), onProgress)
}

func (s *ScrobbleService) FetchRange(ctx context.Context, from, to time.Time, onProgress ProgressFunc) (*model.SyncResult, error) {
	if s.provider == nil {
		return nil, fmt.Errorf("%w: no active scrobble provider configured", provider.ErrInvalidConfig)
	}

	if from.IsZero() {
		lastPlayed, err := s.repo.GetLastPlayedAt(ctx)
		if err != nil {
			return nil, fmt.Errorf("failed to fetch last scrobble timestamp: %w", err)
		}
		from = lastPlayed
	}

	var fromTS int64
	if !from.IsZero() {
		fromTS = from.Unix()
	}

	var toTS int64
	if !to.IsZero() {
		toTS = to.Unix()
	}

	result := &model.SyncResult{}
	cursor := ""
	page := 1

	for {
		resp, err := s.provider.FetchRecent(ctx, model.FetchOptions{
			Limit:  defaultSyncBatchLimit,
			Cursor: cursor,
			From:   fromTS,
			To:     toTS,
		})
		if err != nil {
			return result, fmt.Errorf("failed to fetch page %d from %s: %w", page, s.provider.Name(), err)
		}

		scrobbles := s.mapItemsToScrobbles(resp.Items)
		result.Fetched += len(scrobbles)

		inserted, skipped, err := s.repo.InsertBatch(ctx, scrobbles)
		if err != nil {
			return result, fmt.Errorf("failed to insert batch on page %d: %w", page, err)
		}
		result.Inserted += inserted
		result.Skipped += skipped

		s.captureItemDurations(ctx, resp.Items)

		if onProgress != nil {
			onProgress(model.PageProgress{
				Page:       page,
				TotalPages: 0,
				Fetched:    len(scrobbles),
				Inserted:   inserted,
				Skipped:    skipped,
			})
		}

		if !resp.HasMore || resp.NextCursor == "" {
			break
		}

		select {
		case <-time.After(syncPageRateLimitDelay):
		case <-ctx.Done():
			return result, ctx.Err()
		}

		cursor = resp.NextCursor
		page++
	}

	return result, nil
}

func (s *ScrobbleService) ListScrobbles(ctx context.Context, filter ListFilter) ([]*model.Scrobble, error) {
	limit := filter.Limit
	if limit <= 0 {
		limit = 50
	} else if limit > 200 {
		limit = 200
	}

	page := filter.Page
	if page <= 0 {
		page = 1
	}

	artist := strings.TrimSpace(filter.Artist)
	if artist != "" && s.alias != nil {
		artist = s.alias.ResolveArtistName(artist)
	}

	repoFilter := model.ScrobbleListFilter{
		Artist:  artist,
		Album:   strings.TrimSpace(filter.Album),
		From:    filter.From,
		To:      filter.To,
		Limit:   limit,
		Offset:  (page - 1) * limit,
		Reverse: filter.Reverse,
	}

	return s.repo.List(ctx, repoFilter)
}

func (s *ScrobbleService) mapItemsToScrobbles(items []model.ScrobbleItem) []*model.Scrobble {
	scrobbles := make([]*model.Scrobble, 0, len(items))

	for _, item := range items {
		if item.NowPlaying || item.PlayedAt <= 0 {
			continue
		}

		canonicalArtist := strings.TrimSpace(item.Artist)
		canonicalTitle := strings.TrimSpace(item.Track)
		if s.alias != nil {
			canonicalArtist = s.alias.ResolveArtistName(canonicalArtist)
			canonicalTitle = s.alias.ResolveTrackTitle(canonicalArtist, canonicalTitle)
		}

		scrobbles = append(scrobbles, model.NewScrobble(
			canonicalTitle,
			canonicalArtist,
			item.Album,
			time.Unix(item.PlayedAt, 0),
		))
	}

	return scrobbles
}

func (s *ScrobbleService) captureItemDurations(ctx context.Context, items []model.ScrobbleItem) {
	if s.trackRepo == nil {
		return
	}

	seen := make(map[string]int64)
	for _, item := range items {
		if item.NowPlaying || item.DurationMs <= 0 {
			continue
		}
		canonicalArtist := strings.TrimSpace(item.Artist)
		canonicalTitle := strings.TrimSpace(item.Track)
		if s.alias != nil {
			canonicalArtist = s.alias.ResolveArtistName(canonicalArtist)
			canonicalTitle = s.alias.ResolveTrackTitle(canonicalArtist, canonicalTitle)
		}
		key := aliasKey(canonicalArtist, canonicalTitle)
		if _, ok := seen[key]; !ok {
			seen[key] = item.DurationMs
			_ = s.trackRepo.FillMissingDuration(ctx, canonicalArtist, canonicalTitle, item.DurationMs)
		}
	}
}
