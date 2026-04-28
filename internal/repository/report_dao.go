package repository

import "car-pooling-go/internal/models"

// DailyTripDao wraps the generated DailyTripsByMonthRow for conversion
type DailyTripDao struct {
	DailyTripsByMonthRow
}

func (dao *DailyTripDao) ToModel() *models.DailyTrip {
	return &models.DailyTrip{
		Day:        dao.Day.Time,
		TotalTrips: dao.TotalTrips,
	}
}

// WeeklyTripDao wraps the generated WeeklyTripsByMonthRow for conversion
type WeeklyTripDao struct {
	WeeklyTripsByMonthRow
}

func (dao *WeeklyTripDao) ToModel() *models.WeeklyTrip {
	return &models.WeeklyTrip{
		WeekNumber: dao.WeekNumber,
		WeekStart:  dao.WeekStart.Time,
		TotalTrips: dao.TotalTrips,
	}
}

// Helpers to convert slices
func DailyTripsFromRows(rows []DailyTripsByMonthRow) []*models.DailyTrip {
	out := make([]*models.DailyTrip, 0, len(rows))
	for _, r := range rows {
		dao := DailyTripDao{DailyTripsByMonthRow: r}
		out = append(out, dao.ToModel())
	}
	return out
}

func WeeklyTripsFromRows(rows []WeeklyTripsByMonthRow) []*models.WeeklyTrip {
	out := make([]*models.WeeklyTrip, 0, len(rows))
	for _, r := range rows {
		dao := WeeklyTripDao{WeeklyTripsByMonthRow: r}
		out = append(out, dao.ToModel())
	}
	return out
}
