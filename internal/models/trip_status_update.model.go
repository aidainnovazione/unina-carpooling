package models

import "time"

type TripStatusUpdateType string

const (
	TripStatusDeparted            TripStatusUpdateType = "departed"
	TripStatusArrivingOrigin      TripStatusUpdateType = "arriving_origin"
	TripStatusArrivedOrigin       TripStatusUpdateType = "arrived_origin"
	TripStatusArrivingStop        TripStatusUpdateType = "arriving_stop"
	TripStatusArrivedStop         TripStatusUpdateType = "arrived_stop"
	TripStatusArrivingDestination TripStatusUpdateType = "arriving_destination"
	TripStatusArrivedDestination  TripStatusUpdateType = "arrived_destination"
	TripStatusDelay               TripStatusUpdateType = "delay"
)

type TripStatusUpdate struct {
	Id           string
	TripId       string
	Tenant       string
	Status       TripStatusUpdateType
	StopIndex    *int32
	DelayMinutes *int32
	LocationLat  *float64
	LocationLon  *float64
	Note         *string
	CreatedAt    time.Time
}

type CreateTripStatusUpdateRequest struct {
	TripId       string
	Status       TripStatusUpdateType
	StopIndex    *int32
	DelayMinutes *int32
	LocationLat  *float64
	LocationLon  *float64
	Note         *string
}
