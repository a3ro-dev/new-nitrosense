package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
)

// Settings is what the Settings screen edits. Stored next to the other Nitro config.
type Settings struct {
	Theme          string `json:"theme"`  // system, light, dark
	Accent         string `json:"accent"` // neutral, cool, warm (all greys)
	StartMinimized bool   `json:"start_minimized"`
}

func defaultSettings() Settings { return Settings{Theme: "system", Accent: "neutral"} }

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
