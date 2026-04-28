package service

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"
	_ "time/tzdata"

	"car-pooling-go/internal/models"
	"car-pooling-go/internal/repository"
	"car-pooling-go/pkg/authz"
	"github.com/jackc/pgx/v5/pgtype"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

const maxRecurrenceOccurrences = 500

type recurrenceOccurrence struct {
	DepartureUTC time.Time
	ArrivalUTC   time.Time
	LocalDate    time.Time
}

func (s *TripService) CreateTripWithRecurrence(ctx context.Context, requestTrip models.AddTripRequestModel) (*models.Trip, error) {
	if requestTrip.RecurrenceRule == nil {
		return s.CreateUserTrip(ctx, requestTrip)
	}

	user, err := authUser(ctx)
	if err != nil {
		return nil, err
	}

	seriesID, err := s.createTripSeries(ctx, user.Username, user.Owner, requestTrip.RecurrenceRule)
	if err != nil {
		return nil, err
	}

	occurrences, err := buildOccurrences(requestTrip.DepartureDate, requestTrip.ArrivalDate, requestTrip.RecurrenceRule)
	if err != nil {
		return nil, err
	}
	if len(occurrences) == 0 {
		return nil, status.Error(codes.InvalidArgument, "no recurrence occurrences generated")
	}

	var firstCreated *models.Trip
	baseDeparture := requestTrip.DepartureDate
	baseArrival := requestTrip.ArrivalDate
	for i, occ := range occurrences {
		tripReq := requestTrip
		tripReq.DepartureDate = occ.DepartureUTC
		tripReq.ArrivalDate = occ.ArrivalUTC
		tripReq.RecurrenceSeriesId = seriesID
		tripReq.RecurrenceLocalDate = occ.LocalDate
		tripReq.IsRecurrenceException = false
		tripReq.IntermediateStops = shiftStopsFromBase(requestTrip.IntermediateStops, occ.DepartureUTC.Sub(baseDeparture), occ.ArrivalUTC.Sub(baseArrival))

		created, err := s.CreateUserTrip(ctx, tripReq)
		if err != nil {
			return nil, err
		}
		if i == 0 {
			firstCreated = created
		}
	}

	return firstCreated, nil
}

func (s *TripService) UpdateTripWithRecurrence(ctx context.Context, original models.Trip, updated models.Trip, recurrenceUpdate *models.RecurrenceUpdate) (*models.Trip, error) {
	if recurrenceUpdate == nil {
		return s.UpdateUserTrip(ctx, updated)
	}

	scope := recurrenceUpdate.Scope
	if scope == "" {
		scope = models.RecurrenceScopeThisEventOnly
	}

	if original.RecurrenceSeriesId == "" && recurrenceUpdate.Rule != nil {
		if scope != models.RecurrenceScopeAllEvents {
			return nil, status.Error(codes.InvalidArgument, "non-recurring trips can be converted only with ALL_EVENTS scope")
		}
		return s.convertSingleTripToSeries(ctx, updated, recurrenceUpdate.Rule)
	}

	// Disabling recurrence on an existing series.
	if original.RecurrenceSeriesId != "" && recurrenceUpdate.Rule == nil {
		switch scope {
		case models.RecurrenceScopeThisEventOnly:
			// Keep only this occurrence as standalone; series continues for others.
			standalone := updated
			standalone.RecurrenceSeriesId = ""
			standalone.RecurrenceLocalDate = time.Time{}
			standalone.IsRecurrenceException = false
			return s.UpdateUserTrip(ctx, standalone)
		case models.RecurrenceScopeThisAndFollowing:
			// Stop recurrence from this point: keep selected occurrence standalone,
			// remove all following occurrences.
			user, err := authUser(ctx)
			if err != nil {
				return nil, err
			}

			localDate := updated.RecurrenceLocalDate
			if localDate.IsZero() {
				localDate = time.Date(updated.DepartureDate.Year(), updated.DepartureDate.Month(), updated.DepartureDate.Day(), 0, 0, 0, 0, time.UTC)
			}

			seriesID := original.RecurrenceSeriesId
			targetTrips, err := s.repo.GetTripsBySeriesFromDate(ctx, repository.GetTripsBySeriesFromDateParams{
				RecurrenceSeriesID:  &seriesID,
				Tenant:              user.Owner,
				DriverUsername:      user.Username,
				RecurrenceLocalDate: dateValue(localDate),
			})
			if err != nil {
				return nil, s.handleError(err)
			}

			var updatedTarget *models.Trip
			for _, tripDAO := range targetTrips {
				current := (&repository.TripDAO{Trip: tripDAO}).ToModel()
				if current.Id == updated.Id {
					standalone := updated
					standalone.RecurrenceSeriesId = ""
					standalone.RecurrenceLocalDate = time.Time{}
					standalone.IsRecurrenceException = false

					saved, err := s.UpdateUserTrip(ctx, standalone)
					if err != nil {
						return nil, err
					}
					s.notifyTripUpdatedPassengers(ctx, *saved, user.Owner)
					updatedTarget = saved
					continue
				}

				if _, err := s.deleteTripWithBookingPolicy(ctx, current); err != nil {
					return nil, err
				}
			}

			if updatedTarget == nil {
				return s.GetTrip(ctx, updated.Id)
			}
			return updatedTarget, nil
		}
	}

	if scope == models.RecurrenceScopeThisEventOnly || original.RecurrenceSeriesId == "" {
		updated.IsRecurrenceException = true
		return s.UpdateUserTrip(ctx, updated)
	}

	user, err := authUser(ctx)
	if err != nil {
		return nil, err
	}

	// Disabling recurrence for ALL_EVENTS means: keep only the edited trip as standalone.
	if scope == models.RecurrenceScopeAllEvents && original.RecurrenceSeriesId != "" && recurrenceUpdate.Rule == nil {
		seriesID := original.RecurrenceSeriesId
		seriesTrips, err := s.repo.GetTripsBySeries(ctx, repository.GetTripsBySeriesParams{
			RecurrenceSeriesID: &seriesID,
			Tenant:             user.Owner,
			DriverUsername:     user.Username,
		})
		if err != nil {
			return nil, s.handleError(err)
		}

		var updatedTarget *models.Trip
		for _, tripDAO := range seriesTrips {
			current := (&repository.TripDAO{Trip: tripDAO}).ToModel()
			if current.Id == updated.Id {
				standalone := updated
				standalone.RecurrenceSeriesId = ""
				standalone.RecurrenceLocalDate = time.Time{}
				standalone.IsRecurrenceException = false

				saved, err := s.UpdateUserTrip(ctx, standalone)
				if err != nil {
					return nil, err
				}
				s.notifyTripUpdatedPassengers(ctx, *saved, user.Owner)
				updatedTarget = saved
				continue
			}

			if _, err := s.deleteTripWithBookingPolicy(ctx, current); err != nil {
				return nil, err
			}
		}

		if updatedTarget == nil {
			return s.GetTrip(ctx, updated.Id)
		}
		return updatedTarget, nil
	}

	if recurrenceUpdate.Rule != nil {
		if err := s.updateTripSeries(ctx, original.RecurrenceSeriesId, recurrenceUpdate.Rule); err != nil {
			return nil, err
		}
	}

	seriesID := original.RecurrenceSeriesId
	var targetTrips []repository.Trip
	switch scope {
	case models.RecurrenceScopeThisAndFollowing:
		localDate := updated.RecurrenceLocalDate
		if localDate.IsZero() {
			localDate = time.Date(updated.DepartureDate.Year(), updated.DepartureDate.Month(), updated.DepartureDate.Day(), 0, 0, 0, 0, time.UTC)
		}
		targetTrips, err = s.repo.GetTripsBySeriesFromDate(ctx, repository.GetTripsBySeriesFromDateParams{
			RecurrenceSeriesID:  &seriesID,
			Tenant:              user.Owner,
			DriverUsername:      user.Username,
			RecurrenceLocalDate: dateValue(localDate),
		})
	case models.RecurrenceScopeAllEvents:
		targetTrips, err = s.repo.GetTripsBySeries(ctx, repository.GetTripsBySeriesParams{
			RecurrenceSeriesID: &seriesID,
			Tenant:             user.Owner,
			DriverUsername:     user.Username,
		})
	default:
		return nil, status.Error(codes.InvalidArgument, "invalid recurrence scope")
	}
	if err != nil {
		return nil, s.handleError(err)
	}

	departureShift := updated.DepartureDate.Sub(original.DepartureDate)
	arrivalShift := updated.ArrivalDate.Sub(original.ArrivalDate)
	existingByLocalDate := map[string]struct{}{}
	minLocalDate := time.Time{}

	for _, tripDAO := range targetTrips {
		current := (&repository.TripDAO{Trip: tripDAO}).ToModel()
		localDate := current.RecurrenceLocalDate
		if localDate.IsZero() {
			localDate = time.Date(
				current.DepartureDate.Year(),
				current.DepartureDate.Month(),
				current.DepartureDate.Day(),
				0, 0, 0, 0, time.UTC,
			)
		}

		key := localDate.Format("2006-01-02")
		existingByLocalDate[key] = struct{}{}
		if minLocalDate.IsZero() || localDate.Before(minLocalDate) {
			minLocalDate = localDate
		}
	}

	var updatedTarget *models.Trip
	for _, tripDAO := range targetTrips {
		current := (&repository.TripDAO{Trip: tripDAO}).ToModel()
		tripToPatch := current

		tripToPatch.From = updated.From
		tripToPatch.To = updated.To
		tripToPatch.Vehicle = updated.Vehicle
		tripToPatch.AvailableSeats = updated.AvailableSeats
		tripToPatch.Price = updated.Price
		tripToPatch.Rules = updated.Rules
		tripToPatch.Status = updated.Status
		tripToPatch.DepartureDate = current.DepartureDate.Add(departureShift)
		tripToPatch.ArrivalDate = current.ArrivalDate.Add(arrivalShift)
		tripToPatch.IsRecurrenceException = false

		// Use the updated intermediate stops from the request, shifted by the
		// time delta between the updated base trip and this occurrence.
		occDepartureShift := tripToPatch.DepartureDate.Sub(updated.DepartureDate)
		occArrivalShift := tripToPatch.ArrivalDate.Sub(updated.ArrivalDate)
		tripToPatch.IntermediateStops = shiftStopsFromBase(updated.IntermediateStops, occDepartureShift, occArrivalShift)

		saved, err := s.UpdateUserTrip(ctx, tripToPatch)
		if err != nil {
			return nil, err
		}
		s.notifyTripUpdatedPassengers(ctx, *saved, user.Owner)

		if saved.Id == updated.Id {
			updatedTarget = saved
		}
	}

	// Rule updates on a materialized series must create newly introduced occurrences
	// (e.g. changing weekly Monday -> Monday+Tuesday).
	if recurrenceUpdate.Rule != nil {
		rangeStartLocalDate := minLocalDate
		if scope == models.RecurrenceScopeThisAndFollowing || rangeStartLocalDate.IsZero() {
			rangeStartLocalDate = updated.RecurrenceLocalDate
			if rangeStartLocalDate.IsZero() {
				rangeStartLocalDate = time.Date(
					updated.DepartureDate.Year(),
					updated.DepartureDate.Month(),
					updated.DepartureDate.Day(),
					0, 0, 0, 0, time.UTC,
				)
			}
		}

		baseDepartureUTC, err := alignBaseDepartureToLocalDate(
			updated.DepartureDate,
			rangeStartLocalDate,
			recurrenceUpdate.Rule.TimeZone,
		)
		if err != nil {
			return nil, err
		}
		duration := updated.ArrivalDate.Sub(updated.DepartureDate)
		if duration <= 0 {
			duration = time.Hour
		}
		baseArrivalUTC := baseDepartureUTC.Add(duration)

		occurrences, err := buildOccurrences(baseDepartureUTC, baseArrivalUTC, recurrenceUpdate.Rule)
		if err != nil {
			return nil, err
		}

		for _, occ := range occurrences {
			key := occ.LocalDate.Format("2006-01-02")
			if _, exists := existingByLocalDate[key]; exists {
				continue
			}

			req := models.AddTripRequestModel{
				From:                  updated.From,
				To:                    updated.To,
				DepartureDate:         occ.DepartureUTC,
				ArrivalDate:           occ.ArrivalUTC,
				Status:                updated.Status,
				Vehicle:               updated.Vehicle.Id,
				AvailableSeats:        updated.AvailableSeats,
				Price:                 updated.Price,
				IntermediateStops:     shiftStopsFromBase(updated.IntermediateStops, occ.DepartureUTC.Sub(updated.DepartureDate), occ.ArrivalUTC.Sub(updated.ArrivalDate)),
				Rules:                 updated.Rules,
				RecurrenceRule:        recurrenceUpdate.Rule,
				RecurrenceSeriesId:    seriesID,
				RecurrenceLocalDate:   occ.LocalDate,
				IsRecurrenceException: false,
			}
			if _, err := s.CreateUserTrip(ctx, req); err != nil {
				return nil, err
			}
			existingByLocalDate[key] = struct{}{}
		}
	}

	if updatedTarget == nil {
		return s.GetTrip(ctx, updated.Id)
	}
	return updatedTarget, nil
}

func (s *TripService) DeleteTripScoped(ctx context.Context, id string, scope models.RecurrenceScope) ([]string, error) {
	user, err := authUser(ctx)
	if err != nil {
		return nil, err
	}

	trip, err := s.GetTrip(ctx, id)
	if err != nil {
		return nil, err
	}

	if scope == models.RecurrenceScopeThisEventOnly || trip.RecurrenceSeriesId == "" {
		deletedID, err := s.deleteTripWithBookingPolicy(ctx, *trip)
		if err != nil {
			return nil, err
		}
		return []string{deletedID}, nil
	}

	seriesID := trip.RecurrenceSeriesId
	var scopeTrips []repository.Trip
	switch scope {
	case models.RecurrenceScopeThisAndFollowing:
		localDate := trip.RecurrenceLocalDate
		if localDate.IsZero() {
			localDate = time.Date(trip.DepartureDate.Year(), trip.DepartureDate.Month(), trip.DepartureDate.Day(), 0, 0, 0, 0, time.UTC)
		}
		scopeTrips, err = s.repo.GetTripsBySeriesFromDate(ctx, repository.GetTripsBySeriesFromDateParams{
			RecurrenceSeriesID:  &seriesID,
			Tenant:              user.Owner,
			DriverUsername:      user.Username,
			RecurrenceLocalDate: dateValue(localDate),
		})
	case models.RecurrenceScopeAllEvents:
		scopeTrips, err = s.repo.GetTripsBySeries(ctx, repository.GetTripsBySeriesParams{
			RecurrenceSeriesID: &seriesID,
			Tenant:             user.Owner,
			DriverUsername:     user.Username,
		})
	default:
		return nil, status.Error(codes.InvalidArgument, "invalid recurrence scope")
	}
	if err != nil {
		return nil, s.handleError(err)
	}

	affected := make([]string, 0, len(scopeTrips))
	for _, tripDAO := range scopeTrips {
		tripModel := (&repository.TripDAO{Trip: tripDAO}).ToModel()
		deletedID, err := s.deleteTripWithBookingPolicy(ctx, tripModel)
		if err != nil {
			return nil, err
		}
		affected = append(affected, deletedID)
	}

	return affected, nil
}

func (s *TripService) deleteTripWithBookingPolicy(ctx context.Context, trip models.Trip) (string, error) {
	if trip.Status == models.COMPLETED {
		return "", status.Error(codes.FailedPrecondition, "cannot delete a completed trip")
	}

	user, err := authUser(ctx)
	if err != nil {
		return "", err
	}

	tripBooks, err := s.repo.GetTripBooks(ctx, repository.GetTripBooksParams{
		TripID: trip.Id,
		Tenant: user.Owner,
	})
	if err != nil {
		return "", s.handleError(err)
	}

	if len(tripBooks) > 0 {
		trip.Status = models.CANCELLED
		_, err = s.UpdateUserTrip(ctx, trip)
		if err != nil {
			return "", err
		}
		return trip.Id, nil
	}

	deleted, err := s.DeleteTrip(ctx, trip.Id)
	if err != nil {
		return "", err
	}
	return deleted.Id, nil
}

func (s *TripService) convertSingleTripToSeries(ctx context.Context, updated models.Trip, rule *models.RecurrenceRule) (*models.Trip, error) {
	user, err := authUser(ctx)
	if err != nil {
		return nil, err
	}

	seriesID, err := s.createTripSeries(ctx, user.Username, user.Owner, rule)
	if err != nil {
		return nil, err
	}

	occurrences, err := buildOccurrences(updated.DepartureDate, updated.ArrivalDate, rule)
	if err != nil {
		return nil, err
	}
	if len(occurrences) == 0 {
		return nil, status.Error(codes.InvalidArgument, "no recurrence occurrences generated")
	}

	updated.RecurrenceSeriesId = seriesID
	updated.RecurrenceLocalDate = occurrences[0].LocalDate
	updated.IsRecurrenceException = false
	saved, err := s.UpdateUserTrip(ctx, updated)
	if err != nil {
		return nil, err
	}

	base := *saved
	for i := 1; i < len(occurrences); i++ {
		occ := occurrences[i]
		req := models.AddTripRequestModel{
			From:                  base.From,
			To:                    base.To,
			DepartureDate:         occ.DepartureUTC,
			ArrivalDate:           occ.ArrivalUTC,
			Status:                base.Status,
			Vehicle:               base.Vehicle.Id,
			AvailableSeats:        base.AvailableSeats,
			Price:                 base.Price,
			IntermediateStops:     shiftStopsFromBase(base.IntermediateStops, occ.DepartureUTC.Sub(base.DepartureDate), occ.ArrivalUTC.Sub(base.ArrivalDate)),
			Rules:                 base.Rules,
			RecurrenceRule:        rule,
			RecurrenceSeriesId:    seriesID,
			RecurrenceLocalDate:   occ.LocalDate,
			IsRecurrenceException: false,
		}
		if _, err := s.CreateUserTrip(ctx, req); err != nil {
			return nil, err
		}
	}

	return s.GetTrip(ctx, saved.Id)
}

func (s *TripService) createTripSeries(ctx context.Context, username string, tenant string, rule *models.RecurrenceRule) (string, error) {
	if rule == nil {
		return "", status.Error(codes.InvalidArgument, "recurrence rule is required")
	}

	monthlyMode := string(rule.MonthlyMode)
	if monthlyMode == "" {
		monthlyMode = "BY_MONTH_DAY"
	}

	series, err := s.repo.CreateTripSeries(ctx, repository.CreateTripSeriesParams{
		DriverUsername: username,
		Tenant:         tenant,
		Frequency:      string(rule.Frequency),
		Interval:       rule.Interval,
		WeekDays:       rule.WeekDays,
		MonthlyMode:    &monthlyMode,
		MonthDay:       int4Value(rule.MonthDay),
		NthWeek:        int4Value(rule.NthWeek),
		NthWeekday:     int4Value(rule.NthWeekday),
		UntilDate:      timestamptzValue(rule.UntilDate),
		TimeZone:       strings.TrimSpace(rule.TimeZone),
	})
	if err != nil {
		return "", s.handleError(err)
	}

	return series.ID, nil
}

func (s *TripService) updateTripSeries(ctx context.Context, seriesID string, rule *models.RecurrenceRule) error {
	if rule == nil {
		return nil
	}

	monthlyMode := string(rule.MonthlyMode)
	if monthlyMode == "" {
		monthlyMode = "BY_MONTH_DAY"
	}

	_, err := s.repo.UpdateTripSeries(ctx, repository.UpdateTripSeriesParams{
		ID:          seriesID,
		Frequency:   string(rule.Frequency),
		Interval:    rule.Interval,
		WeekDays:    rule.WeekDays,
		MonthlyMode: &monthlyMode,
		MonthDay:    int4Value(rule.MonthDay),
		NthWeek:     int4Value(rule.NthWeek),
		NthWeekday:  int4Value(rule.NthWeekday),
		UntilDate:   timestamptzValue(rule.UntilDate),
		TimeZone:    strings.TrimSpace(rule.TimeZone),
	})
	if err != nil {
		return s.handleError(err)
	}
	return nil
}

func (s *TripService) notifyTripUpdatedPassengers(ctx context.Context, trip models.Trip, tenant string) {
	if s.notificationClient == nil {
		return
	}
	books, err := s.repo.GetConfirmedTripBooks(ctx, repository.GetConfirmedTripBooksParams{
		TripID: trip.Id,
		Tenant: tenant,
	})
	if err != nil {
		return
	}

	incomingMD, _ := metadata.FromIncomingContext(ctx)
	grpcCtx := metadata.NewOutgoingContext(ctx, incomingMD)
	for _, book := range books {
		notif := models.Notification{
			Recipient: book.PassengerUsername,
			Tenant:    tenant,
			Title:     "Aggiornamento del viaggio",
			Body:      fmt.Sprintf("Il viaggio da %s a %s e' stato aggiornato.", trip.From.DisplayName, trip.To.DisplayName),
			Data: map[string]interface{}{
				"tripId": trip.Id,
				"type":   "car-pooling",
				"action": "recurrence-update",
			},
		}
		_, _ = s.notificationClient.SendPushToUser(grpcCtx, notif)
	}
}

func buildOccurrences(baseDepartureUTC time.Time, baseArrivalUTC time.Time, rule *models.RecurrenceRule) ([]recurrenceOccurrence, error) {
	if rule == nil {
		return nil, status.Error(codes.InvalidArgument, "recurrence rule is required")
	}
	timeZone := strings.TrimSpace(rule.TimeZone)
	loc, err := time.LoadLocation(timeZone)
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, "invalid recurrence timezone")
	}

	baseDepartureLocal := baseDepartureUTC.In(loc)
	baseArrivalLocal := baseArrivalUTC.In(loc)
	duration := baseArrivalLocal.Sub(baseDepartureLocal)
	if duration <= 0 {
		duration = time.Hour
	}

	startDate := midnight(baseDepartureLocal)
	endDate := midnight(rule.UntilDate.In(loc))
	if endDate.Before(startDate) {
		return nil, status.Error(codes.InvalidArgument, "recurrence end date must be after departure date")
	}

	baseWeekStart := startOfWeek(startDate)
	baseMonthStart := time.Date(startDate.Year(), startDate.Month(), 1, 0, 0, 0, 0, loc)
	baseYear := startDate.Year()
	weekDays := rule.WeekDays
	if len(weekDays) == 0 && rule.Frequency == models.RecurrenceWeekly {
		weekDays = []int32{isoWeekday(startDate)}
	}

	matches := func(day time.Time) bool {
		switch rule.Frequency {
		case models.RecurrenceDaily:
			diff := int(day.Sub(startDate).Hours() / 24)
			return diff%int(rule.Interval) == 0
		case models.RecurrenceWeekly:
			if !slices.Contains(weekDays, isoWeekday(day)) {
				return false
			}
			weekDiff := int(startOfWeek(day).Sub(baseWeekStart).Hours() / (24 * 7))
			return weekDiff%int(rule.Interval) == 0
		case models.RecurrenceMonthly:
			monthDiff := (day.Year()-baseMonthStart.Year())*12 + int(day.Month()-baseMonthStart.Month())
			if monthDiff < 0 || monthDiff%int(rule.Interval) != 0 {
				return false
			}
			if rule.MonthlyMode == models.RecurrenceByNthWeekday {
				return nthWeekdayOfMonth(day, rule.NthWeek, rule.NthWeekday)
			}
			return day.Day() == int(rule.MonthDay)
		case models.RecurrenceYearly:
			yearDiff := day.Year() - baseYear
			return yearDiff%int(rule.Interval) == 0 && day.Month() == startDate.Month() && day.Day() == startDate.Day()
		default:
			return false
		}
	}

	result := make([]recurrenceOccurrence, 0)
	for d := startDate; !d.After(endDate); d = d.AddDate(0, 0, 1) {
		if !matches(d) {
			continue
		}
		depLocal := time.Date(d.Year(), d.Month(), d.Day(), baseDepartureLocal.Hour(), baseDepartureLocal.Minute(), baseDepartureLocal.Second(), baseDepartureLocal.Nanosecond(), loc)
		if depLocal.Before(baseDepartureLocal) {
			continue
		}
		arrLocal := depLocal.Add(duration)
		result = append(result, recurrenceOccurrence{
			DepartureUTC: depLocal.UTC(),
			ArrivalUTC:   arrLocal.UTC(),
			LocalDate:    time.Date(d.Year(), d.Month(), d.Day(), 0, 0, 0, 0, time.UTC),
		})
		if len(result) > maxRecurrenceOccurrences {
			return nil, status.Errorf(codes.InvalidArgument, "recurrence generates too many trips (max %d)", maxRecurrenceOccurrences)
		}
	}

	return result, nil
}

func shiftStopsFromBase(stops []models.Stop, departureShift time.Duration, arrivalShift time.Duration) []models.Stop {
	cloned := make([]models.Stop, len(stops))
	for i := range stops {
		cloned[i] = stops[i]
		cloned[i].DepartureDate = cloned[i].DepartureDate.Add(departureShift)
		cloned[i].ArrivalDateTime = cloned[i].ArrivalDateTime.Add(arrivalShift)
	}
	return cloned
}

func alignBaseDepartureToLocalDate(baseDepartureUTC time.Time, localDateUTC time.Time, tz string) (time.Time, error) {
	loc, err := time.LoadLocation(strings.TrimSpace(tz))
	if err != nil {
		return time.Time{}, status.Error(codes.InvalidArgument, "invalid recurrence timezone")
	}

	baseLocal := baseDepartureUTC.In(loc)
	targetDateLocal := localDateUTC.In(loc)
	targetLocal := time.Date(
		targetDateLocal.Year(),
		targetDateLocal.Month(),
		targetDateLocal.Day(),
		baseLocal.Hour(),
		baseLocal.Minute(),
		baseLocal.Second(),
		baseLocal.Nanosecond(),
		loc,
	)
	return targetLocal.UTC(), nil
}

func nthWeekdayOfMonth(day time.Time, nth int32, weekday int32) bool {
	if nth < 1 || weekday < 1 || weekday > 7 {
		return false
	}
	if isoWeekday(day) != weekday {
		return false
	}
	occurrence := int32((day.Day()-1)/7 + 1)
	return occurrence == nth
}

func midnight(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, t.Location())
}

func startOfWeek(t time.Time) time.Time {
	wd := int(isoWeekday(t))
	return midnight(t).AddDate(0, 0, -(wd - 1))
}

func isoWeekday(t time.Time) int32 {
	wd := t.Weekday()
	if wd == time.Sunday {
		return 7
	}
	return int32(wd)
}

func int4Value(v int32) pgtype.Int4 {
	if v == 0 {
		return pgtype.Int4{}
	}
	return pgtype.Int4{Int32: v, Valid: true}
}

func timestamptzValue(v time.Time) pgtype.Timestamptz {
	return pgtype.Timestamptz{Time: v, Valid: !v.IsZero()}
}

func dateValue(v time.Time) pgtype.Date {
	return pgtype.Date{Time: v, Valid: !v.IsZero()}
}

type authUserPayload struct {
	Username string
	Owner    string
}

func authUser(ctx context.Context) (*authUserPayload, error) {
	user, err := authz.GetUserFromContext(ctx)
	if err != nil {
		return nil, status.Error(codes.Unauthenticated, "user not authenticated")
	}
	return &authUserPayload{
		Username: user.Username,
		Owner:    user.Owner,
	}, nil
}
