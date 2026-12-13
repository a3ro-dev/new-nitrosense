package core

import (
	"fmt"
	"slices"
)

// toggleDef is a NitroSense on/off setting. Labels follow NitroSense's own strings.
type toggleDef struct {
	id, fn, label, detail string
}

var toggleDefs = []toggleDef{
	{"backlight_30s", "BACKLIGHT_30S", "Keyboard backlight timeout", "Turn the keyboard light off after 30 seconds without input."},
	{"win_key", "WIN_KEY", "Windows key", "Off disables the Windows key, so it can't interrupt a game."},
	{"sticky_key", "STICKY_KEY", "Sticky keys shortcut", "Pressing Shift five times opens the Sticky Keys prompt."},
	{"lcd_overdrive", "LCD_OVERDRIVE", "Panel overdrive", "Faster pixel response. Only models with the option list it."},
	{"boot_sound", "BOOT_SOUND", "Startup sound", "Play the Acer sound when the laptop powers on."},
}

// Toggles lists the settings this model answers. LCD overdrive also needs SUPPORT_LCD_OVERDRIVE: the
// ANV15-51 can read the value but reports no support, and NitroSense hides it, so we do too.
func (s *service) Toggles() ([]Toggle, error) {
	if s.ades == nil {
		return []Toggle{}, nil
	}
	if _, err := s.ades.Version(); err != nil {
		return nil, err
	}
	out := []Toggle{}
	for _, d := range toggleDefs {
		if d.fn == "LCD_OVERDRIVE" {
			if ok, err := s.ades.SupportsLCDOverdrive(); err != nil || !ok {
				continue
			}
		}
		on, err := s.ades.Toggle(d.fn)
		if err != nil {
			continue // unsupported on this model
		}
		out = append(out, Toggle{ID: d.id, Label: d.label, Detail: d.detail, On: on})
	}
	return out, nil
}

func (s *service) SetToggle(id string, on bool) error {
	if s.ades == nil {
		return fmt.Errorf("toggle %q is not available on this platform", id)
	}
	i := slices.IndexFunc(toggleDefs, func(d toggleDef) bool { return d.id == id })
	if i < 0 {
		return fmt.Errorf("unknown setting %q", id)
	}
	list, err := s.Toggles()
	if err != nil {
		return err
	}
	if !slices.ContainsFunc(list, func(t Toggle) bool { return t.ID == id }) {
		return fmt.Errorf("%s is not available on this model", toggleDefs[i].label)
	}
	return s.ades.SetToggle(toggleDefs[i].fn, on)
}
