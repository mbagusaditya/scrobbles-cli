package service

import (
	"context"
	"fmt"
	"slices"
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
	return &MilestoneService{repo: repo, alias: alias}
}

func validateMilestoneParams(step, minPos, maxPos int64, limit int) (int64, error) {
	if step <= 0 {
		step = DefaultMilestoneStep
	}
	if step%100 != 0 {
		return 0, fmt.Errorf("invalid --step %d: step must be a positive multiple of 100 (e.g. 100, 500, 1000)", step)
	}
	if minPos < 0 {
		return 0, fmt.Errorf("invalid --min %d: minimum milestone cannot be negative", minPos)
	}
	if maxPos < 0 {
		return 0, fmt.Errorf("invalid --max %d: maximum milestone cannot be negative", maxPos)
	}
	if minPos > 0 && maxPos > 0 && minPos > maxPos {
		return 0, fmt.Errorf("invalid range: --min (%d) cannot be greater than --max (%d)", minPos, maxPos)
	}
	if limit < 0 {
		return 0, fmt.Errorf("invalid --limit %d: limit cannot be negative", limit)
	}
	return step, nil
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

func (s *MilestoneService) resolveEntry(e *model.MilestoneEntry) {
	if e == nil {
		return
	}
	e.Artist = strings.TrimSpace(e.Artist)
	e.Title = strings.TrimSpace(e.Title)
	if s.alias != nil {
		e.Artist = s.alias.ResolveArtistName(e.Artist)
		e.Title = s.alias.ResolveTrackTitle(e.Artist, e.Title)
	}
}

// GetMilestones returns chronological milestones matching the given step, position range, ordering, and optional limit.
func (s *MilestoneService) GetMilestones(ctx context.Context, filter model.MilestoneFilter) (*model.MilestoneReport, error) {
	step, err := validateMilestoneParams(filter.Step, filter.Min, filter.Max, filter.Limit)
	if err != nil {
		return nil, err
	}

	hasRangeFilter := filter.Min > 0 || filter.Max > 0

	// Fast path for single-item lookup (e.g., --limit 1) without --min/--max bounds.
	if filter.Limit == 1 && !hasRangeFilter {
		total, err := s.repo.CountTotalScrobbles(ctx)
		if err != nil {
			return nil, err
		}

		totalMatched := int(total / step)
		report := &model.MilestoneReport{TotalScrobbles: total, TotalMatched: totalMatched, Step: step}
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
			s.resolveEntry(entry)
			report.Entries = []model.MilestoneEntry{*entry}
		}
		return report, nil
	}

	entries, total, err := s.repo.GetMilestoneEntriesByStep(ctx, step)
	if err != nil {
		return nil, err
	}
	entries = filterMilestoneEntriesByRange(entries, filter.Min, filter.Max)

	report := &model.MilestoneReport{TotalScrobbles: total, TotalMatched: len(entries), Step: step}
	if len(entries) == 0 {
		return report, nil
	}

	if filter.Reverse {
		slices.Reverse(entries)
	}
	if filter.Limit > 0 && filter.Limit < len(entries) {
		entries = entries[:filter.Limit]
	}
	for i := range entries {
		s.resolveEntry(&entries[i])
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
	s.resolveEntry(entry)
	return entry, total, nil
}

// GetTopMilestoneTracks ranks tracks by how frequently they landed on a milestone position.
func (s *MilestoneService) GetTopMilestoneTracks(ctx context.Context, filter model.MilestoneTopFilter) (*model.MilestoneTopReport, error) {
	return s.getTopMilestoneEntities(ctx, filter, func(e model.MilestoneEntry) (key, name, detail string) {
		return aliasKey(e.Artist, e.Title), e.Title, e.Artist
	})
}

// GetTopMilestoneArtists ranks artists by how frequently they landed on a milestone position.
func (s *MilestoneService) GetTopMilestoneArtists(ctx context.Context, filter model.MilestoneTopFilter) (*model.MilestoneTopReport, error) {
	return s.getTopMilestoneEntities(ctx, filter, func(e model.MilestoneEntry) (key, name, detail string) {
		return artistAliasKey(e.Artist), e.Artist, ""
	})
}

func (s *MilestoneService) getTopMilestoneEntities(
	ctx context.Context,
	filter model.MilestoneTopFilter,
	extract func(model.MilestoneEntry) (key, name, detail string),
) (*model.MilestoneTopReport, error) {
	step, err := validateMilestoneParams(filter.Step, filter.Min, filter.Max, filter.Limit)
	if err != nil {
		return nil, err
	}

	rawEntries, total, err := s.repo.GetMilestoneEntriesByStep(ctx, step)
	if err != nil {
		return nil, err
	}
	rawEntries = filterMilestoneEntriesByRange(rawEntries, filter.Min, filter.Max)

	report := &model.MilestoneTopReport{TotalScrobbles: total, TotalMilestones: len(rawEntries), Step: step}
	if len(rawEntries) == 0 {
		return report, nil
	}

	grouped := make(map[string]*model.MilestoneTopEntry, len(rawEntries))
	for i := range rawEntries {
		s.resolveEntry(&rawEntries[i])
		key, name, detail := extract(rawEntries[i])
		if existing, ok := grouped[key]; ok {
			existing.Count++
			existing.Name = name
			existing.Detail = detail
			existing.Milestones = append(existing.Milestones, rawEntries[i].Number)
		} else {
			grouped[key] = &model.MilestoneTopEntry{
				Name:       name,
				Detail:     detail,
				Count:      1,
				Milestones: []int64{rawEntries[i].Number},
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
		return results[:limit]
	}
	return results
}
