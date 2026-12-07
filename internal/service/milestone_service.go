package service

import (
	"context"
	"fmt"

	"github.com/mbagusaditya/scrobbles-cli/internal/model"
	"github.com/mbagusaditya/scrobbles-cli/internal/repository"
)

const DefaultMilestoneStep int64 = 1000

// MilestoneService computes chronological scrobble milestones and resolves canonical artist and track names.
type MilestoneService struct {
	repo  repository.MilestoneRepository
	alias *AliasService
}

func NewMilestoneService(repo repository.MilestoneRepository, alias *AliasService) *MilestoneService {
	return &MilestoneService{
		repo:  repo,
		alias: alias,
	}
}

// GetMilestones returns all chronological milestones from step up to total scrobbles in increments of step.
// Step must be a positive multiple of 100.
func (s *MilestoneService) GetMilestones(ctx context.Context, step int64) (*model.MilestoneReport, error) {
	if step <= 0 {
		step = DefaultMilestoneStep
	}
	if step%100 != 0 {
		return nil, fmt.Errorf("invalid --step %d: step must be a positive multiple of 100 (e.g. 100, 500, 1000)", step)
	}

	total, err := s.repo.CountTotalScrobbles(ctx)
	if err != nil {
		return nil, err
	}

	report := &model.MilestoneReport{
		TotalScrobbles: total,
		Step:           step,
	}
	if total < step {
		return report, nil
	}

	capacity := int(total / step)
	report.Entries = make([]model.MilestoneEntry, 0, capacity)

	for pos := step; pos <= total; pos += step {
		entry, err := s.repo.GetScrobbleAtPosition(ctx, pos)
		if err != nil {
			return nil, err
		}
		if entry == nil {
			break
		}
		if s.alias != nil {
			entry.Artist = s.alias.ResolveArtistName(entry.Artist)
			entry.Title = s.alias.ResolveTrackTitle(entry.Artist, entry.Title)
		}
		report.Entries = append(report.Entries, *entry)
	}

	return report, nil
}

// GetMilestoneAt returns the exact N-th chronological scrobble (1-based).
func (s *MilestoneService) GetMilestoneAt(ctx context.Context, position int64) (*model.MilestoneEntry, int64, error) {
	if position < 1 {
		return nil, 0, fmt.Errorf("invalid --at %d: position must be at least 1", position)
	}

	total, err := s.repo.CountTotalScrobbles(ctx)
	if err != nil {
		return nil, 0, err
	}
	if position > total {
		return nil, total, nil
	}

	entry, err := s.repo.GetScrobbleAtPosition(ctx, position)
	if err != nil {
		return nil, total, err
	}
	if entry != nil && s.alias != nil {
		entry.Artist = s.alias.ResolveArtistName(entry.Artist)
		entry.Title = s.alias.ResolveTrackTitle(entry.Artist, entry.Title)
	}

	return entry, total, nil
}
