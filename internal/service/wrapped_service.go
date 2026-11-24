package service

import (
	"context"
	"time"

	"github.com/mbagusaditya/scrobbles-cli/internal/model"
	"github.com/mbagusaditya/scrobbles-cli/internal/repository"
)

const defaultWrappedLimit = 5

var shortMonthNames = [13]string{
	"", "Jan", "Feb", "Mar", "Apr", "Mei", "Jun",
	"Jul", "Agu", "Sep", "Okt", "Nov", "Des",
}

// WrappedService menyusun laporan retrospektif periodik (tahunan atau bulanan).
type WrappedService struct {
	statsRepo repository.StatsRepository
	statsSvc  *StatsService
	topSvc    *TopService
	alias     *AliasService
}

func NewWrappedService(
	statsRepo repository.StatsRepository,
	statsSvc *StatsService,
	topSvc *TopService,
	alias *AliasService,
) *WrappedService {
	return &WrappedService{
		statsRepo: statsRepo,
		statsSvc:  statsSvc,
		topSvc:    topSvc,
		alias:     alias,
	}
}

func (s *WrappedService) Generate(ctx context.Context, filter model.WrappedFilter) (*model.WrappedReport, error) {
	limit := filter.Limit
	if limit <= 0 {
		limit = defaultWrappedLimit
	}

	// 1. Ambil statistik agregat dasar (total scrobble, durasi aktual, peak day/hour, repeat ratio)
	statsRes, err := s.statsSvc.GetStats(ctx, model.StatsFilter{
		From: filter.From,
		To:   filter.To,
	})
	if err != nil {
		return nil, err
	}

	report := &model.WrappedReport{
		PeriodLabel: filter.PeriodLabel,
		IsMonthly:   filter.IsMonthly,
		Stats:       statsRes,
	}

	if statsRes.TotalScrobbles == 0 {
		return report, nil
	}

	// 2. Ambil Top N Artists, Tracks, dan Albums melalui TopService (alias-aware)
	topFilter := model.TopFilter{
		From:  filter.From,
		To:    filter.To,
		Limit: limit,
	}

	rawArtists, err := s.topSvc.GetTopArtists(ctx, topFilter)
	if err != nil {
		return nil, err
	}
	rawTracks, err := s.topSvc.GetTopTracks(ctx, topFilter)
	if err != nil {
		return nil, err
	}
	rawAlbums, err := s.topSvc.GetTopAlbums(ctx, topFilter)
	if err != nil {
		return nil, err
	}

	totalFloat := float64(statsRes.TotalScrobbles)
	report.TopArtists = attachSharePct(rawArtists, totalFloat)
	report.TopTracks = attachSharePct(rawTracks, totalFloat)
	report.TopAlbums = attachSharePct(rawAlbums, totalFloat)

	if len(report.TopArtists) > 0 {
		report.TopArtistShare = report.TopArtists[0]
	}

	// 3. Single-pass streaming untuk menghitung tren bulanan & rekor single-day binge
	var monthCounts [13]int
	type dayTrackKey struct {
		date   string
		artist string
		title  string
	}
	dayTrackCounts := make(map[dayTrackKey]int)
	dayTrackDisplay := make(map[dayTrackKey][2]string) // [artist, canonicalTitle]

	err = s.statsRepo.StreamScrobbleRows(ctx, filter.From, filter.To, func(row repository.ScrobbleStatRow) error {
		t := time.Unix(row.PlayedAt, 0).Local()
		if !filter.IsMonthly {
			monthCounts[int(t.Month())]++
		}

		canonicalTitle := s.alias.ResolveTrackTitle(row.RawArtist, row.RawTitle)
		k := dayTrackKey{
			date:   t.Format("2006-01-02"),
			artist: normalizeKey(row.RawArtist),
			title:  normalizeKey(canonicalTitle),
		}
		dayTrackCounts[k]++
		if _, exists := dayTrackDisplay[k]; !exists {
			dayTrackDisplay[k] = [2]string{row.RawArtist, canonicalTitle}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	// Cari single-day binge tertinggi
	var bestBingeKey dayTrackKey
	var bestBingeCount int
	for k, c := range dayTrackCounts {
		if c > bestBingeCount {
			bestBingeKey, bestBingeCount = k, c
		}
	}
	if bestBingeCount > 0 {
		disp := dayTrackDisplay[bestBingeKey]
		report.SingleDayBinge = model.BingeRecord{
			Artist: disp[0],
			Title:  disp[1],
			Date:   bestBingeKey.date,
			Count:  bestBingeCount,
		}
	}

	// Susun MonthlyTrend (Jan..Des) khusus mode tahunan
	if !filter.IsMonthly {
		trend := make([]model.MonthlyBucket, 0, 12)
		for m := 1; m <= 12; m++ {
			trend = append(trend, model.MonthlyBucket{
				Month: m,
				Label: shortMonthNames[m],
				Count: monthCounts[m],
			})
		}
		report.MonthlyTrend = trend
	}

	return report, nil
}

func attachSharePct(items []model.TopItem, totalScrobbles float64) []model.RankedShareItem {
	res := make([]model.RankedShareItem, 0, len(items))
	for _, it := range items {
		var pct float64
		if totalScrobbles > 0 {
			pct = (float64(it.Count) / totalScrobbles) * 100.0
		}
		res = append(res, model.RankedShareItem{
			Name:     it.Name,
			Detail:   it.Detail,
			Count:    it.Count,
			SharePct: pct,
		})
	}
	return res
}
