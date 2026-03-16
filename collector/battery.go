package collector

import (
	"context"
	"fmt"
	"os/exec"

	"howett.net/plist"
)

// IORegBattery implements BatteryInfoProvider by running ioreg and parsing
// the AppleSmartBattery plist output.
type IORegBattery struct{}

// NewIOReg creates an IOReg-backed BatteryInfoProvider.
func NewIOReg() *IORegBattery {
	return &IORegBattery{}
}

func (b *IORegBattery) ReadHealth(ctx context.Context) (BatteryHealth, error) {
	out, err := exec.CommandContext(ctx, "ioreg", "-r", "-c", "AppleSmartBattery", "-a").Output()
	if err != nil {
		return BatteryHealth{}, fmt.Errorf("ioreg: %w", err)
	}
	return parseBatteryPlist(out)
}

// ioregBattery mirrors the keys from AppleSmartBattery plist output.
// Real ioreg output on macOS has:
//   - MaxCapacity: percentage (0-100), NOT raw mAh
//   - NominalChargeCapacity: actual capacity in mAh
//   - DesignCapacity: original design capacity in mAh
//   - CurrentCapacity: current percentage (0-100)
//   - Temperature: centi-celsius (divide by 100)
//   - Voltage: millivolts
//   - Amperage: milliamps (signed: negative=discharging, positive=charging)
type ioregBattery struct {
	CycleCount             int  `plist:"CycleCount"`
	DesignCapacity         int  `plist:"DesignCapacity"`
	MaxCapacity            int  `plist:"MaxCapacity"`
	NominalChargeCapacity  int  `plist:"NominalChargeCapacity"`
	CurrentCapacity        int  `plist:"CurrentCapacity"`
	Temperature            int  `plist:"Temperature"`
	Voltage                int  `plist:"Voltage"`
	Amperage               int  `plist:"Amperage"`
	IsCharging             bool `plist:"IsCharging"`
	ExternalConnected      bool `plist:"ExternalConnected"`
}

// parseBatteryPlist parses ioreg plist output into a BatteryHealth.
// The ioreg -a output is an array of dicts; we take the first one.
func parseBatteryPlist(data []byte) (BatteryHealth, error) {
	var entries []ioregBattery
	if _, err := plist.Unmarshal(data, &entries); err != nil {
		return BatteryHealth{}, fmt.Errorf("unmarshal battery plist: %w", err)
	}
	if len(entries) == 0 {
		return BatteryHealth{}, fmt.Errorf("no battery entries found")
	}
	b := entries[0]

	// NominalChargeCapacity is the actual current max capacity in mAh.
	// MaxCapacity on modern macOS is a percentage (0-100), not mAh.
	// Health = NominalChargeCapacity / DesignCapacity * 100
	nomCap := b.NominalChargeCapacity
	if nomCap == 0 {
		// Fallback: if NominalChargeCapacity is absent, MaxCapacity may
		// be raw mAh on older macOS versions.
		nomCap = b.MaxCapacity
	}

	healthPct := 0
	if b.DesignCapacity > 0 {
		healthPct = nomCap * 100 / b.DesignCapacity
	}

	// WattsDrain = Voltage(V) * |Amperage(A)| = (mV/1000) * (|mA|/1000)
	voltsV := float64(b.Voltage) / 1000.0
	ampsA := float64(b.Amperage) / 1000.0
	wattsDrain := 0.0
	if ampsA < 0 {
		wattsDrain = voltsV * (-ampsA)
	}

	return BatteryHealth{
		CycleCount:      b.CycleCount,
		CurrentPercent:  b.CurrentCapacity,
		DesignCapacity:  b.DesignCapacity,
		NominalCapacity: nomCap,
		HealthPct:       healthPct,
		TemperatureC:    float64(b.Temperature) / 100.0,
		VoltageMV:       float64(b.Voltage),
		AmperageMA:      float64(b.Amperage),
		WattsDrain:      wattsDrain,
		IsCharging:      b.IsCharging,
	}, nil
}
