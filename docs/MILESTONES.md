# Project Milestones

## Development Principles

- **Local-First:** Keep local data accessible and make remote synchronization explicit.
- **Provider-Agnostic Domain:** Isolate external scrobble/metadata APIs behind clean provider interfaces.
- **Separation of Concerns:** Maintain clear boundaries between commands, services, repositories, providers, and models.
- **Data Accuracy:** Prefer actual listening data over estimates whenever possible.
- **Performance:** Avoid unnecessary API calls, full table scans, and N+1 database queries.
- **Consistency:** Maintain predictable command behavior, output formatting, and terminology.
- **Meaningful Analytics:** Provide listening insights that are useful beyond basic scrobble counts.

## Development Timeline

| Version | Milestone                                                        | Status    |
| ------- | ---------------------------------------------------------------- | --------- |
| v1.0.0  | Initial Release                                                  | Completed |
| v1.1.0  | XDG Base Directory Support                                       | Completed |
| v1.2.0  | Artist, Album, and Latest Scrobbles                              | Completed |
| v1.3.0  | Track Statistics and Command Improvements                        | Completed |
| v1.4.0  | Listening Statistics and Background Sync                         | Completed |
| v1.5.0  | Library Browser and Information                                  | Completed |
| v1.6.0  | Data Accuracy and Architecture Improvements                      | Completed |
| v1.7.0  | Local-First Architecture                                         | Completed |
| v1.8.0  | Retrospective Music Wrapped                                      | Completed |
| v2.0.0  | Multi-Provider Migration, CLI Config, Backfill & English UI      | Completed |
| v2.1.0  | Date Range Builder, Relative Presets & Rocksky Provider          | Completed |
| v2.2.0  | Duplicate Scrobble Cleanup, Milestones & Artist Alias Support    | Completed |
| v2.3.0  | Milestone Top Leaderboards, Symmetric Alias CLI & Flag Parity    | Completed |
| v2.4.0  | Time-Series Stats Breakdown, Single-Pass Milestone & Range UX    | Completed |
| v3.0.0  | Foundation, Storage (Schema v4) & Styled CLI                     | Completed |
| v3.1.0  | Extended Analytics, Manual Durations & Safe Maintenance          | Completed |
| v3.2.0  | Machine-Readable Global Output                                   | Completed |
| v3.3.0  | Config, Flag Polish, ATProto Cursor & Platform DB Defaults       | Completed |
| v3.4.0  | Analytics Maturity, Diversity, Alias Audit & Query Optimizations | Completed |
| v3.5.0  | Listening Narrative (`scrobbles story`)                          | Planned   |

## Release History

### v1.0.0 — Initial Release

- Implemented the core Last.fm CLI client.
- Added configuration management, database integration, models, and services.
- Introduced `list`, `sync`, `stats`, `resolve`, and `version` commands.

### v1.1.0 — XDG Base Directory Support

- Adopted the XDG Base Directory specification.
- Added build scripts and updated project documentation.

### v1.2.0 — Artist, Album, and Latest Scrobbles

- Added top artists and top albums commands.
- Introduced the latest scrobbles command.

### v1.3.0 — Track Statistics and Command Improvements

- Added top tracks command.
- Introduced nested subcommands for latest scrobbles.

### v1.4.0 — Listening Statistics and Background Sync

- Added statistics overview and listening habits.
- Implemented automatic background synchronization every two hours.
- Standardized latest command structure and added day, week, and month sync support.

### v1.5.0 — Library Browser and Information

- Introduced the `info` command.
- Added library browsing capabilities.
- Distinguished listening history from synchronization logs.

### v1.6.0 — Data Accuracy and Architecture Improvements

- Improved calendar and statistics grouping and added track title normalization through `aliases.json`.
- Replaced estimated track durations with actual durations via Last.fm `track.getInfo`.
- Introduced the repository pattern, separated service responsibilities, implemented lazy DI, and eliminated N+1 resolution queries.
- Fixed lazy getter behavior and standardized command helpers and output formatting.

### v1.7.0 — Local-First Architecture

- Adopted SQLite as the primary local data store.
- Introduced explicit Turso push and pull replication.
- Established a local-first synchronization workflow.

### v1.8.0 — Retrospective Music Wrapped

- Added the `wrapped` command with `--year` and `--month` calendar filters.
- Added listening insights, timeline visualizations, JSON export, default top-10 podiums, and English UI labels.

### v2.0.0 — Multi-Provider Migration, CLI Config, Backfill & English UI

- Migrated to a multi-provider architecture supporting ListenBrainz, teal.fm, and Last.fm.
- Moved primary configuration to XDG `config.json` with `scrobbles config`.
- Added fingerprint-diff backfill (`--backfill`) for Turso replication and updated `.env.example` with multi-provider variables.
- Standardized all CLI output and documentation in English.

### v2.1.0 — Date Range Builder, Relative Presets & Rocksky Provider

- Added the flexible `--date` range builder and relative period presets (`--yesterday`, `--last-week`, `--last-month`, `--last-year`).
- Added Rocksky provider support via a shared AT Protocol resolver.
- Added `--json` and `--copy` support to `wrapped`, fixed `longest_streak`, and refined `stats` duration display.

### v2.2.0 — Duplicate Scrobble Cleanup, Milestones & Artist Alias Support

- Added `scrobbles dedupe` for cross-provider duplicate detection and cleanup.
- Added `scrobbles milestone` for chronological scrobble tracking.
- Added artist name alias normalization across CLI commands and analytics.

### v2.3.0 — Milestone Top Leaderboards, Symmetric Alias CLI & Flag Parity

- Added `scrobbles milestone top [track|artist]` leaderboards.
- Standardized symmetric `alias track|artist` subcommands.
- Unified `--reverse` and `--limit` flag behavior across milestone commands.

### v2.4.0 — Time-Series Stats Breakdown, Single-Pass Milestone & Range UX

- Added time-series breakdown charts (`--by`) to `scrobbles stats` and optimized milestone queries using a single-pass CTE.
- Enforced strict date range bounds across `stats` breakdown granularities and added `--min`/`--max` position filters to milestones.
- Enriched `stats` insights, aligned breakdown layout, optimized repository SQL queries, flattened `replica`, and modularized services.

### v3.0.0 — Foundation, Storage & Styled CLI

- Implemented schema v4 migrations with `PRAGMA user_version` and `NULL`-when-identical storage.
- Migrated artist and track aliases to database-backed storage.
- Refined Turso Cloud replication for schema v4.
- Introduced `lipgloss`-based cards, tables, and CJK-aware width alignment.
- Added `scrobbles update` self-update support and removed the tracked compiled `scrobbles` binary from the repository.

### v3.1.0 — Extended Analytics, Manual Durations & Safe Maintenance

- **Database Pruning & Zero-Play Guard (`scrobbles db prune`):** Added orphaned/unused record cleanup and a 0-play guard in `FetchMissingDurations`.
- **Safe Single-Target Reset (`scrobbles reset`):** Added targeted reset commands for local SQLite or Turso Cloud databases.
- **Manual Duration Management (`scrobbles duration`):** Added manual duration commands with fuzzy track matching and `db push`/`pull` duration sync flags.
- **Period-over-Period Comparisons (`--compare`):** Added delta comparisons against the previous period in `stats` and `top`.
- **Discovery & Retrospective Commands (`daily`, `overdue`):** Added "On This Day" (`daily`) and forgotten favorites (`overdue`) analytics.
- **Listening Trajectory (`scrobbles trajectory`):** Added artist/track lifecycle analysis with `--date`, `--by`, momentum status (`Steady` band and rolling 30d peak logic in v3.1.3), timeline chart, and fuzzy suggestions.
- **Listening Eras (`scrobbles eras`):** Added chronological era segmentation using top-5 track Jaccard similarity, styled card layout, signature tracks, and `--copy` clipboard export.
- **Sync, Replica & CLI Hardening (v3.1.1–v3.1.3):** Added Turso batch push retry with backoff, fixed `scrobbles update` tag matching, resolved the `sync` ↔ `dedupe` alias loop in `InsertBatch`, added Rocksky to root help, and added `-a`/`-n` flag shorthands.

### v3.2.0 — Machine-Readable Global Output

- Added global `--format table|json|csv` (with `--json` shorthand) across query commands.
- Automatically disabled interactive pagers (`milestone`) when output format is `json` or `csv`.
- Standardized JSON and CSV schemas for external scripts and integrations.

### v3.3.0 — Config, Flag Polish, ATProto Cursor & Platform DB Defaults

- **Local DB Path Configuration:** Added `db.path` / `local_db_path` support in `scrobbles config` (v3.3.0) and standardized platform-native default paths on Windows and macOS with legacy fallback (v3.3.3).
- **CLI Flag Polish & Parity:** Added `-a`/`--artist` on `top track`, scoped `db` flags to `push`/`pull`, added `--date` & presets parity to `info`, pagination to `duration list`, renamed `list` to `library` (keeping `list` alias), and expanded `--copy` across query commands including `milestone` (v3.3.2).
- **ATProto & Incremental Sync:** Added synthetic TID cursor jumping for `O(1)` date jumps in `tealfm`/`rocksky` (v3.3.0) and changed default `scrobbles sync` to resume from `MAX(played_at)` (v3.3.1).
- **Install Scripts & Testing:** Added cross-platform `install.sh` / `install.ps1` with SHA-256 verification and expanded core unit tests (v3.3.2).

### v3.4.0 — Analytics Maturity, Diversity, Alias Audit & Query Optimizations

- **`scrobbles diversity`:** Added variance (unique-to-total ratios), top-1 artist concentration, and first-ever discovery rate metrics with `--compare`, `--copy`, `--format table|json`, and constant-memory streaming (`StreamAllPlaysForDiversity`).
- **Normalized Overdue & Info Metrics:** Added `0.00`–`1.00` normalized overdue scoring (`1 - 1/ratio`) in `overdue`/`info`, plus total playtime (`plays × duration_ms`) and library ranks (`RANK()`) in `info`.
- **Unified Habit Metrics:** Introduced shared `internal/service/habit_metrics.go` (`ComputeStreaks`, `ComputeSessions`), standardizing session idle gap to 30 minutes in `stats` and reusing `ComputeStreaks` in `wrapped`.
- **Alias Audit & Query Performance:** Added `scrobbles alias audit`, combined `GetArtistPlayStats` and `GetArtistPlaytimeStats` into single-pass `GetArtistStatsWithPlaytime`, verified `EXPLAIN QUERY PLAN` indexes on 29k+ rows, and cleaned up empty `artist` columns in `top artist`/`overdue artist` CSV exports.
- **Release Archives:** Organized versioned release notes under `docs/changelogs/` (`v1.0.md`–`v3.4.md`).

---

_Last updated: December 26, 2026_
