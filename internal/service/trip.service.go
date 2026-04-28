package service

import (
	"context"
	"fmt"
	"time"

	"car-pooling-go/internal/identity"
	"car-pooling-go/internal/models"
	"car-pooling-go/internal/repository"
	"car-pooling-go/internal/repository/jsonb"
	"car-pooling-go/pkg/authz"
	"car-pooling-go/pkg/logger"
	notificationclient "car-pooling-go/pkg/notification-client"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

type TripService struct {
	repo               *repository.Queries
	lc                 logger.Logger
	notificationClient *notificationclient.NotificationClient
	identityProvider   identity.IdentityProvider
}

func NewTripService(repo *repository.Queries, lc logger.Logger, nc *notificationclient.NotificationClient, idp identity.IdentityProvider) *TripService {
	return &TripService{
		repo:               repo,
		lc:                 lc,
		notificationClient: nc,
		identityProvider:   idp,
	}
}

func (s *TripService) CreateUserTrip(ctx context.Context, requestTrip models.AddTripRequestModel) (*models.Trip, error) {
	// get session user from jwt data in context
	user, err := authz.GetUserFromContext(ctx)
	if err != nil {
		s.lc.Errorf("failed to get user from context", "error", err)
		return nil, status.Error(codes.Unauthenticated, "user not authenticated")
	}

	// get trip vehicle from add request
	vehicleDao, err := s.repo.GetVehicle(ctx, repository.GetVehicleParams{
		ID:       requestTrip.Vehicle,
		Username: user.Username,
		Tenant:   user.Owner,
	})
	if err != nil {
		s.lc.Errorf("failed to get vehicle for trip creation", "error", err)
		if err.Error() == "no rows in result set" {
			return nil, status.Error(codes.NotFound, "vehicle not found")
		}
		return nil, s.handleError(err)
	}

	intermediateStops := make([]jsonb.Stop, len(requestTrip.IntermediateStops))
	for i, stop := range requestTrip.IntermediateStops {
		intermediateStops[i] = jsonb.Stop{
			Location: jsonb.Location{
				Lat:         stop.Location.Lat,
				Lon:         stop.Location.Lon,
				DisplayName: stop.Location.DisplayName,
			},
			ArrivalDateTime:   uint64(stop.ArrivalDateTime.Unix()),
			ArrivalDelay:      stop.ArrivalDelay,
			DepartureDateTime: uint64(stop.DepartureDate.Unix()),
			DepartureDelay:    stop.DepartureDelay,
			StopSequence:      stop.StopSequence,
		}
	}

	// convert price to pgtype.Numeric
	var price pgtype.Numeric
	if err := price.Scan(fmt.Sprintf("%f", requestTrip.Price)); err != nil {
		s.lc.Errorf("failed to encode price", "error", err)
		return nil, status.Error(codes.Internal, "failed to encode price")
	}

	// add trip
	var recurrenceSeriesID *string
	if requestTrip.RecurrenceSeriesId != "" {
		recurrenceSeriesID = &requestTrip.RecurrenceSeriesId
	}

	recurrenceLocalDate := pgtype.Date{}
	if !requestTrip.RecurrenceLocalDate.IsZero() {
		recurrenceLocalDate = pgtype.Date{Time: requestTrip.RecurrenceLocalDate, Valid: true}
	}

	created, err := s.repo.CreateTrip(ctx, repository.CreateTripParams{
		FromLat:               requestTrip.From.Lat,
		FromLon:               requestTrip.From.Lon,
		FromDisplayName:       requestTrip.From.DisplayName,
		ToLat:                 requestTrip.To.Lat,
		ToLon:                 requestTrip.To.Lon,
		ToDisplayName:         requestTrip.To.DisplayName,
		DepartureDate:         pgtype.Timestamptz{Time: requestTrip.DepartureDate, Valid: true},
		ArrivalDate:           pgtype.Timestamptz{Time: requestTrip.ArrivalDate, Valid: true},
		Status:                string(requestTrip.Status),
		VehicleID:             requestTrip.Vehicle,
		AvailableSeats:        requestTrip.AvailableSeats,
		Price:                 price,
		IntermediateStops:     intermediateStops,
		Rules:                 requestTrip.Rules,
		RecurrenceSeriesID:    recurrenceSeriesID,
		RecurrenceLocalDate:   recurrenceLocalDate,
		IsRecurrenceException: requestTrip.IsRecurrenceException,

		// jwt session username
		DriverUsername: user.Username,
		Tenant:         user.Owner,
	})
	if err != nil {
		s.lc.Errorf("failed to create trip", "error", err)
		return nil, s.handleError(err)
	}

	daoVehicle := &repository.VehicleDAO{
		Single: vehicleDao,
	}
	// convert model to
	dao := &repository.TripDAO{
		Trip: created,
	}
	model := dao.ToModel()
	vehicleModel := daoVehicle.ToModel()
	model.Vehicle = &vehicleModel
	model.RecurrenceRule = requestTrip.RecurrenceRule
	return &model, nil
}

func (s *TripService) GetUserTrips(ctx context.Context) (*[]models.Trip, error) {
	// get session user from jwt data in context
	user, err := authz.GetUserFromContext(ctx)
	if err != nil {
		s.lc.Errorf("failed to get user from context", "error", err)
		return nil, status.Error(codes.Unauthenticated, "user not authenticated")
	}

	// logic
	result, err := s.repo.GetUserTripsWithVehicle(ctx, repository.GetUserTripsWithVehicleParams{
		DriverUsername: user.Username,
		Tenant:         user.Owner,
	})
	if err != nil {
		s.lc.Errorf("failed to get trip", "error", err)
		if err.Error() == "no rows in result set" {
			return nil, status.Error(codes.NotFound, "trip not found")
		}
		return nil, s.handleError(err)
	}

	// convert result to []TripWithVehicle
	var tripsWithVehicle []repository.GetUserTripsWithVehicleRow
	for _, trip := range result {
		tripWithVehicle := repository.GetUserTripsWithVehicleRow{
			Trip:    trip.Trip,
			Vehicle: trip.Vehicle,
		}
		tripsWithVehicle = append(tripsWithVehicle, tripWithVehicle)
	}

	tripsWithVehicleDAO := repository.TripByUserDAO{
		Multiple: tripsWithVehicle,
	}
	tripsWithVehicleModels := tripsWithVehicleDAO.ToModels()
	s.enrichTripsWithRecurrenceRules(ctx, tripsWithVehicleModels, user.Owner)
	return &tripsWithVehicleModels, nil
}

func (s *TripService) GetUserTripsHistory(ctx context.Context) (*[]models.Trip, error) {
	user, err := authz.GetUserFromContext(ctx)
	if err != nil {
		s.lc.Errorf("failed to get user from context", "error", err)
		return nil, status.Error(codes.Unauthenticated, "user not authenticated")
	}

	result, err := s.repo.GetUserTripsHistoryWithVehicle(ctx, repository.GetUserTripsHistoryWithVehicleParams{
		DriverUsername: user.Username,
		Tenant:         user.Owner,
	})
	if err != nil {
		s.lc.Errorf("failed to get trip history", "error", err)
		if err.Error() == "no rows in result set" {
			return nil, status.Error(codes.NotFound, "trip history not found")
		}
		return nil, s.handleError(err)
	}

	var tripsWithVehicle []repository.GetUserTripsWithVehicleRow
	for _, trip := range result {
		tripWithVehicle := repository.GetUserTripsWithVehicleRow{
			Trip:    trip.Trip,
			Vehicle: trip.Vehicle,
		}
		tripsWithVehicle = append(tripsWithVehicle, tripWithVehicle)
	}

	tripsWithVehicleDAO := repository.TripByUserDAO{
		Multiple: tripsWithVehicle,
	}
	tripsWithVehicleModels := tripsWithVehicleDAO.ToModels()
	s.enrichTripsWithRecurrenceRules(ctx, tripsWithVehicleModels, user.Owner)
	return &tripsWithVehicleModels, nil
}

func (s *TripService) GetTrip(ctx context.Context, id string) (*models.Trip, error) {
	// get session user from jwt data in context
	user, err := authz.GetUserFromContext(ctx)
	if err != nil {
		s.lc.Errorf("failed to get user from context", "error", err)
		return nil, status.Error(codes.Unauthenticated, "user not authenticated")
	}

	// logic
	result, err := s.repo.GetTrip(ctx, repository.GetTripParams{
		ID:     id,
		Tenant: user.Owner,
	})
	if err != nil {
		s.lc.Errorf("failed to get trip", "error", err)
		if err.Error() == "no rows in result set" {
			return nil, status.Error(codes.NotFound, "trip not found")
		}
		return nil, s.handleError(err)
	}

	// trip vehicle dao
	vehicleDao, err := s.getTripVehicle(ctx, result.VehicleID, user.Owner, result.DriverUsername)
	if err != nil {
		s.lc.Errorf("failed to get vehicle for trip retrieval", "error", err)
		return nil, s.handleError(err)
	}

	trip := repository.TripDAO{
		Trip: result,
	}
	model := trip.ToModel()
	vehicleModel := vehicleDao.ToModel()
	model.Vehicle = &vehicleModel
	s.enrichTripWithRecurrenceRule(ctx, &model, user.Owner)

	// Populate driver info from JWT context if the driver is the current user
	if model.Driver == user.Username {
		model.DriverEmail = user.Email
		model.DriverPhone = user.Phone
	} else if model.Driver != "" && s.identityProvider != nil {
		// Fetch from Casdoor for other drivers
		userInfo, err := s.identityProvider.GetUserInfo(user.Owner, model.Driver)
		if err == nil && userInfo != nil {
			s.lc.Infof("Fetched driver info from Casdoor: username=%s, email=%s, phone=%s", userInfo.Username, userInfo.Email, userInfo.Phone)
			model.DriverEmail = userInfo.Email
			model.DriverPhone = userInfo.Phone
		} else {
			s.lc.Warnf("Could not fetch driver info from Casdoor for %s: %v", model.Driver, err)
		}
	}
	return &model, nil
}

func (s *TripService) SearchTrips(ctx context.Context, model models.SearchTripRequestModel) ([]*models.SearchTripResponseModel, error) {
	// get session user from jwt data in context
	user, err := authz.GetUserFromContext(ctx)
	if err != nil {
		s.lc.Errorf("failed to get user from context", "error", err)
		return nil, status.Error(codes.Unauthenticated, "user not authenticated")
	}

	// logic
	s.lc.Debugf("searching trips with params: tenant=%s, from=(%f,%f), to=(%f,%f), startAt=%v, passengers=%d, radiusMeters=%d, rangeTimeMin=%d",
		user.Owner, model.FromLat, model.FromLon, model.ToLat, model.ToLon, model.StartAt, model.Passengers, model.DistanceRadius, model.RangeTime)

	startAt := model.StartAt
	var rangeStart, rangeEnd time.Time

	if model.RangeTime > 0 {
		// Search from (startAt - rangeTime) to end of day
		rangeDuration := time.Duration(model.RangeTime) * time.Minute
		rangeStart = startAt.Add(-rangeDuration)
		rangeEnd = time.Date(startAt.Year(), startAt.Month(), startAt.Day(), 23, 59, 59, 0, startAt.Location())
	} else {
		// No tolerance: search entire day (backward compatible)
		startMidnight := time.Date(startAt.Year(), startAt.Month(), startAt.Day(), 0, 0, 0, 0, startAt.Location())
		rangeStart = startMidnight
		rangeEnd = startMidnight.Add(24 * time.Hour)
	}

	// DistanceRadius is already in meters
	radiusMeters := model.DistanceRadius

	trips, err := s.repo.SearchTrips(ctx, repository.SearchTripsParams{
		UserTenant: user.Owner,
		// coords
		UserLatitude:  model.FromLat,
		UserLongitude: model.FromLon,
		ToLatitude:    model.ToLat,
		ToLongitude:   model.ToLon,

		// dates
		DepartureDate: rangeStart,
		RangeDate:     rangeEnd,

		// seats
		RequestedSeats: int32(model.Passengers),
		AcceptedRadius: radiusMeters, // dynamic value from preferences
	})
	if err != nil {
		s.lc.Errorf("failed to search trips", "error", err)
		return nil, s.handleError(err)
	}

	dao := &repository.TripSearchDAO{
		Multiple: trips,
	}
	daoModels := dao.ToModels()
	modelsTrips := make([]*models.SearchTripResponseModel, len(daoModels))
	for i := range daoModels {
		if daoModels[i].Driver == user.Username {
			daoModels[i].DriverEmail = user.Email
			daoModels[i].DriverPhone = user.Phone
		} else if daoModels[i].Driver != "" && s.identityProvider != nil {
			userInfo, err := s.identityProvider.GetUserInfo(user.Owner, daoModels[i].Driver)
			if err == nil && userInfo != nil {
				s.lc.Infof("Fetched driver info from Casdoor: username=%s, email=%s, phone=%s", userInfo.Username, userInfo.Email, userInfo.Phone)
				daoModels[i].DriverEmail = userInfo.Email
				daoModels[i].DriverPhone = userInfo.Phone
			} else {
				s.lc.Warnf("Could not fetch driver info from Casdoor for %s: %v", daoModels[i].Driver, err)
			}
		}
		modelsTrips[i] = &daoModels[i]
	}
	return modelsTrips, nil
}

func (s *TripService) UpdateUserTrip(ctx context.Context, trip models.Trip) (*models.Trip, error) {
	// get session user from jwt data in context
	user, err := authz.GetUserFromContext(ctx)
	if err != nil {
		s.lc.Errorf("failed to get user from context", "error", err)
		return nil, status.Error(codes.Unauthenticated, "user not authenticated")
	}

	// trip validation
	if err := s.handleTripValidation(ctx, user.Username, user.Owner, trip.Id); err != nil {
		s.lc.Errorf("failed to validate trip", "error", err)
		return nil, err
	}

	// get trip vehicle from update request
	vehicleDao, err := s.getTripVehicle(ctx, trip.Vehicle.Id, user.Owner, user.Username)
	if err != nil {
		s.lc.Errorf("failed to get vehicle for trip update", "error", err)
		return nil, err
	}

	intermediateStops := make([]jsonb.Stop, len(trip.IntermediateStops))
	for i, loc := range trip.IntermediateStops {
		intermediateStops[i] = jsonb.Stop{
			Location: jsonb.Location{
				Lat:         loc.Location.Lat,
				Lon:         loc.Location.Lon,
				DisplayName: loc.Location.DisplayName,
			},
			ArrivalDateTime:   uint64(loc.ArrivalDateTime.Unix()),
			ArrivalDelay:      loc.ArrivalDelay,
			DepartureDateTime: uint64(loc.DepartureDate.Unix()),
			DepartureDelay:    loc.DepartureDelay,
			StopSequence:      loc.StopSequence,
		}
	}

	// convert price to pgtype.Numeric
	var price pgtype.Numeric
	if err := price.Scan(fmt.Sprintf("%f", trip.Price)); err != nil {
		s.lc.Errorf("failed to encode price", "error", err)
		return nil, status.Error(codes.Internal, "failed to encode price")
	}

	// update trip
	updated, err := s.repo.UpdateTrip(ctx, repository.UpdateTripParams{
		ID:                trip.Id,
		FromLat:           trip.From.Lat,
		FromLon:           trip.From.Lon,
		FromDisplayName:   trip.From.DisplayName,
		ToLat:             trip.To.Lat,
		ToLon:             trip.To.Lon,
		ToDisplayName:     trip.To.DisplayName,
		DepartureDate:     pgtype.Timestamptz{Time: trip.DepartureDate, Valid: true},
		ArrivalDate:       pgtype.Timestamptz{Time: trip.ArrivalDate, Valid: true},
		Status:            string(trip.Status),
		DriverUsername:    user.Username,
		Tenant:            user.Owner,
		VehicleID:         trip.Vehicle.Id,
		AvailableSeats:    trip.AvailableSeats,
		Price:             price,
		IntermediateStops: intermediateStops,
		Rules:             trip.Rules,
		RecurrenceSeriesID: func() *string {
			if trip.RecurrenceSeriesId == "" {
				return nil
			}
			seriesID := trip.RecurrenceSeriesId
			return &seriesID
		}(),
		RecurrenceLocalDate: func() pgtype.Date {
			if trip.RecurrenceLocalDate.IsZero() {
				return pgtype.Date{}
			}
			return pgtype.Date{Time: trip.RecurrenceLocalDate, Valid: true}
		}(),
		IsRecurrenceException: trip.IsRecurrenceException,
	})
	if err != nil {
		s.lc.Errorf("failed to update trip", "error", err)
		return nil, s.handleError(err)
	}

	dao := &repository.TripDAO{
		Trip: updated,
	}
	model := dao.ToModel()
	vehicleModel := vehicleDao.ToModel()
	model.Vehicle = &vehicleModel
	s.enrichTripWithRecurrenceRule(ctx, &model, user.Owner)

	if trip.Status == models.CANCELLED && s.notificationClient != nil {
		books, err := s.repo.GetTripBooks(ctx, repository.GetTripBooksParams{
			TripID: trip.Id,
			Tenant: user.Owner,
		})
		if err != nil {
			s.lc.Warnf("failed to fetch bookings for cancellation notifications: %v", err)
		} else {
			incomingMD, _ := metadata.FromIncomingContext(ctx)
			grpcCtx := metadata.NewOutgoingContext(ctx, incomingMD)

			for _, b := range books {
				if b.Status == string(models.ACCEPTED) || b.Status == "CONFIRMED" {
					passenger := b.PassengerUsername
					notif := models.Notification{
						Recipient: passenger,
						Tenant:    user.Owner,
						Title:     "Viaggio cancellato",
						Body:      fmt.Sprintf("Il viaggio da %s a %s è stato cancellato dall'autista %s.", trip.From.DisplayName, trip.To.DisplayName, user.Username),
						Data: map[string]interface{}{
							"tripId": trip.Id,
							"driver": user.Username,
							"type":   "car-pooling",
						},
					}

					success, err := s.notificationClient.SendPushToUser(grpcCtx, notif)
					if err != nil || !success {
						s.lc.Warnf("failed to send trip cancellation notification to %s: %v", passenger, err)
					}
				}
			}
		}
	}

	return &model, nil
}

func (s *TripService) DeleteTrip(ctx context.Context, id string) (*models.Trip, error) {
	// get session user from jwt data in context
	user, err := authz.GetUserFromContext(ctx)
	if err != nil {
		s.lc.Errorf("failed to get user from context", "error", err)
		return nil, status.Error(codes.Unauthenticated, "user not authenticated")
	}

	// trip validation
	if err := s.handleTripValidation(ctx, user.Username, user.Owner, id); err != nil {
		s.lc.Errorf("failed to validate trip", "error", err)
		return nil, err
	}

	// fetch all bookings before deletion
	books, err := s.repo.GetTripBooks(ctx, repository.GetTripBooksParams{
		TripID: id,
		Tenant: user.Owner,
	})
	if err != nil {
		s.lc.Errorf("failed to fetch bookings for trip %s before deletion", id, "error", err)
		return nil, s.handleError(err)
	}

	// delete related trip status updates before deleting the trip
	err = s.repo.DeleteTripStatusUpdatesByTripId(ctx, repository.DeleteTripStatusUpdatesByTripIdParams{
		TripID: id,
		Tenant: user.Owner,
	})
	if err != nil {
		s.lc.Errorf("failed to delete trip status updates for trip %s", id, "error", err)
		return nil, s.handleError(err)
	}

	// delete related bookings before deleting the trip
	err = s.repo.DeleteBooksByTripId(ctx, repository.DeleteBooksByTripIdParams{
		TripID: id,
		Tenant: user.Owner,
	})
	if err != nil {
		s.lc.Errorf("failed to delete bookings for trip %s", id, "error", err)
		return nil, s.handleError(err)
	}

	// logic
	deleted, err := s.repo.DeleteTrip(ctx, repository.DeleteTripParams{
		ID:             id,
		DriverUsername: user.Username,
		Tenant:         user.Owner,
	})
	if err != nil {
		s.lc.Errorf("failed to delete trip", "error", err)
		return nil, s.handleError(err)
	}

	// trip vehicle dao
	vehicleDao, err := s.getTripVehicle(ctx, deleted.VehicleID, user.Owner, deleted.DriverUsername)
	if err != nil {
		s.lc.Errorf("failed to get vehicle for trip deletion", "error", err)
		return nil, s.handleError(err)
	}

	dao := &repository.TripDAO{
		Trip: deleted,
	}
	model := dao.ToModel()

	// attach vehicle info to the trip
	vehicleModel := vehicleDao.ToModel()
	model.Vehicle = &vehicleModel

	if s.notificationClient != nil {
		incomingMD, _ := metadata.FromIncomingContext(ctx)
		grpcCtx := metadata.NewOutgoingContext(ctx, incomingMD)

		for _, b := range books {
			if b.Status == string(models.ACCEPTED) {
				notif := models.Notification{
					Recipient: b.PassengerUsername,
					Tenant:    user.Owner,
					Title:     "Viaggio cancellato",
					Body:      fmt.Sprintf("Il viaggio da %s a %s è stato cancellato dall'autista %s.", model.From.DisplayName, model.To.DisplayName, user.Username),
					Data: map[string]interface{}{
						"tripId": id,
						"driver": user.Username,
						"type":   "car-pooling",
						"action": "delete",
					},
				}

				success, err := s.notificationClient.SendPushToUser(grpcCtx, notif)
				if err != nil || !success {
					s.lc.Warnf("failed to send trip cancellation notification to %s: %v", b.PassengerUsername, err)
				}
			}
		}
	}

	return &model, nil
}

// utils
func (s *TripService) enrichTripsWithRecurrenceRules(ctx context.Context, trips []models.Trip, tenant string) {
	seriesCache := map[string]*models.RecurrenceRule{}
	for i := range trips {
		trip := &trips[i]
		if trip.RecurrenceSeriesId == "" {
			continue
		}
		if cached, ok := seriesCache[trip.RecurrenceSeriesId]; ok {
			trip.RecurrenceRule = cached
			continue
		}
		rule := s.getRecurrenceRuleBySeriesID(ctx, trip.RecurrenceSeriesId, tenant)
		seriesCache[trip.RecurrenceSeriesId] = rule
		trip.RecurrenceRule = rule
	}
}

func (s *TripService) enrichTripWithRecurrenceRule(ctx context.Context, trip *models.Trip, tenant string) {
	if trip == nil || trip.RecurrenceSeriesId == "" {
		return
	}
	trip.RecurrenceRule = s.getRecurrenceRuleBySeriesID(ctx, trip.RecurrenceSeriesId, tenant)
}

func (s *TripService) getRecurrenceRuleBySeriesID(ctx context.Context, seriesID string, tenant string) *models.RecurrenceRule {
	series, err := s.repo.GetTripSeries(ctx, repository.GetTripSeriesParams{
		ID:     seriesID,
		Tenant: tenant,
	})
	if err != nil {
		return nil
	}

	mode := models.RecurrenceMonthlyMode("")
	if series.MonthlyMode != nil {
		mode = models.RecurrenceMonthlyMode(*series.MonthlyMode)
	}

	return &models.RecurrenceRule{
		Frequency:   models.RecurrenceFrequency(series.Frequency),
		Interval:    series.Interval,
		WeekDays:    series.WeekDays,
		MonthlyMode: mode,
		MonthDay:    series.MonthDay.Int32,
		NthWeek:     series.NthWeek.Int32,
		NthWeekday:  series.NthWeekday.Int32,
		UntilDate:   series.UntilDate.Time,
		TimeZone:    series.TimeZone,
	}
}

func (s *TripService) getTripVehicle(ctx context.Context, vehicleId string, tenant string, username string) (*repository.VehicleDAO, error) {
	vehicleRepo, err := s.repo.GetVehicle(ctx, repository.GetVehicleParams{
		ID:       vehicleId,
		Username: username,
		Tenant:   tenant,
	})
	if err != nil {
		s.lc.Errorf("failed to get vehicle for trip", "error", err)
		if err.Error() == "no rows in result set" {
			return nil, status.Error(codes.NotFound, fmt.Sprintf("vehicle with id '%s' not found", vehicleId))
		}
		return nil, s.handleError(err)
	}

	daoVehicle := &repository.VehicleDAO{
		Single: vehicleRepo,
	}

	return daoVehicle, nil
}

func (s *TripService) handleTripValidation(ctx context.Context, username string, tenant string, id string) error {
	// check if trip exists
	gotTrip, err := s.GetTrip(ctx, id)
	if err != nil {
		s.lc.Errorf("failed to get trip for validation", "error", err)
		return err
	}

	// check if the user can update the trip
	if username != gotTrip.Driver || tenant != gotTrip.Tenant {
		s.lc.Errorf("user does not have permission to update trip", "username", username, "tenant", tenant, "trip_tenant", gotTrip.Tenant)
		return status.Error(codes.PermissionDenied, fmt.Sprintf("user does not have permission to update this trip (tenant: %s, trip tenant: %s)", tenant, gotTrip.Tenant))
	}

	return nil
}

func (s *TripService) handleError(err error) error {
	pgErr, ok := err.(*pgconn.PgError)
	if !ok {
		s.lc.Errorf("unexpected error type", "error", err)
		return status.Error(codes.Internal, err.Error())
	}
	code := pgErr.Code
	switch code {
	// unique_violation
	case "23505":
		return status.Error(codes.AlreadyExists, "book already exists")
	// foreign_key_violation
	case "23503":
		return status.Error(codes.Internal, "relation constraint on related entity")
	// not_null_violation
	case "23502":
		return status.Error(codes.InvalidArgument, "missing required fields")
		// check_violation
	case "23514":
		return status.Error(codes.InvalidArgument, "check constraint violation")
	// string_data_right_truncation
	case "22001":
		return status.Error(codes.InvalidArgument, "string too long for field")
	// numeric_value_out_of_range
	case "22003":
		return status.Error(codes.InvalidArgument, "numeric value out of range")
	// invalid_datetime_format
	case "22007":
		return status.Error(codes.InvalidArgument, "invalid date/time format")
	// datetime_field_overflow
	case "22008":
		return status.Error(codes.InvalidArgument, "date/time field overflow")
	// exclusion_violation
	case "23504":
		return status.Error(codes.FailedPrecondition, "exclusion constraint violation")
	// generic error
	default:
		return status.Errorf(codes.Internal, "%s", err.Error())
	}
}
