package service

import (
	"context"
	"sort"
	"strings"
	"time"

	"github.com/mbagusaditya/scrobbles-cli/internal/model"
	"github.com/mbagusaditya/scrobbles-cli/internal/repository"
)

const defaultDiversityLimit = 5

// DiversityService computes unique-to-total diversity ratios, top-1 artist concentration,
// and first-ever discovery rates per period.
type DiversityService struct {
	repo  repository.DiversityRepository
	alias *AliasService
}

func NewDiversityService(repo repository.DiversityRepository, alias *AliasService) *DiversityService {
	return &DiversityService{
		repo:  repo,
		alias: alias,
	}
}

func (s *DiversityService) GetDiversity(ctx context.Context, filter model.DiversityFilter) (*model.DiversityResult, error) {
	limit := filter.Limit
	if limit <= 0 {
		limit = defaultDiversityLimit
	}

	isAllTime := filter.From.IsZero() && filter.To.IsZero()
	fromUnix := int64(0)
	toUnix := int64(0)
	if !filter.From.IsZero() {
		fromUnix = filter.From.Unix()
	}
	if !filter.To.IsZero() {
		toUnix = filter.To.Unix()
	}

	type entityStats struct {
		name       string
		artist     string
		firstHeard int64
		allPlays   int
	}

	allArtists := make(map[string]*entityStats)
	allTracks := make(map[string]*entityStats)
	periodArtists := make(map[string]int)
	periodTracks := make(map[string]struct{})
	totalInPeriod := 0

	err := s.repo.StreamAllPlaysForDiversity(ctx, func(p repository.RawDiversityPlay) error {
		canonArtist := s.resolveArtist(p.Artist)
		canonTitle := s.resolveTrack(canonArtist, p.Title)

		aKey := artistAliasKey(canonArtist)
		tKey := aliasKey(canonArtist, canonTitle)

		if aKey != "" {
			if st, ok := allArtists[aKey]; ok {
				st.allPlays++
				if p.PlayedAt < st.firstHeard {
					st.firstHeard = p.PlayedAt
				}
			} else {
				allArtists[aKey] = &entityStats{
					name:       canonArtist,
					firstHeard: p.PlayedAt,
					allPlays:   1,
				}
			}
		}

		if tKey != "" {
			if st, ok := allTracks[tKey]; ok {
				st.allPlays++
				if p.PlayedAt < st.firstHeard {
					st.firstHeard = p.PlayedAt
				}
			} else {
				allTracks[tKey] = &entityStats{
					name:       canonTitle,
					artist:     canonArtist,
					firstHeard: p.PlayedAt,
					allPlays:   1,
				}
			}
		}

		if fromUnix > 0 && p.PlayedAt < fromUnix {
			return nil
		}
		if toUnix > 0 && p.PlayedAt > toUnix {
			return nil
		}

		totalInPeriod++
		if aKey != "" {
			periodArtists[aKey]++
		}
		if tKey != "" {
			periodTracks[tKey] = struct{}{}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	res := &model.DiversityResult{
		IsAllTime:      isAllTime,
		TotalScrobbles: totalInPeriod,
		UniqueTracks:   len(periodTracks),
		UniqueArtists:  len(periodArtists),
	}

	if totalInPeriod == 0 {
		return res, nil
	}

	res.TrackDiversityPct = (float64(res.UniqueTracks) / float64(totalInPeriod)) * 100.0
	res.ArtistDiversityPct = (float64(res.UniqueArtists) / float64(totalInPeriod)) * 100.0

	// Top-1 artist concentration
	for aKey, count := range periodArtists {
		if count > res.TopArtistPlays {
			res.TopArtistPlays = count
			if st, ok := allArtists[aKey]; ok {
				res.TopArtistName = st.name
			}
		}
	}
	res.TopArtistSharePct = (float64(res.TopArtistPlays) / float64(totalInPeriod)) * 100.0

	// Discovery metrics (skip "new" count for All Time since everything is discovered there)
	if !isAllTime {
		var newArtists []model.DiversityDiscovery
		for aKey := range periodArtists {
			st := allArtists[aKey]
			if st == nil {
				continue
			}
			inFrom := fromUnix == 0 || st.firstHeard >= fromUnix
			inTo := toUnix == 0 || st.firstHeard <= toUnix
			if inFrom && inTo {
				res.NewArtists++
				newArtists = append(newArtists, model.DiversityDiscovery{
					Name:       st.name,
					FirstHeard: time.Unix(st.firstHeard, 0).Local(),
					TotalPlays: st.allPlays,
				})
			}
		}

		var newTracks []model.DiversityDiscovery
		for tKey := range periodTracks {
			st := allTracks[tKey]
			if st == nil {
				continue
			}
			inFrom := fromUnix == 0 || st.firstHeard >= fromUnix
			inTo := toUnix == 0 || st.firstHeard <= toUnix
			if inFrom && inTo {
				res.NewTracks++
				newTracks = append(newTracks, model.DiversityDiscovery{
					Name:       st.name,
					Artist:     st.artist,
					FirstHeard: time.Unix(st.firstHeard, 0).Local(),
					TotalPlays: st.allPlays,
				})
			}
		}

		if res.UniqueArtists > 0 {
			res.NewArtistsPct = (float64(res.NewArtists) / float64(res.UniqueArtists)) * 100.0
		}
		if res.UniqueTracks > 0 {
			res.NewTracksPct = (float64(res.NewTracks) / float64(res.UniqueTracks)) * 100.0
		}

		sortDiscoveries(newArtists)
		sortDiscoveries(newTracks)

		if len(newArtists) > limit {
			newArtists = newArtists[:limit]
		}
		if len(newTracks) > limit {
			newTracks = newTracks[:limit]
		}
		res.TopNewArtists = newArtists
		res.TopNewTracks = newTracks
	}

	return res, nil
}

func sortDiscoveries(items []model.DiversityDiscovery) {
	sort.Slice(items, func(i, j int) bool {
		if items[i].TotalPlays != items[j].TotalPlays {
			return items[i].TotalPlays > items[j].TotalPlays
		}
		if !items[i].FirstHeard.Equal(items[j].FirstHeard) {
			return items[i].FirstHeard.Before(items[j].FirstHeard)
		}
		return strings.ToLower(items[i].Name) < strings.ToLower(items[j].Name)
	})
}

func (s *DiversityService) resolveArtist(artist string) string {
	if s.alias != nil {
		return s.alias.ResolveArtistName(artist)
	}
	return strings.TrimSpace(artist)
}

func (s *DiversityService) resolveTrack(artist, title string) string {
	if s.alias != nil {
		return s.alias.ResolveTrackTitle(artist, title)
	}
	return strings.TrimSpace(title)
}
