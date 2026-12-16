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
| v2.4.0  | Time-Series Stats Breakdown, Single-Pass Milestone & Range UX | Currently |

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
- **v1.8.1:** Added listening rhythm, taste rotation, listener archetypes, calendar/monthly timeline visualizations, JSON export, default top-10 podiums, and English output labels.

### v2.0.0 — Multi-Provider Migration, CLI Config, Backfill & English UI

- **Multi-Provider Architecture (`internal/provider`):** Decoupled external API clients behind `ScrobbleProvider` and `MetadataProvider` interfaces, supporting **ListenBrainz** (new default), **teal.fm** (AT Protocol), and **Last.fm** (legacy sync + fallback metadata/duration lookup).
- **XDG JSON Configuration (`scrobbles config`):** Migrated primary configuration to `~/.config/scrobbles/config.json` with `.env` override/migration support and interactive CLI management (`scrobbles config key=value`).
- **Fingerprint-Diff Backfill (`scrobbles db push|pull --backfill`):** Added composite fingerprint set-difference replication (`played_at`, `raw_artist`, `raw_title`) with chunked tuple lookups and Scoped Master Sync to repair out-of-order historical gaps without full database transfers.
- **Full English UI & Standardization:** Standardized all CLI descriptions, prompts, progress logs, error messages, and documentation in English.
- **v2.0.1:** Updated `.env.example` with multi-provider variables.

### v2.1.0 — Date Range Builder, Relative Presets & Rocksky Provider

- **Date Range Builder (`--date`):** Added flexible `--date` anchor parsing (`YYYY`, `YYYY-MM`, `YYYY-MM-DD`, `today`, `yesterday`) with inclusive relative offsets (`+Nd`, `-Nd`, `+Nw`, `-Nw`, `+Nm`, `-Nm`, `+Ny`, `-Ny`) in both spaced (`"2026-05-01 +5d"`) and compact (`2026-05-01+5d`) formats across `sync`, `stats`, `top`, `history`, and `wrapped`, enforced with `cobra.NoArgs` positional argument protection.
- **Relative Date Range Presets:** Added shorthand previous-period flags (`--yesterday`, `--last-week`, `--last-month`, `--last-year`) alongside existing current-period flags.
- **Rocksky Provider (`source=ROCKSKY`):** Extracted a shared AT Protocol DID/PDS resolver (`internal/provider/atproto`) used by both `teal.fm` and `rocksky`, and implemented public XRPC ingestion for `app.rocksky.scrobble` records without requiring an App Password.
- **Wrapped JSON Export & Clipboard Copy (`--json`, `--copy`):** Added structured `snake_case` JSON output and zero-dependency cross-platform UTF-8 clipboard support to `scrobbles wrapped`, alongside fixing consecutive-day `longest_streak` calculation in `WrappedService`.
- **Stats Duration Display Polish:** Refined `scrobbles stats` duration formatting so complete or near-complete duration coverage (`ActualDurationCount == TotalScrobbles || ActualDurationRatio >= 99.95`) omits the approximate `~` prefix and `[100.0% actual duration]` suffix.

### v2.2.0 — Duplicate Scrobble Cleanup, Milestones & Artist Alias Support

- **Duplicate Scrobble Cleanup (`scrobbles dedupe`):** Added chronological cluster detection to identify and clean up duplicate scrobble records within a configurable `--window` (default `30s`) caused by cross-provider timestamp drift or alias variants, retaining the richest metadata record (`track_id` and `raw_album`).
- **Chronological Scrobble Milestones (`scrobbles milestone`):** Added milestone tracking to inspect every N-th scrobble (`--step`, default `1000`) or query an exact chronological scrobble position (`--at`).
- **v2.2.1:** Extended `aliases.json` and `AliasService` with **Artist Name Alias Normalization** (`scrobbles alias artist add|list|remove`), merging canonical artist variants across `top`, `stats`, `info`, `latest`, `list`, `wrapped`, `sync`, `resolve`, `dedupe`, and `milestone` without mutating raw database rows.

### v2.3.0 — Milestone Top Leaderboards, Symmetric Alias CLI & Flag Parity

- **Milestone Top Leaderboards (`scrobbles milestone top [track|artist]`):** Added leaderboard rankings showing which canonical tracks or artists appeared most frequently on chronological milestone positions, complete with share percentages and milestone number previews.
- **Symmetric Alias Subcommands (`scrobbles alias track|artist add|list|remove`):** Standardized track and artist alias management under symmetric noun-verb subcommands while retaining backward-compatible root shortcuts.
- **Ordering & Limit Flag Parity (`--reverse`, `--limit`):** Standardized `-r/--reverse` and `-n/--limit` flags across `milestone` and `milestone top` for consistent ascending/descending inspection.

### v2.4.0 — Time-Series Stats Breakdown, Single-Pass Milestone & Range UX

- **Time-Series Breakdown Visualization (`scrobbles stats --by`):** Added ASCII bar distribution charts (`Hourly`, `Daily`, `Weekly`, `Monthly`, `Yearly`) to `scrobbles stats` with automatic interval selection, `--by` override (`hour`, `day`, `week`, `month`, `year`), and range span guardrails.
- **Single-Pass Milestone CTE Optimization:** Eliminated N+1 `LIMIT/OFFSET` queries in `MilestoneRepository` by computing `ROW_NUMBER()` and `COUNT(*) OVER ()` in a single CTE scan, alongside reverse-offset lookups for upper-half single-position queries.
- **v2.4.1:** Enforced strict `rangeStart`–`rangeEnd` bounds across all `stats` breakdown granularities so out-of-window months or hours are never padded as zero.
- **v2.4.2:** Added inclusive `--min` and `--max` scrobble position range filters to `milestone` and `milestone top` for jumping directly into specific milestone windows without manual offset math.

---

_Last updated: December 17, 2026_
