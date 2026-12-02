# Project Milestones

## Development Principles

- **Local-First:** Keep local data accessible and make remote synchronization explicit.
- **Separation of Concerns:** Maintain clear boundaries between commands, services, repositories, and models.
- **Data Accuracy:** Prefer actual listening data over estimates whenever possible.
- **Performance:** Avoid unnecessary API calls and database queries.
- **Consistency:** Maintain predictable command behavior, output formatting, and terminology.
- **Meaningful Analytics:** Provide listening insights that are useful beyond basic scrobble counts.

## Development Timeline

| Version | Milestone                                      | Status      |
| ------- | ---------------------------------------------- | ----------- |
| v1.0.0  | Initial Release                                | Completed   |
| v1.1.0  | XDG Base Directory Support                     | Completed   |
| v1.2.0  | Artist, Album, and Latest Scrobbles            | Completed   |
| v1.3.0  | Track Statistics and Command Improvements      | Completed   |
| v1.4.0  | Listening Statistics and Background Sync       | Completed   |
| v1.5.0  | Library Browser and Information                | Completed   |
| v1.6.0  | Data Accuracy and Architecture Improvements    | Completed   |
| v1.7.0  | Local-First Architecture                       | Completed   |
| v1.8.0  | Retrospective Music Wrapped                    | Completed   |
| v2.0.0  | ListenBrainz Migration, CLI Config, English UI | In Progress |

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

## Current Development

### v2.0.0 — ListenBrainz Migration, CLI Config & Full English UI

Migrating the default scrobble sync provider to ListenBrainz following Last.fm's Pro-only API restriction on `user.getRecentTracks`, while standardizing configuration and English localization across the entire CLI.

Planned features:

- **ListenBrainz Integration:** Implement a ListenBrainz API client normalized to the existing internal scrobble domain models, set as the default sync provider.
- **Legacy Last.fm Support:** Retain Last.fm as an optional provider with explicit warnings regarding Last.fm Pro subscription requirements for scrobble history fetching.
- **CLI Configuration Management:** Introduce `scrobbles config` (e.g., `source=LISTENBRAINZ|LASTFM`) to manage provider selection and settings directly from the terminal.
- **Full English UI & Standardization:** Standardize all CLI commands, prompts, error messages, and documentation in English.

---

_Last updated: December 2, 2026_
