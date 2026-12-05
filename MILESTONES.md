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

| Version | Milestone                                                   | Status    |
| ------- | ----------------------------------------------------------- | --------- |
| v1.0.0  | Initial Release                                             | Completed |
| v1.1.0  | XDG Base Directory Support                                  | Completed |
| v1.2.0  | Artist, Album, and Latest Scrobbles                         | Completed |
| v1.3.0  | Track Statistics and Command Improvements                   | Completed |
| v1.4.0  | Listening Statistics and Background Sync                    | Completed |
| v1.5.0  | Library Browser and Information                             | Completed |
| v1.6.0  | Data Accuracy and Architecture Improvements                 | Completed |
| v1.7.0  | Local-First Architecture                                    | Completed |
| v1.8.0  | Retrospective Music Wrapped                                 | Completed |
| v2.0.0  | Multi-Provider Migration, CLI Config, Backfill & English UI | Completed |
| v2.1.0  | Relative Date Range Presets                                 | Planned   |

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
- **XDG JSON Configuration (`scrobbles config`):** Migrated primary configuration to `~/.config/scrobbles/config.json` with `.env` override/migration support and interactive CLI management (`config`, `config set`).
- **Fingerprint-Diff Backfill (`scrobbles db push|pull --backfill`):** Added composite fingerprint set-difference replication (`played_at`, `raw_artist`, `raw_title`) with chunked tuple lookups and Scoped Master Sync to repair out-of-order historical gaps without full database transfers.
- **Full English UI & Standardization:** Standardized all CLI descriptions, prompts, progress logs, error messages, and documentation in English.

## Planned Roadmap

### v2.1.0 — Relative Date Range Presets

- Add named relative period flags (`--yesterday`, `--last-week`, `--last-month`, `--last-year`) and dynamic relative offsets (`--last <N>d/w/m`) across `sync`, `stats`, and `top`.

---

_Last updated: December 5, 2026_
