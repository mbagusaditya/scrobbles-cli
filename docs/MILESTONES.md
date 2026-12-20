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

| Version | Milestone                                                     | Status    |
| ------- | ------------------------------------------------------------- | --------- |
| v1.0.0  | Initial Release                                               | Completed |
| v1.1.0  | XDG Base Directory Support                                    | Completed |
| v1.2.0  | Artist, Album, and Latest Scrobbles                           | Completed |
| v1.3.0  | Track Statistics and Command Improvements                     | Completed |
| v1.4.0  | Listening Statistics and Background Sync                      | Completed |
| v1.5.0  | Library Browser and Information                               | Completed |
| v1.6.0  | Data Accuracy and Architecture Improvements                   | Completed |
| v1.7.0  | Local-First Architecture                                      | Completed |
| v1.8.0  | Retrospective Music Wrapped                                   | Completed |
| v2.0.0  | Multi-Provider Migration, CLI Config, Backfill & English UI   | Completed |
| v2.1.0  | Date Range Builder, Relative Presets & Rocksky Provider       | Completed |
| v2.2.0  | Duplicate Scrobble Cleanup, Milestones & Artist Alias Support | Completed |
| v2.3.0  | Milestone Top Leaderboards, Symmetric Alias CLI & Flag Parity | Completed |
| v2.4.0  | Time-Series Stats Breakdown, Single-Pass Milestone & Range UX | Completed |
| v3.0.0  | Foundation, Storage (Schema v4) & Styled CLI                  | Completed |
| v3.1.0  | Extended Analytics, Manual Durations & Safe Maintenance       | Currently |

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
- Standardized latest command structure.
- **v1.4.1:** Added day, week, and month synchronization support.

### v1.5.0 — Library Browser and Information

- Introduced the `info` command.
- Added library browsing capabilities.
- Distinguished listening history from synchronization logs.

### v1.6.0 — Data Accuracy and Architecture Improvements

- Improved calendar and statistics grouping.
- Added track title normalization through `aliases.json`.
- **v1.6.1:** Replaced estimated track durations with actual durations retrieved through Last.fm `track.getInfo`.
- **v1.6.2:** Introduced the repository pattern, separated service responsibilities, implemented lazy dependency injection, and eliminated N+1 resolution queries.
- **v1.6.3:** Fixed lazy getter behavior.
- **v1.6.4:** Standardized command helpers and output formatting.

### v1.7.0 — Local-First Architecture

- Adopted SQLite as the primary local data store.
- Introduced explicit Turso push and pull replication.
- Established a local-first synchronization workflow.

### v1.8.0 — Retrospective Music Wrapped

- Added the `wrapped` command with `--year` and `--month` calendar filters.
- **v1.8.1:** Added listening insights, timeline visualizations, JSON export, default top-10 podiums, and English UI labels.

### v2.0.0 — Multi-Provider Migration, CLI Config, Backfill & English UI

- Migrated to a multi-provider architecture supporting ListenBrainz, teal.fm, and Last.fm.
- Moved primary configuration to XDG `config.json` with `scrobbles config`.
- Added fingerprint-diff backfill (`--backfill`) for Turso replication.
- Standardized all CLI output and documentation in English.
- **v2.0.1:** Updated `.env.example` with multi-provider variables.

### v2.1.0 — Date Range Builder, Relative Presets & Rocksky Provider

- Added the flexible `--date` range builder and relative period presets (`--yesterday`, `--last-week`, `--last-month`, `--last-year`).
- Added Rocksky provider support via a shared AT Protocol resolver.
- Added `--json` and `--copy` support to `wrapped`, fixed `longest_streak`, and refined `stats` duration display.

### v2.2.0 — Duplicate Scrobble Cleanup, Milestones & Artist Alias Support

- Added `scrobbles dedupe` for cross-provider duplicate detection and cleanup.
- Added `scrobbles milestone` for chronological scrobble tracking.
- **v2.2.1:** Added artist name alias normalization across CLI commands and analytics.

### v2.3.0 — Milestone Top Leaderboards, Symmetric Alias CLI & Flag Parity

- Added `scrobbles milestone top [track|artist]` leaderboards.
- Standardized symmetric `alias track|artist` subcommands.
- Unified `--reverse` and `--limit` flag behavior across milestone commands.

### v2.4.0 — Time-Series Stats Breakdown, Single-Pass Milestone & Range UX

- Added time-series breakdown charts (`--by`) to `scrobbles stats`.
- Optimized milestone queries using a single-pass CTE.
- **v2.4.1:** Enforced strict date range bounds across `stats` breakdown granularities.
- **v2.4.2:** Added `--min` and `--max` position range filters to milestone commands.
- **v2.4.3:** Enriched `stats` insights and aligned breakdown layout.
- **v2.4.4:** Optimized repository SQL queries, flattened the `replica` package, and modularized services.

### v3.0.0 — Foundation, Storage & Styled CLI

- Implemented schema v4 migrations with `PRAGMA user_version` and `NULL`-when-identical storage.
- Migrated artist and track aliases to database-backed storage.
- Refined Turso Cloud replication for schema v4.
- Introduced `lipgloss`-based cards, tables, and CJK-aware width alignment.
- Removed the tracked compiled `scrobbles` binary from the repository.

### v3.1.0 — Extended Analytics, Manual Durations & Safe Maintenance

- **Database Pruning & Zero-Play Guard (`scrobbles db prune`):** Added orphaned/unused record cleanup and a 0-play guard in `FetchMissingDurations`.
- **Safe Single-Target Reset (`scrobbles reset`):** Added targeted reset commands for local SQLite or Turso Cloud databases.
- **Manual Duration Management (`scrobbles duration`):** Added manual duration commands with fuzzy track matching and `db push`/`pull` duration sync flags.
- **Period-over-Period Comparisons (`--compare`):** Added delta comparisons against the previous period in `stats` and `top`.
- **Discovery & Retrospective Commands (`daily`, `overdue`):** Added "On This Day" (`daily`) and forgotten favorites (`overdue`) analytics.
- **Sync Duplicate Fix:** Prevented duplicate re-inserts against linked schema v4 rows during `sync`.
- **Listening Trajectory (`scrobbles trajectory`):** Added artist/track lifecycle analysis with `--date`, `--by`, momentum status, timeline chart, and fuzzy suggestions.
- **Listening Eras (`scrobbles eras`):** Added chronological era segmentation using top-5 track Jaccard similarity, styled card layout, signature (over-indexed) tracks, and `--copy` plain-text clipboard expo

### v3.1.1 — Retry Resilience, CLI Polish & Shorthand Parity

- **Turso Batch Push Retry (`replica_repository.go`, `replica_scrobble.go`):** Added `isTransientNetworkErr` and `withReplicaRetry` (up to 3 retries with exponential backoff: 500ms, 1s, 2s) on `UpsertScrobbleLogsBatch` to recover from transient network errors (`EOF`, `io.ErrUnexpectedEOF`, `connection reset`, `broken pipe`, timeouts).
- **CLI Help & Metadata Polish (`cmd/root.go`, `cmd/version.go`):** Added **Rocksky** to the root command description and translated `version` command descriptions and comments to English.
- **Flag Shorthand Parity (`cmd/trajectory.go`, `cmd/duration.go`, `cmd/dedupe.go`):** Added `-a` shorthand for `--artist` on `trajectory track`, `duration set`, and `duration clear`, plus `-n` shorthand for `--limit` on `dedupe`.
- **Command Reference Sync (`docs/commands.md`):** Updated flag tables and examples for `duration`, `dedupe`, and `trajectory` to reflect the new shorthands.

---

_Last updated: December 20, 2026_
