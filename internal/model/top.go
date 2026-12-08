package model

import "time"

type TopFilter struct {
	From    time.Time
	To      time.Time
	Limit   int
	Reverse bool
}

type TopItem struct {
	Name   string
	Detail string
	Count  int
}
