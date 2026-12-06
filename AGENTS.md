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
├── main.go                           # Entry point calling cmd.Execute()
├── build.sh                          # Build script + XDG config sync (.env -> config.json)
├── cmd/
│   ├── app.go                        # Lazy DI Container (App struct) caching DB, providers, & services
│   ├── root.go                       # Root Cobra command & PersistentPostRunE cleanup (app.Close())
│   ├── alias.go                      # Track title normalization rules (JSON-backed, zero DB)
│   ├── config.go                     # CLI configuration viewer & mutator (config.json)
│   ├── db.go                         # Explicit SQLite <-> Turso replication (push, pull, status, --backfill)
│   ├── error.go                      # User-facing error translation & formatting
│   ├── format.go                     # Column alignment & thousand-separator formatting helpers
│   ├── helper.go                     # Date range builder (--date), relative presets, clipboard & pagination helpers
│   ├── history.go                    # Chronological scrobble playback logs
│   ├── info.go                       # Entity metadata + personal play statistics
│   ├── latest.go                     # Most recently played artists, albums, and tracks
│   ├── list.go                       # Unique catalog browser (artists/albums/tracks, A-Z)
│   ├── resolve.go                    # Entity linking (scrobble_logs -> artists/tracks) & duration sync
│   ├── stats.go                      # Listening summary, duration totals, peak day/hour, repeat ratio
│   ├── sync.go                       # Multi-provider scrobble ingestion (ListenBrainz, teal.fm, Rocksky, Last.fm)
│   ├── top.go                        # Top tracks, artists, and albums leaderboard
│   ├── version.go                    # CLI version & build metadata
│   └── wrapped.go                    # Retrospective yearly/monthly/custom-range Wrapped report (--json, --copy)
└── internal/
    ├── config/                       # XDG config.json + .env fallback loader & writer
    ├── db/                           # Database connection factory (*sql.DB for SQLite / Turso)
    ├── model/                        # Pure domain models, filters, provider DTOs, & result types
    │   ├── alias.go
    │   ├── info.go
    │   ├── latest.go
    │   ├── library.go
    │   ├── provider.go
    │   ├── replica.go
    │   ├── resolver.go
    │   ├── scrobble.go
    │   ├── scrobble_sync.go
    │   ├── stats.go
    │   ├── top.go
    │   └── wrapped.go
    ├── provider/                     # External music service adapters
    │   ├── provider.go               # ScrobbleProvider & MetadataProvider interfaces
    │   ├── atproto/                  # Shared AT Protocol handle/DID -> PDS resolver & XRPC listRecords helper
    │   ├── lastfm/                   # Last.fm API client (legacy sync + fallback metadata/duration)
    │   ├── listenbrainz/             # ListenBrainz API client (default sync + metadata lookup)
    │   ├── rocksky/                  # Rocksky AT Protocol PDS client (`app.rocksky.scrobble`)
    │   └── tealfm/                   # teal.fm AT Protocol PDS client (`fm.teal.feed.play` / `alpha`)
    ├── repository/                   # Unified persistence layer (*sql.DB / JSON impls)
    │   ├── alias_repository.go       # JSON file persistence for track aliases
    │   ├── info_repository.go        # Conditional CASE WHEN entity & library stats
    │   ├── latest_repository.go      # Latest played aggregations
    │   ├── library_repository.go     # Paginated unique catalog queries
    │   ├── replica_repository.go     # Type alias & constructor wrapper for replica subpackage
    │   ├── resolver_repository.go    # Batch transactional entity linking
    │   ├── scrobble_repository.go    # Raw scrobble insertion & filtered listing
    │   ├── stats_repository.go       # O(1) memory streaming row projection
    │   ├── top_repository.go         # Ranked aggregation queries
    │   ├── track_repository.go       # Master tracks metadata & duration_ms persistence
    │   ├── wrapped_repository.go     # Yearly/monthly/custom-range wrapped aggregations
    │   └── replica/                  # Batched replication SQL operations
    │       ├── repository.go         # Base Repository struct, summary, watermark, & SQL helpers
    │       ├── artist_repository.go  # Scoped artist lookup & batch upsert
    │       ├── track_repository.go   # Scoped track natural-key lookup & batch upsert/enrich
    │       └── scrobble_repository.go# Watermark, fingerprint diff lookup, & idempotent log upsert
    └── service/                      # Business logic, alias merging, & provider orchestration
        ├── alias_service.go
        ├── info_service.go
        ├── latest_service.go
        ├── library_service.go
        ├── replica_service.go
        ├── resolver_service.go
        ├── scrobble_service.go
        ├── stats_service.go
        ├── top_service.go
        └── wrapped_service.go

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
