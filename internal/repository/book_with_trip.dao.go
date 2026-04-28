package repository

import (
	"car-pooling-go/internal/models"
	"time"
)

type BookWithTripDAO struct {
	Single   GetUserBooksRow
	Multiple []GetUserBooksRow
}

func (dao *BookWithTripDAO) ToModel() models.BookWithRelations {

	book := dao.Single
	return dao.toModelRoutine(book)
}

func (dao *BookWithTripDAO) ToModels() []models.BookWithRelations {
	var models []models.BookWithRelations
	for _, book := range dao.Multiple {
		models = append(models, dao.toModelRoutine(book))
	}
	return models
}

func (dao *BookWithTripDAO) toModelRoutine(book GetUserBooksRow) models.BookWithRelations {
	price, _ := book.Trip.Price.Float64Value()
	var stops []models.Stop
	for _, s := range book.Trip.IntermediateStops {
		stops = append(stops, models.Stop{
			Location: models.Location{
				Lat:         s.Location.Lat,
				Lon:         s.Location.Lon,
				DisplayName: s.Location.DisplayName,
			},
			ArrivalDateTime: time.Unix(int64(s.ArrivalDateTime), 0),
			ArrivalDelay:    s.ArrivalDelay,
			DepartureDate:   time.Unix(int64(s.DepartureDateTime), 0),
			DepartureDelay:  s.DepartureDelay,
			StopSequence:    s.StopSequence,
		})
	}

	var vehicle *models.Vehicle
	if book.Vehicle.ID != "" {

		vehicle = &models.Vehicle{
			Id:           book.Vehicle.ID,
			Make:         strPtrToString(book.Vehicle.Make),
			Model:        strPtrToString(book.Vehicle.Model),
			Year:         book.Vehicle.Year.Int32,
			Color:        strPtrToString(book.Vehicle.Color),
			LicensePlate: strPtrToString(book.Vehicle.LicensePlate),
			Type:         models.VehicleType(book.Vehicle.Type),
			Seats:        book.Vehicle.Seats,
			FuelType:     models.FuelType(book.Vehicle.FuelType),
			Ac:           book.Vehicle.Ac.Bool,
			Photo:        string(book.Vehicle.Photo),
			Username:     book.Vehicle.Username,
			Tenant:       book.Vehicle.Tenant,
			CreatedAt:    book.Vehicle.CreatedAt.Time,
			UpdatedAt:    book.Vehicle.UpdatedAt.Time,
		}
	}

	return models.BookWithRelations{
		Tenant:    book.Tenant,
		Status:    models.BookStatus(book.Status),
		Passenger: book.PassengerUsername,
		Trip: models.Trip{
			Id: book.TripID,
			From: models.Location{
				Lat:         book.Trip.FromLat,
				Lon:         book.Trip.FromLon,
				DisplayName: book.Trip.FromDisplayName,
			},
			To: models.Location{
				Lat:         book.Trip.ToLat,
				Lon:         book.Trip.ToLon,
				DisplayName: book.Trip.ToDisplayName,
			},
			Status:            models.TripStatus(book.Trip.Status),
			Driver:            book.Trip.DriverUsername,
			DepartureDate:     book.Trip.DepartureDate.Time,
			ArrivalDate:       book.Trip.ArrivalDate.Time,
			AvailableSeats:    book.Trip.AvailableSeats,
			Price:             float32(price.Float64),
			Rules:             book.Trip.Rules,
			IntermediateStops: stops,
			Vehicle:           vehicle,
		},
		BookedSeats: int(book.BookedSeats),
		StartIndex:  int(book.StartIndex),
		EndIndex:    int(book.EndIndex),
		CreatedAt:   book.CreatedAt.Time,
		UpdatedAt:   book.UpdatedAt.Time,
	}
}
