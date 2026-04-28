package controller

import (
	"car-pooling-go/internal/dtos"
	"car-pooling-go/internal/pb"
	"car-pooling-go/internal/service"
	"car-pooling-go/pkg/authz"
	"car-pooling-go/pkg/logger"
	"context"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"
)

type ReportController struct {
	pb.UnimplementedReportServiceServer
	reportService *service.ReportService
	lc            logger.Logger
}

func NewReportController(reportService *service.ReportService, lc logger.Logger) *ReportController {
	return &ReportController{
		reportService: reportService,
		lc:            lc,
	}
}

func (c *ReportController) GetTotalTrips(ctx context.Context, _ *emptypb.Empty) (*pb.TotalTripsResponse, error) {
	user, err := authz.GetUserFromContext(ctx)
	if err != nil {
		return nil, status.Error(codes.Unauthenticated, "user not authenticated")
	}

	total, err := c.reportService.CountItineraries(ctx, user.Owner)
	if err != nil {
		c.lc.Errorf("GetTotalTrips service error: %v", err)
		return nil, status.Errorf(codes.Internal, "failed to get total trips: %v", err)
	}

	return &pb.TotalTripsResponse{
		TotalTrips: total,
	}, nil
}

func (c *ReportController) DailyTripsByMonth(ctx context.Context, req *pb.DailyTripsByMonthRequest) (*pb.DailyTripsByMonthResponse, error) {
	user, err := authz.GetUserFromContext(ctx)
	if err != nil {
		c.lc.Errorf("DailyTripsByMonth error: user not authenticated: %v", err)
		return nil, status.Error(codes.Unauthenticated, "user not authenticated")
	}

	monthStr := req.GetMonth()
	if monthStr == "" {
		c.lc.Errorf("DailyTripsByMonth error: month parameter is required")
		return nil, status.Errorf(codes.InvalidArgument, "month parameter is required")
	}

	t, err := time.Parse("2006-01-02", monthStr)
	if err != nil {
		c.lc.Errorf("DailyTripsByMonth parse error: %v", err)
		return nil, status.Errorf(codes.InvalidArgument, "invalid month format, expected YYYY-MM-DD: %v", err)
	}

	days, err := c.reportService.DailyTripsByMonth(ctx, user.Owner, t.Year(), int(t.Month()))
	if err != nil {
		c.lc.Errorf("DailyTripsByMonth service error: %v", err)
		return nil, status.Errorf(codes.Internal, "failed to get daily trips: %v", err)
	}

	dto := dtos.ReportDTO{}
	var protos []*pb.DailyTrip
	for _, d := range days {
		protos = append(protos, dto.DailyFromModel(&d))
	}

	return &pb.DailyTripsByMonthResponse{Trips: protos}, nil
}

func (c *ReportController) WeeklyTripsByMonth(ctx context.Context, req *pb.WeeklyTripsByMonthRequest) (*pb.WeeklyTripsByMonthResponse, error) {
	user, err := authz.GetUserFromContext(ctx)
	if err != nil {
		c.lc.Errorf("WeeklyTripsByMonth error: user not authenticated: %v", err)
		return nil, status.Error(codes.Unauthenticated, "user not authenticated")
	}

	monthStr := req.GetMonth()
	if monthStr == "" {
		c.lc.Errorf("WeeklyTripsByMonth error: month parameter is required")
		return nil, status.Errorf(codes.InvalidArgument, "month parameter is required")
	}

	t, err := time.Parse("2006-01-02", monthStr)
	if err != nil {
		c.lc.Errorf("WeeklyTripsByMonth parse error: %v", err)
		return nil, status.Errorf(codes.InvalidArgument, "invalid month format, expected YYYY-MM-DD: %v", err)
	}

	weeks, err := c.reportService.WeeklyTripsByMonth(ctx, user.Owner, t.Year(), int(t.Month()))
	if err != nil {
		c.lc.Errorf("WeeklyTripsByMonth service error: %v", err)
		return nil, status.Errorf(codes.Internal, "failed to get weekly trips: %v", err)
	}

	dto := dtos.ReportDTO{}
	var protos []*pb.WeeklyTrip
	for _, w := range weeks {
		protos = append(protos, dto.WeeklyFromModel(&w))
	}

	return &pb.WeeklyTripsByMonthResponse{Weeks: protos}, nil
}
