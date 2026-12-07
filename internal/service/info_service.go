package service

import (
	"context"
	"fmt"
	"strings"

	"github.com/mbagusaditya/scrobbles-cli/internal/model"
	"github.com/mbagusaditya/scrobbles-cli/internal/provider"
	"github.com/mbagusaditya/scrobbles-cli/internal/repository"
)

// InfoService combines public catalog metadata from a MetadataProvider with local listening statistics.
type InfoService struct {
	repo     repository.InfoRepository
	metadata provider.MetadataProvider
	alias    *AliasService
}

func NewInfoService(repo repository.InfoRepository, metadata provider.MetadataProvider, alias *AliasService) *InfoService {
	return &InfoService{
		repo:     repo,
		metadata: metadata,
		alias:    alias,
	}
}

// GetArtistInfo retrieves artist statistics across all artist alias variants enriched with public catalog metadata.
func (s *InfoService) GetArtistInfo(ctx context.Context, filter model.InfoFilter) (*model.EntityInfoResult, error) {
	rawArtist := strings.TrimSpace(filter.Query)
	if rawArtist == "" {
		return nil, fmt.Errorf("artist name cannot be empty")
	}

	canonicalArtist, artistVariants := s.expandArtistVariants(rawArtist)

	stat, err := s.repo.GetArtistPlayStats(ctx, artistVariants, filter.From, filter.To)
	if err != nil {
		return nil, err
	}

	res := buildBaseInfoResult("Artist", canonicalArtist, "", stat)

	if s.metadata != nil {
		if apiInfo, err := s.metadata.GetArtistInfo(ctx, canonicalArtist); err == nil {
			applyArtistMetadata(res, apiInfo)
		}
	}

	return res, nil
}

// GetTrackInfo retrieves track statistics and metadata, supporting artist + track alias expansion and artist detection.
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

	res := buildBaseInfoResult("Track", canonicalTitle, canonicalArtist, stat)

	if canonicalArtist != "" && s.metadata != nil {
		if apiInfo, err := s.metadata.GetTrackInfo(ctx, canonicalArtist, canonicalTitle); err == nil {
			applyTrackMetadata(res, apiInfo)
		}
	}

	return res, nil
}

// GetAlbumInfo retrieves album statistics across artist alias variants and public catalog metadata.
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

	res := buildBaseInfoResult("Album", albumName, canonicalArtist, stat)

	if canonicalArtist != "" && s.metadata != nil {
		if apiInfo, err := s.metadata.GetAlbumInfo(ctx, canonicalArtist, albumName); err == nil {
			applyAlbumMetadata(res, apiInfo)
		}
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

func buildBaseInfoResult(entityType, name, artist string, stat *repository.EntityPlayStats) *model.EntityInfoResult {
	var shareRatio float64
	if stat.TotalLibrary > 0 {
		shareRatio = (float64(stat.UserPlays) / float64(stat.TotalLibrary)) * 100.0
	}

	return &model.EntityInfoResult{
		Type:          entityType,
		Name:          name,
		Artist:        artist,
		UserPlaycount: stat.UserPlays,
		TotalLibrary:  stat.TotalLibrary,
		ShareRatio:    shareRatio,
		FirstHeard:    stat.FirstHeard,
		LastHeard:     stat.LastHeard,
	}
}

func applyArtistMetadata(res *model.EntityInfoResult, info model.ArtistInfo) {
	res.GlobalListeners = int(info.Listeners)
	res.GlobalPlaycount = int(info.Playcount)
	res.Tags = append(res.Tags, info.Tags...)
	res.BioOrSummary = cleanWikiSummary(info.Bio)
}

func applyTrackMetadata(res *model.EntityInfoResult, info model.TrackInfo) {
	res.GlobalListeners = int(info.Listeners)
	res.GlobalPlaycount = int(info.Playcount)
	res.DurationSec = int(info.DurationMs / 1000)
	res.Album = info.Album
	res.Tags = append(res.Tags, info.Tags...)
	res.BioOrSummary = cleanWikiSummary(info.Summary)
}

func applyAlbumMetadata(res *model.EntityInfoResult, info model.AlbumInfo) {
	res.GlobalListeners = int(info.Listeners)
	res.GlobalPlaycount = int(info.Playcount)
	res.Tags = append(res.Tags, info.Tags...)
	res.BioOrSummary = cleanWikiSummary(info.Summary)
}

func cleanWikiSummary(summary string) string {
	if idx := strings.Index(summary, "<a href"); idx != -1 {
		summary = summary[:idx]
	}
	return strings.TrimSpace(summary)
}
