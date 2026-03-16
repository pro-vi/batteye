package model

import (
	"context"
	"errors"
	"testing"
	"time"
)

// stubDataSource is a test fixture implementing ReportDataSource.
type stubDataSource struct {
	drain   []DrainPoint
	apps    []AppEnergyPoint
	health  []HealthTrendPoint
	failErr error // if non-nil, all queries return this error
}

func (s *stubDataSource) QueryDrainHistory(_ context.Context, _, _ time.Time) ([]DrainPoint, error) {
	if s.failErr != nil {
		return nil, s.failErr
	}
	return s.drain, nil
}

func (s *stubDataSource) QueryTopApps(_ context.Context, _, _ time.Time, _ int) ([]AppEnergyPoint, error) {
	if s.failErr != nil {
		return nil, s.failErr
	}
	return s.apps, nil
}

func (s *stubDataSource) QueryHealthTrend(_ context.Context, _, _ time.Time) ([]HealthTrendPoint, error) {
	if s.failErr != nil {
		return nil, s.failErr
	}
	return s.health, nil
}

func newStubSource() *stubDataSource {
	now := time.Now()
	return &stubDataSource{
		drain: []DrainPoint{
			{Timestamp: now.Add(-1 * time.Hour), Watts: 8.5},
			{Timestamp: now, Watts: 9.0},
		},
		apps: []AppEnergyPoint{
			{AppName: "Safari", Coalition: "com.apple.Safari", TotalWh: 1.2, AvgWatts: 5.0, SampleCount: 10},
		},
		health: []HealthTrendPoint{
			{Timestamp: now, CycleCount: 200, HealthPct: 95},
		},
	}
}

func TestValidWindowRequest(t *testing.T) {
	svc := NewReportService(newStubSource())
	resp, err := svc.Build(context.Background(), ReportRequest{
		RangeKind: ReportRangeWindow,
		Window:    ReportWindow24H,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.TotalSamples != 2 {
		t.Errorf("expected TotalSamples=2, got %d", resp.TotalSamples)
	}
	if resp.GeneratedAt.IsZero() {
		t.Error("GeneratedAt should be non-zero")
	}
	if len(resp.DrainSeries) != 2 {
		t.Errorf("expected 2 drain points, got %d", len(resp.DrainSeries))
	}
	if len(resp.TopApps) != 1 {
		t.Errorf("expected 1 top app, got %d", len(resp.TopApps))
	}
}

func TestValidAbsoluteRequest(t *testing.T) {
	now := time.Now()
	svc := NewReportService(newStubSource())
	resp, err := svc.Build(context.Background(), ReportRequest{
		RangeKind: ReportRangeAbsolute,
		From:      now.Add(-48 * time.Hour),
		To:        now,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.TotalSamples != 2 {
		t.Errorf("expected TotalSamples=2, got %d", resp.TotalSamples)
	}
}

func TestWindowRequestWithFromToReturnsError(t *testing.T) {
	now := time.Now()
	svc := NewReportService(newStubSource())
	_, err := svc.Build(context.Background(), ReportRequest{
		RangeKind: ReportRangeWindow,
		Window:    ReportWindow24H,
		From:      now.Add(-24 * time.Hour),
		To:        now,
	})
	if !errors.Is(err, ErrInvalidReportRequest) {
		t.Errorf("expected ErrInvalidReportRequest, got %v", err)
	}
}

func TestAbsoluteRequestWithFromAfterTo(t *testing.T) {
	now := time.Now()
	svc := NewReportService(newStubSource())
	_, err := svc.Build(context.Background(), ReportRequest{
		RangeKind: ReportRangeAbsolute,
		From:      now,
		To:        now.Add(-1 * time.Hour), // From after To
	})
	if !errors.Is(err, ErrInvalidReportRange) {
		t.Errorf("expected ErrInvalidReportRange, got %v", err)
	}
}

func TestEmptyWindowReturnsError(t *testing.T) {
	svc := NewReportService(newStubSource())
	_, err := svc.Build(context.Background(), ReportRequest{
		RangeKind: ReportRangeWindow,
		Window:    "", // empty
	})
	if !errors.Is(err, ErrInvalidReportRequest) {
		t.Errorf("expected ErrInvalidReportRequest, got %v", err)
	}
}

func TestAbsoluteRequestWithZeroTimesReturnsError(t *testing.T) {
	svc := NewReportService(newStubSource())
	_, err := svc.Build(context.Background(), ReportRequest{
		RangeKind: ReportRangeAbsolute,
		// From and To are zero values
	})
	if !errors.Is(err, ErrInvalidReportRequest) {
		t.Errorf("expected ErrInvalidReportRequest, got %v", err)
	}
}
