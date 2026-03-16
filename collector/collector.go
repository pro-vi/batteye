package collector

import (
	"context"
	"errors"
	"time"

	"batteye/model"
)

type Mode string

const (
	ModeLive   Mode = "live"
	ModeDaemon Mode = "daemon"
)

type StartRequest struct {
	Mode     Mode
	Interval time.Duration
}

type SampleStream = <-chan model.Sample
type ErrorStream = <-chan error

type Collector interface {
	Start(ctx context.Context, req StartRequest) (SampleStream, ErrorStream, error)
	Stop(ctx context.Context) error
}

type BatteryInfoProvider interface {
	ReadHealth(ctx context.Context) (BatteryHealth, error)
}

type AssertionProbe interface {
	ReadAssertions(ctx context.Context) ([]SleepAssertion, error)
}

type BatteryHealth struct {
	CycleCount      int
	CurrentPercent  int
	DesignCapacity  int
	NominalCapacity int
	HealthPct       int
	TemperatureC    float64
	VoltageMV       float64
	AmperageMA      float64
	WattsDrain      float64
	IsCharging      bool
}

type SleepAssertion struct {
	PID  int
	Name string
	Type string
	Age  time.Duration
}

var (
	ErrPrivilegeRequired = errors.New("privilege required")
	ErrCollectorRunning  = errors.New("collector already running")
	ErrCollectorStopped  = errors.New("collector not running")
)
