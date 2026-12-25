# Command Reference

Complete reference for `scrobbles` CLI commands, flags, and usage examples.

## Table of Contents

- [Sync & Normalization](#sync--normalization)
- [Listening Analytics](#listening-analytics)
- [Browse History & Library](#browse-history--library)
- [Database & Maintenance](#database--maintenance)
- [Configuration & Utilities](#configuration--utilities)

---

## Sync & Normalization

### `scrobbles sync`

Fetch scrobbles from your active provider (`LISTENBRAINZ`, `TEALFM`, `ROCKSKY`, or `LASTFM`). Without flags, defaults to incremental sync from the last stored timestamp (`MAX(played_at)`) through the end of today.

```bash
# Incremental sync from last played timestamp
scrobbles sync

# Sync using Date Range Builder or relative presets
scrobbles sync --yesterday
scrobbles sync --last-week
scrobbles sync --date 2026-05
scrobbles sync --date "2026-05-01 +5d"
scrobbles sync --date 2026-05-01+5d

# Sync explicit YYYY-MM-DD boundaries
scrobbles sync --from 2026-11-01 --to 2026-11-07
```

### `scrobbles resolve`

Link raw scrobble logs to normalized `artists` and `tracks` tables in transactional batches and optionally enrich missing durations from metadata providers.

```bash
# Link raw scrobbles to normalized artists & tracks tables
scrobbles resolve

# Fetch missing track durations from metadata providers
scrobbles resolve --durations
```

### `scrobbles duration`

Manually inspect or update track durations (`duration_ms`).

```bash
scrobbles duration list --missing
scrobbles duration list --limit 25 --page 1
scrobbles duration set "孤壊牢" 3:45 -a "MyGO!!!!!"
scrobbles duration clear "孤壊牢" -a "MyGO!!!!!"
```

| Flag             | Default | Description                                                         |
| ---------------- | ------- | ------------------------------------------------------------------- |
| `--missing`      | `false` | Show active tracks with NULL or `<= 0` `duration_ms` (`list` only). |
| `--limit`        | —       | Maximum rows per page (`list` only).                                |
| `--page`         | `1`     | Page number (`list` only).                                          |
| `-a`, `--artist` | —       | Disambiguate track by exact artist name (`set` / `clear`).          |
| `--id`           | —       | Target track by exact UUID (`set` / `clear`).                       |

### `scrobbles dedupe`

Detect and remove duplicate scrobble logs caused by cross-provider timestamp drift or alias variants within a configurable time window, keeping the richest metadata record.

```bash
# Preview duplicates within a 30s window (dry-run)
scrobbles dedupe

# Limit previewed duplicate groups
scrobbles dedupe -n 10

# Remove detected duplicates permanently
scrobbles dedupe --apply --window 45s
```

| Flag            | Default | Description                                                                 |
| --------------- | ------- | --------------------------------------------------------------------------- |
| `--window`      | `30s`   | Max time difference between plays to treat as duplicate (`0s`, `15s`, etc). |
| `--apply`       | `false` | Delete detected duplicate rows (default is dry-run).                        |
| `--remote`      | `false` | Run deduplication directly against Turso Cloud instead of local SQLite.     |
| `-n`, `--limit` | `25`    | Max duplicate groups to preview in output (`0` for all).                    |

### `scrobbles alias`

Map alternate artist names (native scripts, romanizations) and track titles (translations, remasters, regional variants) to canonical names so plays, durations, and rankings merge cleanly without mutating historical logs. Includes `alias audit` to inspect data integrity.

```bash
# Artist alias mappings
scrobbles alias artist add --from "トゲナシトゲアリ" --to "TOGENASHI TOGEARI"
scrobbles alias artist list
scrobbles alias artist remove 1

# Track alias mappings
scrobbles alias track add --artist "MyGO!!!!!" --from "Sunday" --to "騒混出"
scrobbles alias track list
scrobbles alias track remove 1

# List all configured artist and track aliases together
scrobbles alias list

# Audit alias conflicts, linked mismatches, near-duplicates, and orphans
scrobbles alias audit
```

---

## Listening Analytics

> **Global Output Formats:** Query commands support `--format table|json|csv` (with `--json` shorthand). Interactive pagers are automatically disabled for `json` and `csv` output.

### `scrobbles stats`

Display total listening time, active days, daily averages, peak listening day/hour, repeat ratio, unified streak and 30-minute session gap metrics, and time-series breakdown charts (`--by hour|day|week|month|year`). Supports `--compare` for period-over-period deltas.

```bash
scrobbles stats
scrobbles stats --date 2026-05
scrobbles stats --date "2026-05-05 +5d"
scrobbles stats --last-month

# Override breakdown interval
scrobbles stats --year --by week
scrobbles stats --date "2026-12 -3m" --by month
scrobbles stats --month --compare
scrobbles stats --month --copy
```

### `scrobbles top`

Rank top tracks, artists, or albums over any date window with automatic alias merging. Supports `--compare` for period-over-period deltas and `-a`/`--artist` filtering for tracks.

```bash
scrobbles top track --limit 15
scrobbles top track -a "MyGO!!!!!" --limit 10
scrobbles top artist --yesterday
scrobbles top album --date "2026-05 -3m"
scrobbles top track --month --compare
scrobbles top artist --format csv
```

### `scrobbles diversity`

Measure listening variance (track & artist unique-to-total ratios), top-1 artist concentration, and first-ever discovery rates (`New Artists` / `New Tracks` based on `MIN(played_at)`). Uses constant-memory streaming aggregation for large libraries.

```bash
scrobbles diversity
scrobbles diversity --month --compare
scrobbles diversity --date 2026-05 --limit 10
scrobbles diversity --year --format json --copy
```

| Flag              | Default | Description                                              |
| ----------------- | ------- | -------------------------------------------------------- |
| `--date`          | —       | Date range builder (e.g., `"2026-05"`, `"2026-01 +3m"`). |
| `--from` / `--to` | —       | Explicit `YYYY-MM-DD` range boundaries.                  |
| `--compare`       | `false` | Include period-over-period deltas.                       |
| `-n`, `--limit`   | `5`     | Max top new artists/tracks to display.                   |
| `--copy`          | `false` | Copy the generated output to clipboard.                  |
| `--format`        | `table` | Output format (`table` or `json`).                       |

### `scrobbles latest`

Show the most recently played unique tracks, artists, or albums.

```bash
scrobbles latest track
scrobbles latest artist
scrobbles latest album
```

### `scrobbles milestone`

Show chronological scrobble milestones and milestone leaderboards. Supports `--copy` to copy full output (table, JSON, or CSV) before paging.

```bash
# Chronological milestones & position range filtering
scrobbles milestone
scrobbles milestone --step 100 --min 20000 --max 21000
scrobbles milestone --step 100 --reverse --limit 10
scrobbles milestone --at 25000 --copy

# Rank tracks or artists landing most often on milestones
scrobbles milestone top track --step 100 --limit 10
scrobbles milestone top artist --step 100 --min 20000 --max 27000 --copy
```

### `scrobbles daily`

"On This Day" listening retrospective and Discovery Birthdays (first-ever plays on that date).

```bash
scrobbles daily
scrobbles daily --date 05-12
scrobbles daily --date 2026-05-12
```

### `scrobbles overdue`

Surface forgotten favorites (frequently played tracks/artists you haven't listened to recently) with normalized overdue scores (`0.00`–`1.00`, calculated as `1 - 1/ratio`).

```bash
scrobbles overdue
scrobbles overdue artist --format csv
```

### `scrobbles trajectory`

Analyze listening lifecycle, discovery date, peak period, longest daily streak, momentum status (`Rising`, `Peak`, `Steady`, `Cooling Down`, `Resurging`, `Dormant`), and timeline bar chart for an artist or track. Includes fuzzy matching suggestions when no exact match is found.

```bash
scrobbles trajectory artist "MyGO!!!!!"
scrobbles trajectory track "孤壊牢"
scrobbles trajectory track "孤壊牢" -a "MyGO!!!!!"
scrobbles trajectory track "起死開戦" --by week
scrobbles trajectory track "孤壊牢" --date 2026-05-31
```

| Flag             | Default | Description                                                  |
| ---------------- | ------- | ------------------------------------------------------------ |
| `--by`           | `month` | Timeline granularity (`month` or `week`).                    |
| `--date`         | today   | Analyze history as of this date (`YYYY-MM-DD`).              |
| `-a`, `--artist` | —       | Disambiguate track by artist name (`trajectory track` only). |

### `scrobbles eras`

Automatically segment listening history into contiguous eras by comparing top-5 track overlap (Jaccard similarity) between consecutive months or weeks. Displays each era's date range, top artist, top tracks, and signature (over-indexed) tracks.

```bash
scrobbles eras
scrobbles eras --min-plays 1000 --top 5
scrobbles eras --by week --min-plays 200
scrobbles eras --copy
```

| Flag          | Default | Description                                               |
| ------------- | ------- | --------------------------------------------------------- |
| `--by`        | `month` | Period granularity for era detection (`month` or `week`). |
| `--min-plays` | `0`     | Ignore periods with fewer plays than this threshold.      |
| `--top`       | `3`     | Number of top and signature tracks to show per era.       |
| `--copy`      | `false` | Copy the generated eras report (plain text) to clipboard. |

### `scrobbles wrapped`

Display a yearly, monthly, or custom `--date` retrospective report with unified streak metrics, optional JSON export, and clipboard copy.

```bash
scrobbles wrapped                      # Current year
scrobbles wrapped --year 2026          # Full year 2026
scrobbles wrapped --year 2026 --month 11
scrobbles wrapped --date "2026-01 +3m"
scrobbles wrapped --year 2026 --json --copy
```

| Flag            | Default      | Description                                                  |
| --------------- | ------------ | ------------------------------------------------------------ |
| `--date`        | —            | Date range builder (e.g., `"2026-05"`, `"2026-01 +3m"`).     |
| `--year`        | current year | Retrospective calendar year.                                 |
| `--month`       | `0`          | Specific calendar month (`1-12`).                            |
| `-n`, `--limit` | `10`         | Number of podium items (max: `15`).                          |
| `--json`        | `false`      | Output the wrapped report as formatted JSON.                 |
| `--copy`        | `false`      | Copy the generated output (JSON or plain text) to clipboard. |

---

## Browse History & Library

### `scrobbles history`

Browse chronological scrobble history with filters.

```bash
scrobbles history --artist "MyGO!!!!!" --date 2026-05 --limit 30
```

### `scrobbles library` (alias: `list`)

Browse unique catalog items (A–Z).

```bash
scrobbles library track
scrobbles library artist
scrobbles library album
scrobbles list track
```

### `scrobbles info`

View local-first catalog metadata paired with personal listening history, library share ratio, total playtime (`plays × duration_ms`), overall/in-artist library ranks (`RANK()`), and normalized overdue score (`0.00`–`1.00`). Supports `--date` and relative presets.

```bash
scrobbles info track "騒混出" --artist "MyGO!!!!!"
scrobbles info artist "TOGENASHI TOGEARI"
scrobbles info artist "MyGO!!!!!" --date 2026-05
scrobbles info album "迷跡波" --artist "MyGO!!!!!"
```

---

## Database & Maintenance

### `scrobbles db`

Explicitly replicate between local SQLite and Turso Cloud using **Incremental Watermark + Scoped Master**, full sync (`--full`), or **Fingerprint-Diff Backfill** (`--backfill`).

```bash
# 1. Pull entire database from Turso into local SQLite (new machine setup)
scrobbles db pull --full

# 2. Pull recent changes from Turso (incremental watermark)
scrobbles db pull

# 3. Push new scrobbles and metadata to Turso Cloud (incremental)
scrobbles db push

# 4. Detect and backfill missing records via fingerprint diffing
scrobbles db push --backfill
scrobbles db pull --backfill

# 5. Compare row counts and latest scrobble timestamps
scrobbles db status

# 6. Prune orphaned/unused records from local DB
scrobbles db prune
```

| Flag                 | Default | Description                                                                                                                                 |
| -------------------- | ------- | ------------------------------------------------------------------------------------------------------------------------------------------- |
| `--full`             | `false` | Forces a full synchronization without applying the last recorded watermark (`push` / `pull` only).                                          |
| `--backfill`         | `false` | Compares `(played_at, raw_artist, raw_title)` fingerprints across both databases and transfers only missing records (`push` / `pull` only). |
| `-b`, `--batch-size` | `500`   | Rows processed per transaction batch (max: `5000`, `push` / `pull` only).                                                                   |

### `scrobbles reset`

Safely reset a single target (`local` or `turso`) while preserving aliases by default.

```bash
scrobbles reset local
scrobbles reset local --apply
scrobbles reset turso --apply --with-aliases
```

| Flag             | Default | Description                                                          |
| ---------------- | ------- | -------------------------------------------------------------------- |
| `--apply`        | `false` | Execute the two-step interactive reset confirmation flow.            |
| `--with-aliases` | `false` | Also wipe `artist_aliases` and `track_aliases` (default: preserved). |

---

## Configuration & Utilities

```bash
scrobbles config
scrobbles config key=value
scrobbles version
scrobbles update
scrobbles help
```
