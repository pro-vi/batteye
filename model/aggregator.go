package model

import "sort"

type Aggregator interface {
	Push(s Sample)
	Snapshot() DisplaySnapshot
}

type DisplaySnapshot struct {
	Battery          SmoothedBattery
	Power            SmoothedPower
	AppGroups        []AppGroup
	SystemWatts      float64
	TimeRemainingMin float64
}

type AppGroup struct {
	Name           string
	Coalition      string
	Instances      []ProcessInfo
	TotalCPUPct    float64
	EstWatts       float64
	CostMinPerHour float64
}

type ProcessInfo struct {
	PID    int
	Name   string
	CPUPct float64
	CWD    string
}

type SmoothedBattery struct {
	CurrentPct int
	DrainWatts float64
	TimeRemMin float64
	HealthPct  int
	IsCharging bool
	CycleCount int
}

type SmoothedPower struct {
	PackageW float64
	CPUW     float64
	GPUW     float64
}

// ---------------------------------------------------------------------------
// EWMAAggregator implementation
// ---------------------------------------------------------------------------

const ewmaAlpha = 0.3

// EWMAAggregator smooths battery/power readings with an EWMA and groups
// processes by coalition for display.
type EWMAAggregator struct {
	initialized bool
	last        Sample // most recent raw sample

	// smoothed battery fields
	sBatDrainW float64
	sBatPct    float64
	sBatTimeRm float64

	// smoothed power fields
	sPkgW float64
	sCPUW float64
	sGPUW float64
}

// NewAggregator returns an EWMAAggregator ready for use.
func NewAggregator() *EWMAAggregator {
	return &EWMAAggregator{}
}

// Push feeds a new sample into the aggregator, updating EWMA state.
func (a *EWMAAggregator) Push(s Sample) {
	a.last = s

	rawDrain := s.Battery.WattsDrain
	rawPct := float64(s.Battery.CurrentPercent)
	// Compute time remaining from capacity and drain rate.
	// Battery Wh = NominalCapacity(mAh) * Voltage(mV) / 1,000,000
	// TimeRemMin = (currentPct/100 * Wh) / drainW * 60
	rawTimeRm := 0.0
	if rawDrain > 0 && !s.Battery.IsCharging {
		battWh := float64(s.Battery.NominalCapacity) * s.Battery.VoltageMV / 1_000_000.0
		rawTimeRm = (rawPct / 100.0 * battWh) / rawDrain * 60.0
	}
	rawPkgW := s.Power.PackageW
	rawCPUW := s.Power.CPUW
	rawGPUW := s.Power.GPUW

	if !a.initialized {
		a.sBatDrainW = rawDrain
		a.sBatPct = rawPct
		a.sBatTimeRm = rawTimeRm
		a.sPkgW = rawPkgW
		a.sCPUW = rawCPUW
		a.sGPUW = rawGPUW
		a.initialized = true
		return
	}

	a.sBatDrainW = ewma(a.sBatDrainW, rawDrain)
	a.sBatPct = ewma(a.sBatPct, rawPct)
	a.sBatTimeRm = ewma(a.sBatTimeRm, rawTimeRm)
	a.sPkgW = ewma(a.sPkgW, rawPkgW)
	a.sCPUW = ewma(a.sCPUW, rawCPUW)
	a.sGPUW = ewma(a.sGPUW, rawGPUW)
}

// Snapshot returns the current smoothed display snapshot. Calling it multiple
// times without an intervening Push returns identical results.
func (a *EWMAAggregator) Snapshot() DisplaySnapshot {
	if !a.initialized {
		return DisplaySnapshot{}
	}

	groups := a.buildGroups()

	var systemW float64
	for i := range groups {
		systemW += groups[i].EstWatts
	}

	// Compute CostMinPerHour: how many minutes of battery each app costs per hour.
	totalDrainW := a.sBatDrainW
	if totalDrainW > 0 && !a.last.Battery.IsCharging {
		for i := range groups {
			groups[i].CostMinPerHour = (groups[i].EstWatts / totalDrainW) * 60
		}
	}

	return DisplaySnapshot{
		Battery: SmoothedBattery{
			CurrentPct: int(a.sBatPct),
			DrainWatts: a.sBatDrainW,
			TimeRemMin: a.sBatTimeRm,
			HealthPct:  a.last.Battery.HealthPct,
			IsCharging: a.last.Battery.IsCharging,
			CycleCount: a.last.Battery.CycleCount,
		},
		Power: SmoothedPower{
			PackageW: a.sPkgW,
			CPUW:     a.sCPUW,
			GPUW:     a.sGPUW,
		},
		AppGroups:        groups,
		SystemWatts:      systemW,
		TimeRemainingMin: a.sBatTimeRm,
	}
}

// buildGroups aggregates processes by coalition, estimates watts, and sorts
// descending by EstWatts.
func (a *EWMAAggregator) buildGroups() []AppGroup {
	type coalKey struct{ coalition string }
	index := map[string]*AppGroup{}
	var order []string

	for _, p := range a.last.Processes {
		key := p.Coalition
		if key == "" {
			key = p.Name
		}
		g, ok := index[key]
		if !ok {
			g = &AppGroup{
				Name:      p.Name,
				Coalition: key,
			}
			index[key] = g
			order = append(order, key)
		}
		g.Instances = append(g.Instances, ProcessInfo{
			PID:    p.PID,
			Name:   p.Name,
			CPUPct: p.CPUPercent,
			CWD:    p.CWD,
		})
		g.TotalCPUPct += p.CPUPercent
	}

	groups := make([]AppGroup, 0, len(order))
	pkgW := a.sPkgW
	for _, key := range order {
		g := index[key]
		g.EstWatts = (g.TotalCPUPct / 100.0) * pkgW
		groups = append(groups, *g)
	}

	sort.Slice(groups, func(i, j int) bool {
		return groups[i].EstWatts > groups[j].EstWatts
	})
	return groups
}

func ewma(prev, cur float64) float64 {
	return ewmaAlpha*cur + (1-ewmaAlpha)*prev
}
