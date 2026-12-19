package service

import (
	"context"
	"fmt"

	"github.com/mbagusaditya/scrobbles-cli/internal/model"
	"github.com/mbagusaditya/scrobbles-cli/internal/repository"
)

// PruneService coordinates dry-run inspection and transactional removal of orphan records.
type PruneService struct {
	repo repository.PruneRepository
}

func NewPruneService(repo repository.PruneRepository) *PruneService {
	return &PruneService{repo: repo}
}

func (s *PruneService) Inspect(ctx context.Context, opts model.PruneOptions) (*model.PruneReport, error) {
	if opts.TracksOnly && opts.ArtistsOnly {
		return nil, fmt.Errorf("--tracks-only and --artists-only cannot be used together")
	}

	report := &model.PruneReport{}

	if !opts.ArtistsOnly {
		tracks, err := s.repo.FindOrphanTracks(ctx)
		if err != nil {
			return nil, err
		}
		report.Tracks = tracks
	}

	if !opts.TracksOnly {
		includeCascade := !opts.ArtistsOnly
		artists, err := s.repo.FindOrphanArtists(ctx, includeCascade)
		if err != nil {
			return nil, err
		}
		report.Artists = artists
	}

	return report, nil
}

func (s *PruneService) Apply(ctx context.Context, opts model.PruneOptions) (*model.PruneReport, error) {
	report, err := s.Inspect(ctx, opts)
	if err != nil {
		return nil, err
	}
	if report.Total() == 0 {
		return report, nil
	}

	deletedTracks, deletedArtists, err := s.repo.DeleteOrphans(ctx, opts.TracksOnly, opts.ArtistsOnly)
	if err != nil {
		return nil, err
	}

	report.DeletedTracks = deletedTracks
	report.DeletedArtists = deletedArtists
	report.Applied = true
	return report, nil
}
