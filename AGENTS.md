# Project Architecture & Engineering Guidelines

## Project Overview

`scrobbles-cli` is a Go CLI application for syncing, normalizing,
enriching, and analyzing personal music listening history across
ListenBrainz, teal.fm, Rocksky, and Last.fm backed by a local-first
SQLite database with explicit Turso (libSQL) cloud replication.

- **Module:** `github.com/mbagusaditya/scrobbles-cli`
- **Language:** Go (Cobra CLI framework)
- **Database Engine:** Local SQLite (`modernc.org/sqlite`) + Turso
  (libSQL) via standard `database/sql` (`*sql.DB`)

## Core Architecture & Request Flow

Every command follows a strict unidirectional dependency chain:

```text
user ──► cmd/root.go ──► specific cmd/*.go ──► App (Lazy DI) ──► service ──► repository / provider ──► *sql.DB / JSON / HTTP

```

### Directory Structure

```text
scrobbles-cli/
├── AGENTS.md
├── LICENSE
├── README.md
├── build.sh
├── cli
├── cmd
│   ├── alias.go
│   ├── alias_io.go
│   ├── alias_rules.go
│   ├── alias_suggest.go
│   ├── app.go
│   ├── app_services.go
│   ├── config.go
│   ├── daily.go
│   ├── db.go
│   ├── db_prune.go
│   ├── dedupe.go
│   ├── duration.go
│   ├── eras.go
│   ├── error.go
│   ├── format.go
│   ├── helper.go
│   ├── history.go
│   ├── info.go
│   ├── latest.go
│   ├── list.go
│   ├── milestone.go
│   ├── overdue.go
│   ├── reset.go
│   ├── resolve.go
│   ├── root.go
│   ├── stats.go
│   ├── sync.go
│   ├── top.go
│   ├── trajectory.go
│   ├── update.go
│   ├── version.go
│   └── wrapped.go
├── data
│   └── scrobbles.dev.db
├── docs
│   ├── MILESTONES.md
│   ├── commands.md
│   └── roadmap
│       ├── v3.0.md
│       └── v3.1.md
├── go.mod
├── go.sum
├── internal
│   ├── config
│   │   ├── alias.go
│   │   └── config.go
│   ├── db
│   │   ├── db.go
│   │   ├── migrate.go
│   │   ├── schema.go
│   │   ├── sqlite.go
│   │   └── turso.go
│   ├── model
│   │   ├── alias.go
│   │   ├── alias_suggest.go
│   │   ├── artist.go
│   │   ├── daily.go
│   │   ├── dedupe.go
│   │   ├── duration.go
│   │   ├── eras.go
│   │   ├── helper.go
│   │   ├── info.go
│   │   ├── latest.go
│   │   ├── library.go
│   │   ├── milestone.go
│   │   ├── overdue.go
│   │   ├── provider.go
│   │   ├── prune.go
│   │   ├── replica.go
│   │   ├── reset.go
│   │   ├── resolver.go
│   │   ├── scrobble.go
│   │   ├── stats.go
│   │   ├── top.go
│   │   ├── track.go
│   │   ├── trajectory.go
│   │   └── wrapped.go
│   ├── output
│   │   └── output.go
│   ├── period
│   │   ├── builder.go
│   │   ├── compare.go
│   │   └── range.go
│   ├── provider
│   │   ├── atproto
│   │   │   └── resolver.go
│   │   ├── lastfm
│   │   │   └── client.go
│   │   ├── listenbrainz
│   │   │   ├── client.go
│   │   │   └── metadata.go
│   │   ├── provider.go
│   │   ├── rocksky
│   │   │   └── client.go
│   │   └── tealfm
│   │       └── client.go
│   ├── repository
│   │   ├── alias_repository.go
│   │   ├── alias_suggest_repository.go
│   │   ├── daily_repository.go
│   │   ├── dedupe_repository.go
│   │   ├── duration_repository.go
│   │   ├── eras_repository.go
│   │   ├── info_repository.go
│   │   ├── latest_repository.go
│   │   ├── library_repository.go
│   │   ├── milestone_repository.go
│   │   ├── overdue_repository.go
│   │   ├── prune_repository.go
│   │   ├── replica_alias.go
│   │   ├── replica_artist.go
│   │   ├── replica_repository.go
│   │   ├── replica_scrobble.go
│   │   ├── replica_track.go
│   │   ├── reset_repository.go
│   │   ├── resolver_repository.go
│   │   ├── scrobble_repository.go
│   │   ├── stats_repository.go
│   │   ├── top_repository.go
│   │   ├── track_repository.go
│   │   └── trajectory_repository.go
│   ├── service
│   │   ├── alias_index.go
│   │   ├── alias_service.go
│   │   ├── alias_suggest.go
│   │   ├── daily_service.go
│   │   ├── dedupe_service.go
│   │   ├── duration_service.go
│   │   ├── eras_service.go
│   │   ├── info_service.go
│   │   ├── latest_service.go
│   │   ├── library_service.go
│   │   ├── milestone_service.go
│   │   ├── overdue_service.go
│   │   ├── prune_service.go
│   │   ├── replica_service.go
│   │   ├── replica_sync.go
│   │   ├── reset_service.go
│   │   ├── resolver_service.go
│   │   ├── scrobble_service.go
│   │   ├── stats_aggregator.go
│   │   ├── stats_breakdown.go
│   │   ├── stats_service.go
│   │   ├── top_service.go
│   │   ├── trajectory_service.go
│   │   └── wrapped_service.go
│   ├── textutil
│   │   └── fuzzy.go
│   └── ui
│       ├── card.go
│       ├── pager.go
│       ├── render.go
│       ├── table.go
│       ├── theme.go
│       └── width.go
├── main.go
├── notes.txt
├── schema.sql
├── schema.v3.sql
└── scripts
    └── install-service.sh

22 directories, 146 files
```

## Architectural Conventions & Design Rules

### 1. Provider Abstraction (`internal/provider/`)

- External API integrations must implement `provider.ScrobbleProvider`
  and/or `provider.MetadataProvider` and normalize responses into
  `internal/model` DTOs (`ScrobbleItem`, `ArtistInfo`, `TrackInfo`,
  `AlbumInfo`).
- AT Protocol providers (`tealfm`, `rocksky`) must reuse
  `internal/provider/atproto.IdentityResolver` for handle/DID
  resolution and `com.atproto.repo.listRecords` calls rather than
  duplicating XRPC transport logic.
- `internal/service/` and `internal/repository/` must remain completely
  **provider-agnostic**—never import `internal/provider/*` subpackages
  inside service or repository packages.

### 2. Unified `internal/repository/` Package

- **Do NOT** split domain repositories into driver sub-packages
  (`repository/sqlite`, `repository/turso`).
- Both local SQLite and Turso share the exact same SQLite SQL dialect
  and `database/sql` interface.
- Connection routing (`file:...` vs `libsql://...`) is handled
  exclusively inside `internal/db`. Every SQL repository accepts
  `*sql.DB` via its `New<Domain>Repository(db *sql.DB)` constructor.

### 3. Lazy Dependency Injection (`cmd/app.go`)

- `cmd/root.go` must **never** open a database connection in
  `PersistentPreRunE`.
- Lightweight commands (`version`, `help`, `alias`, `config`) must
  execute without triggering `db.Connect`.
- Each subcommand validates CLI flags first, then retrieves its
  required service via `app.<Domain>Service()`.
- `App.Close()` is called once in `rootCmd.PersistentPostRunE` and
  safely closes `*sql.DB` (both local and remote Turso handles) only if
  initialized.

### 4. CLI Flag, Date Range & Zero-CGO Utility Discipline (`cmd/helper.go`)

- Commands that do not accept positional arguments (`sync`, `stats`,
  `top` leaf commands, `history`, `wrapped`) must declare
  `Args: cobra.NoArgs` so unquoted tokens (e.g. accidental trailing
  offsets) fail fast instead of being silently ignored.
- All period filtering (`--date`, `--from`/`--to`, current/previous
  presets) routes through `parsePeriodRange` / `parseDateBuilder` in
  `cmd/helper.go` with inclusive calendar boundaries.
- System integrations such as clipboard export (`copyToClipboard`) must
  shell out to native OS/WSL tools (`powershell.exe` with UTF-8 encoding,
  `pbcopy`, `wl-copy`, `xclip`, `xsel`) rather than introducing CGO or
  platform-specific GUI dependencies.

### 5. Track Title Canonicalization (`AliasService`)

- Track title aliases are stored locally in `aliases.json`
  (`AliasRepository`) and indexed in-memory with multi-hop cycle
  protection (`maxAliasResolutionHops = 5`).
- Any domain aggregating or querying tracks (`ScrobbleService`,
  `TopService`, `LibraryService`, `LatestService`, `InfoService`,
  `StatsService`, `ResolverService`, `WrappedService`) must normalize
  track titles through `AliasService.ResolveTrackTitle(artist, title)`
  (or `ExpandTrackTitles` for multi-variant lookup).
- For track rankings/lists (`TopTracks`, `ListLibraryTracks`,
  `GetLatestTracks`), raw `(artist, title)` counts/timestamps are
  fetched unpaginated from SQL, merged by canonical key in Go, sorted,
  and sliced in memory so alias variants never split across separate
  entries.

### 6. Query, Replication & Memory Discipline

- **No N+1 Queries in Batches:**
  `ResolverRepository.LinkUnresolvedBatch` preloads existing `artists`
  and `tracks` into Go maps within the transaction (`2 SELECT`s total)
  and uses comparable Go structs (`trackLookupKey`) as map keys
  instead of string-concatenated composite keys.
- **Scoped Master & Fingerprint-Diff Replication:** `ReplicaService`
  only syncs `artists` and `tracks` referenced by candidate
  `scrobble_logs`. For `--backfill`, composite fingerprints
  `(played_at, raw_artist, raw_title)` are diffed in Go and fetched in
  250-tuple SQL chunks (`750` bind parameters max, safely below
  SQLite's `999` limit).
- **Single-Roundtrip Conditional Stats:** `InfoRepository` computes
  total library scrobbles alongside entity play counts,
  `MIN(played_at)`, and `MAX(played_at)` in a single `CASE WHEN` query
  to minimize network roundtrips.
- **Streaming Stats Aggregation:**
  `StatsRepository.StreamScrobbleRows` streams rows via callback
  rather than loading all `scrobble_logs` into a slice, keeping memory
  usage constant.

### 7. Naming, Language & Layer Boundaries

- **Models (`internal/model`):** Input filters (`*Filter`) and output
  DTOs (`*Result`, `*Item`) live in `internal/model`, never in
  `internal/service`.
- **Services (`internal/service`):** Zero raw SQL strings or
  `database/sql` imports allowed inside `internal/service`.
- **Plurality:** Use `stats` (plural) consistently across
  `StatsRepository`, `StatsService`, `stats_repository.go`,
  `stats_service.go`, and `cmd/stats.go`.
- **Language Standard:** All user-facing CLI text, flags, error
  messages, comments, and documentation must be written in English.
