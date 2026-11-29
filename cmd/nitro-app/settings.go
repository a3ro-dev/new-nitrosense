package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"

	"github.com/a3ro-dev/new-nitrosense/internal/core"
	"github.com/a3ro-dev/new-nitrosense/internal/curve"
)

// Settings is what the Settings screen edits. Stored next to the other Nitro config.
type Settings struct {
	Theme          string `json:"theme"`  // system, light, dark
	Accent         string `json:"accent"` // neutral, cool, warm (all greys)
	StartMinimized bool   `json:"start_minimized"`

	// Last fan mode, re-applied at startup so the curve survives a reboot. Owned by SetFanMode, not the Settings screen.
	FanMode string `json:"fan_mode"`
	FanCPU  int    `json:"fan_cpu"`
	FanGPU  int    `json:"fan_gpu"`

	// The curve the curve and smart modes follow. Empty means the default. Owned by SetFanCurve, not the Settings screen.
	Curve []curve.Point `json:"curve,omitempty"`
}

// Curve by default: the EC's own auto mode stops the fans at idle.
func defaultSettings() Settings {
	return Settings{Theme: "system", Accent: "neutral", FanMode: core.FanCurve, FanCPU: 50, FanGPU: 50}
}

func settingsPath() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "nitro", "app.json")
}

func (s Settings) validate() error {
	switch s.Theme {
	case "system", "light", "dark":
	default:
		return errors.New("unknown theme " + s.Theme)
	}
	switch s.Accent {
	case "neutral", "cool", "warm":
	default:
		return errors.New("unknown accent " + s.Accent)
	}
	switch s.FanMode {
	case "", core.FanAuto, core.FanMax, core.FanCustom, core.FanCurve, core.FanSmart:
	default:
		return errors.New("unknown fan mode " + s.FanMode)
	}
	if s.FanCPU < 0 || s.FanCPU > 100 || s.FanGPU < 0 || s.FanGPU > 100 {
		return errors.New("fan percent out of range")
	}
	if len(s.Curve) > 0 {
		return curve.Validate(s.Curve)
	}
	return nil
}

// loadSettings never fails: a missing or broken file means defaults.
func loadSettings(path string) Settings {
	s := defaultSettings()
	if path == "" {
		return s
	}
	b, err := os.ReadFile(path)
	if err != nil || json.Unmarshal(b, &s) != nil || s.validate() != nil {
		return defaultSettings()
	}
	return s
}

func saveSettings(path string, s Settings) error {
	if err := s.validate(); err != nil {
		return err
	}
	if path == "" {
		return errors.New("no config folder on this machine")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	b, _ := json.MarshalIndent(s, "", "  ")
	return os.WriteFile(path, b, 0o644)
}
