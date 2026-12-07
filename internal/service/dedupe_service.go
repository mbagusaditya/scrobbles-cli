package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/mbagusaditya/scrobbles-cli/internal/model"
	"github.com/mbagusaditya/scrobbles-cli/internal/repository"
)

const DefaultDedupeWindow = 30 * time.Second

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

// Run scans scrobble_logs in chronological order, groups duplicates within opts.Window
// using canonical artist names and track titles, and deletes duplicate rows when opts.Apply is true.
func (s *DedupeService) Run(ctx context.Context, opts model.DedupeOptions) (*model.DedupeResult, error) {
	if opts.Window < 0 {
		return nil, fmt.Errorf("deduplication window cannot be negative")
	}

	windowSec := int64(opts.Window.Seconds())

	result := &model.DedupeResult{
		Applied: opts.Apply,
		Window:  opts.Window,
	}

	latestByTrack := make(map[string]activeTrackBucket)
	var duplicateIDs []string

	err := s.repo.StreamOrderedScrobbles(ctx, func(rec model.DedupeRecord) error {
		result.TotalScanned++

		canonicalArtist := strings.TrimSpace(rec.RawArtist)
		canonicalTitle := strings.TrimSpace(rec.RawTitle)
		if s.alias != nil {
			canonicalArtist = s.alias.ResolveArtistName(canonicalArtist)
			canonicalTitle = s.alias.ResolveTrackTitle(canonicalArtist, canonicalTitle)
		}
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
