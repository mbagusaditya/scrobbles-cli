package service

import (
	"context"
	"sort"
	"strings"

	"github.com/mbagusaditya/scrobbles-cli/internal/model"
	"github.com/mbagusaditya/scrobbles-cli/internal/repository"
)

const defaultLatestLimit = 10

// LatestService retrieves the most recently played artists, albums, and tracks with alias merging.
type LatestService struct {
	repo  repository.LatestRepository
	alias *AliasService
}

func NewLatestService(repo repository.LatestRepository, alias *AliasService) *LatestService {
	return &LatestService{
		repo:  repo,
		alias: alias,
	}
}

func normalizeLatestLimit(limit int) int {
	if limit <= 0 {
		return defaultLatestLimit
	}
	return limit
}

// GetLatestArtists returns the N most recently played unique artists, merging artist alias variants.
func (s *LatestService) GetLatestArtists(ctx context.Context, limit int) ([]model.LatestItem, error) {
	limit = normalizeLatestLimit(limit)

	rawItems, err := s.repo.GetAllArtistLastPlayed(ctx)
	if err != nil {
		return nil, err
	}

	merged := make(map[string]*model.LatestItem, len(rawItems))
	for _, item := range rawItems {
		canonicalArtist := s.resolveArtist(item.Name)
		key := artistAliasKey(canonicalArtist)

		if existing, ok := merged[key]; ok {
			if item.PlayedAt.After(existing.PlayedAt) {
				existing.PlayedAt = item.PlayedAt
			}
			existing.Name = canonicalArtist
		} else {
			merged[key] = &model.LatestItem{
				Name:     canonicalArtist,
				PlayedAt: item.PlayedAt,
			}
		}
	}

	return sortAndSliceLatest(merged, limit), nil
}

// GetLatestAlbums returns the N most recently played unique albums, merging artist alias variants.
func (s *LatestService) GetLatestAlbums(ctx context.Context, limit int) ([]model.LatestItem, error) {
	limit = normalizeLatestLimit(limit)

	rawItems, err := s.repo.GetAllAlbumLastPlayed(ctx)
	if err != nil {
		return nil, err
	}

	merged := make(map[string]*model.LatestItem, len(rawItems))
	for _, item := range rawItems {
		canonicalArtist := s.resolveArtist(item.Detail)
		albumName := strings.TrimSpace(item.Name)
		key := aliasKey(canonicalArtist, albumName)

		if existing, ok := merged[key]; ok {
			if item.PlayedAt.After(existing.PlayedAt) {
				existing.PlayedAt = item.PlayedAt
			}
			existing.Name = albumName
			existing.Detail = canonicalArtist
		} else {
			merged[key] = &model.LatestItem{
				Name:     albumName,
				Detail:   canonicalArtist,
				PlayedAt: item.PlayedAt,
			}
		}
	}

	return sortAndSliceLatest(merged, limit), nil
}

// GetLatestTracks returns the N most recently played unique tracks, merging artist and track alias variants.
func (s *LatestService) GetLatestTracks(ctx context.Context, limit int) ([]model.LatestItem, error) {
	limit = normalizeLatestLimit(limit)

	rawItems, err := s.repo.GetAllTrackLastPlayed(ctx)
	if err != nil {
		return nil, err
	}

	merged := make(map[string]*model.LatestItem, len(rawItems))
	for _, item := range rawItems {
		canonicalArtist := s.resolveArtist(item.Detail)
		canonicalTitle := s.resolveTitle(canonicalArtist, item.Name)
		key := aliasKey(canonicalArtist, canonicalTitle)

		if existing, ok := merged[key]; ok {
			if item.PlayedAt.After(existing.PlayedAt) {
				existing.PlayedAt = item.PlayedAt
			}
			existing.Name = canonicalTitle
			existing.Detail = canonicalArtist
		} else {
			merged[key] = &model.LatestItem{
				Name:     canonicalTitle,
				Detail:   canonicalArtist,
				PlayedAt: item.PlayedAt,
			}
		}
	}

	return sortAndSliceLatest(merged, limit), nil
}

func sortAndSliceLatest(merged map[string]*model.LatestItem, limit int) []model.LatestItem {
	results := make([]model.LatestItem, 0, len(merged))
	for _, item := range merged {
		results = append(results, *item)
	}

	sort.Slice(results, func(i, j int) bool {
		if !results[i].PlayedAt.Equal(results[j].PlayedAt) {
			return results[i].PlayedAt.After(results[j].PlayedAt)
		}
		return strings.ToLower(results[i].Name) < strings.ToLower(results[j].Name)
	})

	if len(results) > limit {
		results = results[:limit]
	}

	return results
}

func (s *LatestService) resolveArtist(artist string) string {
	if s.alias != nil {
		return s.alias.ResolveArtistName(artist)
	}
	return strings.TrimSpace(artist)
}

func (s *LatestService) resolveTitle(artist, title string) string {
	if s.alias != nil {
		return s.alias.ResolveTrackTitle(artist, title)
	}
	return strings.TrimSpace(title)
}
