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

// GetArtistInfo retrieves artist statistics from the local repository enriched with public catalog metadata.
func (s *InfoService) GetArtistInfo(ctx context.Context, filter model.InfoFilter) (*model.EntityInfoResult, error) {
	artistName := strings.TrimSpace(filter.Query)
	if artistName == "" {
		return nil, fmt.Errorf("artist name cannot be empty")
	}

	stat, err := s.repo.GetArtistPlayStats(ctx, artistName, filter.From, filter.To)
	if err != nil {
		return nil, err
	}

	res := buildBaseInfoResult("Artist", artistName, "", stat)

	if s.metadata != nil {
		if apiInfo, err := s.metadata.GetArtistInfo(ctx, artistName); err == nil {
			applyArtistMetadata(res, apiInfo)
		}
	}

	return res, nil
}

// GetTrackInfo retrieves track statistics and metadata, supporting alias expansion and automatic artist detection.
func (s *InfoService) GetTrackInfo(ctx context.Context, filter model.InfoFilter) (*model.EntityInfoResult, error) {
	rawQuery := strings.TrimSpace(filter.Query)
	artistName := strings.TrimSpace(filter.Artist)

	if rawQuery == "" {
		return nil, fmt.Errorf("track name cannot be empty")
	}

	canonicalTitle, titleVariants := s.expandTrackVariants(artistName, rawQuery)

	if artistName == "" {
		candidates, err := s.repo.FindArtistsByTrackTitles(ctx, titleVariants)
		if err != nil {
			return nil, err
		}
		detected, err := pickSingleArtist("track", canonicalTitle, candidates)
		if err != nil {
			return nil, err
		}
		artistName = detected

		if artistName != "" {
			canonicalTitle, titleVariants = s.expandTrackVariants(artistName, rawQuery)
		}
	}

	stat, err := s.repo.GetTrackPlayStats(ctx, artistName, titleVariants, filter.From, filter.To)
	if err != nil {
		return nil, err
	}

	res := buildBaseInfoResult("Track", canonicalTitle, artistName, stat)

	if artistName != "" && s.metadata != nil {
		if apiInfo, err := s.metadata.GetTrackInfo(ctx, artistName, canonicalTitle); err == nil {
			applyTrackMetadata(res, apiInfo)
		}
	}

	return res, nil
}

// GetAlbumInfo retrieves album statistics and public catalog metadata.
func (s *InfoService) GetAlbumInfo(ctx context.Context, filter model.InfoFilter) (*model.EntityInfoResult, error) {
	albumName := strings.TrimSpace(filter.Query)
	artistName := strings.TrimSpace(filter.Artist)

	if albumName == "" {
		return nil, fmt.Errorf("album name cannot be empty")
	}

	if artistName == "" {
		candidates, err := s.repo.FindArtistsByAlbum(ctx, albumName)
		if err != nil {
			return nil, err
		}
		detected, err := pickSingleArtist("album", albumName, candidates)
		if err != nil {
			return nil, err
		}
		artistName = detected
	}

	stat, err := s.repo.GetAlbumPlayStats(ctx, artistName, albumName, filter.From, filter.To)
	if err != nil {
		return nil, err
	}

	res := buildBaseInfoResult("Album", albumName, artistName, stat)

	if artistName != "" && s.metadata != nil {
		if apiInfo, err := s.metadata.GetAlbumInfo(ctx, artistName, albumName); err == nil {
			applyAlbumMetadata(res, apiInfo)
		}
	}

	return res, nil
}

func (s *InfoService) expandTrackVariants(artist, title string) (string, []string) {
	if s.alias != nil {
		return s.alias.ExpandTrackTitles(artist, title)
	}
	clean := strings.TrimSpace(title)
	return clean, []string{clean}
}

func pickSingleArtist(entityLabel, entityName string, candidates []string) (string, error) {
	if len(candidates) == 0 {
		return "", nil
	}
	if len(candidates) > 1 {
		return "", fmt.Errorf("found %d different artists for %s %q (%s); please specify one using --artist",
			len(candidates), entityLabel, entityName, strings.Join(candidates, ", "))
	}
	return candidates[0], nil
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
