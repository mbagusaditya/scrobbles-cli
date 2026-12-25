package service

import (
	"context"
	"fmt"
	"time"

	"github.com/mbagusaditya/scrobbles-cli/internal/model"
	"github.com/mbagusaditya/scrobbles-cli/internal/repository"
)

const (
	defaultReplicaBatchSize      = 500
	watermarkSafetyWindowSeconds = 86400 // 24 hours
)

// ReplicaService orchestrates bidirectional synchronization between local SQLite
// and Turso Cloud using Watermark, Full, Fingerprint-Diff Backfill + Scoped Master,
// or Aliases-Only strategies.
type ReplicaService struct {
	localRepo  *repository.ReplicaRepository
	remoteRepo *repository.ReplicaRepository
}

func NewReplicaService(localRepo, remoteRepo *repository.ReplicaRepository) *ReplicaService {
	return &ReplicaService{
		localRepo:  localRepo,
		remoteRepo: remoteRepo,
	}
}

// Push uploads missing or recent scrobbles and alias rules from local SQLite to Turso Cloud.
func (s *ReplicaService) Push(ctx context.Context, opts model.ReplicaOptions, onProgress func(model.ReplicaProgress)) (*model.ReplicaResult, error) {
	return s.transfer(ctx, model.DirectionPush, s.localRepo, s.remoteRepo, opts, onProgress)
}

// Pull downloads missing or recent scrobbles and alias rules from Turso Cloud to local SQLite.
func (s *ReplicaService) Pull(ctx context.Context, opts model.ReplicaOptions, onProgress func(model.ReplicaProgress)) (*model.ReplicaResult, error) {
	return s.transfer(ctx, model.DirectionPull, s.remoteRepo, s.localRepo, opts, onProgress)
}

// InspectDatabases retrieves entity counts and latest scrobble timestamps from both databases.
func (s *ReplicaService) InspectDatabases(ctx context.Context) (local, remote model.DBStatsSummary, err error) {
	local, err = s.localRepo.GetSummary(ctx)
	if err != nil {
		return local, remote, fmt.Errorf("failed to read local SQLite summary: %w", err)
	}
	remote, err = s.remoteRepo.GetSummary(ctx)
	if err != nil {
		return local, remote, fmt.Errorf("failed to read remote Turso summary: %w", err)
	}
	return local, remote, nil
}

func (s *ReplicaService) transfer(
	ctx context.Context,
	dir model.ReplicaDirection,
	src *repository.ReplicaRepository,
	dst *repository.ReplicaRepository,
	opts model.ReplicaOptions,
	onProgress func(model.ReplicaProgress),
) (*model.ReplicaResult, error) {
	start := time.Now()
	batchSize := opts.BatchSize
	if batchSize <= 0 {
		batchSize = defaultReplicaBatchSize
	}

	res := &model.ReplicaResult{Direction: dir}

	// Sync alias tables first so alias-only changes replicate even when no new scrobbles exist.
	if err := s.syncAliases(ctx, src, dst, res, onProgress); err != nil {
		return nil, err
	}

	// Short-circuit: when --aliases-only is set, do not touch scrobble_logs, artists, or tracks.
	if opts.AliasesOnly {
		res.Duration = time.Since(start)
		return res, nil
	}

	srcLogs, err := s.collectCandidateLogs(ctx, src, dst, opts, res, onProgress)
	if err != nil {
		return nil, err
	}

	// Short-circuit: if no candidate logs exist, skip touching master tables.
	if len(srcLogs) == 0 {
		res.Duration = time.Since(start)
		return res, nil
	}

	trackIDMap, err := s.syncScopedMaster(ctx, dir, src, dst, srcLogs, batchSize, opts, res, onProgress)
	if err != nil {
		return nil, err
	}

	insertedLogs, err := s.syncLogs(ctx, dst, srcLogs, trackIDMap, batchSize, onProgress)
	if err != nil {
		return nil, fmt.Errorf("failed to sync scrobble_logs: %w", err)
	}
	res.LogsProcessed = len(srcLogs)
	res.LogsInserted = insertedLogs
	res.Duration = time.Since(start)

	return res, nil
}

func (s *ReplicaService) collectCandidateLogs(
	ctx context.Context,
	src *repository.ReplicaRepository,
	dst *repository.ReplicaRepository,
	opts model.ReplicaOptions,
	res *model.ReplicaResult,
	onProgress func(model.ReplicaProgress),
) ([]model.ReplicaScrobbleLog, error) {
	if opts.Backfill {
		return s.collectBackfillLogs(ctx, src, dst, res, onProgress)
	}

	var minPlayedAt int64
	if !opts.Full {
		maxDstPlayed, err := dst.GetMaxPlayedAt(ctx)
		if err != nil {
			return nil, fmt.Errorf("failed to read destination watermark: %w", err)
		}
		if maxDstPlayed > watermarkSafetyWindowSeconds {
			minPlayedAt = maxDstPlayed - watermarkSafetyWindowSeconds
		}
	}

	logs, err := src.ListScrobbleLogsSince(ctx, minPlayedAt)
	if err != nil {
		return nil, fmt.Errorf("failed to read scrobble_logs from source: %w", err)
	}
	return logs, nil
}
