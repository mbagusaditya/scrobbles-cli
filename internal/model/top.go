package model

import "time"

type TopFilter struct {
	From    time.Time
	To      time.Time
	Limit   int
	Reverse bool
}

type TopItem struct {
	Name      string
	Detail    string
	Count     int
	PrevRank  int // 0 indicates item was absent in the comparison period
	PrevCount int
}
