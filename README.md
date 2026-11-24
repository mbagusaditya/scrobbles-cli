# scrobbles-cli

A fast, modular command-line tool written in Go to sync, normalize,
enrich, and analyze your Last.fm listening history using a local
SQLite database with optional Turso Cloud replication.

## Features

- **Incremental & Range Sync (`sync`):** Fetches new scrobbles from
  Last.fm starting from your latest stored timestamp, or backfills
  custom date ranges (`--from`, `--to`).
- **Track Alias Normalization (`alias`):** Maps alternate track titles
  (translations, remasters, regional variants) to canonical titles so
  plays, durations, and rankings merge cleanly across all commands.
- **Relational Entity Resolution & Duration Sync (`resolve`):** Links
  raw scrobble logs to normalized `artists` and `tracks` tables in
  transactional batches and enriches tracks with actual durations
  (`duration_ms`) from Last.fm.
- **Comprehensive Listening Analytics (`stats`, `top`, `latest`,
  `list`, `info`, `history`):**
    - Total listening time (using actual track durations with
      automatic fallback), active days, daily averages, peak listening
      day/hour, and repeat ratio.
    - Top tracks, artists, and albums over any date window.
    - Combined global Last.fm metadata (tags, listeners, wiki summary)
      paired with personal listening history and library share ratio.
- **Local-First SQLite Database:** All daily commands operate entirely
  on a local SQLite database using `modernc.org/sqlite` in WAL mode.
  Database tables and indexes are initialized automatically without
  requiring manual migrations.
- **Optional Turso Cloud Replication (`db`):** Explicitly synchronize
  local SQLite data with Turso Cloud using Incremental Watermark +
  Scoped Master, transferring new scrobbles and their referenced
  `artists` and `tracks` entities.
- **Lazy Resource Initialization:** Commands that do not require
  database access (such as `alias`, `version`, and `help`) run without
  opening a database connection.

## Installation

### Build from Source

Make sure you have Go and Git installed on your system.

Clone the repository:

```bash
git clone https://github.com/mbagusaditya/scrobbles-cli.git
cd scrobbles-cli
```

Run the automated build and installation script:

```bash
chmod +x build.sh
./build.sh
```

The script automatically performs the following steps:

1. **Configuration Setup:** Creates the XDG configuration directory
   (`~/.config/scrobbles/` or `$XDG_CONFIG_HOME/scrobbles/`).
   If `config.env` does not already exist, it copies the local `.env`
   file into the configuration directory.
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
```

You can then move the binary into your `$PATH`:

```bash
mv scrobbles ~/.local/bin/
```

## Configuration

`scrobbles` loads environment variables using the following priority:

1. `.env` file in the current working directory (development/local mode).
2. Standard XDG configuration file:
   `$XDG_CONFIG_HOME/scrobbles/config.env`
   (default: `~/.config/scrobbles/config.env`).
3. System environment variables.

### Environment Variables

Configure your Last.fm credentials and optional database settings:

```env
# Last.fm (Required for synchronization)
LASTFM_API_KEY=your_lastfm_api_key
LASTFM_USERNAME=your_lastfm_username
LASTFM_SHARED_SECRET=

# Local SQLite Database (Optional)
LOCAL_DB_PATH=

# Turso Cloud Replication (Optional)
DATABASE_URL=libsql://your-database-name.turso.io
DATABASE_AUTH_TOKEN=your_turso_auth_token
```

| Variable               | Required      | Description                                                                                    |
| :--------------------- | :------------ | :--------------------------------------------------------------------------------------------- |
| `LASTFM_API_KEY`       | Yes           | API key from your Last.fm API account.                                                         |
| `LASTFM_USERNAME`      | Yes           | Last.fm username whose listening history will be synchronized.                                 |
| `LASTFM_SHARED_SECRET` | No            | Last.fm shared secret (fallback for signed request endpoints).                                 |
| `LOCAL_DB_PATH`        | No            | Custom path to the local SQLite database. Defaults to `~/.local/share/scrobbles/scrobbles.db`. |
| `DATABASE_URL`         | Only for `db` | Turso Cloud connection URL (`libsql://...`). Only validated when executing `scrobbles db`.     |
| `DATABASE_AUTH_TOKEN`  | Only for `db` | Turso authentication token. Only validated when executing `scrobbles db`.                      |

## Usage

### 1. Sync Scrobbles from Last.fm

```bash
# Incremental sync from your latest recorded scrobble
scrobbles sync

# Sync a specific date range (YYYY-MM-DD)
scrobbles sync --from 2026-11-01 --to 2026-11-07
```

### 2. Resolve Entities & Sync Track Durations

```bash
# Link raw scrobbles to normalized artists & tracks tables
scrobbles resolve

# Fetch missing track durations from Last.fm
scrobbles resolve durations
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

### 4. Inspect Listening Statistics & Rankings

```bash
# Overall listening summary (total duration, active days, peak day/hour, repeat ratio)
scrobbles stats
scrobbles stats --from 2026-01-01 --to 2026-12-31

# Top tracks, artists, or albums
scrobbles top tracks --limit 15
scrobbles top artists --from 2026-11-01
scrobbles top albums --limit 10

# Most recently played unique tracks, artists, or albums
scrobbles latest tracks
scrobbles latest artists
scrobbles latest albums
```

### 5. Browse Logs, Library & Entity Details

```bash
# Browse raw scrobble logs with filters
scrobbles list --artist "MyGO!!!!!" --limit 30

# Browse unique catalog items (A-Z)
scrobbles list tracks
scrobbles list artists
scrobbles list albums

# View combined Last.fm metadata + personal play statistics
scrobbles info track "騒混出" --artist "MyGO!!!!!"
scrobbles info artist "MyGO!!!!!"
scrobbles info album "迷跡波" --artist "MyGO!!!!!"
```

### 6. Browse Listening History

```bash
# Browse historical listening records
scrobbles history
```

## Database Architecture: Local-First & Turso Replication

Starting from **v1.7.0**, `scrobbles-cli` adopts a local-first
database architecture.

All daily commands (`sync`, `resolve`, `stats`, `top`, `latest`,
`list`, `info`, and `history`) operate entirely on the local SQLite
database using `modernc.org/sqlite` in WAL mode.

Database tables and indexes are initialized automatically when a
command is executed for the first time. No manual migration is required.

Turso Cloud is no longer used as the primary database for daily
operations. Instead, it serves as an optional remote replication
target, synchronized explicitly through the `scrobbles db` subcommand.

### Subcommand `scrobbles db`

Database replication uses **Incremental Watermark + Scoped Master**.
This mechanism transfers only new scrobbles and their referenced
`artists` and `tracks` entities instead of transferring the entire
database during every synchronization.

```bash
# 1. Pull the entire database from Turso into local SQLite
# Required when initializing a new machine from an existing cloud database
scrobbles db pull --full

# 2. Pull the latest changes from Turso into local SQLite (incremental)
scrobbles db pull

# 3. Push new scrobbles and metadata from local SQLite to Turso Cloud (incremental)
scrobbles db push

# 4. Compare row counts and the latest scrobble timestamps
# between local SQLite and Turso Cloud
scrobbles db status
```

### Available Flags

| Flag                 | Default | Description                                                                                    |
| :------------------- | :------ | :--------------------------------------------------------------------------------------------- |
| `--full`             | `false` | Forces a full synchronization from the beginning without applying the last recorded watermark. |
| `-b`, `--batch-size` | `500`   | Number of rows processed per transaction batch during synchronization (maximum: `5000`).       |

## License

MIT
