package model

// AliasSource identifies how an alias rule was created.
type AliasSource string

const (
	AliasSourceManual  AliasSource = "manual"
	AliasSourceImport  AliasSource = "import"
	AliasSourceSuggest AliasSource = "suggest"
)

// ArtistAlias maps a variant/legacy artist name to its canonical artist name.
type ArtistAlias struct {
	ID        string      `json:"-"`
	From      string      `json:"from"` // Variant/legacy artist name (e.g., "トゲナシトゲアリ")
	To        string      `json:"to"`   // Canonical artist name (e.g., "TOGENASHI TOGEARI")
	Source    AliasSource `json:"-"`
	CreatedAt int64       `json:"-"`
	UpdatedAt int64       `json:"-"`
}

// TrackAlias maps a variant/legacy track title to its canonical title under an artist.
type TrackAlias struct {
	ID        string      `json:"-"`
	Artist    string      `json:"artist"`
	From      string      `json:"from"` // Variant/legacy title (e.g., "孤壊牢 - KOKORO")
	To        string      `json:"to"`   // Canonical target title (e.g., "孤壊牢")
	Source    AliasSource `json:"-"`
	CreatedAt int64       `json:"-"`
	UpdatedAt int64       `json:"-"`
}

// AliasConfig is the root schema of aliases.json and the in-memory bundle loaded into AliasIndex.
type AliasConfig struct {
	Artists []ArtistAlias `json:"artists,omitempty"`
	Tracks  []TrackAlias  `json:"tracks"`
}

// AliasImportResult summarizes a batch import of aliases into SQLite.
type AliasImportResult struct {
	ArtistsInserted int
	ArtistsSkipped  int
	TracksInserted  int
	TracksSkipped   int
}

// AliasAuditOptions configures read-only alias & mapping diagnostics.
type AliasAuditOptions struct {
	Artist string
}

// AliasAuditLinkedRow is a linked scrobble_logs row where raw_artist or raw_title is non-NULL.
type AliasAuditLinkedRow struct {
	ID              string
	TrackID         string
	HasRawArtist    bool
	RawArtist       string
	HasRawTitle     bool
	RawTitle        string
	CanonicalArtist string
	CanonicalTitle  string
	PlayedAt        int64
}

// AliasAuditMasterArtist represents an artists row scanned for near-duplicates and orphan checks.
type AliasAuditMasterArtist struct {
	ID   string
	Name string
}

// AliasAuditMasterTrack represents a tracks row scanned for near-duplicates and orphan checks.
type AliasAuditMasterTrack struct {
	ID         string
	ArtistName string
	Title      string
}

// AliasAuditMismatch flags a linked row with a non-NULL raw value that lacks a matching alias rule
// (or redundantly repeats the canonical string).
type AliasAuditMismatch struct {
	ID              string
	Field           string // "artist", "title", or "both"
	RawArtist       string
	RawTitle        string
	CanonicalArtist string
	CanonicalTitle  string
	PlayedAt        int64
	Reason          string
}

// AliasAuditConflict flags a linked row where AliasService resolution disagrees with the linked entity.
type AliasAuditConflict struct {
	ID             string
	RawArtist      string
	RawTitle       string
	LinkedArtist   string
	LinkedTitle    string
	ResolvedArtist string
	ResolvedTitle  string
	PlayedAt       int64
}

// AliasAuditNearDuplicate groups master artist or track names that normalize to the same key.
type AliasAuditNearDuplicate struct {
	Kind     string // "artist" or "track"
	Artist   string // Populated when Kind == "track"
	NormKey  string
	Variants []string
}

// AliasAuditOrphan flags an alias rule whose canonical target does not exist in master tables.
type AliasAuditOrphan struct {
	Kind   string // "artist" or "track"
	Artist string // Populated when Kind == "track"
	From   string
	To     string
}

// AliasAuditResult aggregates all diagnostic findings from AliasService.Audit.
type AliasAuditResult struct {
	ScannedRows    int
	Mismatches     []AliasAuditMismatch
	Conflicts      []AliasAuditConflict
	NearDuplicates []AliasAuditNearDuplicate
	Orphans        []AliasAuditOrphan
}
