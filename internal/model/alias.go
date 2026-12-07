package model

// ArtistAlias maps a variant/legacy artist name to its canonical artist name.
type ArtistAlias struct {
	From string `json:"from"` // Variant/legacy artist name (e.g., "トゲナシトゲアリ")
	To   string `json:"to"`   // Canonical artist name (e.g., "TOGENASHI TOGEARI")
}

// TrackAlias maps a variant/legacy track title to its canonical title under an artist.
type TrackAlias struct {
	Artist string `json:"artist"`
	From   string `json:"from"` // Variant/legacy title (e.g., "孤壊牢 - KOKORO")
	To     string `json:"to"`   // Canonical target title (e.g., "孤壊牢")
}

// AliasConfig is the root schema of aliases.json.
type AliasConfig struct {
	Artists []ArtistAlias `json:"artists,omitempty"`
	Tracks  []TrackAlias  `json:"tracks"`
}
