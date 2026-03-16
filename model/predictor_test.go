package model

import (
	"testing"
)

func makeSnapshot(charging bool, battPct int, timeRemMin float64, groups []AppGroup) DisplaySnapshot {
	var sysW float64
	for _, g := range groups {
		sysW += g.EstWatts
	}
	return DisplaySnapshot{
		Battery: SmoothedBattery{
			CurrentPct: battPct,
			DrainWatts: sysW,
			TimeRemMin: timeRemMin,
			HealthPct:  95,
			IsCharging: charging,
			CycleCount: 200,
		},
		Power: SmoothedPower{
			PackageW: sysW,
		},
		AppGroups:        groups,
		SystemWatts:      sysW,
		TimeRemainingMin: timeRemMin,
	}
}

func TestWhatIfRemoveApp(t *testing.T) {
	groups := []AppGroup{
		{Name: "Safari", Coalition: "com.apple.Safari", EstWatts: 5},
		{Name: "Xcode", Coalition: "com.apple.Xcode", EstWatts: 8},
		{Name: "Slack", Coalition: "com.tinyspeck.slackmacgap", EstWatts: 2},
	}
	snap := makeSnapshot(false, 80, 300, groups)

	pred := NewPredictor()
	result := pred.WhatIf(snap, []string{"com.apple.Xcode"})

	expectedW := 5.0 + 2.0 // Safari + Slack
	if result.NewWatts != expectedW {
		t.Errorf("expected NewWatts=%f, got %f", expectedW, result.NewWatts)
	}
	if result.NewTimeRemMin <= snap.TimeRemainingMin {
		t.Errorf("expected NewTimeRemMin (%f) > original (%f)", result.NewTimeRemMin, snap.TimeRemainingMin)
	}
	if result.GainMin <= 0 {
		t.Errorf("expected positive GainMin, got %f", result.GainMin)
	}
}

func TestWhatIfRemoveAllApps(t *testing.T) {
	groups := []AppGroup{
		{Name: "Safari", Coalition: "com.apple.Safari", EstWatts: 5},
		{Name: "Xcode", Coalition: "com.apple.Xcode", EstWatts: 8},
	}
	snap := makeSnapshot(false, 80, 300, groups)

	pred := NewPredictor()
	result := pred.WhatIf(snap, []string{"com.apple.Safari", "com.apple.Xcode"})

	if result.NewWatts > 0.02 {
		t.Errorf("expected NewWatts near 0 when all apps removed, got %f", result.NewWatts)
	}
	// With near-zero drain, time should be much larger than current.
	if result.NewTimeRemMin < snap.TimeRemainingMin {
		t.Errorf("expected NewTimeRemMin > current, got %f vs %f", result.NewTimeRemMin, snap.TimeRemainingMin)
	}
}

func TestWhatIfCharging(t *testing.T) {
	groups := []AppGroup{
		{Name: "Safari", Coalition: "com.apple.Safari", EstWatts: 5},
	}
	snap := makeSnapshot(true, 60, 45, groups) // charging: 45 min to full

	pred := NewPredictor()
	result := pred.WhatIf(snap, []string{"com.apple.Safari"})

	if result.GainMin != 0 {
		t.Errorf("expected GainMin=0 when charging, got %f", result.GainMin)
	}
}

func TestHealthTrajectoryStartsAtCurrent(t *testing.T) {
	pred := NewPredictor()
	points := pred.HealthTrajectory(200, 95)

	if len(points) == 0 {
		t.Fatal("expected at least one health point")
	}
	if points[0].Cycles != 200 {
		t.Errorf("expected first point at cycle 200, got %d", points[0].Cycles)
	}
	if points[0].HealthPct != 95 {
		t.Errorf("expected first point health=95, got %f", points[0].HealthPct)
	}
}

func TestHealthTrajectoryAt1000Cycles(t *testing.T) {
	pred := NewPredictor()
	points := pred.HealthTrajectory(200, 95)

	// Find the point at or near 1000 cycles.
	var at1000 *HealthPoint
	for i := range points {
		if points[i].Cycles == 1000 {
			at1000 = &points[i]
			break
		}
	}
	if at1000 == nil {
		t.Fatal("expected a point at 1000 cycles")
	}
	// Should be near 80%.
	if at1000.HealthPct < 79 || at1000.HealthPct > 81 {
		t.Errorf("expected ~80%% health at 1000 cycles, got %f", at1000.HealthPct)
	}
}

func TestHealthTrajectoryNeverBelowZero(t *testing.T) {
	pred := NewPredictor()
	// Start with low health and high cycles to push toward zero.
	points := pred.HealthTrajectory(900, 50)

	for _, p := range points {
		if p.HealthPct < 0 {
			t.Errorf("health at cycle %d is below 0: %f", p.Cycles, p.HealthPct)
		}
	}
}
