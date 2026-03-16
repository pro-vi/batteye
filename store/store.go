package store

import (
	"context"
	"errors"
	"time"

	"batteye/model"
)

const TimestampUnitEpochSeconds = "epoch_seconds"

type RetentionPolicy struct {
	MaxAge time.Duration
}

type StoredSample struct {
	Timestamp  time.Time
	BatteryPct int
	IsCharging bool
	WattsTotal float64
	CPUW       float64
	GPUW       float64
	TempC      float64
	VoltageMV  float64
	AmperageMA float64
	CycleCount int
	MaxCapPct  int
}

type Store interface {
	Init(ctx context.Context, policy RetentionPolicy) error
	WriteSample(ctx context.Context, s model.Sample, apps []model.AppGroup) error
	QueryDrainHistory(ctx context.Context, from, to time.Time) ([]StoredSample, error)
	QueryTopApps(ctx context.Context, from, to time.Time, limit int) ([]model.AppEnergyPoint, error)
	QueryHealthTrend(ctx context.Context, from, to time.Time) ([]model.HealthTrendPoint, error)
	Prune(ctx context.Context) error
	Close() error
	AsReportDataSource() model.ReportDataSource
}

type MetaKey string

const (
	MetaKeySchemaVersion MetaKey = "schema_version"
	MetaKeyCreatedAt     MetaKey = "created_at"
)

const SchemaVersion = "1"

var (
	ErrStoreClosed      = errors.New("store closed")
	ErrInvalidTimeRange = errors.New("invalid time range")
	ErrSchemaMismatch   = errors.New("schema version mismatch")
)
