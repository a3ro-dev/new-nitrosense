package core

import (
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"time"
)

// root\WMI BatteryStatus has the live charge and discharge rate; Win32_Battery the percentage.
// Both work without admin. Design capacity is not in WMI here, see designCapacity.
const batteryScript = `$ErrorActionPreference='SilentlyContinue'
$s=Get-CimInstance -Namespace root\wmi -ClassName BatteryStatus|Select-Object -First 1
$f=Get-CimInstance -Namespace root\wmi -ClassName BatteryFullChargedCapacity|Select-Object -First 1
$c=Get-CimInstance -Namespace root\wmi -ClassName BatteryCycleCount|Select-Object -First 1
$w=Get-CimInstance Win32_Battery|Select-Object -First 1
[pscustomobject]@{remaining=$s.RemainingCapacity;charge=$s.ChargeRate;discharge=$s.DischargeRate;voltage=$s.Voltage;online=$s.PowerOnline;charging=$s.Charging;full=$f.FullChargedCapacity;cycles=$c.CycleCount;pct=$w.EstimatedChargeRemaining}|ConvertTo-Json -Compress`

type batteryJSON struct {
	Remaining, Charge, Discharge, Voltage, Full float64 // mWh, mW, mW, mV, mWh
	Online, Charging                            bool
	Cycles                                      int
	Pct                                         float64
}

// parseBattery turns the script's JSON into a Battery. designMWh is 0 while unknown.
func parseBattery(out string, designMWh int) (Battery, error) {
	var j batteryJSON
	if err := json.Unmarshal([]byte(strings.TrimSpace(out)), &j); err != nil {
		return Battery{}, fmt.Errorf("reading battery: %w", err)
	}
	b := Battery{Present: j.Full > 0 || j.Pct > 0, ACOnline: j.Online, Charging: j.Charging, VoltageV: j.Voltage / 1000,
		RemainingWh: j.Remaining / 1000, FullWh: j.Full / 1000, Cycles: j.Cycles, MinutesLeft: -1}
	if !b.Present {
		return b, nil
	}
	b.Percent = j.Pct
	if j.Full > 0 && j.Remaining > 0 {
		b.Percent = j.Remaining / j.Full * 100
	}
	switch {
	case j.Charging && j.Charge > 0:
		b.RateW = j.Charge / 1000
		if j.Full > j.Remaining {
			b.MinutesLeft = int((j.Full - j.Remaining) / j.Charge * 60)
		}
	case j.Discharge > 0:
		b.RateW = -j.Discharge / 1000
		b.MinutesLeft = int(j.Remaining / j.Discharge * 60)
	}
	if designMWh > 0 {
		b.DesignWh = float64(designMWh) / 1000
		b.HealthPct = j.Full / float64(designMWh) * 100
	}
	return b, nil
}

type batteryCache struct {
	mu       sync.Mutex
	design   int
	tried    time.Time
	fetching bool
}

// designCapacity returns the new-battery capacity in mWh from `powercfg /batteryreport`, which takes a
// few seconds, so it runs once in the background (retried hourly if it fails) and Battery reports 0 until then.
func (s *service) designCapacity() int {
	c := &s.bat
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.design == 0 && !c.fetching && time.Since(c.tried) > time.Hour {
		c.fetching, c.tried = true, time.Now()
		go func() {
			b, err := readBattery()
			c.mu.Lock()
			c.fetching = false
			if err == nil {
				c.design = b.Design
			}
			c.mu.Unlock()
		}()
	}
	return c.design
}

func (s *service) Battery() (Battery, error) {
	out, err := powershell(20*time.Second, batteryScript)
	if err != nil {
		return Battery{}, fmt.Errorf("reading battery: %w", err)
	}
	return parseBattery(out, s.designCapacity())
}
