# scrobbles-cli

A fast, modular command-line tool written in Go to sync, normalize, enrich, and analyze your music listening history across **ListenBrainz**, **teal.fm** (AT Protocol), **Rocksky** (AT Protocol), and **Last.fm** using a local-first SQLite database with explicit Turso Cloud replication.

## Features

- **Multi-Provider Scrobble Sync (`sync`):**
    - **ListenBrainz (Default):** Incremental sync from your latest stored timestamp or custom date-range backfills via the public ListenBrainz API.
    - **teal.fm (AT Protocol):** Resolves handles/DIDs to their PDS and ingests public `fm.teal.feed.play` / `fm.teal.alpha.feed.play` records.
    - **Rocksky (AT Protocol):** Ingests public `app.rocksky.scrobble` records via the shared AT Protocol resolver without requiring an App Password.
    - **Last.fm (Legacy):** Retained as an optional provider (requires Last.fm Pro for `user.getRecentTracks` history).
- **Flexible Date Range Builder (`--date`) & Presets:** Supports partial calendar anchors (`YYYY`, `YYYY-MM`, `YYYY-MM-DD`, `today`, `yesterday`) with relative offsets (`+Nd`, `-Nd`, `+Nw`, `-Nw`, `+Nm`, `-Nm`, `+Ny`, `-Ny`) and shorthand presets (`--day`, `--week`, `--month`, `--year`, `--yesterday`, `--last-week`, `--last-month`, `--last-year`).
- **Alias Normalization, Audit, Resolution & Durations (`alias`, `resolve`, `duration`, `dedupe`):** Maps alternate artist/track names via database-backed aliases, audits conflicts/mismatches/orphans with `alias audit`, links raw scrobble logs to normalized `artists` and `tracks` tables, manages track durations (automatic enrichment plus manual commands with fuzzy matching), and removes cross-provider duplicates.
- **Listening Analytics:**
    - **Summaries, Deltas & Habits:** `stats` and `top` with `--by` time-series breakdowns, `--compare` period-over-period deltas, and unified streak & 30-minute session gap metrics across `stats` and `wrapped`.
    - **Entity Profiles & Library Ranks:** `info` with total playtime (`plays × duration_ms`), overall/in-artist library ranks (`RANK()`), and normalized overdue score (`0.00`–`1.00`).
    - **Variance & Discovery:** `diversity` measuring track/artist unique-to-total ratios, top-1 artist concentration, and first-ever discovery rates with streaming low-memory aggregation.
    - **Milestones & Retrospectives:** Chronological `milestone` tracking and `wrapped` reports with `--json` export and `--copy` clipboard support.
    - **Discovery & Lifecycle:** On This Day (`daily` with `--date` and discovery birthdays), forgotten favorites (`overdue` with normalized score), artist/track lifecycle and momentum (`trajectory` with `--date` and fuzzy suggestions), and chronological listening phases (`eras` with card layout, signature tracks, and `--copy`).
- **Machine-Readable Global Output:** Consistent `--format table|json|csv` (with `--json` shorthand) across query commands, automatically disabling interactive pagers for structured exports.
- **Styled Terminal UI:** Clean, `lipgloss`-powered cards, tables, and timelines with CJK-aware width alignment.
- **Local-First SQLite + Turso Cloud Replication (`db`, `reset`):** Daily commands run entirely on local SQLite (`modernc.org/sqlite` in WAL mode) using schema v4 storage with automatic migrations. Sync explicitly to/from Turso Cloud via `db pull`, `db push` (including duration flags, `--full`, and `--backfill` fingerprint diffing), clean unused rows with `db prune`, or safely clear a single target (local or Turso) with `reset`.
- **Lazy Resource Initialization:** Commands that do not need database access (`config`, `version`, `help`) run without opening a database connection.

## Installation

### Quick Install (Recommended)

**Linux / macOS:**

```bash
curl -fsSL https://raw.githubusercontent.com/mbagusaditya/scrobbles-cli/main/scripts/install.sh | sh
```

Install a specific version:

```bash
VERSION=v3.4.0 curl -fsSL https://raw.githubusercontent.com/mbagusaditya/scrobbles-cli/main/scripts/install.sh| sh
```

**Windows (PowerShell):**

```powershell
irm https://raw.githubusercontent.com/mbagusaditya/scrobbles-cli/main/scripts/install.ps1 | iex
```

Both installers download the latest pre-built archive from GitHub Releases, verify its SHA-256 checksum against `checksums.txt`, and place the binary into `~/.local/bin/scrobbles` (Linux/macOS) or `%LOCALAPPDATA%\Programs\scrobbles\scrobbles.exe` (Windows). You can inspect the installation scripts in the [`scripts` folder](https://github.com/mbagusaditya/scrobbles-cli/tree/main/scripts).

Verify the installation:

```bash
scrobbles version
```

_(Once installed, you can check for or install newer releases with `scrobbles update`.)_

### Manual Download (GitHub Releases)

Download the archive for your platform from the [Releases](https://github.com/mbagusaditya/scrobbles-cli/releases) page:

- **Linux / macOS:** `scrobbles-cli_<version>_<os>_<arch>.tar.gz` (`amd64` / `arm64`)
- **Windows:** `scrobbles-cli_<version>_windows_amd64.zip`

Extract the binary and move it to a directory in your `PATH` (e.g. `~/.local/bin/` on Linux/macOS).

### Build from Source

Make sure you have Go and Git installed.

```bash
git clone https://github.com/mbagusaditya/scrobbles-cli.git
cd scrobbles-cli
./scripts/build.sh
```

`scripts/build.sh` sets up the XDG config directory (`~/.config/scrobbles/`), compiles the binary with Git version metadata, and installs it to `~/.local/bin/scrobbles`.

### Manual Build

```bash
go build -o scrobbles .
mv scrobbles ~/.local/bin/
```

## Configuration

Settings are resolved in the following priority order:

1. XDG JSON configuration: `$XDG_CONFIG_HOME/scrobbles/config.json` (default: `~/.config/scrobbles/config.json`).
2. Fallback `.env` in the current directory or `~/.config/scrobbles/config.env`.
3. System environment variables.

```bash
# View current configuration (sensitive tokens are masked)
scrobbles config

# Switch active provider (LISTENBRAINZ | TEALFM | ROCKSKY | LASTFM)
scrobbles config source=LISTENBRAINZ
scrobbles config listenbrainz.username=your_lb_username listenbrainz.token=your_lb_user_token

# AT Protocol providers
scrobbles config source=TEALFM tealfm.identifier=yourname.bsky.social
scrobbles config source=ROCKSKY rocksky.identifier=yourname.bsky.social

# Optional Last.fm credentials (metadata enrichment / legacy sync)
scrobbles config lastfm.api_key=your_lastfm_api_key lastfm.username=your_lastfm_username

# Optional Turso Cloud replication
scrobbles config turso.url=libsql://your-database-name.turso.io turso.auth_token=your_turso_auth_token
```

| JSON Key (`config.json`) | Environment Variable    | Description                                                                                                                                                                                                                                                                                      |
| ------------------------ | ----------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| `source`                 | `SOURCE`                | Active provider: `LISTENBRAINZ` (default), `TEALFM`, `ROCKSKY`, or `LASTFM` (legacy fallback: `SCROBBLE_SOURCE`).                                                                                                                                                                                |
| `listenbrainz.username`  | `LISTENBRAINZ_USERNAME` | ListenBrainz username whose listens will be synchronized.                                                                                                                                                                                                                                        |
| `listenbrainz.token`     | `LISTENBRAINZ_TOKEN`    | Optional ListenBrainz user token for higher rate limits.                                                                                                                                                                                                                                         |
| `tealfm.identifier`      | `TEALFM_IDENTIFIER`     | AT Protocol handle or `did:plc:...` for teal.fm.                                                                                                                                                                                                                                                 |
| `tealfm.pds_url`         | `TEALFM_PDS_URL`        | Optional custom PDS base URL (auto-discovered if omitted).                                                                                                                                                                                                                                       |
| `rocksky.identifier`     | `ROCKSKY_IDENTIFIER`    | AT Protocol handle or `did:plc:...` for Rocksky.                                                                                                                                                                                                                                                 |
| `rocksky.pds_url`        | `ROCKSKY_PDS_URL`       | Optional custom PDS base URL (auto-discovered if omitted).                                                                                                                                                                                                                                       |
| `lastfm.api_key`         | `LASTFM_API_KEY`        | Last.fm API key (legacy sync and fallback metadata/duration enrichment).                                                                                                                                                                                                                         |
| `lastfm.username`        | `LASTFM_USERNAME`       | Last.fm username (required when `source=LASTFM`).                                                                                                                                                                                                                                                |
| `lastfm.shared_secret`   | `LASTFM_SHARED_SECRET`  | Optional Last.fm shared secret.                                                                                                                                                                                                                                                                  |
| `db.path`                | `LOCAL_DB_PATH`         | Custom SQLite path (default: `~/.local/share/scrobbles/scrobbles.db` on Linux; `%APPDATA%\scrobbles\scrobbles.db` on Windows; `~/Library/Application Support/scrobbles/scrobbles.db` on macOS. Automatically falls back to `~/.local/share/scrobbles/scrobbles.db` if present on Windows/macOS). |
| `turso.url`              | `TURSO_DATABASE_URL`    | Turso Cloud URL (`libsql://...`), used only by `scrobbles db` (legacy fallback: `DATABASE_URL`).                                                                                                                                                                                                 |
| `turso.auth_token`       | `TURSO_AUTH_TOKEN`      | Turso auth token, used only by `scrobbles db` (legacy fallback: `DATABASE_AUTH_TOKEN`).                                                                                                                                                                                                          |

## Quick Start

```bash
scrobbles sync                           # Incremental sync from last played timestamp
scrobbles resolve --durations            # Link raw logs to normalized entities and fetch durations
scrobbles alias audit                    # Check for alias conflicts, mismatches, and orphans
scrobbles stats --month --compare        # Monthly summary with period-over-period deltas
scrobbles top track --limit 10           # Top tracks
scrobbles diversity --month --compare    # Listening variance, concentration, and discovery rate
scrobbles info artist "MyGO!!!!!"        # Playtime, library rank, and normalized overdue score
scrobbles daily                          # On This Day retrospective & discovery birthdays
scrobbles overdue                        # Forgotten favorites
scrobbles trajectory artist "MyGO!!!!!"  # Artist lifecycle & momentum
scrobbles eras                           # Chronological listening eras
scrobbles wrapped --year 2026            # Annual retrospective report
```

For the full list of commands, subcommands, flags, and examples, see **[docs/commands.md](docs/commands.md)**. For release history, see **[docs/changelogs/](docs/changelogs/)**.

## Database Architecture: Local-First & Turso Replication

All daily commands operate entirely on the local SQLite database in WAL mode. Tables, indexes, and schema v4 migrations are initialized automatically on first run. Turso Cloud is synchronized explicitly through `scrobbles db pull`, `scrobbles db push`, `scrobbles db status`, and `scrobbles db prune`, while `scrobbles reset` provides safe single-target resets. See [docs/commands.md](docs/commands.md#database--maintenance) for full details and flags.

## License

MIT
