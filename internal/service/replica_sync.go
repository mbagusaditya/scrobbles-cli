package service

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/mbagusaditya/scrobbles-cli/internal/model"
	"github.com/mbagusaditya/scrobbles-cli/internal/repository"
)

func (s *ReplicaService) collectBackfillLogs(
	ctx context.Context,
	src *repository.ReplicaRepository,
	dst *repository.ReplicaRepository,
	res *model.ReplicaResult,
	onProgress func(model.ReplicaProgress),
) ([]model.ReplicaScrobbleLog, error) {
	srcFingerprints, err := src.ListScrobbleFingerprints(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to read source fingerprints: %w", err)
	}

	dstFingerprints, err := dst.ListScrobbleFingerprints(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to read destination fingerprints: %w", err)
	}

	dstSet := make(map[model.ScrobbleFingerprint]struct{}, len(dstFingerprints))
	for _, fp := range dstFingerprints {
		dstSet[fp] = struct{}{}
	}

	var missing []model.ScrobbleFingerprint
	for _, fp := range srcFingerprints {
		if _, exists := dstSet[fp]; !exists {
			missing = append(missing, fp)
		}
	}

	res.MissingDetected = len(missing)
	if onProgress != nil {
		onProgress(model.ReplicaProgress{
			Stage:     "fingerprints",
			Processed: len(missing),
			Total:     len(srcFingerprints),
		})
	}

	if len(missing) == 0 {
		return nil, nil
	}

	sort.Slice(missing, func(i, j int) bool {
		return missing[i].PlayedAt < missing[j].PlayedAt
	})

	logs, err := src.ListScrobbleLogsByFingerprints(ctx, missing)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch missing scrobble rows: %w", err)
	}
	return logs, nil
}

func (s *ReplicaService) syncScopedMaster(
	ctx context.Context,
	dir model.ReplicaDirection,
	src *repository.ReplicaRepository,
	dst *repository.ReplicaRepository,
	srcLogs []model.ReplicaScrobbleLog,
	batchSize int,
	opts model.ReplicaOptions,
	res *model.ReplicaResult,
	onProgress func(model.ReplicaProgress),
) (map[string]string, error) {
	trackIDSet := make(map[string]struct{})
	for _, l := range srcLogs {
		if l.TrackID != "" {
			trackIDSet[l.TrackID] = struct{}{}
		}
	}

	srcTracks, err := src.ListTracksByIDs(ctx, keysOfSet(trackIDSet))
	if err != nil {
		return nil, fmt.Errorf("failed to read referenced tracks from source: %w", err)
	}

	artistIDSet := make(map[string]struct{}, len(srcTracks))
	for _, t := range srcTracks {
		if t.ArtistID != "" {
			artistIDSet[t.ArtistID] = struct{}{}
		}
	}

	srcArtists, err := src.ListArtistsByIDs(ctx, keysOfSet(artistIDSet))
	if err != nil {
		return nil, fmt.Errorf("failed to read referenced artists from source: %w", err)
	}

	artistIDMap, insertedArtists, err := s.syncScopedArtists(ctx, dst, srcArtists, batchSize, onProgress)
	if err != nil {
		return nil, fmt.Errorf("failed to sync artists: %w", err)
	}
	res.ArtistsProcessed = len(srcArtists)
	res.ArtistsInserted = insertedArtists

	overwriteDuration := (dir == model.DirectionPush && !opts.WithoutDurations) ||
		(dir == model.DirectionPull && opts.WithDurations)

	trackIDMap, insertedTracks, skippedDurations, err := s.syncScopedTracks(ctx, dir, dst, srcTracks, artistIDMap, batchSize, overwriteDuration, onProgress)
	if err != nil {
		return nil, fmt.Errorf("failed to sync tracks: %w", err)
	}
	res.TracksProcessed = len(srcTracks)
	res.TracksInserted = insertedTracks
	res.DurationsSkipped = skippedDurations

	return trackIDMap, nil
}

func (s *ReplicaService) syncScopedArtists(
	ctx context.Context,
	dst *repository.ReplicaRepository,
	srcArtists []model.ReplicaArtist,
	batchSize int,
	onProgress func(model.ReplicaProgress),
) (map[string]string, int, error) {
	sourceToTarget := make(map[string]string, len(srcArtists))
	if len(srcArtists) == 0 {
		return sourceToTarget, 0, nil
	}

	names := make([]string, 0, len(srcArtists))
	for _, a := range srcArtists {
		names = append(names, a.Name)
	}

	dstNameToID, err := dst.GetArtistNameMapByNames(ctx, names)
	if err != nil {
		return nil, 0, err
	}

	inserted := 0
	total := len(srcArtists)

	for i := 0; i < total; i += batchSize {
		end := min(i+batchSize, total)
		var batch []model.ReplicaArtist

		for _, a := range srcArtists[i:end] {
			if existingID, ok := dstNameToID[a.Name]; ok {
				sourceToTarget[a.ID] = existingID
				if a.MBID != "" || a.ImageURL != "" {
					a.ID = existingID
					batch = append(batch, a)
				}
				continue
			}

			dstNameToID[a.Name] = a.ID
			sourceToTarget[a.ID] = a.ID
			batch = append(batch, a)
			inserted++
		}

		if len(batch) > 0 {
			if err := dst.UpsertArtistsBatch(ctx, batch); err != nil {
				return nil, 0, err
			}
		}

		if onProgress != nil {
			onProgress(model.ReplicaProgress{Stage: "artists", Processed: end, Total: total})
		}
	}

	return sourceToTarget, inserted, nil
}

func (s *ReplicaService) syncScopedTracks(
	ctx context.Context,
	dir model.ReplicaDirection,
	dst *repository.ReplicaRepository,
	srcTracks []model.ReplicaTrack,
	artistIDMap map[string]string,
	batchSize int,
	overwriteDuration bool,
	onProgress func(model.ReplicaProgress),
) (map[string]string, int, int, error) {
	sourceToTarget := make(map[string]string, len(srcTracks))
	if len(srcTracks) == 0 {
		return sourceToTarget, 0, 0, nil
	}

	targetArtistIDSet := make(map[string]struct{}, len(artistIDMap))
	for _, targetID := range artistIDMap {
		targetArtistIDSet[targetID] = struct{}{}
	}

	dstTrackMap, err := dst.GetTrackNaturalMapByArtists(ctx, keysOfSet(targetArtistIDSet))
	if err != nil {
		return nil, 0, 0, err
	}

	inserted := 0
	skippedDurations := 0
	total := len(srcTracks)

	for i := 0; i < total; i += batchSize {
		end := min(i+batchSize, total)
		var toInsert, toEnrich []model.ReplicaTrack

		for _, t := range srcTracks[i:end] {
			targetArtistID, ok := artistIDMap[t.ArtistID]
			if !ok {
				continue
			}

			key := model.TrackNaturalKey{
				ArtistID: targetArtistID,
				Title:    t.Title,
				Album:    t.AlbumName,
			}

			if existingTrackID, exists := dstTrackMap[key]; exists {
				sourceToTarget[t.ID] = existingTrackID
				if dir == model.DirectionPull && !overwriteDuration && t.HasDur {
					skippedDurations++
				}
				if overwriteDuration || t.CoverURL != "" {
					t.ID = existingTrackID
					toEnrich = append(toEnrich, t)
				}
				continue
			}

			t.ArtistID = targetArtistID
			dstTrackMap[key] = t.ID
			sourceToTarget[t.ID] = t.ID
			toInsert = append(toInsert, t)
			inserted++
		}

		if len(toInsert) > 0 || len(toEnrich) > 0 {
			if err := dst.UpsertTracksBatch(ctx, toInsert, toEnrich, overwriteDuration); err != nil {
				return nil, 0, 0, err
			}
		}

		if onProgress != nil {
			onProgress(model.ReplicaProgress{Stage: "tracks", Processed: end, Total: total})
		}
	}

	return sourceToTarget, inserted, skippedDurations, nil
}

func (s *ReplicaService) syncLogs(
	ctx context.Context,
	dst *repository.ReplicaRepository,
	srcLogs []model.ReplicaScrobbleLog,
	trackIDMap map[string]string,
	batchSize int,
	onProgress func(model.ReplicaProgress),
) (int, error) {
	inserted := 0
	total := len(srcLogs)

	for i := 0; i < total; i += batchSize {
		end := min(i+batchSize, total)
		batch := make([]model.ReplicaScrobbleLog, 0, end-i)

		for _, l := range srcLogs[i:end] {
			if l.TrackID != "" {
				l.TrackID = trackIDMap[l.TrackID]
			}
			batch = append(batch, l)
		}

		affected, err := dst.UpsertScrobbleLogsBatch(ctx, batch)
		if err != nil {
			return 0, err
		}
		inserted += affected

		if onProgress != nil {
			onProgress(model.ReplicaProgress{Stage: "scrobble_logs", Processed: end, Total: total})
		}
	}

	return inserted, nil
}

// syncAliases synchronizes artist_aliases and track_aliases using natural-key diffing
// and last-write-wins semantics based on UpdatedAt.
func (s *ReplicaService) syncAliases(
	ctx context.Context,
	src *repository.ReplicaRepository,
	dst *repository.ReplicaRepository,
	res *model.ReplicaResult,
	onProgress func(model.ReplicaProgress),
) error {
	srcArtists, err := src.ListAllArtistAliases(ctx)
	if err != nil {
		return fmt.Errorf("failed to read source artist aliases: %w", err)
	}
	dstArtists, err := dst.ListAllArtistAliases(ctx)
	if err != nil {
		return fmt.Errorf("failed to read destination artist aliases: %w", err)
	}

	dstArtistMap := make(map[model.ArtistAliasNaturalKey]model.ArtistAlias, len(dstArtists))
	for _, a := range dstArtists {
		key := model.ArtistAliasNaturalKey{Alias: strings.ToLower(strings.TrimSpace(a.From))}
		dstArtistMap[key] = a
	}

	var artistToUpsert []model.ArtistAlias
	for _, a := range srcArtists {
		key := model.ArtistAliasNaturalKey{Alias: strings.ToLower(strings.TrimSpace(a.From))}
		existing, exists := dstArtistMap[key]
		if !exists || a.UpdatedAt > existing.UpdatedAt || (a.UpdatedAt == existing.UpdatedAt && a.To != existing.To) {
			artistToUpsert = append(artistToUpsert, a)
		}
	}

	res.ArtistAliasesProcessed = len(srcArtists)
	if len(artistToUpsert) > 0 {
		synced, err := dst.UpsertArtistAliasesBatch(ctx, artistToUpsert)
		if err != nil {
			return fmt.Errorf("failed to sync artist aliases: %w", err)
		}
		res.ArtistAliasesSynced = synced
	}
	if onProgress != nil {
		onProgress(model.ReplicaProgress{Stage: "artist_aliases", Processed: len(srcArtists), Total: len(srcArtists)})
	}

	srcTracks, err := src.ListAllTrackAliases(ctx)
	if err != nil {
		return fmt.Errorf("failed to read source track aliases: %w", err)
	}
	dstTracks, err := dst.ListAllTrackAliases(ctx)
	if err != nil {
		return fmt.Errorf("failed to read destination track aliases: %w", err)
	}

	dstTrackMap := make(map[model.TrackAliasNaturalKey]model.TrackAlias, len(dstTracks))
	for _, t := range dstTracks {
		key := model.TrackAliasNaturalKey{
			Artist: strings.ToLower(strings.TrimSpace(t.Artist)),
			Alias:  strings.ToLower(strings.TrimSpace(t.From)),
		}
		dstTrackMap[key] = t
	}

	var trackToUpsert []model.TrackAlias
	for _, t := range srcTracks {
		key := model.TrackAliasNaturalKey{
			Artist: strings.ToLower(strings.TrimSpace(t.Artist)),
			Alias:  strings.ToLower(strings.TrimSpace(t.From)),
		}
		existing, exists := dstTrackMap[key]
		if !exists || t.UpdatedAt > existing.UpdatedAt || (t.UpdatedAt == existing.UpdatedAt && t.To != existing.To) {
			trackToUpsert = append(trackToUpsert, t)
		}
	}

	res.TrackAliasesProcessed = len(srcTracks)
	if len(trackToUpsert) > 0 {
		synced, err := dst.UpsertTrackAliasesBatch(ctx, trackToUpsert)
		if err != nil {
			return fmt.Errorf("failed to sync track aliases: %w", err)
		}
		res.TrackAliasesSynced = synced
	}
	if onProgress != nil {
		onProgress(model.ReplicaProgress{Stage: "track_aliases", Processed: len(srcTracks), Total: len(srcTracks)})
	}

	return nil
}

func keysOfSet(set map[string]struct{}) []string {
	keys := make([]string, 0, len(set))
	for k := range set {
		keys = append(keys, k)
	}
	return keys
}
