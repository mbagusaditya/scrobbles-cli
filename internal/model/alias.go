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
