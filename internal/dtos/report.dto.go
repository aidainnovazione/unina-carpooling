package dtos

import (
	"car-pooling-go/internal/models"
	"car-pooling-go/internal/pb"
	"time"
)

type ReportDTO struct{}

func (dto *ReportDTO) DailyFromModel(m *models.DailyTrip) *pb.DailyTrip {
	if m == nil {
		return nil
	}
	return &pb.DailyTrip{
		Day:        m.Day.UTC().Format("2006-01-02"),
		TotalTrips: m.TotalTrips,
	}
}

func (dto *ReportDTO) DailyToModel(p *pb.DailyTrip) *models.DailyTrip {
	if p == nil {
		return nil
	}
	t, _ := time.Parse("2006-01-02", p.GetDay())
	return &models.DailyTrip{
		Day:        t.UTC(),
		TotalTrips: p.GetTotalTrips(),
	}
}

func (dto *ReportDTO) DailyListFromModels(ms []*models.DailyTrip) []*pb.DailyTrip {
	out := make([]*pb.DailyTrip, 0, len(ms))
	for _, m := range ms {
		out = append(out, dto.DailyFromModel(m))
	}
	return out
}

func (dto *ReportDTO) DailyListToModels(ps []*pb.DailyTrip) []*models.DailyTrip {
	out := make([]*models.DailyTrip, 0, len(ps))
	for _, p := range ps {
		out = append(out, dto.DailyToModel(p))
	}
	return out
}

func (dto *ReportDTO) WeeklyFromModel(m *models.WeeklyTrip) *pb.WeeklyTrip {
	if m == nil {
		return nil
	}
	return &pb.WeeklyTrip{
		WeekNumber: m.WeekNumber,
		WeekStart:  m.WeekStart.UTC().Format("2006-01-02"),
		TotalTrips: m.TotalTrips,
	}
}

func (dto *ReportDTO) WeeklyToModel(p *pb.WeeklyTrip) *models.WeeklyTrip {
	if p == nil {
		return nil
	}
	t, _ := time.Parse("2006-01-02", p.GetWeekStart())
	return &models.WeeklyTrip{
		WeekNumber: p.GetWeekNumber(),
		WeekStart:  t.UTC(),
		TotalTrips: p.GetTotalTrips(),
	}
}

func (dto *ReportDTO) WeeklyListFromModels(ms []*models.WeeklyTrip) []*pb.WeeklyTrip {
	out := make([]*pb.WeeklyTrip, 0, len(ms))
	for _, m := range ms {
		out = append(out, dto.WeeklyFromModel(m))
	}
	return out
}

func (dto *ReportDTO) WeeklyListToModels(ps []*pb.WeeklyTrip) []*models.WeeklyTrip {
	out := make([]*models.WeeklyTrip, 0, len(ps))
	for _, p := range ps {
		out = append(out, dto.WeeklyToModel(p))
	}
	return out
}
