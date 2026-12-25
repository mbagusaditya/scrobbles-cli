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
	DefaultDedupeWindow  = 30 * time.Second
	MinDedupeIDPrefixLen = 6
)

// DedupeService detects and optionally removes duplicate scrobble logs caused by
// artist/track alias variants or cross-provider timestamp drift.
type DedupeService struct {
	repo  repository.DedupeRepository
	alias *AliasService
}

func NewDedupeService(repo repository.DedupeRepository, alias *AliasService) *DedupeService {
	return &DedupeService{
		repo:  repo,
		alias: alias,
	}
}

type activeTrackBucket struct {
	clusterIdx int
	anchorTS   int64
}

// Run either deletes/inspects specific rows by ID prefix (when opts.IDs is set)
// or scans scrobble_logs in chronological order, groups duplicates within opts.Window
// using canonical artist names and track titles, and deletes duplicate rows when opts.Apply is true.
func (s *DedupeService) Run(ctx context.Context, opts model.DedupeOptions) (*model.DedupeResult, error) {
	if len(opts.IDs) > 0 {
		return s.runByIDs(ctx, opts)
	}

	if opts.Window < 0 {
		return nil, fmt.Errorf("deduplication window cannot be negative")
	}

	windowSec := int64(opts.Window.Seconds())

	var fromTS, toTS int64
	hasFrom := opts.From != nil
	hasTo := opts.To != nil
	if hasFrom {
		fromTS = opts.From.Unix()
	}
	if hasTo {
		toTS = opts.To.Unix()
	}

	filterArtist := strings.TrimSpace(opts.Artist)
	filterTitle := strings.TrimSpace(opts.Title)
	if s.alias != nil {
		if filterArtist != "" {
			filterArtist = s.alias.ResolveArtistName(filterArtist)
		}
		if filterTitle != "" && filterArtist != "" {
			filterTitle = s.alias.ResolveTrackTitle(filterArtist, filterTitle)
		}
	}
	filterArtistLower := strings.ToLower(filterArtist)
	filterTitleLower := strings.ToLower(filterTitle)

	result := &model.DedupeResult{
		Applied: opts.Apply,
		Window:  opts.Window,
	}

	latestByTrack := make(map[string]activeTrackBucket)
	var duplicateIDs []string

	err := s.repo.StreamOrderedScrobbles(ctx, func(rec model.DedupeRecord) error {
		if hasFrom && rec.PlayedAt < fromTS {
			return nil
		}
		if hasTo && rec.PlayedAt > toTS {
			return nil
		}

		canonicalArtist := strings.TrimSpace(rec.RawArtist)
		canonicalTitle := strings.TrimSpace(rec.RawTitle)
		if s.alias != nil {
			canonicalArtist = s.alias.ResolveArtistName(canonicalArtist)
			canonicalTitle = s.alias.ResolveTrackTitle(canonicalArtist, canonicalTitle)
		}

		if filterArtistLower != "" &&
			!strings.EqualFold(canonicalArtist, filterArtistLower) &&
			!strings.EqualFold(strings.TrimSpace(rec.RawArtist), filterArtistLower) {
			return nil
		}
		if filterTitleLower != "" &&
			!strings.EqualFold(canonicalTitle, filterTitleLower) &&
			!strings.EqualFold(strings.TrimSpace(rec.RawTitle), filterTitleLower) {
			return nil
		}

		result.TotalScanned++
		key := aliasKey(canonicalArtist, canonicalTitle)

		bucket, exists := latestByTrack[key]
		if exists && (rec.PlayedAt-bucket.anchorTS) <= windowSec {
			cluster := &result.Clusters[bucket.clusterIdx]
			drift := rec.PlayedAt - cluster.Kept.PlayedAt
			if drift > cluster.MaxDriftSeconds {
				cluster.MaxDriftSeconds = drift
			}

			if recordRichnessScore(rec) > recordRichnessScore(cluster.Kept) {
				duplicateIDs = append(duplicateIDs, cluster.Kept.ID)
				cluster.Duplicates = append(cluster.Duplicates, cluster.Kept)
				cluster.Kept = rec
			} else {
				duplicateIDs = append(duplicateIDs, rec.ID)
				cluster.Duplicates = append(cluster.Duplicates, rec)
			}

			result.DuplicateCount++
			bucket.anchorTS = rec.PlayedAt
			latestByTrack[key] = bucket
			return nil
		}

		clusterIdx := len(result.Clusters)
		result.Clusters = append(result.Clusters, model.DedupeCluster{
			Artist:         canonicalArtist,
			CanonicalTitle: canonicalTitle,
			Kept:           rec,
		})
		latestByTrack[key] = activeTrackBucket{
			clusterIdx: clusterIdx,
			anchorTS:   rec.PlayedAt,
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	matchedClusters := make([]model.DedupeCluster, 0, result.DuplicateCount)
	for _, c := range result.Clusters {
		if len(c.Duplicates) > 0 {
			matchedClusters = append(matchedClusters, c)
		}
	}
	result.Clusters = matchedClusters

	if opts.Apply && len(duplicateIDs) > 0 {
		deleted, err := s.repo.DeleteByIDs(ctx, duplicateIDs)
		if err != nil {
			return result, err
		}
		result.DeletedCount = deleted
	}

	return result, nil
}

func (s *DedupeService) runByIDs(ctx context.Context, opts model.DedupeOptions) (*model.DedupeResult, error) {
	prefixes := make([]string, 0, len(opts.IDs))
	for _, raw := range opts.IDs {
		p := strings.TrimSpace(raw)
		if p == "" {
			continue
		}
		if len(p) < MinDedupeIDPrefixLen {
			return nil, fmt.Errorf("ID prefix %q is too short (minimum %d characters)", p, MinDedupeIDPrefixLen)
		}
		prefixes = append(prefixes, p)
	}
	if len(prefixes) == 0 {
		return nil, fmt.Errorf("--ids must contain at least one valid ID or prefix")
	}

	matched, err := s.repo.FindByIDPrefixes(ctx, prefixes)
	if err != nil {
		return nil, err
	}

	result := &model.DedupeResult{
		Applied:        opts.Apply,
		MatchedRecords: matched,
		DuplicateCount: len(matched),
	}

	if opts.Apply && len(matched) > 0 {
		idsToDelete := make([]string, len(matched))
		for i, rec := range matched {
			idsToDelete[i] = rec.ID
		}
		deleted, err := s.repo.DeleteByIDs(ctx, idsToDelete)
		if err != nil {
			return result, err
		}
		result.DeletedCount = deleted
	}

	return result, nil
}

func recordRichnessScore(rec model.DedupeRecord) int {
	score := 0
	if strings.TrimSpace(rec.TrackID) != "" {
		score += 2
	}
	if strings.TrimSpace(rec.RawAlbum) != "" {
		score += 1
	}
	return score
}
