//go:build linux

package core

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

func readPSUStr(dir, name string) string {
	b, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

func readPSUFloat(dir, name string) (float64, bool) {
	s := readPSUStr(dir, name)
	if s == "" {
		return 0, false
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return 0, false
	}
	return v, true
}

func findBatteryDir() string {
	dirs, _ := filepath.Glob("/sys/class/power_supply/BAT*")
	if len(dirs) > 0 {
		return dirs[0]
	}
	return ""
}

func acOnline() bool {
	dirs, _ := filepath.Glob("/sys/class/power_supply/*")
	for _, d := range dirs {
		if readPSUStr(d, "type") == "Mains" {
			if v, ok := readPSUFloat(d, "online"); ok && v > 0 {
				return true
			}
		}
	}
	return false
}

func (s *service) Battery() (Battery, error) {
	dir := findBatteryDir()
	if dir == "" {
		return Battery{Present: false, ACOnline: acOnline(), MinutesLeft: -1}, nil
	}
	b := Battery{Present: true, ACOnline: acOnline(), MinutesLeft: -1}
	status := strings.ToLower(readPSUStr(dir, "status"))
	b.Charging = status == "charging"
	if v, ok := readPSUFloat(dir, "voltage_now"); ok {
		b.VoltageV = v / 1e6
	}
	if v, ok := readPSUFloat(dir, "cycle_count"); ok {
		b.Cycles = int(v)
	}
	// Prefer energy_* (µWh) when present; otherwise convert charge_* (µAh) * voltage_min_design (or voltage_now).
	eNow, hasENow := readPSUFloat(dir, "energy_now")
	eFull, hasEFull := readPSUFloat(dir, "energy_full")
	eDes, hasEDes := readPSUFloat(dir, "energy_full_design")
	pNow, hasPNow := readPSUFloat(dir, "power_now")

	if !hasEFull {
		vRef := b.VoltageV
		if vmin, ok := readPSUFloat(dir, "voltage_min_design"); ok && vmin > 0 {
			vRef = vmin / 1e6
		}
		if vRef <= 0 {
			vRef = 15.4
		}
		if cNow, ok := readPSUFloat(dir, "charge_now"); ok {
			eNow, hasENow = cNow*vRef, true
		}
		if cFull, ok := readPSUFloat(dir, "charge_full"); ok {
			eFull, hasEFull = cFull*vRef, true
		}
		if cDes, ok := readPSUFloat(dir, "charge_full_design"); ok {
			eDes, hasEDes = cDes*vRef, true
		}
		if !hasPNow {
			if iNow, ok := readPSUFloat(dir, "current_now"); ok {
				vCur := b.VoltageV
				if vCur <= 0 {
					vCur = vRef
				}
				pNow, hasPNow = iNow*vCur, true
			}
		}
	}

	if hasENow {
		b.RemainingWh = eNow / 1e6
	}
	if hasEFull {
		b.FullWh = eFull / 1e6
	}
	if hasEDes && eDes > 0 {
		b.DesignWh = eDes / 1e6
		if b.FullWh > 0 {
			b.HealthPct = b.FullWh / b.DesignWh * 100
		}
	}
	if pct, ok := readPSUFloat(dir, "capacity"); ok {
		b.Percent = pct
	}
	if b.FullWh > 0 && b.RemainingWh > 0 {
		b.Percent = b.RemainingWh / b.FullWh * 100
	}
	if hasPNow && pNow != 0 {
		w := pNow / 1e6
		if w < 0 {
			w = -w
		}
		switch status {
		case "charging":
			b.RateW = w
			if b.FullWh > b.RemainingWh {
				b.MinutesLeft = int((b.FullWh - b.RemainingWh) / w * 60)
			}
		case "discharging":
			b.RateW = -w
			if b.RemainingWh > 0 {
				b.MinutesLeft = int(b.RemainingWh / w * 60)
			}
		}
	}
	return b, nil
}

func readBattery() (battery, error) {
	dir := findBatteryDir()
	if dir == "" {
		return battery{}, errors.New("no battery found in /sys/class/power_supply")
	}
	var s service
	b, err := s.Battery()
	if err != nil {
		return battery{}, err
	}
	if b.DesignWh <= 0 || b.FullWh <= 0 {
		return battery{}, errors.New("battery design capacity unavailable")
	}
	return battery{Design: int(b.DesignWh * 1000), Full: int(b.FullWh * 1000), Cycles: b.Cycles}, nil
}
