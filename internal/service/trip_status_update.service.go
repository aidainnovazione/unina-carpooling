package service

import (
	"context"
	"fmt"

	"car-pooling-go/internal/models"
	"car-pooling-go/internal/repository"
	"car-pooling-go/pkg/authz"
	"car-pooling-go/pkg/logger"
	notificationclient "car-pooling-go/pkg/notification-client"

	"github.com/jackc/pgx/v5/pgtype"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

type TripStatusUpdateService struct {
	repo               *repository.Queries
	lc                 logger.Logger
	notificationClient *notificationclient.NotificationClient
}

func NewTripStatusUpdateService(repo *repository.Queries, lc logger.Logger, nc *notificationclient.NotificationClient) *TripStatusUpdateService {
	return &TripStatusUpdateService{
		repo:               repo,
		lc:                 lc,
		notificationClient: nc,
	}
}

func (s *TripStatusUpdateService) CreateTripStatusUpdate(ctx context.Context, req models.CreateTripStatusUpdateRequest) (*models.TripStatusUpdate, error) {
	// get session user from jwt data in context
	user, err := authz.GetUserFromContext(ctx)
	if err != nil {
		s.lc.Errorf("failed to get user from context", "error", err)
		return nil, status.Error(codes.Unauthenticated, "user not authenticated")
	}

	// get the trip to verify ownership and get passengers
	trip, err := s.repo.GetTrip(ctx, repository.GetTripParams{
		ID:     req.TripId,
		Tenant: user.Owner,
	})
	if err != nil {
		s.lc.Errorf("failed to get trip", "error", err)
		return nil, status.Error(codes.NotFound, "trip not found")
	}

	// verify the user is the driver of the trip
	if trip.DriverUsername != user.Username {
		return nil, status.Error(codes.PermissionDenied, "only the driver can update trip status")
	}

	// trip must be CONFIRMED or ONGOING to send status updates
	if trip.Status != string(models.CONFIRMED) && trip.Status != string(models.ONGOING) {
		return nil, status.Error(codes.FailedPrecondition, "trip must be confirmed before sending status updates")
	}

	// must have at least 1 confirmed passenger
	confirmedBooks, err := s.repo.GetConfirmedTripBooks(ctx, repository.GetConfirmedTripBooksParams{
		TripID: req.TripId,
		Tenant: user.Owner,
	})
	if err != nil {
		s.lc.Errorf("failed to check confirmed bookings", "error", err)
		return nil, status.Error(codes.Internal, "failed to verify booking requirements")
	}
	if len(confirmedBooks) == 0 {
		return nil, status.Error(codes.FailedPrecondition, "trip must have at least one confirmed passenger")
	}

	// create the status update
	params := repository.CreateTripStatusUpdateParams{
		TripID: req.TripId,
		Tenant: user.Owner,
		Status: string(req.Status),
	}

	if req.StopIndex != nil {
		params.StopIndex = pgtype.Int4{Int32: *req.StopIndex, Valid: true}
	}
	if req.DelayMinutes != nil {
		params.DelayMinutes = pgtype.Int4{Int32: *req.DelayMinutes, Valid: true}
	}
	if req.LocationLat != nil {
		params.LocationLat = pgtype.Float8{Float64: *req.LocationLat, Valid: true}
	}
	if req.LocationLon != nil {
		params.LocationLon = pgtype.Float8{Float64: *req.LocationLon, Valid: true}
	}
	if req.Note != nil {
		params.Note = req.Note
	}

	statusUpdate, err := s.repo.CreateTripStatusUpdate(ctx, params)
	if err != nil {
		s.lc.Errorf("failed to create trip status update", "error", err)
		return nil, status.Error(codes.Internal, "failed to create status update")
	}

	// if the status is DEPARTED and trip is CONFIRMED, auto-transition to ONGOING
	if req.Status == models.TripStatusDeparted && trip.Status == string(models.CONFIRMED) {
		_, err := s.repo.UpdateTripStatus(ctx, repository.UpdateTripStatusParams{
			ID:     req.TripId,
			Status: string(models.ONGOING),
			Tenant: user.Owner,
		})
		if err != nil {
			s.lc.Errorf("failed to update trip status to ONGOING", "error", err)
			// don't fail the request, just log the error
		}
	}

	// if the status is ARRIVED_DESTINATION, update the trip status to COMPLETED
	if req.Status == models.TripStatusArrivedDestination {
		_, err := s.repo.UpdateTripStatus(ctx, repository.UpdateTripStatusParams{
			ID:     req.TripId,
			Status: string(models.COMPLETED),
			Tenant: user.Owner,
		})
		if err != nil {
			s.lc.Errorf("failed to update trip status to COMPLETED", "error", err)
			// don't fail the request, just log the error
		}
	}

	// notify passengers asynchronously
	go s.notifyPassengers(trip, req.Status, req.StopIndex, req.DelayMinutes)

	return s.toModel(statusUpdate), nil
}

func (s *TripStatusUpdateService) GetTripStatusUpdates(ctx context.Context, tripId string) ([]models.TripStatusUpdate, error) {
	user, err := authz.GetUserFromContext(ctx)
	if err != nil {
		s.lc.Errorf("failed to get user from context", "error", err)
		return nil, status.Error(codes.Unauthenticated, "user not authenticated")
	}

	// get the trip to verify access
	trip, err := s.repo.GetTrip(ctx, repository.GetTripParams{
		ID:     tripId,
		Tenant: user.Owner,
	})
	if err != nil {
		s.lc.Errorf("failed to get trip", "error", err)
		return nil, status.Error(codes.NotFound, "trip not found")
	}

	// check if user is the driver
	isDriver := trip.DriverUsername == user.Username

	// check if user is a confirmed passenger
	isPassenger := false
	if !isDriver {
		books, err := s.repo.GetConfirmedTripBooks(ctx, repository.GetConfirmedTripBooksParams{
			TripID: tripId,
			Tenant: user.Owner,
		})
		if err != nil {
			s.lc.Errorf("failed to get confirmed bookings", "error", err)
			return nil, status.Error(codes.Internal, "failed to verify access")
		}

		for _, book := range books {
			if book.PassengerUsername == user.Username {
				isPassenger = true
				break
			}
		}
	}

	// deny access if user is neither driver nor passenger
	if !isDriver && !isPassenger {
		return nil, status.Error(codes.PermissionDenied, "only the driver or confirmed passengers can view trip status updates")
	}

	updates, err := s.repo.GetTripStatusUpdates(ctx, repository.GetTripStatusUpdatesParams{
		TripID: tripId,
		Tenant: user.Owner,
	})
	if err != nil {
		s.lc.Errorf("failed to get trip status updates", "error", err)
		return nil, status.Error(codes.Internal, "failed to get status updates")
	}

	result := make([]models.TripStatusUpdate, len(updates))
	for i, u := range updates {
		result[i] = *s.toModel(u)
	}

	return result, nil
}

func (s *TripStatusUpdateService) notifyPassengers(trip repository.Trip, statusType models.TripStatusUpdateType, stopIndex *int32, delayMinutes *int32) {
	if s.notificationClient == nil {
		return
	}

	// get confirmed bookings for this trip
	books, err := s.repo.GetConfirmedTripBooks(context.Background(), repository.GetConfirmedTripBooksParams{
		TripID: trip.ID,
		Tenant: trip.Tenant,
	})
	if err != nil {
		s.lc.Errorf("failed to get confirmed bookings for notification", "error", err)
		return
	}

	// build notification message based on status
	title, body := s.buildNotificationMessage(statusType, stopIndex, delayMinutes, trip)

	// prepare gRPC context with metadata
	md := metadata.Pairs("x-tenant", trip.Tenant)
	grpcCtx := metadata.NewOutgoingContext(context.Background(), md)

	// send notification to each passenger
	for _, book := range books {
		notif := models.Notification{
			Recipient: book.PassengerUsername,
			Tenant:    trip.Tenant,
			Title:     title,
			Body:      body,
			Data: map[string]interface{}{
				"tripId": trip.ID,
				"type":   "car-pooling",
				"action": "status_update",
				"status": string(statusType),
			},
		}

		success, err := s.notificationClient.SendPushToUser(grpcCtx, notif)
		if err != nil || !success {
			s.lc.Warnf("failed to send push notification to passenger %s: %v", book.PassengerUsername, err)
		}
	}
}

func (s *TripStatusUpdateService) buildNotificationMessage(statusType models.TripStatusUpdateType, stopIndex *int32, delayMinutes *int32, trip repository.Trip) (string, string) {
	switch statusType {
	case models.TripStatusDeparted:
		return "Viaggio iniziato", fmt.Sprintf("Il conducente è partito per il viaggio da %s a %s", trip.FromDisplayName, trip.ToDisplayName)
	case models.TripStatusArrivingOrigin:
		return "In partenza", fmt.Sprintf("Il conducente è in partenza verso il punto di ritiro: %s", trip.FromDisplayName)
	case models.TripStatusArrivedOrigin:
		return "Conducente arrivato", fmt.Sprintf("Il conducente è arrivato al punto di partenza: %s", trip.FromDisplayName)
	case models.TripStatusArrivingStop:
		stopMsg := "una fermata intermedia"
		if stopIndex != nil {
			stopMsg = fmt.Sprintf("la fermata %d", *stopIndex)
		}
		return "In arrivo", fmt.Sprintf("Il conducente sta arrivando a %s", stopMsg)
	case models.TripStatusArrivedStop:
		stopMsg := "una fermata intermedia"
		if stopIndex != nil {
			stopMsg = fmt.Sprintf("la fermata %d", *stopIndex)
		}
		return "Fermata raggiunta", fmt.Sprintf("Il conducente è arrivato a %s", stopMsg)
	case models.TripStatusArrivingDestination:
		return "In arrivo a destinazione", fmt.Sprintf("Il conducente sta arrivando alla destinazione: %s", trip.ToDisplayName)
	case models.TripStatusArrivedDestination:
		return "Viaggio completato", fmt.Sprintf("Il conducente è arrivato alla destinazione: %s", trip.ToDisplayName)
	case models.TripStatusDelay:
		delayMsg := "un ritardo"
		if delayMinutes != nil {
			delayMsg = fmt.Sprintf("un ritardo di %d minuti", *delayMinutes)
		}
		return "Ritardo", fmt.Sprintf("Il conducente ha segnalato %s per il viaggio da %s a %s", delayMsg, trip.FromDisplayName, trip.ToDisplayName)
	default:
		return "Aggiornamento viaggio", "Il conducente ha inviato un aggiornamento"
	}
}

func (s *TripStatusUpdateService) toModel(u repository.TripStatusUpdate) *models.TripStatusUpdate {
	model := &models.TripStatusUpdate{
		Id:        u.ID,
		TripId:    u.TripID,
		Tenant:    u.Tenant,
		Status:    models.TripStatusUpdateType(u.Status),
		CreatedAt: u.CreatedAt.Time,
	}

	if u.StopIndex.Valid {
		model.StopIndex = &u.StopIndex.Int32
	}
	if u.DelayMinutes.Valid {
		model.DelayMinutes = &u.DelayMinutes.Int32
	}
	if u.LocationLat.Valid {
		model.LocationLat = &u.LocationLat.Float64
	}
	if u.LocationLon.Valid {
		model.LocationLon = &u.LocationLon.Float64
	}
	if u.Note != nil {
		model.Note = u.Note
	}

	return model
}
