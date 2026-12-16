package model

import "time"

// StatsGranularity menentukan satuan pengelompokan grafik breakdown pada statistik.
type StatsGranularity string

const (
	StatsGranularityAuto  StatsGranularity = ""
	StatsGranularityHour  StatsGranularity = "hour"
	StatsGranularityDay   StatsGranularity = "day"
	StatsGranularityWeek  StatsGranularity = "week"
	StatsGranularityMonth StatsGranularity = "month"
	StatsGranularityYear  StatsGranularity = "year"
)

// StatsFilter menampung parameter filter rentang waktu dan granularitas breakdown untuk agregasi statistik.
type StatsFilter struct {
	From time.Time
	To   time.Time
	By   StatsGranularity
}

// StatsBreakdownBucket merepresentasikan satu batang pada grafik distribusi scrobble.
type StatsBreakdownBucket struct {
	Label string
	Count int
}

// StatsShareHighlight menyimpan entitas teratas beserta jumlah putar dan persentase dominasinya.
type StatsShareHighlight struct {
	Name     string
	Detail   string
	Count    int
	SharePct float64
}

// StatsSessionHighlight menyimpan sesi mendengarkan beruntun terpanjang (jeda antar-lagu <= 15 menit).
type StatsSessionHighlight struct {
	Plays      int
	DurationMs int64
	Start      time.Time
	End        time.Time
}

// StatsResult menampung hasil lengkap ringkasan statistik mendengarkan.
type StatsResult struct {
	// Ringkasan Utama
	TotalScrobbles int
	TotalArtists   int
	TotalAlbums    int
	TotalTracks    int

	// Durasi Mendengarkan
	TotalDurationMs     int64   // Akumulasi total durasi (aktual + fallback) dalam milidetik
	ActualDurationCount int     // Jumlah scrobble yang memiliki durasi aktual (> 0 ms)
	ActualDurationRatio float64 // Persentase scrobble dengan durasi aktual (0.0 - 100.0)

	// Konsentrasi Entitas Teratas
	TopArtist StatsShareHighlight
	TopTrack  StatsShareHighlight

	// Rentang & Metrik Kebiasaan
	FirstScrobble  time.Time
	LastScrobble   time.Time
	ActiveHours    int
	ActiveDays     int
	TotalDays      int
	AvgPerDay      float64
	PeakDayDate    string
	PeakDayHits    int
	PeakHour       int
	RepeatRatio    float64
	LongestSession StatsSessionHighlight

	// Ritme Waktu Harian & Mingguan
	Dayparts  []StatsBreakdownBucket
	DayOfWeek []StatsBreakdownBucket

	// Breakdown Distribusi Waktu
	BreakdownTitle string
	Breakdown      []StatsBreakdownBucket
}
