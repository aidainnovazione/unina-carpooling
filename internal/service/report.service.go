package service

import (
	"car-pooling-go/internal/models"
	"car-pooling-go/internal/repository"
	"car-pooling-go/pkg/logger"
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
)

type ReportService struct {
	repo *repository.Queries
	lc   logger.Logger
}

func NewReportService(repo *repository.Queries, lc logger.Logger) *ReportService {
	return &ReportService{
		repo: repo,
		lc:   lc,
	}
}

func (s *ReportService) CountItineraries(ctx context.Context, tenant string) (int64, error) {
	return s.repo.CountItineraries(ctx, tenant)
}

func (s *ReportService) DailyTripsByMonth(ctx context.Context, tenant string, year int, month int) ([]models.DailyTrip, error) {
	dt := time.Date(year, time.Month(month), 1, 0, 0, 0, 0, time.UTC)
	pgDate := pgtype.Date{Time: dt, Valid: true}

	rows, err := s.repo.DailyTripsByMonth(ctx, repository.DailyTripsByMonthParams{
		Tenant:  tenant,
		Column2: pgDate,
	})
	if err != nil {
		return nil, err
	}

	var res []models.DailyTrip
	for _, r := range rows {
		res = append(res, models.DailyTrip{
			Day:        r.Day.Time,
			TotalTrips: r.TotalTrips,
		})
	}
	return res, nil
}

func (s *ReportService) WeeklyTripsByMonth(ctx context.Context, tenant string, year int, month int) ([]models.WeeklyTrip, error) {
	dt := time.Date(year, time.Month(month), 1, 0, 0, 0, 0, time.UTC)
	pgDate := pgtype.Date{Time: dt, Valid: true}

	rows, err := s.repo.WeeklyTripsByMonth(ctx, repository.WeeklyTripsByMonthParams{
		Tenant:  tenant,
		Column2: pgDate,
	})
	if err != nil {
		return nil, err
	}

	var res []models.WeeklyTrip
	for _, r := range rows {
		res = append(res, models.WeeklyTrip{
			WeekNumber: r.WeekNumber,
			WeekStart:  r.WeekStart.Time,
			TotalTrips: r.TotalTrips,
		})
	}
	return res, nil
}
