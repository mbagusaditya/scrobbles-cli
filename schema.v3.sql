-- =====================================================================
-- scrobbles-cli Schema v4 (NULL-when-identical)
-- Compatible with SQLite (modernc.org/sqlite) & Turso (libSQL)
-- =====================================================================

-- 1. Core Master Tables (unchanged)
CREATE TABLE `artists` (
	`id` text PRIMARY KEY NOT NULL,
	`name` text NOT NULL,
	`mbid` text,
	`image_url` text,
	`created_at` integer NOT NULL
);

CREATE TABLE `tracks` (
	`id` text PRIMARY KEY NOT NULL,
	`artist_id` text NOT NULL,
	`title` text NOT NULL,
	`album_name` text,
	`duration_ms` integer,
	`created_at` integer NOT NULL,
	`cover_url` text,
	CONSTRAINT `fk_tracks_artist_id_artists_id_fk` FOREIGN KEY (`artist_id`) REFERENCES `artists`(`id`) ON DELETE CASCADE
);

-- raw_title and raw_artist are NULL when identical to linked tracks.title / artists.name
CREATE TABLE `scrobble_logs` (
	`id` text PRIMARY KEY NOT NULL,
	`track_id` text,
	`raw_title` text,
	`raw_artist` text,
	`raw_album` text,
	`played_at` integer NOT NULL,
	`created_at` integer NOT NULL,
	CONSTRAINT `fk_scrobble_logs_track_id_tracks_id_fk` FOREIGN KEY (`track_id`) REFERENCES `tracks`(`id`) ON DELETE SET NULL
);

-- 2. DB-Backed Canonical Aliases
CREATE TABLE `artist_aliases` (
	`id` text PRIMARY KEY NOT NULL,
	`alias_name` text NOT NULL COLLATE NOCASE,
	`canonical_name` text NOT NULL,
	`source` text NOT NULL DEFAULT 'manual',
	`created_at` integer NOT NULL,
	`updated_at` integer NOT NULL,
	CONSTRAINT `chk_artist_aliases_not_self` CHECK (LOWER(TRIM(`alias_name`)) != LOWER(TRIM(`canonical_name`)))
);

CREATE TABLE `track_aliases` (
	`id` text PRIMARY KEY NOT NULL,
	`artist_name` text NOT NULL COLLATE NOCASE,
	`alias_title` text NOT NULL COLLATE NOCASE,
	`canonical_title` text NOT NULL,
	`source` text NOT NULL DEFAULT 'manual',
	`created_at` integer NOT NULL,
	`updated_at` integer NOT NULL,
	CONSTRAINT `chk_track_aliases_not_self` CHECK (LOWER(TRIM(`alias_title`)) != LOWER(TRIM(`canonical_title`)))
);

-- 3. Core Indexes
-- Master lookups & uniqueness
CREATE UNIQUE INDEX `idx_artists_name` ON `artists` (`name`);
CREATE UNIQUE INDEX `idx_tracks_artist_title_album` ON `tracks` (`artist_id`, `title`, `album_name`);

-- Scrobble deduplication (split into 2 partial unique indexes because NULL != NULL in SQLite)
CREATE UNIQUE INDEX `idx_scrobble_logs_unique_linked` ON `scrobble_logs` (`track_id`, `played_at`) WHERE `track_id` IS NOT NULL;
CREATE UNIQUE INDEX `idx_scrobble_logs_unique_unlinked` ON `scrobble_logs` (`raw_artist`, `raw_title`, `played_at`) WHERE `track_id` IS NULL;

-- Range, ordering & period filters
CREATE INDEX `idx_scrobble_logs_played_at` ON `scrobble_logs` (`played_at`);

-- Entity + period lookups (partial: only rows where raw_artist is stored)
CREATE INDEX `idx_scrobble_logs_artist_played` ON `scrobble_logs` (`raw_artist`, `played_at`) WHERE `raw_artist` IS NOT NULL;

-- Album lookup (matches info_repository: WHERE raw_album = ? COLLATE NOCASE)
CREATE INDEX `idx_scrobble_logs_valid_albums` ON `scrobble_logs` (`raw_album` COLLATE NOCASE);

-- Partial index khusus resolver (hanya baris track_id IS NULL)
CREATE INDEX `idx_scrobble_logs_unresolved` ON `scrobble_logs` (`raw_artist`, `raw_title`) WHERE `track_id` IS NULL;

-- FK ON DELETE SET NULL + local-first info & v3.1 timeline
CREATE INDEX `idx_scrobble_logs_track_played` ON `scrobble_logs` (`track_id`, `played_at`);

-- 4. Alias Indexes
CREATE UNIQUE INDEX `idx_artist_aliases_alias_name` ON `artist_aliases` (`alias_name` COLLATE NOCASE);
CREATE INDEX `idx_artist_aliases_canonical_name` ON `artist_aliases` (`canonical_name` COLLATE NOCASE);

CREATE UNIQUE INDEX `idx_track_aliases_artist_alias` ON `track_aliases` (`artist_name` COLLATE NOCASE, `alias_title` COLLATE NOCASE);
CREATE INDEX `idx_track_aliases_artist_canonical` ON `track_aliases` (`artist_name` COLLATE NOCASE, `canonical_title` COLLATE NOCASE);
