package collector

import (
	"context"
	"math"
	"os"
	"testing"
	"time"
)

// Fixture matches real powermetrics -f plist output on Apple Silicon (M1 Pro).
// Verified against /tmp/pm_raw.plist captured from this machine.
// Key differences from earlier fiction:
//   - cpu_power/gpu_power/combined_power are in mW (rates, not energy)
//   - No per-cluster power in plist (clusters just have name + freq info)
//   - DEAD_TASKS entry has pid=-1 and should be skipped
//   - coalition key only present with --show-process-coalition flag
const fixturePlist = `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
<key>elapsed_ns</key><integer>2000000000</integer>
<key>processor</key>
<dict>
<key>clusters</key>
<array>
<dict>
<key>name</key><string>E-Cluster</string>
</dict>
<dict>
<key>name</key><string>P0-Cluster</string>
</dict>
</array>
<key>cpu_energy</key><integer>39801</integer>
<key>cpu_power</key><real>19662.3</real>
<key>gpu_energy</key><integer>5023</integer>
<key>gpu_power</key><real>2481.43</real>
<key>ane_energy</key><integer>0</integer>
<key>ane_power</key><real>0</real>
<key>combined_power</key><real>22143.7</real>
</dict>
<key>tasks</key>
<array>
<dict>
<key>pid</key><integer>67045</integer>
<key>name</key><string>BaiduNetdisk_mac</string>
<key>coalition</key><string>com.baidu.netdisk</string>
<key>cputime_ms_per_s</key><real>1015.94</real>
<key>idle_wakeups</key><integer>0</integer>
</dict>
<dict>
<key>pid</key><integer>-1</integer>
<key>name</key><string>DEAD_TASKS</string>
<key>cputime_ms_per_s</key><real>907.904</real>
<key>idle_wakeups</key><integer>0</integer>
</dict>
<dict>
<key>pid</key><integer>31291</integer>
<key>name</key><string>qemu-system-aarch64</string>
<key>coalition</key><string>com.utmapp.UTM</string>
<key>cputime_ms_per_s</key><real>1279.05</real>
<key>idle_wakeups</key><integer>0</integer>
</dict>
</array>
</dict>
</plist>`

func TestParsePowermetricsPlist_Power(t *testing.T) {
	power, _, err := parsePowermetricsPlist([]byte(fixturePlist))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// combined_power=22143.7 mW → 22.1437 W
	assertFloat(t, "PackageW", 22.1437, power.PackageW)
	// cpu_power=19662.3 mW → 19.6623 W
	assertFloat(t, "CPUW", 19.6623, power.CPUW)
	// gpu_power=2481.43 mW → 2.48143 W
	assertFloat(t, "GPUW", 2.48143, power.GPUW)
}

func TestParsePowermetricsPlist_Processes(t *testing.T) {
	_, procs, err := parsePowermetricsPlist([]byte(fixturePlist))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// DEAD_TASKS (pid=-1) should be filtered out
	if len(procs) != 2 {
		t.Fatalf("expected 2 processes (DEAD_TASKS filtered), got %d", len(procs))
	}

	p := procs[0]
	if p.PID != 67045 {
		t.Errorf("PID = %d, want 67045", p.PID)
	}
	if p.Name != "BaiduNetdisk_mac" {
		t.Errorf("Name = %q, want BaiduNetdisk_mac", p.Name)
	}
	if p.Coalition != "com.baidu.netdisk" {
		t.Errorf("Coalition = %q, want com.baidu.netdisk", p.Coalition)
	}
	// CPUPercent = cputime_ms_per_s / 10 = 1015.94 / 10 = 101.594
	assertFloat(t, "CPUPercent", 101.594, p.CPUPercent)

	p2 := procs[1]
	if p2.PID != 31291 {
		t.Errorf("PID = %d, want 31291", p2.PID)
	}
	if p2.Coalition != "com.utmapp.UTM" {
		t.Errorf("Coalition = %q, want com.utmapp.UTM", p2.Coalition)
	}
}

func TestParsePowermetricsPlist_NoCoalitionFallback(t *testing.T) {
	// Without --show-process-coalition, coalition is absent.
	data := `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
<key>tasks</key>
<array>
<dict>
<key>pid</key><integer>100</integer>
<key>name</key><string>Safari</string>
<key>cputime_ms_per_s</key><real>50.0</real>
<key>idle_wakeups</key><integer>5</integer>
</dict>
</array>
</dict>
</plist>`
	_, procs, err := parsePowermetricsPlist([]byte(data))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(procs) != 1 {
		t.Fatalf("expected 1 process, got %d", len(procs))
	}
	// Coalition should fall back to Name
	if procs[0].Coalition != "Safari" {
		t.Errorf("Coalition = %q, want Safari (fallback to name)", procs[0].Coalition)
	}
}

func TestParsePowermetricsPlist_InvalidPlist(t *testing.T) {
	_, _, err := parsePowermetricsPlist([]byte("not a plist"))
	if err == nil {
		t.Fatal("expected error for invalid plist")
	}
}

func TestParsePowermetricsPlist_EmptyProcessor(t *testing.T) {
	data := `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
<key>tasks</key>
<array/>
</dict>
</plist>`
	power, procs, err := parsePowermetricsPlist([]byte(data))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if power.PackageW != 0 {
		t.Errorf("PackageW = %f, want 0", power.PackageW)
	}
	if len(procs) != 0 {
		t.Errorf("expected 0 processes, got %d", len(procs))
	}
}

// --- State machine tests ---

func TestCollector_StopWithoutStart(t *testing.T) {
	c := NewPowermetricsCollector(nil)
	err := c.Stop(context.Background())
	if err != ErrCollectorStopped {
		t.Errorf("Stop without Start: got %v, want ErrCollectorStopped", err)
	}
}

func TestCollector_DoubleStop(t *testing.T) {
	c := NewPowermetricsCollector(nil)
	err := c.Stop(context.Background())
	if err != ErrCollectorStopped {
		t.Errorf("first Stop: got %v, want ErrCollectorStopped", err)
	}
	err = c.Stop(context.Background())
	if err != ErrCollectorStopped {
		t.Errorf("second Stop: got %v, want ErrCollectorStopped", err)
	}
}

func TestCollector_StartRequiresRoot(t *testing.T) {
	if isRoot() {
		t.Skip("test must not run as root")
	}
	c := NewPowermetricsCollector(nil)
	_, _, err := c.Start(context.Background(), StartRequest{
		Mode:     ModeLive,
		Interval: time.Second,
	})
	if err != ErrPrivilegeRequired {
		t.Errorf("Start as non-root: got %v, want ErrPrivilegeRequired", err)
	}
}

func TestCollector_StartTwiceReturnsError(t *testing.T) {
	c := NewPowermetricsCollector(nil)
	c.mu.Lock()
	c.running = true
	c.mu.Unlock()

	_, _, err := c.Start(context.Background(), StartRequest{
		Mode:     ModeLive,
		Interval: time.Second,
	})
	if err != ErrCollectorRunning {
		t.Errorf("double Start: got %v, want ErrCollectorRunning", err)
	}
}

// --- helpers ---

func isRoot() bool {
	return os.Getuid() == 0
}

func assertFloat(t *testing.T, name string, want, got float64) {
	t.Helper()
	if math.Abs(want-got) > 0.01 {
		t.Errorf("%s = %f, want %f", name, got, want)
	}
}
