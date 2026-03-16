package model

import "time"

type Sample struct {
	Timestamp time.Time
	Battery   BatterySample
	Power     PowerSample
	Processes []ProcessSample
}

type BatterySample struct {
	CurrentPercent   int
	VoltageMV        float64
	AmperageMA       float64
	WattsDrain       float64
	TemperatureC     float64
	CycleCount       int
	HealthPct        int
	DesignCapacity   int
	NominalCapacity  int
	IsCharging       bool
	TimeRemainingMin int
}

type PowerSample struct {
	PackageW float64
	CPUW     float64
	GPUW     float64
	ECoresW  float64
	PCoresW  float64
}

type ProcessSample struct {
	PID         int
	Name        string
	Coalition   string
	CPUPercent  float64
	CPUTimeMS   float64
	IdleWakeups int
	CWD         string
}
