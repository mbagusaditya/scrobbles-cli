package service

import (
	"context"
	"fmt"
	"sort"
	"strings"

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

func validateMilestoneStep(step int64) (int64, error) {
	if step <= 0 {
		step = DefaultMilestoneStep
	}
	if step%100 != 0 {
		return 0, fmt.Errorf("invalid --step %d: step must be a positive multiple of 100 (e.g. 100, 500, 1000)", step)
	}
	return step, nil
}

func validateMilestoneBounds(minPos, maxPos int64) error {
	if minPos < 0 {
		return fmt.Errorf("invalid --min %d: minimum milestone cannot be negative", minPos)
	}
	if maxPos < 0 {
		return fmt.Errorf("invalid --max %d: maximum milestone cannot be negative", maxPos)
	}
	if minPos > 0 && maxPos > 0 && minPos > maxPos {
		return fmt.Errorf("invalid range: --min (%d) cannot be greater than --max (%d)", minPos, maxPos)
	}
	return nil
}

func filterMilestoneEntriesByRange(entries []model.MilestoneEntry, minPos, maxPos int64) []model.MilestoneEntry {
	if minPos <= 0 && maxPos <= 0 {
		return entries
	}
	filtered := make([]model.MilestoneEntry, 0, len(entries))
	for _, e := range entries {
		if minPos > 0 && e.Number < minPos {
			continue
		}
		if maxPos > 0 && e.Number > maxPos {
			break // entries are sorted ascending by Number
		}
		filtered = append(filtered, e)
	}
	return filtered
}

// GetMilestones returns chronological milestones matching the given step, position range, ordering, and optional limit.
// Step must be a positive multiple of 100.
func (s *MilestoneService) GetMilestones(ctx context.Context, filter model.MilestoneFilter) (*model.MilestoneReport, error) {
	step, err := validateMilestoneStep(filter.Step)
	if err != nil {
		return nil, err
	}
	if err := validateMilestoneBounds(filter.Min, filter.Max); err != nil {
		return nil, err
	}
	if filter.Limit < 0 {
		return nil, fmt.Errorf("invalid --limit %d: limit cannot be negative", filter.Limit)
	}

	hasRangeFilter := filter.Min > 0 || filter.Max > 0

	// Fast path for single-item lookup (e.g., --limit 1) when no --min/--max bounds are applied
	if filter.Limit == 1 && !hasRangeFilter {
		total, err := s.repo.CountTotalScrobbles(ctx)
		if err != nil {
			return nil, err
		}

		totalMatched := int(total / step)
		report := &model.MilestoneReport{
			TotalScrobbles: total,
			TotalMatched:   totalMatched,
			Step:           step,
		}
		if totalMatched == 0 {
			return report, nil
		}

		pos := step
		if filter.Reverse {
			pos = int64(totalMatched) * step
		}
		entry, err := s.repo.GetScrobbleAtPosition(ctx, pos, total)
		if err != nil {
			return nil, err
		}
		if entry != nil {
			if s.alias != nil {
				entry.Artist = s.alias.ResolveArtistName(entry.Artist)
				entry.Title = s.alias.ResolveTrackTitle(entry.Artist, entry.Title)
			}
			report.Entries = []model.MilestoneEntry{*entry}
		}
		return report, nil
	}

	// Single-pass CTE window query retrieves both milestone entries and total scrobble count.
	entries, total, err := s.repo.GetMilestoneEntriesByStep(ctx, step)
	if err != nil {
		return nil, err
	}

	entries = filterMilestoneEntriesByRange(entries, filter.Min, filter.Max)

	report := &model.MilestoneReport{
		TotalScrobbles: total,
		TotalMatched:   len(entries),
		Step:           step,
	}
	if len(entries) == 0 {
		return report, nil
	}

	if filter.Reverse {
		for i, j := 0, len(entries)-1; i < j; i, j = i+1, j-1 {
			entries[i], entries[j] = entries[j], entries[i]
		}
	}

	if filter.Limit > 0 && filter.Limit < len(entries) {
		entries = entries[:filter.Limit]
	}

	if s.alias != nil {
		for i := range entries {
			entries[i].Artist = s.alias.ResolveArtistName(entries[i].Artist)
			entries[i].Title = s.alias.ResolveTrackTitle(entries[i].Artist, entries[i].Title)
		}
	}

	report.Entries = entries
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

	entry, err := s.repo.GetScrobbleAtPosition(ctx, position, total)
	if err != nil {
		return nil, total, err
	}
	if entry != nil && s.alias != nil {
		entry.Artist = s.alias.ResolveArtistName(entry.Artist)
		entry.Title = s.alias.ResolveTrackTitle(entry.Artist, entry.Title)
	}

	return entry, total, nil
}

// GetTopMilestoneTracks ranks tracks by how frequently they landed on a milestone position.
func (s *MilestoneService) GetTopMilestoneTracks(ctx context.Context, filter model.MilestoneTopFilter) (*model.MilestoneTopReport, error) {
	step, err := validateMilestoneStep(filter.Step)
	if err != nil {
		return nil, err
	}
	if err := validateMilestoneBounds(filter.Min, filter.Max); err != nil {
		return nil, err
	}
	if filter.Limit < 0 {
		return nil, fmt.Errorf("invalid --limit %d: limit cannot be negative", filter.Limit)
	}

	rawEntries, total, err := s.repo.GetMilestoneEntriesByStep(ctx, step)
	if err != nil {
		return nil, err
	}

	rawEntries = filterMilestoneEntriesByRange(rawEntries, filter.Min, filter.Max)

	report := &model.MilestoneTopReport{
		TotalScrobbles:  total,
		TotalMilestones: len(rawEntries),
		Step:            step,
	}
	if len(rawEntries) == 0 {
		return report, nil
	}

	grouped := make(map[string]*model.MilestoneTopEntry, len(rawEntries))
	for _, entry := range rawEntries {
		canonicalArtist := strings.TrimSpace(entry.Artist)
		canonicalTitle := strings.TrimSpace(entry.Title)
		if s.alias != nil {
			canonicalArtist = s.alias.ResolveArtistName(canonicalArtist)
			canonicalTitle = s.alias.ResolveTrackTitle(canonicalArtist, canonicalTitle)
		}

		key := aliasKey(canonicalArtist, canonicalTitle)
		if existing, ok := grouped[key]; ok {
			existing.Count++
			existing.Name = canonicalTitle
			existing.Detail = canonicalArtist
			existing.Milestones = append(existing.Milestones, entry.Number)
		} else {
			grouped[key] = &model.MilestoneTopEntry{
				Name:       canonicalTitle,
				Detail:     canonicalArtist,
				Count:      1,
				Milestones: []int64{entry.Number},
			}
		}
	}

	report.Entries = rankMilestoneTopEntries(grouped, filter.Limit, filter.Reverse)
	return report, nil
}

// GetTopMilestoneArtists ranks artists by how frequently they landed on a milestone position.
func (s *MilestoneService) GetTopMilestoneArtists(ctx context.Context, filter model.MilestoneTopFilter) (*model.MilestoneTopReport, error) {
	step, err := validateMilestoneStep(filter.Step)
	if err != nil {
		return nil, err
	}
	if err := validateMilestoneBounds(filter.Min, filter.Max); err != nil {
		return nil, err
	}
	if filter.Limit < 0 {
		return nil, fmt.Errorf("invalid --limit %d: limit cannot be negative", filter.Limit)
	}

	rawEntries, total, err := s.repo.GetMilestoneEntriesByStep(ctx, step)
	if err != nil {
		return nil, err
	}

	rawEntries = filterMilestoneEntriesByRange(rawEntries, filter.Min, filter.Max)

	report := &model.MilestoneTopReport{
		TotalScrobbles:  total,
		TotalMilestones: len(rawEntries),
		Step:            step,
	}
	if len(rawEntries) == 0 {
		return report, nil
	}

	grouped := make(map[string]*model.MilestoneTopEntry, len(rawEntries))
	for _, entry := range rawEntries {
		canonicalArtist := strings.TrimSpace(entry.Artist)
		if s.alias != nil {
			canonicalArtist = s.alias.ResolveArtistName(canonicalArtist)
		}

		key := artistAliasKey(canonicalArtist)
		if existing, ok := grouped[key]; ok {
			existing.Count++
			existing.Name = canonicalArtist
			existing.Milestones = append(existing.Milestones, entry.Number)
		} else {
			grouped[key] = &model.MilestoneTopEntry{
				Name:       canonicalArtist,
				Count:      1,
				Milestones: []int64{entry.Number},
			}
		}
	}

	report.Entries = rankMilestoneTopEntries(grouped, filter.Limit, filter.Reverse)
	return report, nil
}

func rankMilestoneTopEntries(grouped map[string]*model.MilestoneTopEntry, limit int, reverse bool) []model.MilestoneTopEntry {
	results := make([]model.MilestoneTopEntry, 0, len(grouped))
	for _, item := range grouped {
		results = append(results, *item)
	}

	sort.Slice(results, func(i, j int) bool {
		if results[i].Count != results[j].Count {
			if reverse {
				return results[i].Count < results[j].Count
			}
			return results[i].Count > results[j].Count
		}
		// Tie-breaker: most recently reached milestone first
		lastI := results[i].Milestones[len(results[i].Milestones)-1]
		lastJ := results[j].Milestones[len(results[j].Milestones)-1]
		if lastI != lastJ {
			if reverse {
				return lastI < lastJ
			}
			return lastI > lastJ
		}
		return strings.ToLower(results[i].Name) < strings.ToLower(results[j].Name)
	})

	if limit > 0 && limit < len(results) {
		results = results[:limit]
	}

	return results
}
