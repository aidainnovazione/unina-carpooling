package models

import "time"

type DailyTrip struct {
	Day        time.Time
	TotalTrips int64
}

type WeeklyTrip struct {
	WeekNumber int32
	WeekStart  time.Time
	TotalTrips int64
}
