package model

import "time"

// WrappedFilter menentukan parameter periode retrospektif.
type WrappedFilter struct {
	From        time.Time
	To          time.Time
	PeriodLabel string // Misal: "2026" atau "Januari 2026"
	IsMonthly   bool   // True jika filter menggunakan --month spesifik (tidak perlu chart bulanan)
	Limit       int    // Jumlah item pada podium Top Artists/Tracks/Albums (default 5)
}

// RankedShareItem menyimpan item peringkat beserta persentase kontribusinya terhadap total scrobble.
type RankedShareItem struct {
	Name     string
	Detail   string
	Count    int
	SharePct float64
}

// BingeRecord menyimpan rekor lagu yang paling sering diulang dalam satu hari kalender.
type BingeRecord struct {
	Title  string
	Artist string
	Date   string // YYYY-MM-DD
	Count  int
}

// MonthlyBucket menyimpan total scrobble untuk satu bulan kalender (1-12).
type MonthlyBucket struct {
	Month int // 1 = Jan .. 12 = Des
	Label string
	Count int
}

// WrappedReport merangkum seluruh narasi dan metrik retrospektif untuk `scrobbles wrapped`.
type WrappedReport struct {
	PeriodLabel string
	IsMonthly   bool

	// Ringkasan Volume & Waktu (berasal dari StatsResult)
	Stats *StatsResult

	// Sorotan Dominasi & Rekor
	TopArtistShare RankedShareItem // Artis #1 beserta % dominasinya
	SingleDayBinge BingeRecord     // Lagu dengan putar harian terbanyak

	// Podium Top N
	TopArtists []RankedShareItem
	TopTracks  []RankedShareItem
	TopAlbums  []RankedShareItem

	// Tren Bulanan (diisi hanya ketika IsMonthly == false)
	MonthlyTrend []MonthlyBucket
}
