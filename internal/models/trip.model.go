package models

import (
	"time"
)

type TripStatus string

const (
	ONGOING   TripStatus = "ONGOING"
	SCHEDULED TripStatus = "SCHEDULED"
	CONFIRMED TripStatus = "CONFIRMED"
	CANCELLED TripStatus = "CANCELLED"
	COMPLETED TripStatus = "COMPLETED"
	UPDATED   TripStatus = "UPDATED"
)

type Trip struct {
	Id                string
	From              Location
	To                Location
	DepartureDate     time.Time
	ArrivalDate       time.Time
	Status            TripStatus
	Driver            string
	Tenant            string
	Vehicle           *Vehicle
	AvailableSeats    int32
	Price             float32
	IntermediateStops []Stop
	Rules             []string
	CreatedAt         time.Time
	UpdatedAt         time.Time

	// driver contact info (populated from identity provider)
	DriverEmail string
	DriverPhone string

	RecurrenceSeriesId   string
	RecurrenceLocalDate  time.Time
	IsRecurrenceException bool
	RecurrenceRule       *RecurrenceRule
}

type AddTripRequestModel struct {
	From              Location
	To                Location
	DepartureDate     time.Time
	ArrivalDate       time.Time
	Status            TripStatus
	Vehicle           string
	AvailableSeats    int32
	Price             float32
	IntermediateStops []Stop
	Rules             []string

	// jwt session username
	Driver string

	RecurrenceRule *RecurrenceRule
	RecurrenceSeriesId string
	RecurrenceLocalDate time.Time
	IsRecurrenceException bool
}

type RecurrenceScope string

const (
	RecurrenceScopeThisEventOnly    RecurrenceScope = "THIS_EVENT_ONLY"
	RecurrenceScopeThisAndFollowing RecurrenceScope = "THIS_AND_FOLLOWING"
	RecurrenceScopeAllEvents        RecurrenceScope = "ALL_EVENTS"
)

type RecurrenceFrequency string

const (
	RecurrenceDaily   RecurrenceFrequency = "DAILY"
	RecurrenceWeekly  RecurrenceFrequency = "WEEKLY"
	RecurrenceMonthly RecurrenceFrequency = "MONTHLY"
	RecurrenceYearly  RecurrenceFrequency = "YEARLY"
)

type RecurrenceMonthlyMode string

const (
	RecurrenceByMonthDay   RecurrenceMonthlyMode = "BY_MONTH_DAY"
	RecurrenceByNthWeekday RecurrenceMonthlyMode = "BY_NTH_WEEKDAY"
)

type RecurrenceRule struct {
	Frequency   RecurrenceFrequency
	Interval    int32
	WeekDays    []int32
	MonthlyMode RecurrenceMonthlyMode
	MonthDay    int32
	NthWeek     int32
	NthWeekday  int32
	UntilDate   time.Time
	TimeZone    string
}

type RecurrenceUpdate struct {
	Scope RecurrenceScope
	Rule  *RecurrenceRule
}

type SearchTripRequestModel struct {
	FromLat         float64
	FromLon         float64
	FromDisplayName string
	ToLat           float64
	ToLon           float64
	ToDisplayName   string
	StartAt         time.Time
	Passengers      int32
	// Preference parameters (matching frontend naming)
	RangeTime      int32 // minutes range to search before startAt
	DistanceRadius int32 // radius in meters
}

type SearchTripResponseModel struct {
	Id                string
	From              Location
	To                Location
	DepartureDate     time.Time
	ArrivalDate       time.Time
	Status            TripStatus
	Vehicle           Vehicle
	AvailableSeats    int32
	RemainingSeats    int32
	Price             float32
	IntermediateStops []Stop
	Rules             []string

	// matched stop for search
	MatchedFromStop int32
	MatchedToStop   int32

	// jwt session username
	Driver string
	Tenant string

	// date trackers
	CreatedAt time.Time
	UpdatedAt time.Time

	// driver contact info (populated from identity provider)
	DriverEmail string
	DriverPhone string
}

/*
Location represents a geographical location with its latitude, longitude, and description.
Encoded as JSONB
*/
type Location struct {
	Lat         float64 `json:"latitude"`
	Lon         float64 `json:"longitude"`
	DisplayName string  `json:"displayName"`
}

type Stop struct {
	Location Location `json:"location"`
	// arrival
	ArrivalDateTime time.Time `json:"arrival_date_time"`
	ArrivalDelay    int       `json:"arrival_delay"`

	// departure
	DepartureDate  time.Time `json:"departure_date"`
	DepartureDelay int       `json:"departure_delay"`

	// order
	StopSequence int `json:"stop_sequence"`
}
