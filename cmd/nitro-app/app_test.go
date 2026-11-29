package main

import (
	"path/filepath"
	"testing"

	"github.com/a3ro-dev/new-nitrosense/internal/core"
)

func TestTickKeepsHistoryAndEmits(t *testing.T) {
	a := NewApp(core.NewFake(), true, "")
	var events []string
	a.emit = func(ev string, _ ...any) { events = append(events, ev) }
	for i := 0; i < histMax+10; i++ {
		a.tick()
	}
	if len(a.History()) != histMax {
		t.Fatalf("history len = %d, want %d", len(a.History()), histMax)
	}
	if len(events) != histMax+10 || events[0] != "snapshot" {
		t.Fatalf("unexpected events: %d, first %q", len(events), events[0])
	}
}

func TestSettingsRoundTripAndFallback(t *testing.T) {
	p := filepath.Join(t.TempDir(), "nitro", "app.json")
	if got := loadSettings(p); got != defaultSettings() {
		t.Fatalf("missing file should give defaults, got %+v", got)
	}
	want := Settings{Theme: "dark", Accent: "warm", StartMinimized: true, FanMode: "smart", FanCPU: 40, FanGPU: 60}
	if err := saveSettings(p, want); err != nil {
		t.Fatal(err)
	}
	if got := loadSettings(p); got != want {
		t.Fatalf("round trip: got %+v want %+v", got, want)
	}
	if err := saveSettings(p, Settings{Theme: "neon", Accent: "neutral"}); err == nil {
		t.Fatal("invalid theme should be rejected")
	}
	if err := saveSettings(p, Settings{Theme: "dark", Accent: "neutral", FanMode: "turbo"}); err == nil {
		t.Fatal("invalid fan mode should be rejected")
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
