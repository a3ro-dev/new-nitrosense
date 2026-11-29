package main

import (
	"path/filepath"
	"reflect"
	"testing"

	"github.com/a3ro-dev/new-nitrosense/internal/core"
	"github.com/a3ro-dev/new-nitrosense/internal/curve"
)

func TestTickKeepsHistoryAndEmits(t *testing.T) {
	a := NewApp(core.NewFake(), true, "")
	var snaps, evs int
	a.emit = func(ev string, _ ...any) {
		switch ev {
		case "snapshot":
			snaps++
		case "event":
			evs++
		}
	}
	for i := 0; i < histMax+10; i++ {
		a.tick()
	}
	if len(a.History()) != histMax {
		t.Fatalf("history len = %d, want %d", len(a.History()), histMax)
	}
	if snaps != histMax+10 {
		t.Fatalf("snapshot events = %d, want %d", snaps, histMax+10)
	}
	if evs != 1 || a.Events()[0].Title != "Started watching" { // the first snapshot sets the baseline; nothing else changes
		t.Fatalf("timeline events = %d: %+v", evs, a.Events())
	}
}

func TestSettingsRoundTripAndFallback(t *testing.T) {
	p := filepath.Join(t.TempDir(), "nitro", "app.json")
	if got := loadSettings(p); !reflect.DeepEqual(got, defaultSettings()) {
		t.Fatalf("missing file should give defaults, got %+v", got)
	}
	want := Settings{Theme: "dark", Accent: "warm", StartMinimized: true, FanMode: "smart", FanCPU: 40, FanGPU: 60,
		Curve: pts(40, 30, 70, 60, 85, 100)}
	if err := saveSettings(p, want); err != nil {
		t.Fatal(err)
	}
	if got := loadSettings(p); !reflect.DeepEqual(got, want) {
		t.Fatalf("round trip: got %+v want %+v", got, want)
	}
	if err := saveSettings(p, Settings{Theme: "neon", Accent: "neutral"}); err == nil {
		t.Fatal("invalid theme should be rejected")
	}
	if err := saveSettings(p, Settings{Theme: "dark", Accent: "neutral", FanMode: "turbo"}); err == nil {
		t.Fatal("invalid fan mode should be rejected")
	}
	if err := saveSettings(p, Settings{Theme: "dark", Accent: "neutral", Curve: pts(40, 10, 85, 20)}); err == nil {
		t.Fatal("a curve that never gets the fans above 20% should be rejected")
	}
}

func TestFakeFlagGivesDemoService(t *testing.T) {
	svc, err := newService(true, "ades")
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := svc.(*core.Fake); !ok {
		t.Fatalf("got %T, want *core.Fake", svc)
	}
}

func TestSetFanCurveIsAppliedAndRemembered(t *testing.T) {
	p := filepath.Join(t.TempDir(), "nitro", "app.json")
	a := NewApp(core.NewFake(), true, p)
	want := pts(45, 30, 70, 70, 85, 100)
	if err := a.SetFanCurve(want); err != nil {
		t.Fatal(err)
	}
	if got, _ := a.FanCurve(); !reflect.DeepEqual(got, want) {
		t.Errorf("service curve = %v", got)
	}
	if got := loadSettings(p).Curve; !reflect.DeepEqual(got, want) {
		t.Errorf("saved curve = %v", got)
	}
	if err := a.SetFanCurve(pts(45, 30, 85, 40)); err == nil {
		t.Error("an unsafe curve was applied")
	}
	if got := loadSettings(p).Curve; !reflect.DeepEqual(got, want) {
		t.Errorf("a rejected curve overwrote the saved one: %v", got)
	}
}

// pts builds a curve from temp, pct pairs (vet rejects unkeyed literals of another package's struct).
func pts(v ...float64) []curve.Point {
	var out []curve.Point
	for i := 0; i+1 < len(v); i += 2 {
		out = append(out, curve.Point{Temp: v[i], Pct: v[i+1]})
	}
	return out
}
