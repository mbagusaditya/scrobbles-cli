package service

import (
	"context"
	"sort"
	"strings"
	"time"

	"github.com/mbagusaditya/scrobbles-cli/internal/model"
	"github.com/mbagusaditya/scrobbles-cli/internal/repository"
)

const (
	defaultOverdueDays     = 90
	defaultOverdueMinPlays = 5
	defaultOverdueLimit    = 10
)

// OverdueService ranks forgotten favorites by total_plays * days_since_last_play.
type OverdueService struct {
	repo  repository.OverdueRepository
	alias *AliasService
}

func NewOverdueService(repo repository.OverdueRepository, alias *AliasService) *OverdueService {
	return &OverdueService{
		repo:  repo,
		alias: alias,
	}
}

func (s *OverdueService) GetOverdue(ctx context.Context, filter model.OverdueFilter) ([]model.OverdueItem, error) {
	if filter.MinDays <= 0 {
		filter.MinDays = defaultOverdueDays
	}
	if filter.MinPlays <= 0 {
		filter.MinPlays = defaultOverdueMinPlays
	}
	if filter.Limit <= 0 {
		filter.Limit = defaultOverdueLimit
	}
	if filter.Now.IsZero() {
		filter.Now = time.Now()
	}

	var raw []repository.RawEntityPlay
	var err error
	if filter.Target == model.OverdueTargetArtist {
		raw, err = s.repo.FetchArtistPlaySummaries(ctx)
	} else {
		raw, err = s.repo.FetchTrackPlaySummaries(ctx)
	}
	if err != nil {
		return nil, err
	}

	merged := make(map[string]*model.OverdueItem, len(raw))
	for _, r := range raw {
		var key, name, detail string
		if filter.Target == model.OverdueTargetArtist {
			name = s.resolveArtist(r.Name)
			key = artistAliasKey(name)
		} else {
			detail = s.resolveArtist(r.Detail)
			name = s.resolveTrack(detail, r.Name)
			key = aliasKey(detail, name)
		}

		last := time.Unix(r.LastPlayed, 0).Local()
		if existing, ok := merged[key]; ok {
			existing.TotalPlays += r.TotalPlays
			if last.After(existing.LastPlayed) {
				existing.LastPlayed = last
			}
		} else {
			merged[key] = &model.OverdueItem{
				Name:       name,
				Detail:     detail,
				TotalPlays: r.TotalPlays,
				LastPlayed: last,
			}
		}
	}

	var results []model.OverdueItem
	for _, item := range merged {
		daysAgo := int(filter.Now.Sub(item.LastPlayed).Hours() / 24)
		if daysAgo < 0 {
			daysAgo = 0
		}
		if daysAgo < filter.MinDays || item.TotalPlays < filter.MinPlays {
			continue
		}
		item.DaysAgo = daysAgo
		item.Score = int64(item.TotalPlays) * int64(daysAgo)
		results = append(results, *item)
	}

	sort.Slice(results, func(i, j int) bool {
		if results[i].Score != results[j].Score {
			return results[i].Score > results[j].Score
		}
		if results[i].TotalPlays != results[j].TotalPlays {
			return results[i].TotalPlays > results[j].TotalPlays
		}
		return strings.ToLower(results[i].Name) < strings.ToLower(results[j].Name)
	})

	if len(results) > filter.Limit {
		results = results[:filter.Limit]
	}
	return results, nil
}

func (s *OverdueService) resolveArtist(artist string) string {
	if s.alias != nil {
		return s.alias.ResolveArtistName(artist)
	}
	return strings.TrimSpace(artist)
}

func (s *OverdueService) resolveTrack(artist, title string) string {
	if s.alias != nil {
		return s.alias.ResolveTrackTitle(artist, title)
	}
	return strings.TrimSpace(title)
}
