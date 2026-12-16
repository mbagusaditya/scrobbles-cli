# scrobbles-cli

A fast, modular command-line tool written in Go to sync, normalize,
enrich, and analyze your music listening history across **ListenBrainz**,
**teal.fm** (AT Protocol), **Rocksky** (AT Protocol), and **Last.fm**
using a local-first SQLite database with explicit Turso Cloud replication.

## Features

- **Multi-Provider Scrobble Sync (`sync`):**
    - **ListenBrainz (Default):** Fetches incremental scrobbles starting
      from your latest stored timestamp or backfills custom date ranges
      via the public ListenBrainz API.
    - **teal.fm (AT Protocol):** Resolves user handles/DIDs to their PDS
      and ingests public `fm.teal.feed.play` / `fm.teal.alpha.feed.play` records.
    - **Rocksky (AT Protocol):** Resolves user handles/DIDs via the shared
      AT Protocol resolver and ingests public `app.rocksky.scrobble` records
      without requiring an App Password.
    - **Last.fm (Legacy):** Retained as an optional provider (requires an
      active Last.fm Pro subscription for `user.getRecentTracks` history).
- **Date Range Builder (`--date`) & Relative Presets:**
    - Flexible `--date` builder supporting partial calendar anchors
      (`YYYY`, `YYYY-MM`, `YYYY-MM-DD`, `today`, `yesterday`) with
      inclusive relative offsets (`+Nd`, `-Nd`, `+Nw`, `-Nw`, `+Nm`, `-Nm`,
      `+Ny`, `-Ny`) in both spaced (`--date "2026-05-01 +5d"`) and compact
      (`--date 2026-05-01+5d`) syntax across `sync`, `stats`, `top`,
      `history`, and `wrapped`.
    - Shorthand current-period (`--day`, `--week`, `--month`, `--year`) and
      previous-period (`--yesterday`, `--last-week`, `--last-month`,
      `--last-year`) presets.
- **CLI Configuration Management (`config`):** Manage active source
  providers (`LISTENBRAINZ`, `TEALFM`, `ROCKSKY`, `LASTFM`) and credentials
  directly from the terminal in `~/.config/scrobbles/config.json`,
  with automatic `.env` fallback.
- **Artist & Track Alias Normalization (`alias`):** Maps alternate artist
  names (native scripts, romanizations) and track titles (translations,
  remasters, regional variants) to canonical names in `~/.config/scrobbles/aliases.json`
  using symmetric `alias track` and `alias artist` subcommands so plays,
  durations, and rankings merge cleanly across all commands without
  mutating historical records.
- **Relational Entity Resolution & Duration Sync (`resolve`):** Links
  raw scrobble logs to normalized `artists` and `tracks` tables in
  transactional batches and enriches tracks with actual durations
  (`duration_ms`) from metadata providers (with automatic Last.fm
  fallback when `LASTFM_API_KEY` is configured).
- **Cross-Provider Duplicate Cleanup (`dedupe`):** Detects and removes
  duplicate scrobble logs caused by cross-provider timestamp drift or
  artist/track alias variants within a configurable time window, keeping
  the richest metadata record.
- **Comprehensive Listening Analytics (`stats`, `top`, `latest`,
  `list`, `info`, `history`, `milestone`, `wrapped`):**
    - Total listening time (using actual track durations with
      automatic fallback), active days, daily averages, peak listening
      day/hour, repeat ratio, and visual time-series breakdown charts
      (`--by hour|day|week|month|year`) strictly bounded to the queried window.
    - Top tracks, artists, and albums over any date window with automatic
      artist and track alias merging.
    - Combined catalog metadata (tags, listeners, summary) paired with
      personal listening history and library share ratio.
    - Chronological scrobble milestones (`milestone`) and milestone
      leaderboards (`milestone top track|artist`) with customizable
      `--step` intervals, `--min`/`--max` position bounds, exact `--at`
      lookups, and `--reverse`/`--limit` controls.
    - Retrospective yearly, monthly, and custom `--date` `wrapped` reports
      with structured `--json` export and cross-platform UTF-8 `--copy`
      clipboard integration.
- **Local-First SQLite Database:** All daily commands operate entirely
  on a local SQLite database using `modernc.org/sqlite` in WAL mode.
  Database tables and indexes are initialized automatically without
  requiring manual migrations.
- **Turso Cloud Replication (`db`):** Explicitly synchronize local
  SQLite data with Turso Cloud using **Incremental Watermark + Scoped
  Master**, full sync (`--full`), or **Fingerprint-Diff Backfill**
  (`--backfill`) to repair historical gaps across any time range.
- **Lazy Resource Initialization:** Commands that do not require
  database access (`config`, `alias`, `version`, `help`) run without
  opening a database connection.

## Installation

### Build from Source

Make sure you have Go and Git installed on your system.

Clone the repository:

```bash
git clone [https://github.com/mbagusaditya/scrobbles-cli.git](https://github.com/mbagusaditya/scrobbles-cli.git)
cd scrobbles-cli
```

Run the automated build and installation script:

```bash
chmod +x build.sh
./build.sh

```

The script automatically performs the following steps:

1. **Configuration Setup:** Creates the XDG configuration directory
   (`~/.config/scrobbles/` or `$XDG_CONFIG_HOME/scrobbles/`). If a
   local `.env` file is present, it syncs populated values into
   `config.json`.
2. **Build & Installation:** Retrieves Git metadata (version, commit
   hash, and build date), compiles the application with optimized
   linker flags, and installs the binary to `~/.local/bin/scrobbles`.
3. **PATH Verification:** Checks whether `~/.local/bin` is included
   in your `$PATH`.

If `~/.local/bin` is not in your `$PATH`, add the following line to
your shell configuration file (`~/.bashrc` or `~/.zshrc`):

```bash
export PATH="$HOME/.local/bin:$PATH"

```

Reload your shell configuration or open a new terminal, then verify
the installation:

```bash
scrobbles version

```

### Manual Build

Alternatively, you can build the binary manually without using the
installation script:

```bash
go build -o scrobbles .
mv scrobbles ~/.local/bin/

```

## Configuration

`scrobbles` resolves settings using the following priority order:

1. Standard XDG JSON configuration file:
   `$XDG_CONFIG_HOME/scrobbles/config.json`
   (default: `~/.config/scrobbles/config.json`).
2. Fallback environment variables from `.env` in the current working
   directory or `~/.config/scrobbles/config.env`.
3. System environment variables.

### Managing Config via CLI

Inspect and update your configuration directly via `scrobbles config key=value`:

```bash
# View current configuration (sensitive tokens are masked)
scrobbles config

# Switch active sync provider (LISTENBRAINZ | TEALFM | ROCKSKY | LASTFM)
scrobbles config source=LISTENBRAINZ

# Configure ListenBrainz credentials
scrobbles config listenbrainz.username=your_lb_username listenbrainz.token=your_lb_user_token

# Configure teal.fm (AT Protocol) handle or DID
scrobbles config source=TEALFM tealfm.identifier=yourname.bsky.social

# Configure Rocksky (AT Protocol) handle or DID
scrobbles config source=ROCKSKY rocksky.identifier=yourname.bsky.social

# Configure optional Last.fm credentials (metadata enrichment / legacy sync)
scrobbles config lastfm.api_key=your_lastfm_api_key lastfm.username=your_lastfm_username

```

### Supported Configuration Keys & Environment Variables

| JSON Key (`config.json`) | Environment Variable    | Description                                                                                |
| ------------------------ | ----------------------- | ------------------------------------------------------------------------------------------ |
| `source`                 | `SCROBBLE_SOURCE`       | Active scrobble sync provider: `LISTENBRAINZ` (default), `TEALFM`, `ROCKSKY`, or `LASTFM`. |
| `listenbrainz.username`  | `LISTENBRAINZ_USERNAME` | ListenBrainz username whose listens will be synchronized.                                  |
| `listenbrainz.token`     | `LISTENBRAINZ_TOKEN`    | Optional ListenBrainz user token for higher rate limits.                                   |
| `tealfm.identifier`      | `TEALFM_IDENTIFIER`     | AT Protocol handle (e.g., `alice.bsky.social`) or `did:plc:...` for teal.fm.               |
| `tealfm.pds_url`         | `TEALFM_PDS_URL`        | Optional custom PDS base URL (auto-discovered from DID if omitted).                        |
| `rocksky.identifier`     | `ROCKSKY_IDENTIFIER`    | AT Protocol handle (e.g., `alice.bsky.social`) or `did:plc:...` for Rocksky.               |
| `rocksky.pds_url`        | `ROCKSKY_PDS_URL`       | Optional custom PDS base URL (auto-discovered from DID if omitted).                        |
| `lastfm.api_key`         | `LASTFM_API_KEY`        | Last.fm API key (used for legacy sync and fallback metadata/duration enrichment).          |
| `lastfm.username`        | `LASTFM_USERNAME`       | Last.fm username (required when `source=LASTFM`).                                          |
| `lastfm.shared_secret`   | `LASTFM_SHARED_SECRET`  | Optional Last.fm shared secret.                                                            |
| —                        | `LOCAL_DB_PATH`         | Custom SQLite database path (defaults to `~/.local/share/scrobbles/scrobbles.db`).         |
| —                        | `DATABASE_URL`          | Turso Cloud connection URL (`libsql://...`), validated only by `scrobbles db`.             |
| —                        | `DATABASE_AUTH_TOKEN`   | Turso authentication token, validated only by `scrobbles db`.                              |

## Usage

### 1. Sync Scrobbles

```bash
# Sync full current day from your active provider (defaults to ListenBrainz)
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

### 2. Resolve Entities & Deduplicate Logs

```bash
# Link raw scrobbles to normalized artists & tracks tables
scrobbles resolve

# Fetch missing track durations from metadata providers
scrobbles resolve --durations

# Preview duplicate scrobbles within a 30s window (dry-run)
scrobbles dedupe

# Remove detected duplicates permanently
scrobbles dedupe --apply --window 45s

```

### 3. Manage Artist & Track Aliases

```bash
# Add, list, or remove canonical artist name mappings
scrobbles alias artist add --from "トゲナシトゲアリ" --to "TOGENASHI TOGEARI"
scrobbles alias artist list
scrobbles alias artist remove 1

# Add, list, or remove canonical track title mappings
scrobbles alias track add --artist "MyGO!!!!!" --from "Sunday" --to "騒混出"
scrobbles alias track list
scrobbles alias track remove 1

# List all configured artist and track aliases together
scrobbles alias list

```

### 4. Inspect Listening Statistics, Rankings, Milestones & Wrapped

```bash
# Overall listening summary with automatic time-series breakdown
scrobbles stats
scrobbles stats --date 2026-05
scrobbles stats --date "2026-05-05 +5d"
scrobbles stats --last-month

# Override breakdown interval (--by hour | day | week | month | year)
scrobbles stats --year --by week
scrobbles stats --date "2026-12 -3m" --by month

# Top tracks, artists, or albums
scrobbles top track --limit 15
scrobbles top artist --yesterday
scrobbles top album --date "2026-05 -3m"

# Most recently played unique tracks, artists, or albums
scrobbles latest track
scrobbles latest artist
scrobbles latest album

# Chronological scrobble milestones & position range filtering
scrobbles milestone
scrobbles milestone --step 100 --min 20000 --max 21000
scrobbles milestone --step 100 --reverse --limit 10
scrobbles milestone --at 25000

# Rank tracks or artists that landed most often on milestones
scrobbles milestone top track --step 100 --limit 10
scrobbles milestone top artist --step 100 --min 20000 --max 27000

# Yearly, monthly, or custom date-range retrospective Wrapped report
scrobbles wrapped --year 2026
scrobbles wrapped --year 2026 --month 11
scrobbles wrapped --date "2026-01 +3m"

# Export Wrapped as structured JSON and copy directly to system clipboard
scrobbles wrapped --year 2026 --json --copy

```

### 5. Browse History, Library & Entity Details

```bash
# Browse chronological scrobble history with filters
scrobbles history --artist "MyGO!!!!!" --date 2026-05 --limit 30

# Browse unique catalog items (A-Z)
scrobbles list track
scrobbles list artist
scrobbles list album

# View combined catalog metadata + personal play statistics
scrobbles info track "騒混出" --artist "MyGO!!!!!"
scrobbles info artist "TOGENASHI TOGEARI"
scrobbles info album "迷跡波" --artist "MyGO!!!!!"

```

## Database Architecture: Local-First & Turso Replication

Starting from **v1.7.0**, `scrobbles-cli` adopts a local-first
database architecture.

All daily commands (`sync`, `resolve`, `dedupe`, `stats`, `top`, `latest`,
`list`, `info`, `history`, `milestone`, and `wrapped`) operate entirely on
the local SQLite database using `modernc.org/sqlite` in WAL mode.

Database tables and indexes are initialized automatically when a
command is executed for the first time. No manual migration is required.

Turso Cloud is synchronized explicitly through the `scrobbles db`
subcommand.

### Subcommand `scrobbles db`

Database replication supports three transfer modes paired with
**Scoped Master Sync** (transferring only `artists` and `tracks`
referenced by the synced scrobbles):

```bash
# 1. Pull the entire database from Turso into local SQLite
# Required when initializing a new machine from an existing cloud database
scrobbles db pull --full

# 2. Pull recent changes from Turso into local SQLite (incremental watermark)
scrobbles db pull

# 3. Push new scrobbles and metadata from local SQLite to Turso Cloud (incremental)
scrobbles db push

# 4. Detect and backfill missing records across any date range via fingerprint diffing
scrobbles db push --backfill
scrobbles db pull --backfill

# 5. Compare row counts and latest scrobble timestamps
scrobbles db status

```

### Available Flags

| Flag                 | Default | Description                                                                                                          |
| -------------------- | ------- | -------------------------------------------------------------------------------------------------------------------- |
| `--full`             | `false` | Forces a full synchronization from the beginning without applying the last recorded watermark.                       |
| `--backfill`         | `false` | Compares `(played_at, raw_artist, raw_title)` fingerprints across both databases and transfers only missing records. |
| `-b`, `--batch-size` | `500`   | Number of rows processed per transaction batch during synchronization (maximum: `5000`).                             |

## License

MIT
