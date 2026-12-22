package service

import (
	"context"
	"sort"
	"strings"

	"github.com/mbagusaditya/scrobbles-cli/internal/model"
	"github.com/mbagusaditya/scrobbles-cli/internal/repository"
)

const (
	defaultTopLimit     = 10
	albumComparePoolCap = 1000
)

// TopService ranks the most-played (or least-played when reversed) tracks, artists, and albums with canonical alias merging.
type TopService struct {
	repo  repository.TopRepository
	alias *AliasService
}

func NewTopService(repo repository.TopRepository, alias *AliasService) *TopService {
	return &TopService{
		repo:  repo,
		alias: alias,
	}
}

func normalizeTopLimit(limit int) int {
	if limit <= 0 {
		return defaultTopLimit
	}
	return limit
}

// GetTopTracks retrieves top (or bottom when reversed) tracks after merging artist and track title alias variants.
func (s *TopService) GetTopTracks(ctx context.Context, filter model.TopFilter) ([]model.TopItem, error) {
	limit := normalizeTopLimit(filter.Limit)

	rawItems, err := s.repo.FetchTrackCounts(ctx, filter.From, filter.To)
	if err != nil {
		return nil, err
	}

	return s.mergeAndRankTracks(rawItems, limit, filter.Reverse, filter.Artist), nil
}

// GetTopArtists retrieves top (or bottom when reversed) artists after merging artist alias variants.
func (s *TopService) GetTopArtists(ctx context.Context, filter model.TopFilter) ([]model.TopItem, error) {
	limit := normalizeTopLimit(filter.Limit)

	rawItems, err := s.repo.FetchArtistCounts(ctx, filter.From, filter.To)
	if err != nil {
		return nil, err
	}

	return s.mergeAndRankArtists(rawItems, limit, filter.Reverse), nil
}

// GetTopAlbums retrieves top (or bottom when reversed) albums within the given time range.
func (s *TopService) GetTopAlbums(ctx context.Context, filter model.TopFilter) ([]model.TopItem, error) {
	return s.repo.FetchTopAlbums(ctx, filter.From, filter.To, normalizeTopLimit(filter.Limit), filter.Reverse)
}

// CompareTop enriches the current period's top list with exact rank and play counts
// from the full previous equivalent period.
func (s *TopService) CompareTop(
	ctx context.Context,
	targetType string,
	filter model.TopFilter,
	prevFilter model.TopFilter,
) ([]model.TopItem, error) {
	limit := normalizeTopLimit(filter.Limit)

	var cur, prev []model.TopItem
	var keyFn func(model.TopItem) string

	switch targetType {
	case "Artist":
		curRaw, err := s.repo.FetchArtistCounts(ctx, filter.From, filter.To)
		if err != nil {
			return nil, err
		}
		prevRaw, err := s.repo.FetchArtistCounts(ctx, prevFilter.From, prevFilter.To)
		if err != nil {
			return nil, err
		}
		cur = s.mergeAndRankArtists(curRaw, limit, filter.Reverse)
		prev = s.mergeAndRankArtists(prevRaw, 0, filter.Reverse)
		keyFn = func(item model.TopItem) string {
			return artistAliasKey(item.Name)
		}

	case "Album":
		var err error
		cur, err = s.repo.FetchTopAlbums(ctx, filter.From, filter.To, limit, filter.Reverse)
		if err != nil {
			return nil, err
		}
		pool := max(limit*20, albumComparePoolCap)
		prev, err = s.repo.FetchTopAlbums(ctx, prevFilter.From, prevFilter.To, pool, filter.Reverse)
		if err != nil {
			return nil, err
		}
		keyFn = func(item model.TopItem) string {
			return strings.ToLower(strings.TrimSpace(item.Name))
		}

	default: // Track
		curRaw, err := s.repo.FetchTrackCounts(ctx, filter.From, filter.To)
		if err != nil {
			return nil, err
		}
		prevRaw, err := s.repo.FetchTrackCounts(ctx, prevFilter.From, prevFilter.To)
		if err != nil {
			return nil, err
		}
		cur = s.mergeAndRankTracks(curRaw, limit, filter.Reverse, filter.Artist)
		prev = s.mergeAndRankTracks(prevRaw, 0, filter.Reverse, prevFilter.Artist)
		keyFn = func(item model.TopItem) string {
			return aliasKey(item.Detail, item.Name)
		}
	}

	type prevEntry struct {
		rank  int
		count int
	}
	prevMap := make(map[string]prevEntry, len(prev))
	for i, item := range prev {
		prevMap[keyFn(item)] = prevEntry{rank: i + 1, count: item.Count}
	}

	for i := range cur {
		if p, ok := prevMap[keyFn(cur[i])]; ok {
			cur[i].PrevRank = p.rank
			cur[i].PrevCount = p.count
		}
	}

	return cur, nil
}

func (s *TopService) mergeAndRankArtists(rawItems []model.TopItem, limit int, reverse bool) []model.TopItem {
	mergedMap := make(map[string]*model.TopItem, len(rawItems))

	for _, raw := range rawItems {
		canonicalArtist := s.resolveArtist(raw.Name)
		key := artistAliasKey(canonicalArtist)

		if existing, ok := mergedMap[key]; ok {
			existing.Count += raw.Count
			existing.Name = canonicalArtist
		} else {
			mergedMap[key] = &model.TopItem{
				Name:  canonicalArtist,
				Count: raw.Count,
			}
		}
	}

	results := make([]model.TopItem, 0, len(mergedMap))
	for _, item := range mergedMap {
		results = append(results, *item)
	}

	sort.Slice(results, func(i, j int) bool {
		if results[i].Count != results[j].Count {
			if reverse {
				return results[i].Count < results[j].Count
			}
			return results[i].Count > results[j].Count
		}
		return strings.ToLower(results[i].Name) < strings.ToLower(results[j].Name)
	})

	if limit > 0 && len(results) > limit {
		results = results[:limit]
	}

	return results
}

func (s *TopService) mergeAndRankTracks(rawItems []model.TopItem, limit int, reverse bool, artistFilter string) []model.TopItem {
	filterKey := ""
	if strings.TrimSpace(artistFilter) != "" {
		filterKey = artistAliasKey(s.resolveArtist(artistFilter))
	}

	mergedMap := make(map[string]*model.TopItem, len(rawItems))

	for _, raw := range rawItems {
		canonicalArtist := s.resolveArtist(raw.Detail)
		if filterKey != "" && artistAliasKey(canonicalArtist) != filterKey {
			continue
		}
		canonicalTitle := s.resolveTrack(canonicalArtist, raw.Name)
		key := aliasKey(canonicalArtist, canonicalTitle)

		if existing, ok := mergedMap[key]; ok {
			existing.Count += raw.Count
			existing.Name = canonicalTitle
			existing.Detail = canonicalArtist
		} else {
			mergedMap[key] = &model.TopItem{
				Name:   canonicalTitle,
				Detail: canonicalArtist,
				Count:  raw.Count,
			}
		}
	}

	results := make([]model.TopItem, 0, len(mergedMap))
	for _, item := range mergedMap {
		results = append(results, *item)
	}

	sort.Slice(results, func(i, j int) bool {
		if results[i].Count != results[j].Count {
			if reverse {
				return results[i].Count < results[j].Count
			}
			return results[i].Count > results[j].Count
		}
		return strings.ToLower(results[i].Name) < strings.ToLower(results[j].Name)
	})

	if limit > 0 && len(results) > limit {
		results = results[:limit]
	}

	return results
}

func (s *TopService) resolveArtist(artist string) string {
	if s.alias != nil {
		return s.alias.ResolveArtistName(artist)
	}
	return strings.TrimSpace(artist)
}

func (s *TopService) resolveTrack(artist, title string) string {
	if s.alias != nil {
		return s.alias.ResolveTrackTitle(artist, title)
	}
	return strings.TrimSpace(title)
}
