//go:build linux

package core

import "testing"

func TestPctToPWMExactRoundTrip(t *testing.T) {
	for pct := 0; pct <= 100; pct++ {
		pwm := pctToPWM(pct)
		if pwm < 0 || pwm > 255 {
			t.Fatalf("pctToPWM(%d) = %d out of 0..255", pct, pwm)
		}
		// Match acer_wmi_hwmon_write's integer conversion: (pwm * 100) / 255.
		if got := (pwm * 100) / 255; got != pct {
			t.Fatalf("pct=%d -> pwm=%d -> acer_wmi pct=%d", pct, pwm, got)
		}
	}
}

func TestParseCPUList(t *testing.T) {
	got := parseCPUList("0-1,4-5,8")
	want := []int{0, 1, 4, 5, 8}
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got %v, want %v", got, want)
		}
	}
}

func TestParseCacheSizeKB(t *testing.T) {
	if got := parseCacheSizeKB("12288K"); got != 12288 {
		t.Fatalf("12288K = %d", got)
	}
	if got := parseCacheSizeKB("12M"); got != 12288 {
		t.Fatalf("12M = %d", got)
	}
}
