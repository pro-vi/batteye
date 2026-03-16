package model

import (
	"context"
	"errors"
	"time"
)

type ReportWindow string

const (
	ReportWindow24H ReportWindow = "24h"
	ReportWindow7D  ReportWindow = "7d"
)

type ReportRangeKind string

const (
	ReportRangeWindow   ReportRangeKind = "window"
	ReportRangeAbsolute ReportRangeKind = "absolute"
)

type ReportRequest struct {
	RangeKind ReportRangeKind
	Window    ReportWindow
	From      time.Time
	To        time.Time
	Limit     int
}

type ReportResponse struct {
	GeneratedAt  time.Time
	Window       ReportWindow
	DrainSeries  []DrainPoint
	TopApps      []AppEnergyPoint
	HealthTrend  []HealthTrendPoint
	TotalSamples int
}

type DrainPoint struct {
	Timestamp time.Time
	Watts     float64
}

type AppEnergyPoint struct {
	AppName        string
	Coalition      string
	TotalWh        float64
	AvgWatts       float64
	CostUSDPerHour float64
	SampleCount    int
}

type HealthTrendPoint struct {
	Timestamp  time.Time
	CycleCount int
	HealthPct  float64
}

type ReportDataSource interface {
	QueryDrainHistory(ctx context.Context, from, to time.Time) ([]DrainPoint, error)
	QueryTopApps(ctx context.Context, from, to time.Time, limit int) ([]AppEnergyPoint, error)
	QueryHealthTrend(ctx context.Context, from, to time.Time) ([]HealthTrendPoint, error)
}

type ReportService interface {
	Build(ctx context.Context, req ReportRequest) (ReportResponse, error)
}

var (
	ErrInvalidReportRequest = errors.New("invalid report request")
	ErrInvalidReportRange   = errors.New("invalid report time range")
)
