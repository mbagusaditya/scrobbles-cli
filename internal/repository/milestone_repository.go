package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/mbagusaditya/scrobbles-cli/internal/model"
)

// MilestoneRepository retrieves chronological scrobble counts and N-th scrobble records.
type MilestoneRepository interface {
	CountTotalScrobbles(ctx context.Context) (int64, error)
	GetScrobbleAtPosition(ctx context.Context, position int64, total int64) (*model.MilestoneEntry, error)
	GetMilestoneEntriesByStep(ctx context.Context, step int64) (entries []model.MilestoneEntry, totalScrobbles int64, err error)
}

var _ MilestoneRepository = (*sqlMilestoneRepository)(nil)

type sqlMilestoneRepository struct {
	db *sql.DB
}

func NewMilestoneRepository(db *sql.DB) MilestoneRepository {
	return &sqlMilestoneRepository{db: db}
}

func (r *sqlMilestoneRepository) CountTotalScrobbles(ctx context.Context) (int64, error) {
	const query = `SELECT COUNT(*) FROM scrobble_logs`
	var total int64
	if err := r.db.QueryRowContext(ctx, query).Scan(&total); err != nil {
		return 0, fmt.Errorf("failed to count total scrobbles: %w", err)
	}
	return total, nil
}

// GetScrobbleAtPosition fetches the 1-based chronological scrobble at the given position.
// When total is known and position lies in the upper half, it scans from newest-first to minimize OFFSET.
func (r *sqlMilestoneRepository) GetScrobbleAtPosition(ctx context.Context, position int64, total int64) (*model.MilestoneEntry, error) {
	if position < 1 {
		return nil, fmt.Errorf("scrobble position must be >= 1")
	}

	query := `
		SELECT raw_title, raw_artist, COALESCE(raw_album, ''), played_at
		FROM scrobble_logs
		ORDER BY played_at ASC, id ASC
		LIMIT 1 OFFSET ?
	`
	offset := position - 1

	if total > 0 && position <= total && position > total/2 {
		query = `
			SELECT raw_title, raw_artist, COALESCE(raw_album, ''), played_at
			FROM scrobble_logs
			ORDER BY played_at DESC, id DESC
			LIMIT 1 OFFSET ?
		`
		offset = total - position
	}

	var entry model.MilestoneEntry
	var playedAtRaw any
	err := r.db.QueryRowContext(ctx, query, offset).Scan(
		&entry.Title,
		&entry.Artist,
		&entry.Album,
		&playedAtRaw,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to query scrobble at position %d: %w", position, err)
	}

	playedAt, err := parseMilestoneTimestamp(playedAtRaw)
	if err != nil {
		return nil, fmt.Errorf("failed to parse played_at at position %d: %w", position, err)
	}

	entry.Number = position
	entry.PlayedAt = playedAt
	return &entry, nil
}

// GetMilestoneEntriesByStep retrieves all chronological entries whose 1-based position is divisible by step
// along with the total scrobble count in a single pass using SQLite window functions.
func (r *sqlMilestoneRepository) GetMilestoneEntriesByStep(ctx context.Context, step int64) ([]model.MilestoneEntry, int64, error) {
	if step < 1 {
		return nil, 0, fmt.Errorf("milestone step must be >= 1")
	}

	const query = `
		WITH numbered AS (
			SELECT
				ROW_NUMBER() OVER (ORDER BY played_at ASC, id ASC) AS rn,
				COUNT(*) OVER () AS total_count,
				raw_title,
				raw_artist,
				COALESCE(raw_album, '') AS raw_album,
				played_at
			FROM scrobble_logs
		)
		SELECT rn, total_count, raw_title, raw_artist, raw_album, played_at
		FROM numbered
		WHERE rn % ? = 0
	`

	rows, err := r.db.QueryContext(ctx, query, step)
	if err != nil {
		return nil, 0, fmt.Errorf("failed to query milestone entries for step %d: %w", step, err)
	}
	defer rows.Close()

	var entries []model.MilestoneEntry
	var totalScrobbles int64
	for rows.Next() {
		var entry model.MilestoneEntry
		var playedAtRaw any
		if err := rows.Scan(
			&entry.Number,
			&totalScrobbles,
			&entry.Title,
			&entry.Artist,
			&entry.Album,
			&playedAtRaw,
		); err != nil {
			return nil, 0, fmt.Errorf("failed to scan milestone entry: %w", err)
		}

		playedAt, err := parseMilestoneTimestamp(playedAtRaw)
		if err != nil {
			return nil, 0, fmt.Errorf("failed to parse played_at at milestone %d: %w", entry.Number, err)
		}
		entry.PlayedAt = playedAt
		entries = append(entries, entry)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}

	// If total scrobbles is below step (0 rows matched), fetch the exact total count.
	if len(entries) == 0 {
		totalScrobbles, err = r.CountTotalScrobbles(ctx)
		if err != nil {
			return nil, 0, err
		}
	}

	return entries, totalScrobbles, nil
}

func parseMilestoneTimestamp(raw any) (time.Time, error) {
	switch v := raw.(type) {
	case time.Time:
		return v.Local(), nil
	case int64:
		return time.Unix(v, 0).Local(), nil
	case []byte:
		return parseMilestoneTimestampString(string(v))
	case string:
		return parseMilestoneTimestampString(v)
	default:
		return time.Time{}, fmt.Errorf("unsupported timestamp type %T", raw)
	}
}

func parseMilestoneTimestampString(s string) (time.Time, error) {
	layouts := []string{
		time.RFC3339Nano,
		time.RFC3339,
		"2006-01-02 15:04:05.999999999-07:00",
		"2006-01-02 15:04:05.999999999",
		"2006-01-02 15:04:05",
	}
	for _, layout := range layouts {
		if t, err := time.ParseInLocation(layout, s, time.Local); err == nil {
			return t.Local(), nil
		}
	}
	return time.Time{}, fmt.Errorf("unrecognized timestamp format %q", s)
}
