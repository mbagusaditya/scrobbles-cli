package service

import (
	"context"
	"fmt"
	"strings"

	"github.com/mbagusaditya/scrobbles-cli/internal/model"
	"github.com/mbagusaditya/scrobbles-cli/internal/repository"
)

// AliasService manages in-memory canonical resolution and persistence for artist and track aliases.
type AliasService struct {
	repo        repository.AliasRepository
	cfg         *model.AliasConfig
	artistIndex artistAliasIndex
	trackIndex  trackAliasIndex
}

func NewAliasService(repo repository.AliasRepository) (*AliasService, error) {
	if repo == nil {
		return nil, fmt.Errorf("alias repository cannot be nil")
	}

	svc := &AliasService{
		repo:        repo,
		artistIndex: make(artistAliasIndex),
		trackIndex:  make(trackAliasIndex),
	}

	if err := svc.Reload(); err != nil {
		return nil, err
	}

	return svc, nil
}

// ConfigPath returns the storage descriptor for the active alias store.
func (s *AliasService) ConfigPath() string {
	return "sqlite"
}

func (s *AliasService) Reload() error {
	return s.ReloadContext(context.Background())
}

func (s *AliasService) ReloadContext(ctx context.Context) error {
	cfg, err := s.repo.Load(ctx)
	if err != nil {
		return err
	}
	if cfg == nil {
		cfg = &model.AliasConfig{}
	}

	s.cfg = cfg
	s.rebuildIndexes()
	return nil
}

func (s *AliasService) rebuildIndexes() {
	s.artistIndex = newArtistAliasIndex(s.cfg.Artists)
	s.trackIndex = newTrackAliasIndex(s.cfg.Tracks, s.artistIndex)
}

// ResolveArtistName returns the canonical artist name for a raw artist string.
func (s *AliasService) ResolveArtistName(artist string) string {
	if s == nil {
		return strings.TrimSpace(artist)
	}
	return s.artistIndex.resolve(artist)
}

// ExpandArtistNames returns the canonical artist name along with all alias variants
// that resolve to that canonical artist (used for multi-variant SQL lookups).
func (s *AliasService) ExpandArtistNames(artist string) (canonical string, variants []string) {
	canonical = s.ResolveArtistName(artist)
	if canonical == "" {
		return "", nil
	}

	seen := map[string]struct{}{
		artistAliasKey(canonical): {},
	}
	variants = []string{canonical}

	if s == nil || s.cfg == nil {
		return canonical, variants
	}

	for _, rule := range s.cfg.Artists {
		if strings.EqualFold(s.artistIndex.resolve(rule.From), canonical) {
			fromClean := strings.TrimSpace(rule.From)
			lowerFrom := artistAliasKey(fromClean)
			if _, exists := seen[lowerFrom]; !exists && fromClean != "" {
				seen[lowerFrom] = struct{}{}
				variants = append(variants, fromClean)
			}
		}
	}

	return canonical, variants
}

// ResolveTrackTitle normalizes the artist first, then returns the canonical track title.
func (s *AliasService) ResolveTrackTitle(artist, title string) string {
	if s == nil {
		return strings.TrimSpace(title)
	}
	canonicalArtist := s.artistIndex.resolve(artist)
	return s.trackIndex.resolve(canonicalArtist, title)
}

// ExpandTrackTitles returns the canonical track title along with all alias variants
// that resolve to that canonical title (matching across any alias variants of artist).
func (s *AliasService) ExpandTrackTitles(artist, title string) (canonical string, variants []string) {
	canonical = s.ResolveTrackTitle(artist, title)
	if canonical == "" {
		return "", nil
	}

	seen := map[string]struct{}{
		strings.ToLower(canonical): {},
	}
	variants = []string{canonical}

	if s == nil || s.cfg == nil {
		return canonical, variants
	}

	canonicalArtist := s.ResolveArtistName(artist)
	for _, rule := range s.cfg.Tracks {
		ruleCanonicalArtist := s.ResolveArtistName(rule.Artist)
		if canonicalArtist != "" && !strings.EqualFold(ruleCanonicalArtist, canonicalArtist) {
			continue
		}
		if strings.EqualFold(s.trackIndex.resolve(ruleCanonicalArtist, rule.From), canonical) {
			fromClean := strings.TrimSpace(rule.From)
			lowerFrom := strings.ToLower(fromClean)
			if _, exists := seen[lowerFrom]; !exists && fromClean != "" {
				seen[lowerFrom] = struct{}{}
				variants = append(variants, fromClean)
			}
		}
	}

	return canonical, variants
}

// Audit runs read-only data integrity checks across linked scrobble_logs (non-NULL raw values),
// master artists/tracks (Unicode/casing near-duplicates), and alias rules (orphan targets).
func (s *AliasService) Audit(ctx context.Context, opts model.AliasAuditOptions) (*model.AliasAuditResult, error) {
	artistFilter := strings.TrimSpace(opts.Artist)
	canonicalFilter := ""
	if artistFilter != "" {
		canonicalFilter = s.ResolveArtistName(artistFilter)
	}

	linkedRows, err := s.repo.ListAuditLinkedRows(ctx, canonicalFilter)
	if err != nil {
		return nil, err
	}
	artists, err := s.repo.ListAuditArtists(ctx)
	if err != nil {
		return nil, err
	}
	tracks, err := s.repo.ListAuditTracks(ctx)
	if err != nil {
		return nil, err
	}

	res := &model.AliasAuditResult{
		ScannedRows: len(linkedRows),
	}

	// 1 & 2: Linked Mismatches & Alias Conflicts (only non-NULL raw columns under v4 schema)
	for _, row := range linkedRows {
		effectiveArtist := row.CanonicalArtist
		if row.HasRawArtist {
			effectiveArtist = row.RawArtist
		}
		effectiveTitle := row.CanonicalTitle
		if row.HasRawTitle {
			effectiveTitle = row.RawTitle
		}

		resolvedArtist := s.ResolveArtistName(effectiveArtist)
		resolvedTitle := s.ResolveTrackTitle(resolvedArtist, effectiveTitle)

		artistConflict := row.HasRawArtist && !strings.EqualFold(resolvedArtist, row.CanonicalArtist)
		titleConflict := row.HasRawTitle && !strings.EqualFold(resolvedTitle, row.CanonicalTitle)

		if artistConflict || titleConflict {
			res.Conflicts = append(res.Conflicts, model.AliasAuditConflict{
				ID:             row.ID,
				RawArtist:      effectiveArtist,
				RawTitle:       effectiveTitle,
				LinkedArtist:   row.CanonicalArtist,
				LinkedTitle:    row.CanonicalTitle,
				ResolvedArtist: resolvedArtist,
				ResolvedTitle:  resolvedTitle,
				PlayedAt:       row.PlayedAt,
			})
			continue
		}

		redundantArtist := row.HasRawArtist && strings.TrimSpace(row.RawArtist) == strings.TrimSpace(row.CanonicalArtist)
		redundantTitle := row.HasRawTitle && strings.TrimSpace(row.RawTitle) == strings.TrimSpace(row.CanonicalTitle)
		if redundantArtist || redundantTitle {
			field := "artist"
			if redundantArtist && redundantTitle {
				field = "both"
			} else if redundantTitle {
				field = "title"
			}
			res.Mismatches = append(res.Mismatches, model.AliasAuditMismatch{
				ID:              row.ID,
				Field:           field,
				RawArtist:       effectiveArtist,
				RawTitle:        effectiveTitle,
				CanonicalArtist: row.CanonicalArtist,
				CanonicalTitle:  row.CanonicalTitle,
				PlayedAt:        row.PlayedAt,
				Reason:          "redundant raw value (identical to canonical, expected NULL in v4 schema)",
			})
		}
	}

	// 3: Near-duplicates in master artists & tracks
	artistBuckets := make(map[string][]string)
	artistSet := make(map[string]struct{}, len(artists))
	for _, a := range artists {
		artistSet[strings.ToLower(strings.TrimSpace(a.Name))] = struct{}{}
		if canonicalFilter != "" && !strings.EqualFold(a.Name, canonicalFilter) {
			continue
		}
		key := normalizeAuditKey(a.Name)
		if key != "" {
			artistBuckets[key] = append(artistBuckets[key], a.Name)
		}
	}
	for k, variants := range artistBuckets {
		if len(variants) > 1 {
			res.NearDuplicates = append(res.NearDuplicates, model.AliasAuditNearDuplicate{
				Kind:     "artist",
				NormKey:  k,
				Variants: variants,
			})
		}
	}

	type trackBucketKey struct {
		artist string
		title  string
	}
	trackBuckets := make(map[trackBucketKey][]string)
	trackSet := make(map[trackBucketKey]struct{}, len(tracks))
	for _, t := range tracks {
		ak := strings.ToLower(strings.TrimSpace(t.ArtistName))
		tk := strings.ToLower(strings.TrimSpace(t.Title))
		trackSet[trackBucketKey{artist: ak, title: tk}] = struct{}{}

		if canonicalFilter != "" && !strings.EqualFold(t.ArtistName, canonicalFilter) {
			continue
		}
		nk := trackBucketKey{artist: normalizeAuditKey(t.ArtistName), title: normalizeAuditKey(t.Title)}
		if nk.title != "" {
			trackBuckets[nk] = append(trackBuckets[nk], t.Title)
		}
	}
	for k, variants := range trackBuckets {
		if len(variants) > 1 {
			res.NearDuplicates = append(res.NearDuplicates, model.AliasAuditNearDuplicate{
				Kind:     "track",
				Artist:   k.artist,
				NormKey:  k.title,
				Variants: variants,
			})
		}
	}

	// 4: Orphan / stale alias rules
	if s.cfg != nil {
		for _, rule := range s.cfg.Artists {
			if canonicalFilter != "" && !strings.EqualFold(rule.To, canonicalFilter) && !strings.EqualFold(rule.From, canonicalFilter) {
				continue
			}
			if _, ok := artistSet[strings.ToLower(strings.TrimSpace(rule.To))]; !ok {
				res.Orphans = append(res.Orphans, model.AliasAuditOrphan{
					Kind: "artist",
					From: rule.From,
					To:   rule.To,
				})
			}
		}
		for _, rule := range s.cfg.Tracks {
			if canonicalFilter != "" && !strings.EqualFold(rule.Artist, canonicalFilter) {
				continue
			}
			key := trackBucketKey{
				artist: strings.ToLower(strings.TrimSpace(s.ResolveArtistName(rule.Artist))),
				title:  strings.ToLower(strings.TrimSpace(rule.To)),
			}
			if _, ok := trackSet[key]; !ok {
				res.Orphans = append(res.Orphans, model.AliasAuditOrphan{
					Kind:   "track",
					Artist: rule.Artist,
					From:   rule.From,
					To:     rule.To,
				})
			}
		}
	}

	return res, nil
}

func normalizeAuditKey(s string) string {
	s = strings.TrimSpace(strings.ToLower(s))
	replacer := strings.NewReplacer(
		"＊", "*",
		" ", " ",
		"！", "!",
		"？", "?",
		"（", "(",
		"）", ")",
		"：", ":",
		"－", "-",
		"ー", "-",
	)
	s = replacer.Replace(s)
	return strings.Join(strings.Fields(s), " ")
}

// --- Import / Export ---

// ImportFromJSON loads alias rules from jsonRepo, validates them against self-aliases
// and circular chains, inserts new rules into SQLite idempotently, and reloads in-memory indexes.
func (s *AliasService) ImportFromJSON(ctx context.Context, jsonRepo repository.JSONAliasRepository) (model.AliasImportResult, error) {
	if jsonRepo == nil {
		return model.AliasImportResult{}, fmt.Errorf("JSON alias repository cannot be nil")
	}

	incoming, err := jsonRepo.Load()
	if err != nil {
		return model.AliasImportResult{}, fmt.Errorf("load aliases JSON: %w", err)
	}
	if incoming == nil {
		return model.AliasImportResult{}, nil
	}

	filtered := &model.AliasConfig{}
	var preSkippedArtists, preSkippedTracks int

	workingArtists := make([]model.ArtistAlias, 0, len(s.cfg.Artists)+len(incoming.Artists))
	workingArtists = append(workingArtists, s.cfg.Artists...)
	workingArtistIdx := newArtistAliasIndex(workingArtists)

	for _, rule := range incoming.Artists {
		from := strings.TrimSpace(rule.From)
		to := strings.TrimSpace(rule.To)
		if from == "" || to == "" || strings.EqualFold(from, to) {
			preSkippedArtists++
			continue
		}
		if strings.EqualFold(workingArtistIdx.resolve(to), from) {
			preSkippedArtists++
			continue
		}

		cleanRule := model.ArtistAlias{
			From:   from,
			To:     to,
			Source: model.AliasSourceImport,
		}
		filtered.Artists = append(filtered.Artists, cleanRule)
		workingArtists = append(workingArtists, cleanRule)
		workingArtistIdx = newArtistAliasIndex(workingArtists)
	}

	workingTracks := make([]model.TrackAlias, 0, len(s.cfg.Tracks)+len(incoming.Tracks))
	workingTracks = append(workingTracks, s.cfg.Tracks...)
	workingTrackIdx := newTrackAliasIndex(workingTracks, workingArtistIdx)

	for _, rule := range incoming.Tracks {
		artist := strings.TrimSpace(rule.Artist)
		from := strings.TrimSpace(rule.From)
		to := strings.TrimSpace(rule.To)
		if artist == "" || from == "" || to == "" || strings.EqualFold(from, to) {
			preSkippedTracks++
			continue
		}

		canonicalArtist := workingArtistIdx.resolve(artist)
		if strings.EqualFold(workingTrackIdx.resolve(canonicalArtist, to), from) {
			preSkippedTracks++
			continue
		}

		cleanRule := model.TrackAlias{
			Artist: canonicalArtist,
			From:   from,
			To:     to,
			Source: model.AliasSourceImport,
		}
		filtered.Tracks = append(filtered.Tracks, cleanRule)
		workingTracks = append(workingTracks, cleanRule)
		workingTrackIdx = newTrackAliasIndex(workingTracks, workingArtistIdx)
	}

	stats, err := s.repo.ImportBatch(ctx, filtered, model.AliasSourceImport)
	if err != nil {
		return stats, err
	}

	stats.ArtistsSkipped += preSkippedArtists
	stats.TracksSkipped += preSkippedTracks

	if err := s.ReloadContext(ctx); err != nil {
		return stats, err
	}

	return stats, nil
}

// ExportToJSON writes the current SQLite alias rules deterministically to jsonRepo.
func (s *AliasService) ExportToJSON(ctx context.Context, jsonRepo repository.JSONAliasRepository) error {
	if jsonRepo == nil {
		return fmt.Errorf("JSON alias repository cannot be nil")
	}

	cfg, err := s.repo.Load(ctx)
	if err != nil {
		return fmt.Errorf("load aliases from database: %w", err)
	}
	if cfg == nil {
		cfg = &model.AliasConfig{}
	}

	if err := jsonRepo.Save(cfg); err != nil {
		return fmt.Errorf("save aliases JSON: %w", err)
	}

	return nil
}

// --- Artist Alias CRUD ---

func (s *AliasService) ListArtistAliases() []model.ArtistAlias {
	if s.cfg == nil {
		return nil
	}
	res := make([]model.ArtistAlias, len(s.cfg.Artists))
	copy(res, s.cfg.Artists)
	return res
}

func (s *AliasService) AddArtistAlias(fromArtist, toArtist string) error {
	fromArtist = strings.TrimSpace(fromArtist)
	toArtist = strings.TrimSpace(toArtist)

	if err := s.validateArtistRule(fromArtist, toArtist); err != nil {
		return err
	}

	rule := model.ArtistAlias{
		From:   fromArtist,
		To:     toArtist,
		Source: model.AliasSourceManual,
	}
	if err := s.repo.UpsertArtistAlias(context.Background(), rule); err != nil {
		return err
	}

	return s.Reload()
}

func (s *AliasService) RemoveArtistAlias(index int) (*model.ArtistAlias, error) {
	if s.cfg == nil || index < 1 || index > len(s.cfg.Artists) {
		maxIdx := 0
		if s.cfg != nil {
			maxIdx = len(s.cfg.Artists)
		}
		return nil, fmt.Errorf("invalid index %d (choose between 1 and %d)", index, maxIdx)
	}

	removed := s.cfg.Artists[index-1]
	deleted, err := s.repo.DeleteArtistAlias(context.Background(), removed.From)
	if err != nil {
		return nil, err
	}
	if !deleted {
		return nil, fmt.Errorf("artist alias %q was not found in database", removed.From)
	}

	if err := s.Reload(); err != nil {
		return nil, err
	}
	return &removed, nil
}

func (s *AliasService) validateArtistRule(fromArtist, toArtist string) error {
	if fromArtist == "" || toArtist == "" {
		return fmt.Errorf("source artist (--from) and target artist (--to) cannot be empty")
	}

	if strings.EqualFold(fromArtist, toArtist) {
		return fmt.Errorf("source artist and target artist cannot be identical (%q)", fromArtist)
	}

	resolvedTarget := s.artistIndex.resolve(toArtist)
	if strings.EqualFold(resolvedTarget, fromArtist) {
		return fmt.Errorf("circular artist alias detected: %q already resolves back to %q", toArtist, fromArtist)
	}

	return nil
}

// --- Track Alias CRUD ---

func (s *AliasService) ListTrackAliases() []model.TrackAlias {
	if s.cfg == nil {
		return nil
	}
	res := make([]model.TrackAlias, len(s.cfg.Tracks))
	copy(res, s.cfg.Tracks)
	return res
}

func (s *AliasService) AddTrackAlias(artist, fromTitle, toTitle string) error {
	artist = strings.TrimSpace(artist)
	fromTitle = strings.TrimSpace(fromTitle)
	toTitle = strings.TrimSpace(toTitle)

	if err := s.validateTrackRule(artist, fromTitle, toTitle); err != nil {
		return err
	}

	canonicalArtist := s.artistIndex.resolve(artist)
	rule := model.TrackAlias{
		Artist: canonicalArtist,
		From:   fromTitle,
		To:     toTitle,
		Source: model.AliasSourceManual,
	}
	if err := s.repo.UpsertTrackAlias(context.Background(), rule); err != nil {
		return err
	}

	return s.Reload()
}

func (s *AliasService) RemoveTrackAlias(index int) (*model.TrackAlias, error) {
	if s.cfg == nil || index < 1 || index > len(s.cfg.Tracks) {
		maxIdx := 0
		if s.cfg != nil {
			maxIdx = len(s.cfg.Tracks)
		}
		return nil, fmt.Errorf("invalid index %d (choose between 1 and %d)", index, maxIdx)
	}

	removed := s.cfg.Tracks[index-1]
	deleted, err := s.repo.DeleteTrackAlias(context.Background(), removed.Artist, removed.From)
	if err != nil {
		return nil, err
	}
	if !deleted {
		return nil, fmt.Errorf("track alias %q (%q) was not found in database", removed.Artist, removed.From)
	}

	if err := s.Reload(); err != nil {
		return nil, err
	}
	return &removed, nil
}

func (s *AliasService) validateTrackRule(artist, fromTitle, toTitle string) error {
	if artist == "" || fromTitle == "" || toTitle == "" {
		return fmt.Errorf("artist, source title (--from), and target title (--to) cannot be empty")
	}

	if strings.EqualFold(fromTitle, toTitle) {
		return fmt.Errorf("source title and target title cannot be identical (%q)", fromTitle)
	}

	canonicalArtist := s.artistIndex.resolve(artist)
	resolvedTarget := s.trackIndex.resolve(canonicalArtist, toTitle)
	if strings.EqualFold(resolvedTarget, fromTitle) {
		return fmt.Errorf("circular track alias detected: %q already resolves back to %q", toTitle, fromTitle)
	}

	return nil
}
