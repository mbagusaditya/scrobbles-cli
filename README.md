# scrobbles-cli

A fast, modular command-line tool written in Go to sync, normalize,
enrich, and analyze your music listening history across **ListenBrainz**,
**teal.fm** (AT Protocol), and **Last.fm** using a local-first SQLite
database with explicit Turso Cloud replication.

## Features

- **Multi-Provider Scrobble Sync (`sync`):**
    - **ListenBrainz (Default):** Fetches incremental scrobbles starting
      from your latest stored timestamp or backfills custom date ranges
      (`--from`, `--to`, `--day`, `--week`, `--month`) via the public
      ListenBrainz API.
    - **teal.fm (AT Protocol):** Resolves user handles/DIDs to their PDS
      and ingests `fm.teal.alpha.feed.play` records.
    - **Last.fm (Legacy):** Retained as an optional provider (requires an
      active Last.fm Pro subscription for `user.getRecentTracks` history).
- **CLI Configuration Management (`config`):** Manage active source
  providers (`LISTENBRAINZ`, `TEALFM`, `LASTFM`) and credentials
  directly from the terminal in `~/.config/scrobbles/config.json`,
  with automatic `.env` fallback.
- **Track Alias Normalization (`alias`):** Maps alternate track titles
  (translations, remasters, regional variants) to canonical titles so
  plays, durations, and rankings merge cleanly across all commands.
- **Relational Entity Resolution & Duration Sync (`resolve`):** Links
  raw scrobble logs to normalized `artists` and `tracks` tables in
  transactional batches and enriches tracks with actual durations
  (`duration_ms`) from metadata providers (with automatic Last.fm
  fallback when `LASTFM_API_KEY` is configured).
- **Comprehensive Listening Analytics (`stats`, `top`, `latest`,
  `list`, `info`, `history`, `wrapped`):**
    - Total listening time (using actual track durations with
      automatic fallback), active days, daily averages, peak listening
      day/hour, and repeat ratio.
    - Top tracks, artists, and albums over any date window.
    - Combined catalog metadata (tags, listeners, summary) paired with
      personal listening history and library share ratio.
    - Retrospective yearly and monthly `wrapped` summaries with JSON
      export (`--json`).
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
   local `.env` file is present, it migrates any missing keys into
   `config.json` without overwriting existing CLI settings.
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

1. `.env` file in the current working directory (local override).
2. Standard XDG JSON configuration file:
   `$XDG_CONFIG_HOME/scrobbles/config.json`
   (default: `~/.config/scrobbles/config.json`).
3. System environment variables.

### Managing Config via CLI

You can inspect and update your configuration directly via `scrobbles config`:

```bash
# View current configuration (sensitive tokens are masked)
scrobbles config

# Switch active sync provider (LISTENBRAINZ | TEALFM | LASTFM)
scrobbles config set source LISTENBRAINZ

# Configure ListenBrainz credentials
scrobbles config set listenbrainz.username your_lb_username
scrobbles config set listenbrainz.token your_lb_user_token

# Configure teal.fm (AT Protocol) handle or DID
scrobbles config set tealfm.identifier yourname.bsky.social

# Configure optional Last.fm credentials (metadata enrichment / legacy sync)
scrobbles config set lastfm.api_key your_lastfm_api_key
scrobbles config set lastfm.username your_lastfm_username

```

### Supported Configuration Keys & Environment Variables

| JSON Key (`config.json`)    | Environment Variable    | Description                                                                        |
| --------------------------- | ----------------------- | ---------------------------------------------------------------------------------- |
| `source`                    | `SOURCE`                | Active scrobble sync provider: `LISTENBRAINZ` (default), `TEALFM`, or `LASTFM`.    |
| `listenbrainz.username`     | `LISTENBRAINZ_USERNAME` | ListenBrainz username whose listens will be synchronized.                          |
| `listenbrainz.token`        | `LISTENBRAINZ_TOKEN`    | Optional ListenBrainz user token for higher rate limits.                           |
| `tealfm.identifier`         | `TEALFM_IDENTIFIER`     | AT Protocol handle (e.g., `alice.bsky.social`) or `did:plc:...` for teal.fm.       |
| `lastfm.api_key`            | `LASTFM_API_KEY`        | Last.fm API key (used for legacy sync and fallback metadata/duration enrichment).  |
| `lastfm.username`           | `LASTFM_USERNAME`       | Last.fm username (required when `source=LASTFM`).                                  |
| `lastfm.shared_secret`      | `LASTFM_SHARED_SECRET`  | Optional Last.fm shared secret.                                                    |
| `database.local_path`       | `LOCAL_DB_PATH`         | Custom SQLite database path (defaults to `~/.local/share/scrobbles/scrobbles.db`). |
| `database.turso_url`        | `DATABASE_URL`          | Turso Cloud connection URL (`libsql://...`), validated only by `scrobbles db`.     |
| `database.turso_auth_token` | `DATABASE_AUTH_TOKEN`   | Turso authentication token, validated only by `scrobbles db`.                      |

## Usage

### 1. Sync Scrobbles

```bash
# Incremental sync from your active provider (defaults to ListenBrainz)
scrobbles sync

# Override provider for a single run
scrobbles sync --source TEALFM

# Sync a specific date range (YYYY-MM-DD) or period preset
scrobbles sync --from 2026-11-01 --to 2026-11-07
scrobbles sync --week

```

### 2. Resolve Entities & Sync Track Durations

```bash
# Link raw scrobbles to normalized artists & tracks tables
scrobbles resolve

# Fetch missing track durations from metadata providers
scrobbles resolve --durations

```

### 3. Manage Track Aliases

```bash
# Add a canonical title mapping
scrobbles alias add --artist "MyGO!!!!!" --from "Sunday" --to "騒混出"

# List configured track aliases
scrobbles alias list

# Remove an alias rule by index
scrobbles alias remove 1

```

### 4. Inspect Listening Statistics, Rankings & Wrapped

```bash
# Overall listening summary (total duration, active days, peak day/hour, repeat ratio)
scrobbles stats
scrobbles stats --from 2026-01-01 --to 2026-12-31

# Top tracks, artists, or albums
scrobbles top track --limit 15
scrobbles top artist --month
scrobbles top album --limit 10

# Most recently played unique tracks, artists, or albums
scrobbles latest track
scrobbles latest artist
scrobbles latest album

# Yearly or monthly retrospective Wrapped report
scrobbles wrapped --year 2026
scrobbles wrapped --year 2026 --month 11 --json

```

### 5. Browse History, Library & Entity Details

```bash
# Browse chronological scrobble history with filters
scrobbles history --artist "MyGO!!!!!" --limit 30

# Browse unique catalog items (A-Z)
scrobbles list track
scrobbles list artist
scrobbles list album

# View combined catalog metadata + personal play statistics
scrobbles info track "騒混出" --artist "MyGO!!!!!"
scrobbles info artist "MyGO!!!!!"
scrobbles info album "迷跡波" --artist "MyGO!!!!!"

```

## Database Architecture: Local-First & Turso Replication

Starting from **v1.7.0**, `scrobbles-cli` adopts a local-first
database architecture.

All daily commands (`sync`, `resolve`, `stats`, `top`, `latest`,
`list`, `info`, `history`, and `wrapped`) operate entirely on the local
SQLite database using `modernc.org/sqlite` in WAL mode.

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
