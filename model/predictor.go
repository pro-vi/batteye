package model

type Predictor interface {
	WhatIf(snap DisplaySnapshot, removeApps []string) WhatIfResult
	HealthTrajectory(currentCycles int, currentHealthPct int) []HealthPoint
}

type WhatIfResult struct {
	NewWatts      float64
	NewTimeRemMin float64
	GainMin       float64
}

type HealthPoint struct {
	Cycles    int
	HealthPct float64
}

// ---------------------------------------------------------------------------
// SimplePredictor implementation
// ---------------------------------------------------------------------------

const nominalBatteryWh = 72.0

// SimplePredictor provides WhatIf analysis and health trajectory projections.
type SimplePredictor struct{}

// NewPredictor returns a SimplePredictor ready for use.
func NewPredictor() *SimplePredictor {
	return &SimplePredictor{}
}

// WhatIf estimates the impact of removing a set of apps from the current
// workload. When the battery is charging, GainMin is 0.
func (p *SimplePredictor) WhatIf(snap DisplaySnapshot, removeApps []string) WhatIfResult {
	removed := make(map[string]bool, len(removeApps))
	for _, name := range removeApps {
		removed[name] = true
	}

	var removedW float64
	for _, g := range snap.AppGroups {
		if removed[g.Coalition] || removed[g.Name] {
			removedW += g.EstWatts
		}
	}

	if snap.Battery.IsCharging || snap.Battery.DrainWatts <= 0 {
		return WhatIfResult{
			NewWatts:      snap.Battery.DrainWatts,
			NewTimeRemMin: snap.TimeRemainingMin,
			GainMin:       0,
		}
	}

	// Proportional reduction: if removed apps account for X% of system watts,
	// reduce actual drain by that proportion.
	drainW := snap.Battery.DrainWatts
	reduction := 0.0
	if snap.SystemWatts > 0 {
		reduction = removedW / snap.SystemWatts
	}
	newDrainW := drainW * (1 - reduction)
	if newDrainW < 0.01 {
		newDrainW = 0.01
	}

	// Time remaining scales inversely with drain.
	currentTimeMin := snap.TimeRemainingMin
	newTimeMin := currentTimeMin * (drainW / newDrainW)

	return WhatIfResult{
		NewWatts:      newDrainW,
		NewTimeRemMin: newTimeMin,
		GainMin:       newTimeMin - currentTimeMin,
	}
}

// HealthTrajectory projects battery health degradation over future cycles.
// Apple batteries target 80% capacity at 1000 cycles. We use linear
// interpolation from current state to that target, then continue the slope.
func (p *SimplePredictor) HealthTrajectory(currentCycles int, currentHealthPct int) []HealthPoint {
	const targetCycles = 1000
	const targetHealth = 80.0
	const maxCycles = 1500
	const step = 100

	cur := float64(currentHealthPct)
	// Degradation rate per cycle based on linear interpolation to 80% at 1000 cycles.
	var ratePerCycle float64
	if targetCycles > currentCycles {
		ratePerCycle = (cur - targetHealth) / float64(targetCycles-currentCycles)
	} else {
		// Already past 1000 cycles: extrapolate same overall rate.
		if currentCycles > 0 {
			ratePerCycle = (100.0 - cur) / float64(currentCycles)
		}
	}

	// Start at a step boundary at or after currentCycles.
	start := currentCycles
	if start%step != 0 {
		start = ((start / step) + 1) * step
	}

	points := []HealthPoint{
		{Cycles: currentCycles, HealthPct: cur},
	}

	for c := start; c <= maxCycles; c += step {
		if c == currentCycles {
			continue // already included the exact starting point
		}
		health := cur - ratePerCycle*float64(c-currentCycles)
		if health < 0 {
			health = 0
		}
		points = append(points, HealthPoint{Cycles: c, HealthPct: health})
	}

	return points
}
