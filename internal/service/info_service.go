package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/mbagusaditya/scrobbles-cli/internal/model"
	"github.com/mbagusaditya/scrobbles-cli/internal/repository"
)

// InfoService builds 100% local-first entity profiles from SQLite master tables and listening history.
type InfoService struct {
	repo  repository.InfoRepository
	alias *AliasService
}

func NewInfoService(repo repository.InfoRepository, alias *AliasService) *InfoService {
	return &InfoService{
		repo:  repo,
		alias: alias,
	}
}

// GetArtistInfo retrieves local artist metadata and listening statistics across all artist alias variants.
func (s *InfoService) GetArtistInfo(ctx context.Context, filter model.InfoFilter) (*model.EntityInfoResult, error) {
	rawArtist := strings.TrimSpace(filter.Query)
	if rawArtist == "" {
		return nil, fmt.Errorf("artist name cannot be empty")
	}

	canonicalArtist, artistVariants := s.expandArtistVariants(rawArtist)

	stat, pt, err := s.repo.GetArtistStatsWithPlaytime(ctx, artistVariants, filter.From, filter.To)
	if err != nil {
		return nil, err
	}

	res := buildBaseInfoResult("Artist", canonicalArtist, "", stat, filterAliases(canonicalArtist, artistVariants))

	if meta, err := s.repo.GetLocalArtistMetadata(ctx, artistVariants); err == nil && meta != nil {
		res.MBID = meta.MBID
		res.ImageURL = meta.ImageURL
	}

	if res.UserPlaycount > 0 {
		if pt != nil {
			res.TotalPlaytimeSec = pt.TotalPlaytimeSec
			res.PlaytimeTracksWithDur = pt.TracksWithDur
			res.PlaytimeTracksTotal = pt.TracksTotal
		}
		if rnk, err := s.repo.GetArtistRankOverall(ctx, artistVariants, filter.From, filter.To); err == nil {
			res.RankOverall = rnk
		}
	}

	return res, nil
}

// GetTrackInfo retrieves local track metadata and listening statistics with artist/track alias expansion.
func (s *InfoService) GetTrackInfo(ctx context.Context, filter model.InfoFilter) (*model.EntityInfoResult, error) {
	rawQuery := strings.TrimSpace(filter.Query)
	rawArtist := strings.TrimSpace(filter.Artist)

	if rawQuery == "" {
		return nil, fmt.Errorf("track name cannot be empty")
	}

	canonicalArtist, artistVariants := s.expandArtistVariants(rawArtist)
	canonicalTitle, titleVariants := s.expandTrackVariants(canonicalArtist, rawQuery)

	if canonicalArtist == "" {
		candidates, err := s.repo.FindArtistsByTrackTitles(ctx, titleVariants)
		if err != nil {
			return nil, err
		}
		detected, err := s.pickSingleCanonicalArtist("track", canonicalTitle, candidates)
		if err != nil {
			return nil, err
		}
		if detected != "" {
			canonicalArtist, artistVariants = s.expandArtistVariants(detected)
			canonicalTitle, titleVariants = s.expandTrackVariants(canonicalArtist, rawQuery)
		}
	}

	stat, err := s.repo.GetTrackPlayStats(ctx, artistVariants, titleVariants, filter.From, filter.To)
	if err != nil {
		return nil, err
	}

	res := buildBaseInfoResult("Track", canonicalTitle, canonicalArtist, stat, filterAliases(canonicalTitle, titleVariants))

	if meta, err := s.repo.GetLocalTrackMetadata(ctx, artistVariants, titleVariants); err == nil && meta != nil {
		res.Album = meta.AlbumName
		res.CoverURL = meta.CoverURL
		if meta.DurationMs > 0 {
			res.DurationSec = int(meta.DurationMs / 1000)
			if res.UserPlaycount > 0 {
				res.TotalPlaytimeSec = int64(res.UserPlaycount) * int64(res.DurationSec)
			}
		}
	}

	if res.UserPlaycount > 0 {
		if rnk, err := s.repo.GetTrackRankOverall(ctx, artistVariants, titleVariants, filter.From, filter.To); err == nil {
			res.RankOverall = rnk
		}
		if rnkArtist, err := s.repo.GetTrackRankInArtist(ctx, artistVariants, titleVariants, filter.From, filter.To); err == nil {
			res.RankInArtist = rnkArtist
		}
	}

	return res, nil
}

// GetAlbumInfo retrieves local album metadata and listening statistics across artist alias variants.
func (s *InfoService) GetAlbumInfo(ctx context.Context, filter model.InfoFilter) (*model.EntityInfoResult, error) {
	albumName := strings.TrimSpace(filter.Query)
	rawArtist := strings.TrimSpace(filter.Artist)

	if albumName == "" {
		return nil, fmt.Errorf("album name cannot be empty")
	}

	canonicalArtist, artistVariants := s.expandArtistVariants(rawArtist)

	if canonicalArtist == "" {
		candidates, err := s.repo.FindArtistsByAlbum(ctx, albumName)
		if err != nil {
			return nil, err
		}
		detected, err := s.pickSingleCanonicalArtist("album", albumName, candidates)
		if err != nil {
			return nil, err
		}
		if detected != "" {
			canonicalArtist, artistVariants = s.expandArtistVariants(detected)
		}
	}

	stat, err := s.repo.GetAlbumPlayStats(ctx, artistVariants, albumName, filter.From, filter.To)
	if err != nil {
		return nil, err
	}

	res := buildBaseInfoResult("Album", albumName, canonicalArtist, stat, filterAliases(canonicalArtist, artistVariants))

	if meta, err := s.repo.GetLocalAlbumMetadata(ctx, artistVariants, albumName); err == nil && meta != nil {
		res.CoverURL = meta.CoverURL
	}

	return res, nil
}

func (s *InfoService) expandArtistVariants(artist string) (string, []string) {
	clean := strings.TrimSpace(artist)
	if clean == "" {
		return "", nil
	}
	if s.alias != nil {
		return s.alias.ExpandArtistNames(clean)
	}
	return clean, []string{clean}
}

func (s *InfoService) expandTrackVariants(artist, title string) (string, []string) {
	if s.alias != nil {
		return s.alias.ExpandTrackTitles(artist, title)
	}
	clean := strings.TrimSpace(title)
	return clean, []string{clean}
}

func (s *InfoService) pickSingleCanonicalArtist(entityLabel, entityName string, rawCandidates []string) (string, error) {
	if len(rawCandidates) == 0 {
		return "", nil
	}

	seen := make(map[string]struct{}, len(rawCandidates))
	canonicalCandidates := make([]string, 0, len(rawCandidates))
	for _, raw := range rawCandidates {
		canon := strings.TrimSpace(raw)
		if s.alias != nil {
			canon = s.alias.ResolveArtistName(canon)
		}
		key := artistAliasKey(canon)
		if key == "" {
			continue
		}
		if _, exists := seen[key]; !exists {
			seen[key] = struct{}{}
			canonicalCandidates = append(canonicalCandidates, canon)
		}
	}

	if len(canonicalCandidates) == 0 {
		return "", nil
	}
	if len(canonicalCandidates) > 1 {
		return "", fmt.Errorf("found %d different artists for %s %q (%s); please specify one using --artist",
			len(canonicalCandidates), entityLabel, entityName, strings.Join(canonicalCandidates, ", "))
	}
	return canonicalCandidates[0], nil
}

func buildBaseInfoResult(entityType, name, artist string, stat *repository.EntityPlayStats, aliases []string) *model.EntityInfoResult {
	var shareRatio float64
	if stat.TotalLibrary > 0 {
		shareRatio = (float64(stat.UserPlays) / float64(stat.TotalLibrary)) * 100.0
	}

	avgInterval, ratio, score := computeNormalizedOverdue(stat.FirstHeard, stat.LastHeard, time.Now(), stat.UserPlays)

	return &model.EntityInfoResult{
		Type:            entityType,
		Name:            name,
		Artist:          artist,
		UserPlaycount:   stat.UserPlays,
		TotalLibrary:    stat.TotalLibrary,
		ShareRatio:      shareRatio,
		ActiveDays:      stat.ActiveDays,
		ResolvedCount:   stat.ResolvedCount,
		UnresolvedCount: stat.UnresolvedCount,
		FirstHeard:      stat.FirstHeard,
		LastHeard:       stat.LastHeard,
		AliasVariants:   aliases,
		AvgIntervalDays: avgInterval,
		OverdueRatio:    ratio,
		OverdueScore:    score,
	}
}

func filterAliases(canonical string, variants []string) []string {
	var aliases []string
	for _, v := range variants {
		if !strings.EqualFold(v, canonical) {
			aliases = append(aliases, v)
		}
	}
	return aliases
}
