package service

import (
	"context"
	"sort"
	"strings"

	"github.com/mbagusaditya/scrobbles-cli/internal/model"
	"github.com/mbagusaditya/scrobbles-cli/internal/repository"
)

const defaultTopLimit = 10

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

	return s.mergeAndRankTracks(rawItems, limit, filter.Reverse), nil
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

	if len(results) > limit {
		results = results[:limit]
	}

	return results
}

func (s *TopService) mergeAndRankTracks(rawItems []model.TopItem, limit int, reverse bool) []model.TopItem {
	mergedMap := make(map[string]*model.TopItem, len(rawItems))

	for _, raw := range rawItems {
		canonicalArtist := s.resolveArtist(raw.Detail)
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

	if len(results) > limit {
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
