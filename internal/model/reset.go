package model

// ResetTarget identifies the single database target for a reset operation.
type ResetTarget string

const (
	ResetTargetLocal ResetTarget = "local"
	ResetTargetTurso ResetTarget = "turso"
)

// ResetOptions controls dry-run/apply and whether alias tables are included.
type ResetOptions struct {
	Target      ResetTarget
	Apply       bool
	WithAliases bool
}

// ResetCounts holds current row counts across all reset-eligible tables.
type ResetCounts struct {
	ScrobbleLogs  int64
	Tracks        int64
	Artists       int64
	TrackAliases  int64
	ArtistAliases int64
}

// TotalToDelete returns the number of rows that will be removed for the given options.
func (c ResetCounts) TotalToDelete(withAliases bool) int64 {
	total := c.ScrobbleLogs + c.Tracks + c.Artists
	if withAliases {
		total += c.TrackAliases + c.ArtistAliases
	}
	return total
}

// ResetReport summarizes blast radius, backup path (local only), and deletion outcome.
type ResetReport struct {
	Target     ResetTarget
	Before     ResetCounts
	Deleted    ResetCounts
	BackupPath string
	Applied    bool
}
