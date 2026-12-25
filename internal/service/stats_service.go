package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/mbagusaditya/scrobbles-cli/internal/model"
	"github.com/mbagusaditya/scrobbles-cli/internal/repository"
)

const (
	fallbackTrackDurationMs int64         = 210_000 // 3.5 minutes when actual track duration is unavailable
	sessionMaxIdleGap       time.Duration = defaultSessionMaxGap
)

type StatsService struct {
	statsRepo repository.StatsRepository
	trackRepo repository.TrackRepository
	alias     *AliasService
}

func NewStatsService(statsRepo repository.StatsRepository, trackRepo repository.TrackRepository, alias *AliasService) *StatsService {
	return &StatsService{
		statsRepo: statsRepo,
		trackRepo: trackRepo,
		alias:     alias,
	}
}

func ParseStatsGranularity(raw string) (model.StatsGranularity, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "":
		return model.StatsGranularityAuto, nil
	case "hour", "hourly", "h":
		return model.StatsGranularityHour, nil
	case "day", "daily", "d":
		return model.StatsGranularityDay, nil
	case "week", "weekly", "w":
		return model.StatsGranularityWeek, nil
	case "month", "monthly", "m":
		return model.StatsGranularityMonth, nil
	case "year", "yearly", "y":
		return model.StatsGranularityYear, nil
	default:
		return "", fmt.Errorf("invalid --by %q: must be one of hour, day, week, month, or year", raw)
	}
}

func (s *StatsService) GetStats(ctx context.Context, filter model.StatsFilter) (*model.StatsResult, error) {
	granularity, err := ParseStatsGranularity(string(filter.By))
	if err != nil {
		return nil, err
	}

	// Early validation when explicit bounds are already known before querying.
	if !filter.From.IsZero() && !filter.To.IsZero() && granularity != model.StatsGranularityAuto {
		if _, err := resolveStatsGranularity(granularity, filter.From, filter.To); err != nil {
			return nil, err
		}
	}

	durationMap := s.loadDurationMap(ctx)
	agg := newStatsAggregator()

	err = s.statsRepo.StreamScrobbleRows(ctx, filter.From, filter.To, func(row repository.ScrobbleStatRow) error {
		canonicalArtist := s.resolveArtist(row.RawArtist)
		canonicalTitle := s.resolveTrack(canonicalArtist, row.RawTitle)
		agg.add(row.PlayedAt, canonicalArtist, canonicalTitle, row.RawAlbum, durationMap)
		return nil
	})
	if err != nil {
		return nil, err
	}

	if agg.totalScrobbles == 0 {
		return &model.StatsResult{}, nil
	}

	rangeStart, rangeEnd := agg.firstPlayed, agg.lastPlayed
	if !filter.From.IsZero() {
		rangeStart = filter.From
	}
	if !filter.To.IsZero() {
		rangeEnd = filter.To
	}

	resolvedBy, err := resolveStatsGranularity(granularity, rangeStart, rangeEnd)
	if err != nil {
		return nil, err
	}

	return agg.finalize(resolvedBy, rangeStart, rangeEnd), nil
}

func (s *StatsService) loadDurationMap(ctx context.Context) map[string]int64 {
	result := make(map[string]int64)
	if s.trackRepo == nil {
		return result
	}

	known, err := s.trackRepo.FetchKnownDurations(ctx)
	if err != nil {
		return result
	}

	for rawKey, durMs := range known {
		if artist, title, ok := strings.Cut(rawKey, "\x00"); ok {
			canonicalArtist := s.resolveArtist(artist)
			key := aliasKey(canonicalArtist, s.resolveTrack(canonicalArtist, title))
			if durMs > result[key] {
				result[key] = durMs
			}
		}
	}
	return result
}

func (s *StatsService) resolveArtist(artist string) string {
	if s.alias != nil {
		return s.alias.ResolveArtistName(artist)
	}
	return strings.TrimSpace(artist)
}

func (s *StatsService) resolveTrack(artist, title string) string {
	if s.alias != nil {
		return s.alias.ResolveTrackTitle(artist, title)
	}
	return strings.TrimSpace(title)
}
