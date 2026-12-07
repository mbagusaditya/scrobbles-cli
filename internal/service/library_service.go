package service

import (
	"context"
	"sort"
	"strings"

	"github.com/mbagusaditya/scrobbles-cli/internal/model"
	"github.com/mbagusaditya/scrobbles-cli/internal/repository"
)

// LibraryService manages browsing unique catalog entities (artists, albums, tracks) with alias merging.
type LibraryService struct {
	repo  repository.LibraryRepository
	alias *AliasService
}

func NewLibraryService(repo repository.LibraryRepository, alias *AliasService) *LibraryService {
	return &LibraryService{
		repo:  repo,
		alias: alias,
	}
}

// ListLibraryArtists returns unique artists sorted A-Z after merging artist alias variants.
func (s *LibraryService) ListLibraryArtists(ctx context.Context, filter model.LibraryFilter) (*model.LibraryResult, error) {
	page, limit, offset := normalizePagination(filter)

	rawItems, err := s.repo.FetchAllArtistCounts(ctx)
	if err != nil {
		return nil, err
	}

	merged := s.mergeAndSortArtists(rawItems)
	totalItems := len(merged)

	if totalItems == 0 || offset >= totalItems {
		return buildLibraryPage([]model.LibraryItem{}, totalItems, page, limit), nil
	}

	end := min(offset+limit, totalItems)
	return buildLibraryPage(merged[offset:end], totalItems, page, limit), nil
}

// ListLibraryAlbums returns unique albums sorted A-Z after merging artist alias variants.
func (s *LibraryService) ListLibraryAlbums(ctx context.Context, filter model.LibraryFilter) (*model.LibraryResult, error) {
	page, limit, offset := normalizePagination(filter)

	rawItems, err := s.repo.FetchAllAlbumCounts(ctx)
	if err != nil {
		return nil, err
	}

	merged := s.mergeAndSortAlbums(rawItems)
	totalItems := len(merged)

	if totalItems == 0 || offset >= totalItems {
		return buildLibraryPage([]model.LibraryItem{}, totalItems, page, limit), nil
	}

	end := min(offset+limit, totalItems)
	return buildLibraryPage(merged[offset:end], totalItems, page, limit), nil
}

// ListLibraryTracks returns unique tracks sorted A-Z after merging artist and track title alias variants.
func (s *LibraryService) ListLibraryTracks(ctx context.Context, filter model.LibraryFilter) (*model.LibraryResult, error) {
	page, limit, offset := normalizePagination(filter)

	rawItems, err := s.repo.FetchAllTrackCounts(ctx)
	if err != nil {
		return nil, err
	}

	merged := s.mergeAndSortTracks(rawItems)
	totalItems := len(merged)

	if totalItems == 0 || offset >= totalItems {
		return buildLibraryPage([]model.LibraryItem{}, totalItems, page, limit), nil
	}

	end := min(offset+limit, totalItems)
	return buildLibraryPage(merged[offset:end], totalItems, page, limit), nil
}

func (s *LibraryService) mergeAndSortArtists(rawItems []model.LibraryItem) []model.LibraryItem {
	mergedMap := make(map[string]*model.LibraryItem, len(rawItems))

	for _, raw := range rawItems {
		canonicalArtist := s.resolveArtist(raw.Name)
		key := artistAliasKey(canonicalArtist)

		if existing, ok := mergedMap[key]; ok {
			existing.TotalPlays += raw.TotalPlays
			existing.Name = canonicalArtist
		} else {
			mergedMap[key] = &model.LibraryItem{
				Name:       canonicalArtist,
				TotalPlays: raw.TotalPlays,
			}
		}
	}

	allItems := make([]model.LibraryItem, 0, len(mergedMap))
	for _, item := range mergedMap {
		allItems = append(allItems, *item)
	}

	sort.Slice(allItems, func(i, j int) bool {
		return strings.ToLower(allItems[i].Name) < strings.ToLower(allItems[j].Name)
	})

	return allItems
}

func (s *LibraryService) mergeAndSortAlbums(rawItems []model.LibraryItem) []model.LibraryItem {
	mergedMap := make(map[string]*model.LibraryItem, len(rawItems))

	for _, raw := range rawItems {
		canonicalArtist := s.resolveArtist(raw.Detail)
		albumName := strings.TrimSpace(raw.Name)
		key := aliasKey(canonicalArtist, albumName)

		if existing, ok := mergedMap[key]; ok {
			existing.TotalPlays += raw.TotalPlays
			existing.Name = albumName
			existing.Detail = canonicalArtist
		} else {
			mergedMap[key] = &model.LibraryItem{
				Name:       albumName,
				Detail:     canonicalArtist,
				TotalPlays: raw.TotalPlays,
			}
		}
	}

	allItems := make([]model.LibraryItem, 0, len(mergedMap))
	for _, item := range mergedMap {
		allItems = append(allItems, *item)
	}

	sort.Slice(allItems, func(i, j int) bool {
		ai := strings.ToLower(allItems[i].Name)
		aj := strings.ToLower(allItems[j].Name)
		if ai != aj {
			return ai < aj
		}
		return strings.ToLower(allItems[i].Detail) < strings.ToLower(allItems[j].Detail)
	})

	return allItems
}

func (s *LibraryService) mergeAndSortTracks(rawItems []model.LibraryItem) []model.LibraryItem {
	mergedMap := make(map[string]*model.LibraryItem, len(rawItems))

	for _, raw := range rawItems {
		canonicalArtist := s.resolveArtist(raw.Detail)
		canonicalTitle := s.resolveTrack(canonicalArtist, raw.Name)

		key := aliasKey(canonicalArtist, canonicalTitle)
		if existing, ok := mergedMap[key]; ok {
			existing.TotalPlays += raw.TotalPlays
			existing.Name = canonicalTitle
			existing.Detail = canonicalArtist
		} else {
			mergedMap[key] = &model.LibraryItem{
				Name:       canonicalTitle,
				Detail:     canonicalArtist,
				TotalPlays: raw.TotalPlays,
			}
		}
	}

	allItems := make([]model.LibraryItem, 0, len(mergedMap))
	for _, item := range mergedMap {
		allItems = append(allItems, *item)
	}

	sort.Slice(allItems, func(i, j int) bool {
		ti := strings.ToLower(allItems[i].Name)
		tj := strings.ToLower(allItems[j].Name)
		if ti != tj {
			return ti < tj
		}
		return strings.ToLower(allItems[i].Detail) < strings.ToLower(allItems[j].Detail)
	})

	return allItems
}

func (s *LibraryService) resolveArtist(artist string) string {
	if s.alias != nil {
		return s.alias.ResolveArtistName(artist)
	}
	return strings.TrimSpace(artist)
}

func (s *LibraryService) resolveTrack(artist, title string) string {
	if s.alias != nil {
		return s.alias.ResolveTrackTitle(artist, title)
	}
	return strings.TrimSpace(title)
}

func normalizePagination(filter model.LibraryFilter) (page int, limit int, offset int) {
	limit = filter.Limit
	if limit <= 0 {
		limit = 50
	} else if limit > 200 {
		limit = 200
	}

	page = filter.Page
	if page <= 0 {
		page = 1
	}

	offset = (page - 1) * limit
	return page, limit, offset
}

func calculateTotalPages(totalItems, limit int) int {
	if totalItems == 0 || limit <= 0 {
		return 1
	}
	totalPages := totalItems / limit
	if totalItems%limit != 0 {
		totalPages++
	}
	return totalPages
}

func buildLibraryPage(items []model.LibraryItem, totalItems, page, limit int) *model.LibraryResult {
	if items == nil {
		items = []model.LibraryItem{}
	}
	return &model.LibraryResult{
		Items:      items,
		TotalItems: totalItems,
		Page:       page,
		Limit:      limit,
		TotalPages: calculateTotalPages(totalItems, limit),
	}
}
