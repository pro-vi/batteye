package collector

import (
	"os/exec"
	"testing"
	"time"
)

// Fixture from real pmset -g assertions output.
const fixtureAssertions = `2026-03-15 20:29:40 -0700
Assertion status system-wide:
   BackgroundTask                 0
   ApplePushServiceTask           0
   UserIsActive                   1
   PreventUserIdleDisplaySleep    0
   PreventSystemSleep             0
   ExternalMedia                  0
   PreventUserIdleSystemSleep     1
   NetworkClientActive            0
Listed by owning process:
   pid 330(powerd): [0x00ec1be600018c1e] 00:34:31 PreventUserIdleSystemSleep named: "Powerd - Prevent sleep while display is on"
   pid 330(powerd): [0x00ec1c1b00098c38] 00:00:09 UserIsActive named: "com.apple.powermanagement.kernel.useractive"
	Timeout will fire in 590 secs Action=TimeoutActionRelease
   pid 422(coreaudiod): [0x00ebd4b600018454] 05:38:15 PreventUserIdleSystemSleep named: "com.apple.audio.context"
	Created for PID: 29238.
   pid 18826(caffeinate): [0x00ec23f400018d36] 00:00:09 PreventUserIdleSystemSleep named: "caffeinate command-line tool"
	Details: caffeinate asserting for 300 secs
   pid 67045(BaiduNetdisk_mac): [0x00e5da07000192a8] 144:39:50 NoIdleSleepAssertion named: "BaiduNetdisk Transfering File"
No kernel assertions.
`

func TestParseAssertions(t *testing.T) {
	result, err := parseAssertions([]byte(fixtureAssertions))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(result) != 5 {
		t.Fatalf("expected 5 assertions, got %d", len(result))
	}

	tests := []struct {
		pid  int
		name string
		typ  string
		age  time.Duration
	}{
		{330, "powerd", "PreventUserIdleSystemSleep", 34*time.Minute + 31*time.Second},
		{330, "powerd", "UserIsActive", 9 * time.Second},
		{422, "coreaudiod", "PreventUserIdleSystemSleep", 5*time.Hour + 38*time.Minute + 15*time.Second},
		{18826, "caffeinate", "PreventUserIdleSystemSleep", 9 * time.Second},
		{67045, "BaiduNetdisk_mac", "NoIdleSleepAssertion", 144*time.Hour + 39*time.Minute + 50*time.Second},
	}

	for i, tt := range tests {
		a := result[i]
		if a.PID != tt.pid {
			t.Errorf("[%d] PID = %d, want %d", i, a.PID, tt.pid)
		}
		if a.Name != tt.name {
			t.Errorf("[%d] Name = %q, want %q", i, a.Name, tt.name)
		}
		if a.Type != tt.typ {
			t.Errorf("[%d] Type = %q, want %q", i, a.Type, tt.typ)
		}
		if a.Age != tt.age {
			t.Errorf("[%d] Age = %v, want %v", i, a.Age, tt.age)
		}
	}
}

func TestParseAssertions_Empty(t *testing.T) {
	result, err := parseAssertions([]byte(""))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(result) != 0 {
		t.Errorf("expected 0 assertions, got %d", len(result))
	}
}

func TestParseAssertions_NoMatches(t *testing.T) {
	data := `2024-03-15 10:30:00 -0700
Assertion status system-wide:
   BackgroundTask                 0
No kernel assertions.
`
	result, err := parseAssertions([]byte(data))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(result) != 0 {
		t.Errorf("expected 0 assertions, got %d", len(result))
	}
}

// TestParseAssertions_Live parses actual pmset output on this machine.
func TestParseAssertions_Live(t *testing.T) {
	out, err := exec.Command("pmset", "-g", "assertions").Output()
	if err != nil {
		t.Skipf("pmset not available: %v", err)
	}
	result, err := parseAssertions(out)
	if err != nil {
		t.Fatalf("parse error on live output: %v", err)
	}
	// On any active Mac there should be at least one assertion.
	if len(result) == 0 {
		t.Log("WARNING: no assertions parsed from live pmset output")
		t.Log("Raw output:")
		t.Log(string(out))
	}
	for i, a := range result {
		if a.PID <= 0 {
			t.Errorf("[%d] invalid PID: %d", i, a.PID)
		}
		if a.Name == "" {
			t.Errorf("[%d] empty Name", i)
		}
		if a.Type == "" {
			t.Errorf("[%d] empty Type", i)
		}
		t.Logf("  [%d] pid=%d name=%s type=%s age=%s", i, a.PID, a.Name, a.Type, a.Age)
	}
}
