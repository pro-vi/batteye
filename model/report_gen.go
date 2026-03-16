package model

import (
	"context"
	"time"
)

// ---------------------------------------------------------------------------
// reportService implementation
// ---------------------------------------------------------------------------

type reportService struct {
	src ReportDataSource
}

// NewReportService returns a ReportService backed by the given data source.
func NewReportService(src ReportDataSource) ReportService {
	return &reportService{src: src}
}

// Build validates the request, resolves the time range, queries the data
// source, and assembles a ReportResponse.
func (rs *reportService) Build(ctx context.Context, req ReportRequest) (ReportResponse, error) {
	from, to, err := rs.resolveRange(req)
	if err != nil {
		return ReportResponse{}, err
	}

	limit := req.Limit
	if limit <= 0 {
		limit = 10 // sensible default
	}

	drain, err := rs.src.QueryDrainHistory(ctx, from, to)
	if err != nil {
		return ReportResponse{}, err
	}

	topApps, err := rs.src.QueryTopApps(ctx, from, to, limit)
	if err != nil {
		return ReportResponse{}, err
	}

	health, err := rs.src.QueryHealthTrend(ctx, from, to)
	if err != nil {
		return ReportResponse{}, err
	}

	return ReportResponse{
		GeneratedAt:  time.Now(),
		Window:       req.Window,
		DrainSeries:  drain,
		TopApps:      topApps,
		HealthTrend:  health,
		TotalSamples: len(drain),
	}, nil
}

// resolveRange validates the request and returns the concrete from/to times.
func (rs *reportService) resolveRange(req ReportRequest) (time.Time, time.Time, error) {
	switch req.RangeKind {
	case ReportRangeWindow:
		// Window mode: Window must be non-empty, From/To must be zero.
		if req.Window == "" {
			return time.Time{}, time.Time{}, ErrInvalidReportRequest
		}
		if !req.From.IsZero() || !req.To.IsZero() {
			return time.Time{}, time.Time{}, ErrInvalidReportRequest
		}
		now := time.Now()
		var from time.Time
		switch req.Window {
		case ReportWindow24H:
			from = now.Add(-24 * time.Hour)
		case ReportWindow7D:
			from = now.Add(-7 * 24 * time.Hour)
		default:
			return time.Time{}, time.Time{}, ErrInvalidReportRequest
		}
		return from, now, nil

	case ReportRangeAbsolute:
		// Absolute mode: Window must be empty, From/To must be non-zero, From < To.
		if req.Window != "" {
			return time.Time{}, time.Time{}, ErrInvalidReportRequest
		}
		if req.From.IsZero() || req.To.IsZero() {
			return time.Time{}, time.Time{}, ErrInvalidReportRequest
		}
		if !req.From.Before(req.To) {
			return time.Time{}, time.Time{}, ErrInvalidReportRange
		}
		return req.From, req.To, nil

	default:
		return time.Time{}, time.Time{}, ErrInvalidReportRequest
	}
}
