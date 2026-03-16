package collector

import (
	"math"
	"os/exec"
	"testing"
)

// Fixture modeled after real ioreg -r -c AppleSmartBattery -a output.
// Key difference from earlier fixture: NominalChargeCapacity is the real
// capacity in mAh; MaxCapacity is a percentage (100 = fully charged).
const fixtureBatteryPlist = `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<array>
	<dict>
		<key>CycleCount</key>
		<integer>353</integer>
		<key>DesignCapacity</key>
		<integer>8694</integer>
		<key>MaxCapacity</key>
		<integer>100</integer>
		<key>NominalChargeCapacity</key>
		<integer>7105</integer>
		<key>CurrentCapacity</key>
		<integer>100</integer>
		<key>Temperature</key>
		<integer>3076</integer>
		<key>Voltage</key>
		<integer>12649</integer>
		<key>Amperage</key>
		<integer>530</integer>
		<key>IsCharging</key>
		<true/>
		<key>ExternalConnected</key>
		<true/>
	</dict>
</array>
</plist>`

func TestParseBatteryPlist(t *testing.T) {
	bh, err := parseBatteryPlist([]byte(fixtureBatteryPlist))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if bh.CycleCount != 353 {
		t.Errorf("CycleCount = %d, want 353", bh.CycleCount)
	}
	if bh.DesignCapacity != 8694 {
		t.Errorf("DesignCapacity = %d, want 8694", bh.DesignCapacity)
	}
	// NominalCapacity should come from NominalChargeCapacity, not MaxCapacity.
	if bh.NominalCapacity != 7105 {
		t.Errorf("NominalCapacity = %d, want 7105 (from NominalChargeCapacity)", bh.NominalCapacity)
	}

	// HealthPct = 7105 * 100 / 8694 = 81
	wantHealth := 7105 * 100 / 8694
	if bh.HealthPct != wantHealth {
		t.Errorf("HealthPct = %d, want %d", bh.HealthPct, wantHealth)
	}

	// Temperature = 3076 / 100 = 30.76
	if math.Abs(bh.TemperatureC-30.76) > 0.01 {
		t.Errorf("TemperatureC = %f, want 30.76", bh.TemperatureC)
	}

	// Voltage is millivolts already (12649mV)
	if math.Abs(bh.VoltageMV-12649.0) > 0.001 {
		t.Errorf("VoltageMV = %f, want 12649", bh.VoltageMV)
	}

	// Amperage = 530 (positive = charging)
	if math.Abs(bh.AmperageMA-530.0) > 0.001 {
		t.Errorf("AmperageMA = %f, want 530", bh.AmperageMA)
	}

	if !bh.IsCharging {
		t.Error("IsCharging should be true")
	}
}

func TestParseBatteryPlist_Discharging(t *testing.T) {
	data := `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<array>
	<dict>
		<key>CycleCount</key>
		<integer>200</integer>
		<key>DesignCapacity</key>
		<integer>6000</integer>
		<key>MaxCapacity</key>
		<integer>95</integer>
		<key>NominalChargeCapacity</key>
		<integer>5700</integer>
		<key>CurrentCapacity</key>
		<integer>72</integer>
		<key>Temperature</key>
		<integer>2987</integer>
		<key>Voltage</key>
		<integer>11800</integer>
		<key>Amperage</key>
		<integer>-1234</integer>
		<key>IsCharging</key>
		<false/>
		<key>ExternalConnected</key>
		<false/>
	</dict>
</array>
</plist>`

	bh, err := parseBatteryPlist([]byte(data))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if bh.IsCharging {
		t.Error("IsCharging should be false")
	}
	if bh.AmperageMA != -1234 {
		t.Errorf("AmperageMA = %f, want -1234 (negative when discharging)", bh.AmperageMA)
	}
	if bh.NominalCapacity != 5700 {
		t.Errorf("NominalCapacity = %d, want 5700", bh.NominalCapacity)
	}
}

func TestParseBatteryPlist_FallbackMaxCapacity(t *testing.T) {
	// Test fallback: when NominalChargeCapacity is absent, use MaxCapacity.
	data := `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<array>
	<dict>
		<key>CycleCount</key>
		<integer>100</integer>
		<key>DesignCapacity</key>
		<integer>5103</integer>
		<key>MaxCapacity</key>
		<integer>4825</integer>
		<key>Temperature</key>
		<integer>3000</integer>
		<key>Voltage</key>
		<integer>12000</integer>
		<key>Amperage</key>
		<integer>0</integer>
		<key>IsCharging</key>
		<false/>
		<key>ExternalConnected</key>
		<false/>
	</dict>
</array>
</plist>`

	bh, err := parseBatteryPlist([]byte(data))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	// No NominalChargeCapacity → falls back to MaxCapacity (4825)
	if bh.NominalCapacity != 4825 {
		t.Errorf("NominalCapacity = %d, want 4825 (fallback to MaxCapacity)", bh.NominalCapacity)
	}
	wantHealth := 4825 * 100 / 5103
	if bh.HealthPct != wantHealth {
		t.Errorf("HealthPct = %d, want %d", bh.HealthPct, wantHealth)
	}
}

func TestParseBatteryPlist_Empty(t *testing.T) {
	data := `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<array/>
</plist>`

	_, err := parseBatteryPlist([]byte(data))
	if err == nil {
		t.Fatal("expected error for empty array")
	}
}

func TestParseBatteryPlist_Invalid(t *testing.T) {
	_, err := parseBatteryPlist([]byte("not xml"))
	if err == nil {
		t.Fatal("expected error for invalid data")
	}
}

// TestParseBatteryPlist_Live parses actual ioreg output on this machine.
func TestParseBatteryPlist_Live(t *testing.T) {
	out, err := exec.Command("ioreg", "-r", "-c", "AppleSmartBattery", "-a").Output()
	if err != nil {
		t.Skipf("ioreg not available: %v", err)
	}
	bh, err := parseBatteryPlist(out)
	if err != nil {
		t.Fatalf("parse error on live ioreg output: %v", err)
	}

	// Sanity checks on live data.
	if bh.CycleCount <= 0 {
		t.Errorf("CycleCount = %d, expected positive", bh.CycleCount)
	}
	if bh.DesignCapacity <= 0 {
		t.Errorf("DesignCapacity = %d, expected positive", bh.DesignCapacity)
	}
	if bh.NominalCapacity <= 0 {
		t.Errorf("NominalCapacity = %d, expected positive", bh.NominalCapacity)
	}
	if bh.HealthPct <= 0 || bh.HealthPct > 110 {
		t.Errorf("HealthPct = %d, expected 1-110", bh.HealthPct)
	}
	if bh.TemperatureC < 10 || bh.TemperatureC > 60 {
		t.Errorf("TemperatureC = %f, expected 10-60", bh.TemperatureC)
	}
	if bh.VoltageMV < 5000 || bh.VoltageMV > 20000 {
		t.Errorf("VoltageMV = %f, expected 5000-20000", bh.VoltageMV)
	}

	t.Logf("Live battery: cycles=%d design=%d nominal=%d health=%d%% temp=%.1fC voltage=%.0fmV amperage=%.0fmA charging=%v",
		bh.CycleCount, bh.DesignCapacity, bh.NominalCapacity, bh.HealthPct,
		bh.TemperatureC, bh.VoltageMV, bh.AmperageMA, bh.IsCharging)
}
