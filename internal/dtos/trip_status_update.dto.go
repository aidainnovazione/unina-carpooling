package dtos

import (
	"car-pooling-go/internal/models"
	"car-pooling-go/internal/pb"
	"strings"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"
)

type CreateTripStatusUpdateRequestDTO struct {
	*pb.CreateTripStatusUpdateRequest
}

func (d *CreateTripStatusUpdateRequestDTO) Validate() error {
	if d.CreateTripStatusUpdateRequest == nil {
		return status.Error(codes.InvalidArgument, "request body is missing")
	}

	if d.TripId == "" {
		return status.Error(codes.InvalidArgument, "trip_id is required")
	}

	if d.Status == "" {
		return status.Error(codes.InvalidArgument, "status is required")
	}

	upperStatus := strings.ToUpper(d.Status)

	// validate stop_index is provided when status is ARRIVED_STOP or ARRIVING_STOP
	if (upperStatus == "ARRIVED_STOP" || upperStatus == "ARRIVING_STOP") && d.StopIndex == 0 {
		return status.Error(codes.InvalidArgument, "stop_index is required when status is ARRIVED_STOP or ARRIVING_STOP")
	}

	// validate delay_minutes is provided when status is DELAY
	if upperStatus == "DELAY" && d.DelayMinutes == 0 {
		return status.Error(codes.InvalidArgument, "delay_minutes is required when status is DELAY")
	}

	return nil
}

func (d *CreateTripStatusUpdateRequestDTO) ToModel() *models.CreateTripStatusUpdateRequest {
	if d.CreateTripStatusUpdateRequest == nil {
		return nil
	}

	// Convert optional fields to pointers
	var stopIndex *int32
	if d.StopIndex != 0 {
		stopIndex = &d.StopIndex
	}

	var delayMinutes *int32
	if d.DelayMinutes != 0 {
		delayMinutes = &d.DelayMinutes
	}

	var locationLat *float64
	if d.LocationLat != 0 {
		locationLat = &d.LocationLat
	}

	var locationLon *float64
	if d.LocationLon != 0 {
		locationLon = &d.LocationLon
	}

	var note *string
	if d.Note != "" {
		note = &d.Note
	}

	model := &models.CreateTripStatusUpdateRequest{
		TripId:       d.TripId,
		Status:       stringToModelStatus(d.Status),
		StopIndex:    stopIndex,
		DelayMinutes: delayMinutes,
		LocationLat:  locationLat,
		LocationLon:  locationLon,
		Note:         note,
	}

	return model
}

func stringToModelStatus(s string) models.TripStatusUpdateType {
	switch strings.ToUpper(s) {
	case "DEPARTED":
		return models.TripStatusDeparted
	case "ARRIVING_ORIGIN":
		return models.TripStatusArrivingOrigin
	case "ARRIVED_ORIGIN":
		return models.TripStatusArrivedOrigin
	case "ARRIVING_STOP":
		return models.TripStatusArrivingStop
	case "ARRIVED_STOP":
		return models.TripStatusArrivedStop
	case "ARRIVING_DESTINATION":
		return models.TripStatusArrivingDestination
	case "ARRIVED_DESTINATION":
		return models.TripStatusArrivedDestination
	case "DELAY":
		return models.TripStatusDelay
	default:
		return models.TripStatusDeparted
	}
}

type TripStatusUpdateDTO struct {
	*pb.TripStatusUpdate
}

func (d *TripStatusUpdateDTO) FromModel(model *models.TripStatusUpdate) {
	if model == nil {
		return
	}

	// Convert optional pointer fields to values
	var stopIndex int32
	if model.StopIndex != nil {
		stopIndex = *model.StopIndex
	}

	var delayMinutes int32
	if model.DelayMinutes != nil {
		delayMinutes = *model.DelayMinutes
	}

	var locationLat float64
	if model.LocationLat != nil {
		locationLat = *model.LocationLat
	}

	var locationLon float64
	if model.LocationLon != nil {
		locationLon = *model.LocationLon
	}

	var note string
	if model.Note != nil {
		note = *model.Note
	}

	d.TripStatusUpdate = &pb.TripStatusUpdate{
		Id:           model.Id,
		TripId:       model.TripId,
		Status:       modelStatusToString(model.Status),
		StopIndex:    stopIndex,
		DelayMinutes: delayMinutes,
		LocationLat:  locationLat,
		LocationLon:  locationLon,
		Note:         note,
		CreatedAt:    timestamppb.New(model.CreatedAt),
	}
}

func modelStatusToString(s models.TripStatusUpdateType) string {
	switch s {
	case models.TripStatusDeparted:
		return "DEPARTED"
	case models.TripStatusArrivingOrigin:
		return "ARRIVING_ORIGIN"
	case models.TripStatusArrivedOrigin:
		return "ARRIVED_ORIGIN"
	case models.TripStatusArrivingStop:
		return "ARRIVING_STOP"
	case models.TripStatusArrivedStop:
		return "ARRIVED_STOP"
	case models.TripStatusArrivingDestination:
		return "ARRIVING_DESTINATION"
	case models.TripStatusArrivedDestination:
		return "ARRIVED_DESTINATION"
	case models.TripStatusDelay:
		return "DELAY"
	default:
		return "DEPARTED"
	}
}
