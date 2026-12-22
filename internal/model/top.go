package model

import "time"

type TopFilter struct {
	From    time.Time `json:"from"`
	To      time.Time `json:"to"`
	Limit   int       `json:"limit"`
	Reverse bool      `json:"reverse"`
	Artist  string    `json:"artist,omitempty"`
}

type TopItem struct {
	Name      string `json:"name"`
	Detail    string `json:"detail,omitempty"`
	Count     int    `json:"count"`
	PrevRank  int    `json:"prev_rank,omitempty"` // 0 indicates item was absent in the comparison period
	PrevCount int    `json:"prev_count,omitempty"`
}
