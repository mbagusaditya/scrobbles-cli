package model

import "time"

// LatestItem merepresentasikan riwayat pemutaran terakhir dari artis, album, atau trek.
type LatestItem struct {
	Name     string    `json:"name"`
	Detail   string    `json:"detail,omitempty"` // Nama artis (jika targetnya track/album)
	PlayedAt time.Time `json:"played_at"`
}
