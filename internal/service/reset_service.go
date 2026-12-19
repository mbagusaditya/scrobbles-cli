package service

import (
	"context"

	"github.com/mbagusaditya/scrobbles-cli/internal/model"
	"github.com/mbagusaditya/scrobbles-cli/internal/repository"
)

// ResetService orchestrates safe single-target inspection, backup, wipe, and compaction.
type ResetService struct {
	repo repository.ResetRepository
}

func NewResetService(repo repository.ResetRepository) *ResetService {
	return &ResetService{repo: repo}
}

func (s *ResetService) Inspect(ctx context.Context, target model.ResetTarget) (*model.ResetReport, error) {
	counts, err := s.repo.InspectCounts(ctx)
	if err != nil {
		return nil, err
	}
	return &model.ResetReport{
		Target: target,
		Before: counts,
	}, nil
}

func (s *ResetService) Apply(ctx context.Context, opts model.ResetOptions, backupPath string) (*model.ResetReport, error) {
	before, err := s.repo.InspectCounts(ctx)
	if err != nil {
		return nil, err
	}

	report := &model.ResetReport{
		Target: opts.Target,
		Before: before,
	}

	if before.TotalToDelete(opts.WithAliases) == 0 {
		return report, nil
	}

	if opts.Target == model.ResetTargetLocal && backupPath != "" {
		if err := s.repo.Backup(ctx, backupPath); err != nil {
			return nil, err
		}
		report.BackupPath = backupPath
	}

	deleted, err := s.repo.Wipe(ctx, opts.WithAliases)
	if err != nil {
		return nil, err
	}

	if opts.Target == model.ResetTargetLocal {
		if err := s.repo.Vacuum(ctx); err != nil {
			return nil, err
		}
	}

	report.Deleted = deleted
	report.Applied = true
	return report, nil
}
