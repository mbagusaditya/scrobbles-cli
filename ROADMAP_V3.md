# Roadmap — scrobbles-cli v3.0.0

## Vision & Architectural Goals

Version **3.0.0** evolves `scrobbles-cli` into a self-contained, local-first longitudinal music analytics engine with polished terminal presentation—while preserving its core principles:

1. **Zero-Friction Distribution:** Prebuilt cross-platform binaries and built-in self-updates without requiring a local Go/Git toolchain.
2. **Ultra-Compact, 100% Lossless Local Storage:** Keep SQLite databases under **20 MB for 300,000+ scrobbles** without discarding raw historical metadata.
3. **Predictable Single-Source Sync & DB-Backed Aliases:** Keep a single active provider in `config.json` (avoiding silent tag-drift and timestamp-skew duplicates) with explicit `dedupe`, while migrating canonical aliases into SQLite so they replicate cleanly via Turso.
4. **Polished, CJK-Safe Styled CLI:** Upgrade terminal typography, color hierarchy, bar charts, and table alignment via `lipgloss` without sacrificing pipe/script friendliness or instant execution.
5. **100% Local-First Entity & Longitudinal Analytics:** Remove slow external metadata lookups from `info` in favor of instant local analytics, and expand beyond static period snapshots with entity lifecycles (`trajectory`), listening phases (`eras`), period-over-period deltas (`--compare`), and personal catalog rediscovery (`daily`, `overdue`).

---

## Core Pillars

### 1. Distribution & Installation System

- **Cross-Platform Release Pipeline (GoReleaser + GitHub Actions):**
    - Automated builds for `linux`, `darwin`, and `windows` (`amd64` and `arm64`) with SHA-256 `checksums.txt` attached to every GitHub Release tag.
- **Build-Time Environment Resolution (`APP_ENV` via `-ldflags`):**
    - Default `AppEnv = "development"` in source (`go run .` loads `./.env` from the current working directory).
    - Overridden to `production` by `build.sh` and GoReleaser via `-ldflags`, forcing binaries to load `<configDir>/.env` (preventing accidental `.env` collision when run from other project directories).
    - Still overridable at runtime via OS environment variable (`APP_ENV=development scrobbles ...`).
    - Surface active `Env` and `.env` path inside `scrobbles version` and `scrobbles config`.
- **One-Line Installer & Standard Go Install:**
    - Shell installer (`curl -fsSL ... | sh`) that detects OS/architecture, verifies checksums, and installs to `~/.local/bin/scrobbles`.
    - Standard Go module layout supporting `go install github.com/mbagusaditya/scrobbles-cli/cmd/scrobbles@latest`.
- **Self-Update Command (`scrobbles update`):**
    - Queries GitHub Releases API, compares semantic versions, verifies archive checksums, and atomically replaces the running binary.

---

### 2. Compact, 100% Lossless SQLite Storage (< 20 MB @ 300k Rows)

Rather than introducing external database servers or CGO dependencies (DuckDB/PostgreSQL), `v3.0.0` retains pure-Go SQLite (`modernc.org/sqlite`) + Turso Cloud replication while cutting disk footprint by >65%:

- **Conditional `NULL`-When-Identical Raw Storage:**
    - During `resolve`, `raw_artist`, `raw_title`, and `raw_album` in `scrobble_logs` are set to `NULL` (0 bytes in SQLite record payload) **only when byte-for-byte identical** to their canonical `artists`/`tracks` master rows.
    - Any casing difference, alternate script, typo, or unaliased variant remains preserved verbatim, reconstructed losslessly via `COALESCE(s.raw_title, t.title)`.
- **Index Pruning & Page Tuning:**
    - Eliminate redundant `TEXT` indexes on `scrobble_logs`; rely on `id INTEGER PRIMARY KEY` (rowid alias) and targeted composite indexes `(played_at)` and `(track_id, played_at)`.
    - Configure `PRAGMA page_size = 8192` and post-migration `VACUUM` to minimize B-Tree page overhead.
- **Versioned Schema Migrations (`PRAGMA user_version`):**
    - Replace ad-hoc `CREATE TABLE IF NOT EXISTS` initialization with explicit, forward-only schema migrations (`v1` -> `v2` -> `v3`).

---

### 3. Single-Source Sync Discipline & DB-Backed Alias Engine _(Breaking Changes)_

- **Retain Single Active Provider (`source` in `config.json`):**
    - Keep `scrobbles sync` tied to one configured active source (`LISTENBRAINZ`, `TEALFM`, `ROCKSKY`, or `LASTFM`) to prevent unaliased cross-provider duplicates caused by tag normalization drift or start-vs-end timestamp skew.
    - Support one-off manual overrides via `--source <provider>` when pulling from another platform is explicitly desired.
    - Keep `scrobbles dedupe` as an explicit, user-triggered cleanup command after canonical alias rules are in place.
- **Database-Backed Canonical Aliases (`artist_aliases` & `track_aliases`):**
    - Migrate alias rules from `~/.config/scrobbles/aliases.json` into SQLite tables so canonical mappings replicate automatically via `scrobbles db push` and `scrobbles db pull`.
    - Provide automatic one-time import from existing `aliases.json` on first `v3.0.0` startup, plus `scrobbles alias export` for JSON backups.
    - **Auto-Discovery (`scrobbles alias suggest`):** Scan local library metadata for cross-script, punctuation, and remaster variants to propose alias rules.

---

### 4. Styled CLI & CJK-Safe Rendering (`lipgloss`)

Keep the CLI fast, stateless, and 100% composable with pipes (`|`), `--copy`, and `NO_COLOR` by adopting **`lipgloss`** (standalone, without full-screen TUI event loops):

- **Centralized Theme Package (`internal/ui`):**
    - Define consistent semantic styles (`Title`, `Section`, `Accent`, `Muted`, `Success`, `Warning`, `Error`, `BarFill`) that automatically adapt to light/dark terminals and degrade cleanly to plain text when redirected or when `NO_COLOR=1` is set.
- **Accurate East Asian / CJK Cell-Width Alignment:**
    - Replace byte-length padding (`len(str)`) with `lipgloss.Width()` so Japanese/CJK track and artist names align cleanly alongside Latin text across `milestone`, `top`, `history`, `stats`, and `wrapped`.
- **Structured Tables & Visual Bar Charts:**
    - Upgrade tabular commands (`milestone`, `top`, `history`, `list`, `config`, `db status`) with `lipgloss/table` borders and dimmed headers.
    - Highlight active bar segments and dim zero-count buckets in `stats` and `wrapped` breakdowns for faster visual scanning.

---

### 5. Local-First `info`, Longitudinal & Rediscovery Analytics

- **Local-Only `scrobbles info` _(Deprecates MusicBrainz Lookup in `info`)_:**
    - Remove external MusicBrainz metadata queries from `info` (`MetadataProvider` stays reserved strictly for `resolve --durations`) to eliminate multi-second latency and inconsistent reissue/script mismatches.
    - Replace `--- Global Metadata ---` with a local `--- Library Profile ---`: track duration, total listening time, **multi-album breakdown** from actual scrobble history (`GROUP BY COALESCE(raw_album, album)`), contextual ranks (`overall` and `within artist`), peak day/month, and a mini monthly trend bar chart.
    - Apply the same local-first depth to `info artist` and `info album` (unique tracks, total time, share ratio, and top tracks).
- **`scrobbles trajectory <artist|track>` (Lifecycle & Momentum):**
    - Tracks an entity from first discovery date, cumulative play curve, peak month/week, longest streak, and current momentum status (`Rising`, `Peak`, `Cooling Down`, `Resurging`, `Dormant`).
- **`scrobbles eras` (Chronological Listening Phases):**
    - Segments listening history into rolling 28-day or monthly windows to highlight dominant artists, albums, and concentration shifts across time.
- **Period-over-Period Comparison (`--compare`):**
    - Opt-in flag on `stats` and `top` to display percentage deltas (`+18.4%`) and rank movements (`▲ +2`, `▼ -1`, `NEW`) against the immediately preceding equivalent period.
- **`scrobbles daily` (On This Day & Discovery Birthday):**
    - Surfaces tracks and artists whose very first play (`MIN(played_at)`) occurred on today's calendar month-and-day (`MM-DD`) in prior years, alongside historical "On This Day" playback snapshots.
- **`scrobbles overdue` (Forgotten Favorites):**
    - Ranks high-play tracks or artists that have not been played within a configurable cooldown window (e.g., `--days 90`) using a decay-weighted score (`total_plays × days_since_last_play`) to surface neglected favorites for rotation.

---

## Phased Rollout Plan

| Release    | Scope                                    | Key Deliverables                                                                                                                                                                                                                                                                       |
| :--------- | :--------------------------------------- | :------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| **v3.0.0** | **Foundation, Storage & Styled CLI**     | GoReleaser + `scrobbles update`, `PRAGMA user_version` migrations, `NULL`-when-identical storage + index pruning, `--source` one-off sync override, DB-backed aliases (`alias suggest`), local-only `scrobbles info` refactor, and `internal/ui` (`lipgloss`) styling + CJK alignment. |
| **v3.1.0** | **Longitudinal & Rediscovery Analytics** | `scrobbles trajectory`, `scrobbles eras`, `--compare` period deltas, `scrobbles daily` (Discovery Birthday), and `scrobbles overdue` (Forgotten Favorites).                                                                                                                            |
| **v3.2.0** | **Machine-Readable Global Output**       | Global `--format table\|json\|csv` (`--json` shorthand) across all query commands for external scripts and portfolio integrations.                                                                                                                                                     |

---

## Deferred Beyond v3 (Future v4.0.0 Candidates)

- **Opt-In Interactive Terminal UI (`scrobbles tui`):** Full-screen interactive dashboard (`bubbletea`) for browsing tabs (`Overview`, `Top`, `History`, `Trajectory`, `Eras`) and interactive `alias suggest` curation, deferred to `v4.0.0` so `v3.x` stays focused on fast, composable CLI ergonomics.
