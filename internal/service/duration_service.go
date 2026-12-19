package service

import (
	"context"
	"database/sql"
	"fmt"
	"strconv"
	"strings"

	"github.com/mbagusaditya/scrobbles-cli/internal/model"
	"github.com/mbagusaditya/scrobbles-cli/internal/repository"
	"github.com/mbagusaditya/scrobbles-cli/internal/textutil"
)

// DurationService manages listing, fuzzy suggestion, conflict detection, and updating of duration_ms.
type DurationService struct {
	repo repository.DurationRepository
}

func NewDurationService(repo repository.DurationRepository) *DurationService {
	return &DurationService{repo: repo}
}

func (s *DurationService) ListMissing(ctx context.Context) ([]model.DurationTrack, error) {
	return s.repo.ListMissingActive(ctx)
}

func (s *DurationService) Set(ctx context.Context, title, artist, id string, durationMs int64) (*model.DurationUpdateResult, error) {
	if durationMs <= 0 {
		return nil, fmt.Errorf("duration must be greater than 0")
	}
	return s.apply(ctx, title, artist, id, sql.NullInt64{Int64: durationMs, Valid: true})
}

func (s *DurationService) Clear(ctx context.Context, title, artist, id string) (*model.DurationUpdateResult, error) {
	return s.apply(ctx, title, artist, id, sql.NullInt64{Valid: false})
}

func (s *DurationService) apply(ctx context.Context, title, artist, id string, next sql.NullInt64) (*model.DurationUpdateResult, error) {
	var target model.DurationTrack

	if id != "" {
		found, err := s.repo.FindByID(ctx, id)
		if err != nil {
			return nil, err
		}
		if found == nil {
			return nil, fmt.Errorf("track with id %q not found", id)
		}
		target = *found
	} else {
		matches, err := s.repo.FindExact(ctx, title, artist)
		if err != nil {
			return nil, err
		}
		if len(matches) == 0 {
			suggests, err := s.suggestSimilar(ctx, title)
			if err != nil {
				return nil, err
			}
			return &model.DurationUpdateResult{Suggests: suggests}, nil
		}
		if len(matches) > 1 {
			return &model.DurationUpdateResult{
				Conflicts:  matches,
				ConflictBy: detectConflictReason(matches),
			}, nil
		}
		target = matches[0]
	}

	if err := s.repo.SetDurationByID(ctx, target.ID, next); err != nil {
		return nil, err
	}

	return &model.DurationUpdateResult{
		Track:     target,
		OldDurMs:  target.DurationMs,
		HadOldDur: target.HasDur,
		NewDurMs:  next.Int64,
		Cleared:   !next.Valid,
	}, nil
}

func (s *DurationService) suggestSimilar(ctx context.Context, title string) ([]model.DurationTrack, error) {
	all, err := s.repo.ListAllActive(ctx)
	if err != nil {
		return nil, err
	}
	titles := make([]string, len(all))
	for i, t := range all {
		titles[i] = t.Title
	}
	matches := textutil.FuzzyMatch(title, titles, textutil.FuzzyOptions{
		MaxResults: 5,
		MinScore:   0.45,
	})
	suggests := make([]model.DurationTrack, 0, len(matches))
	for _, m := range matches {
		suggests = append(suggests, all[m.Index])
	}
	return suggests, nil
}

func detectConflictReason(tracks []model.DurationTrack) string {
	artists := make(map[string]struct{}, len(tracks))
	for _, t := range tracks {
		artists[t.ArtistName] = struct{}{}
	}
	if len(artists) > 1 {
		return "same title exists across multiple artists"
	}
	return "multiple album entries exist for the same artist and title"
}

// ParseDuration parses flexible duration input into milliseconds.
// Supported formats: mm:ss, h:mm:ss, <n>s, <n>ms. Values <= 0 are rejected.
func ParseDuration(raw string) (int64, error) {
	s := strings.TrimSpace(strings.ToLower(raw))
	if s == "" {
		return 0, fmt.Errorf("duration cannot be empty")
	}

	if strings.HasSuffix(s, "ms") {
		numStr := strings.TrimSuffix(s, "ms")
		ms, err := strconv.ParseInt(numStr, 10, 64)
		if err != nil || ms <= 0 {
			return 0, fmt.Errorf("invalid duration %q (expected positive integer ms, e.g. 204000ms)", raw)
		}
		return ms, nil
	}

	if strings.HasSuffix(s, "s") {
		numStr := strings.TrimSuffix(s, "s")
		sec, err := strconv.ParseInt(numStr, 10, 64)
		if err != nil || sec <= 0 {
			return 0, fmt.Errorf("invalid duration %q (expected positive integer seconds, e.g. 204s)", raw)
		}
		return sec * 1000, nil
	}

	parts := strings.Split(s, ":")
	switch len(parts) {
	case 2: // mm:ss
		minVal, err1 := strconv.ParseInt(parts[0], 10, 64)
		secVal, err2 := strconv.ParseInt(parts[1], 10, 64)
		if err1 != nil || err2 != nil || minVal < 0 || secVal < 0 || secVal >= 60 {
			return 0, fmt.Errorf("invalid duration %q (expected mm:ss, e.g. 3:24)", raw)
		}
		total := (minVal*60 + secVal) * 1000
		if total <= 0 {
			return 0, fmt.Errorf("duration must be greater than 0")
		}
		return total, nil

	case 3: // h:mm:ss
		hrVal, err1 := strconv.ParseInt(parts[0], 10, 64)
		minVal, err2 := strconv.ParseInt(parts[1], 10, 64)
		secVal, err3 := strconv.ParseInt(parts[2], 10, 64)
		if err1 != nil || err2 != nil || err3 != nil || hrVal < 0 || minVal < 0 || minVal >= 60 || secVal < 0 || secVal >= 60 {
			return 0, fmt.Errorf("invalid duration %q (expected h:mm:ss, e.g. 1:02:05)", raw)
		}
		total := (hrVal*3600 + minVal*60 + secVal) * 1000
		if total <= 0 {
			return 0, fmt.Errorf("duration must be greater than 0")
		}
		return total, nil

	default:
		return 0, fmt.Errorf("invalid duration format %q (supported: mm:ss, h:mm:ss, <n>s, <n>ms)", raw)
	}
}

// FormatDuration formats milliseconds into m:ss or h:mm:ss.
func FormatDuration(ms int64) string {
	totalSec := ms / 1000
	hr := totalSec / 3600
	minVal := (totalSec % 3600) / 60
	sec := totalSec % 60
	if hr > 0 {
		return fmt.Sprintf("%d:%02d:%02d", hr, minVal, sec)
	}
	return fmt.Sprintf("%d:%02d", minVal, sec)
}
