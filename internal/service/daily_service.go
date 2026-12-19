package service

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/mbagusaditya/scrobbles-cli/internal/model"
	"github.com/mbagusaditya/scrobbles-cli/internal/repository"
)

// DailyService computes On This Day snapshots and Discovery Birthdays for a calendar MM-DD.
type DailyService struct {
	repo  repository.DailyRepository
	alias *AliasService
}

func NewDailyService(repo repository.DailyRepository, alias *AliasService) *DailyService {
	return &DailyService{
		repo:  repo,
		alias: alias,
	}
}

// ParseDailyDate parses an optional --date argument ("MM-DD" or "YYYY-MM-DD").
// When empty, it defaults to today's local date.
func ParseDailyDate(raw string, now time.Time) (refYear int, month time.Month, day int, err error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return now.Year(), now.Month(), now.Day(), nil
	}

	if len(s) == 10 {
		t, parseErr := time.ParseInLocation("2006-01-02", s, now.Location())
		if parseErr != nil {
			return 0, 0, 0, fmt.Errorf("invalid --date %q (expected MM-DD or YYYY-MM-DD)", raw)
		}
		return t.Year(), t.Month(), t.Day(), nil
	}

	if len(s) == 5 {
		t, parseErr := time.ParseInLocation("2006-01-02", fmt.Sprintf("%d-%s", now.Year(), s), now.Location())
		if parseErr != nil {
			return 0, 0, 0, fmt.Errorf("invalid --date %q (expected MM-DD or YYYY-MM-DD)", raw)
		}
		return now.Year(), t.Month(), t.Day(), nil
	}

	return 0, 0, 0, fmt.Errorf("invalid --date %q (expected MM-DD or YYYY-MM-DD)", raw)
}

func (s *DailyService) GetDaily(ctx context.Context, refYear int, month time.Month, day int, loc *time.Location) (*model.DailyResult, error) {
	if loc == nil {
		loc = time.Local
	}

	type entityTrack struct {
		name       string
		detail     string
		firstPlay  time.Time
		totalPlays int
	}

	type yearAgg struct {
		plays       int
		trackCounts map[string]*struct {
			title  string
			artist string
			count  int
		}
	}

	tracks := make(map[string]*entityTrack)
	artists := make(map[string]*entityTrack)
	years := make(map[int]*yearAgg)

	err := s.repo.StreamAllScrobbles(ctx, func(row repository.DailyScrobbleRow) error {
		canonicalArtist := s.resolveArtist(row.RawArtist)
		canonicalTitle := s.resolveTrack(canonicalArtist, row.RawTitle)
		playedAt := time.Unix(row.PlayedAt, 0).In(loc)

		if canonicalArtist != "" {
			aKey := artistAliasKey(canonicalArtist)
			if a, ok := artists[aKey]; ok {
				a.totalPlays++
				if playedAt.Before(a.firstPlay) {
					a.firstPlay = playedAt
				}
			} else {
				artists[aKey] = &entityTrack{
					name:       canonicalArtist,
					firstPlay:  playedAt,
					totalPlays: 1,
				}
			}
		}

		if canonicalTitle != "" {
			tKey := aliasKey(canonicalArtist, canonicalTitle)
			if t, ok := tracks[tKey]; ok {
				t.totalPlays++
				if playedAt.Before(t.firstPlay) {
					t.firstPlay = playedAt
				}
			} else {
				tracks[tKey] = &entityTrack{
					name:       canonicalTitle,
					detail:     canonicalArtist,
					firstPlay:  playedAt,
					totalPlays: 1,
				}
			}
		}

		if playedAt.Month() == month && playedAt.Day() == day && playedAt.Year() < refYear {
			y := playedAt.Year()
			ya, ok := years[y]
			if !ok {
				ya = &yearAgg{
					trackCounts: make(map[string]*struct {
						title  string
						artist string
						count  int
					}),
				}
				years[y] = ya
			}
			ya.plays++
			if canonicalTitle != "" {
				tKey := aliasKey(canonicalArtist, canonicalTitle)
				if tc, exists := ya.trackCounts[tKey]; exists {
					tc.count++
				} else {
					ya.trackCounts[tKey] = &struct {
						title  string
						artist string
						count  int
					}{
						title:  canonicalTitle,
						artist: canonicalArtist,
						count:  1,
					}
				}
			}
		}

		return nil
	})
	if err != nil {
		return nil, err
	}

	res := &model.DailyResult{
		Month:   month,
		Day:     day,
		RefYear: refYear,
	}

	for _, t := range tracks {
		if t.firstPlay.Month() == month && t.firstPlay.Day() == day && t.firstPlay.Year() < refYear {
			res.TrackDiscoveries = append(res.TrackDiscoveries, model.DailyDiscovery{
				Name:       t.name,
				Detail:     t.detail,
				FirstPlay:  t.firstPlay,
				YearsAgo:   refYear - t.firstPlay.Year(),
				TotalPlays: t.totalPlays,
			})
		}
	}
	sort.Slice(res.TrackDiscoveries, func(i, j int) bool {
		if res.TrackDiscoveries[i].TotalPlays != res.TrackDiscoveries[j].TotalPlays {
			return res.TrackDiscoveries[i].TotalPlays > res.TrackDiscoveries[j].TotalPlays
		}
		return strings.ToLower(res.TrackDiscoveries[i].Name) < strings.ToLower(res.TrackDiscoveries[j].Name)
	})

	for _, a := range artists {
		if a.firstPlay.Month() == month && a.firstPlay.Day() == day && a.firstPlay.Year() < refYear {
			res.ArtistDiscoveries = append(res.ArtistDiscoveries, model.DailyDiscovery{
				Name:       a.name,
				FirstPlay:  a.firstPlay,
				YearsAgo:   refYear - a.firstPlay.Year(),
				TotalPlays: a.totalPlays,
			})
		}
	}
	sort.Slice(res.ArtistDiscoveries, func(i, j int) bool {
		if res.ArtistDiscoveries[i].TotalPlays != res.ArtistDiscoveries[j].TotalPlays {
			return res.ArtistDiscoveries[i].TotalPlays > res.ArtistDiscoveries[j].TotalPlays
		}
		return strings.ToLower(res.ArtistDiscoveries[i].Name) < strings.ToLower(res.ArtistDiscoveries[j].Name)
	})

	for year, ya := range years {
		var topTitle, topArtist string
		var topCount int
		for _, tc := range ya.trackCounts {
			if tc.count > topCount || (tc.count == topCount && strings.ToLower(tc.title) < strings.ToLower(topTitle)) {
				topTitle = tc.title
				topArtist = tc.artist
				topCount = tc.count
			}
		}
		res.Snapshots = append(res.Snapshots, model.DailyYearSnapshot{
			Year:      year,
			Plays:     ya.plays,
			TopTrack:  topTitle,
			TopArtist: topArtist,
			TopCount:  topCount,
		})
	}
	sort.Slice(res.Snapshots, func(i, j int) bool {
		return res.Snapshots[i].Year > res.Snapshots[j].Year
	})

	return res, nil
}

func (s *DailyService) resolveArtist(artist string) string {
	if s.alias != nil {
		return s.alias.ResolveArtistName(artist)
	}
	return strings.TrimSpace(artist)
}

func (s *DailyService) resolveTrack(artist, title string) string {
	if s.alias != nil {
		return s.alias.ResolveTrackTitle(artist, title)
	}
	return strings.TrimSpace(title)
}
