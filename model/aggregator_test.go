package model

import (
	"math"
	"testing"
	"time"
)

// helper to build a sample with the given processes and power.
func makeSample(pkgW, drainW float64, charging bool, procs []ProcessSample) Sample {
	return Sample{
		Timestamp: time.Now(),
		Battery: BatterySample{
			CurrentPercent:   80,
			WattsDrain:       drainW,
			TimeRemainingMin: 300,
			HealthPct:        95,
			IsCharging:       charging,
			CycleCount:       200,
		},
		Power: PowerSample{
			PackageW: pkgW,
			CPUW:     pkgW * 0.6,
			GPUW:     pkgW * 0.4,
		},
		Processes: procs,
	}
}

func TestCoalitionGrouping(t *testing.T) {
	procs := []ProcessSample{
		{PID: 1, Name: "Safari", Coalition: "com.apple.Safari", CPUPercent: 10},
		{PID: 2, Name: "Safari Networking", Coalition: "com.apple.Safari", CPUPercent: 5},
		{PID: 3, Name: "Spotlight", Coalition: "com.apple.Spotlight", CPUPercent: 2},
	}
	agg := NewAggregator()
	agg.Push(makeSample(10, 8, false, procs))
	snap := agg.Snapshot()

	if len(snap.AppGroups) != 2 {
		t.Fatalf("expected 2 groups, got %d", len(snap.AppGroups))
	}

	// Find the Safari group.
	var safari *AppGroup
	for i := range snap.AppGroups {
		if snap.AppGroups[i].Coalition == "com.apple.Safari" {
			safari = &snap.AppGroups[i]
			break
		}
	}
	if safari == nil {
		t.Fatal("Safari coalition group not found")
	}
	if len(safari.Instances) != 2 {
		t.Errorf("expected 2 instances in Safari group, got %d", len(safari.Instances))
	}
	if safari.TotalCPUPct != 15 {
		t.Errorf("expected TotalCPUPct=15, got %f", safari.TotalCPUPct)
	}
}

func TestRanking(t *testing.T) {
	procs := []ProcessSample{
		{PID: 1, Name: "LowApp", Coalition: "low", CPUPercent: 1},
		{PID: 2, Name: "HighApp", Coalition: "high", CPUPercent: 50},
		{PID: 3, Name: "MidApp", Coalition: "mid", CPUPercent: 10},
	}
	agg := NewAggregator()
	agg.Push(makeSample(20, 15, false, procs))
	snap := agg.Snapshot()

	if len(snap.AppGroups) != 3 {
		t.Fatalf("expected 3 groups, got %d", len(snap.AppGroups))
	}
	if snap.AppGroups[0].Coalition != "high" {
		t.Errorf("expected first group to be 'high', got %q", snap.AppGroups[0].Coalition)
	}
	if snap.AppGroups[1].Coalition != "mid" {
		t.Errorf("expected second group to be 'mid', got %q", snap.AppGroups[1].Coalition)
	}
	if snap.AppGroups[2].Coalition != "low" {
		t.Errorf("expected third group to be 'low', got %q", snap.AppGroups[2].Coalition)
	}
}

func TestEWMASmoothing(t *testing.T) {
	procs := []ProcessSample{
		{PID: 1, Name: "App", Coalition: "app", CPUPercent: 20},
	}

	agg := NewAggregator()
	// Push 10 samples with varying package watts.
	for i := 0; i < 10; i++ {
		pkgW := 10.0
		if i%2 == 0 {
			pkgW = 20.0
		}
		agg.Push(makeSample(pkgW, pkgW*0.8, false, procs))
	}

	snap := agg.Snapshot()

	// The last raw sample had pkgW=10 (i=9, odd). Smoothed value should differ.
	rawLast := 10.0
	if math.Abs(snap.Power.PackageW-rawLast) < 0.01 {
		t.Errorf("smoothed PackageW (%f) should differ from raw last (%f)", snap.Power.PackageW, rawLast)
	}
	// The smoothed value should be between 10 and 20.
	if snap.Power.PackageW < 10 || snap.Power.PackageW > 20 {
		t.Errorf("smoothed PackageW (%f) should be between 10 and 20", snap.Power.PackageW)
	}
}

func TestSnapshotStability(t *testing.T) {
	procs := []ProcessSample{
		{PID: 1, Name: "App", Coalition: "app", CPUPercent: 25},
	}
	agg := NewAggregator()
	agg.Push(makeSample(15, 12, false, procs))

	snap1 := agg.Snapshot()
	snap2 := agg.Snapshot()

	if snap1.Power.PackageW != snap2.Power.PackageW {
		t.Errorf("snapshot instability: PackageW %f != %f", snap1.Power.PackageW, snap2.Power.PackageW)
	}
	if snap1.SystemWatts != snap2.SystemWatts {
		t.Errorf("snapshot instability: SystemWatts %f != %f", snap1.SystemWatts, snap2.SystemWatts)
	}
	if snap1.TimeRemainingMin != snap2.TimeRemainingMin {
		t.Errorf("snapshot instability: TimeRemainingMin %f != %f", snap1.TimeRemainingMin, snap2.TimeRemainingMin)
	}
	if len(snap1.AppGroups) != len(snap2.AppGroups) {
		t.Fatalf("snapshot instability: group count %d != %d", len(snap1.AppGroups), len(snap2.AppGroups))
	}
	for i := range snap1.AppGroups {
		if snap1.AppGroups[i].EstWatts != snap2.AppGroups[i].EstWatts {
			t.Errorf("snapshot instability: group %d EstWatts %f != %f",
				i, snap1.AppGroups[i].EstWatts, snap2.AppGroups[i].EstWatts)
		}
	}
}
