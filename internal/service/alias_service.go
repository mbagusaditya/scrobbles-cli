package service

import (
	"fmt"
	"strings"

	"github.com/mbagusaditya/scrobbles-cli/internal/model"
	"github.com/mbagusaditya/scrobbles-cli/internal/repository"
)

const maxAliasResolutionHops = 5

type artistAliasIndex map[string]string
type trackAliasIndex map[string]string

func newArtistAliasIndex(artists []model.ArtistAlias) artistAliasIndex {
	idx := make(artistAliasIndex, len(artists))
	for _, item := range artists {
		from := artistAliasKey(item.From)
		to := strings.TrimSpace(item.To)
		if from != "" && to != "" {
			idx[from] = to
		}
	}
	return idx
}

func newTrackAliasIndex(tracks []model.TrackAlias, artistIdx artistAliasIndex) trackAliasIndex {
	idx := make(trackAliasIndex, len(tracks))
	for _, item := range tracks {
		canonicalArtist := artistIdx.resolve(item.Artist)
		idx[aliasKey(canonicalArtist, item.From)] = strings.TrimSpace(item.To)
	}
	return idx
}

func artistAliasKey(artist string) string {
	return strings.ToLower(strings.TrimSpace(artist))
}

func aliasKey(artist, title string) string {
	return strings.ToLower(strings.TrimSpace(artist)) + "\x00" + strings.ToLower(strings.TrimSpace(title))
}

func (idx artistAliasIndex) resolve(artist string) string {
	cleanArtist := strings.TrimSpace(artist)
	if len(idx) == 0 || cleanArtist == "" {
		return cleanArtist
	}

	current := cleanArtist
	for range maxAliasResolutionHops {
		next, found := idx[artistAliasKey(current)]
		if !found || strings.EqualFold(next, current) {
			break
		}
		current = next
	}

	return current
}

func (idx trackAliasIndex) resolve(canonicalArtist, title string) string {
	cleanTitle := strings.TrimSpace(title)
	if len(idx) == 0 || cleanTitle == "" {
		return cleanTitle
	}

	current := cleanTitle
	for range maxAliasResolutionHops {
		next, found := idx[aliasKey(canonicalArtist, current)]
		if !found || strings.EqualFold(next, current) {
			break
		}
		current = next
	}

	return current
}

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

func (s *AliasService) ConfigPath() string {
	return s.repo.Location()
}

func (s *AliasService) Reload() error {
	cfg, err := s.repo.Load()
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

	s.upsertArtistRule(fromArtist, toArtist)

	if err := s.repo.Save(s.cfg); err != nil {
		return err
	}

	s.rebuildIndexes()
	return nil
}

func (s *AliasService) RemoveArtistAlias(index int) (*model.ArtistAlias, error) {
	if index < 1 || index > len(s.cfg.Artists) {
		return nil, fmt.Errorf("invalid index %d (choose between 1 and %d)", index, len(s.cfg.Artists))
	}

	removed := s.cfg.Artists[index-1]
	s.cfg.Artists = append(s.cfg.Artists[:index-1], s.cfg.Artists[index:]...)

	if err := s.repo.Save(s.cfg); err != nil {
		return nil, err
	}

	s.rebuildIndexes()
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

func (s *AliasService) upsertArtistRule(fromArtist, toArtist string) {
	for i, existing := range s.cfg.Artists {
		if strings.EqualFold(strings.TrimSpace(existing.From), fromArtist) {
			s.cfg.Artists[i].From = fromArtist
			s.cfg.Artists[i].To = toArtist
			return
		}
	}

	s.cfg.Artists = append(s.cfg.Artists, model.ArtistAlias{
		From: fromArtist,
		To:   toArtist,
	})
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

	s.upsertTrackRule(artist, fromTitle, toTitle)

	if err := s.repo.Save(s.cfg); err != nil {
		return err
	}

	s.rebuildIndexes()
	return nil
}

func (s *AliasService) RemoveTrackAlias(index int) (*model.TrackAlias, error) {
	if index < 1 || index > len(s.cfg.Tracks) {
		return nil, fmt.Errorf("invalid index %d (choose between 1 and %d)", index, len(s.cfg.Tracks))
	}

	removed := s.cfg.Tracks[index-1]
	s.cfg.Tracks = append(s.cfg.Tracks[:index-1], s.cfg.Tracks[index:]...)

	if err := s.repo.Save(s.cfg); err != nil {
		return nil, err
	}

	s.rebuildIndexes()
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

func (s *AliasService) upsertTrackRule(artist, fromTitle, toTitle string) {
	canonicalArtist := s.artistIndex.resolve(artist)
	for i, existing := range s.cfg.Tracks {
		if strings.EqualFold(s.artistIndex.resolve(existing.Artist), canonicalArtist) &&
			strings.EqualFold(strings.TrimSpace(existing.From), fromTitle) {
			s.cfg.Tracks[i].Artist = canonicalArtist
			s.cfg.Tracks[i].From = fromTitle
			s.cfg.Tracks[i].To = toTitle
			return
		}
	}

	s.cfg.Tracks = append(s.cfg.Tracks, model.TrackAlias{
		Artist: canonicalArtist,
		From:   fromTitle,
		To:     toTitle,
	})
}
