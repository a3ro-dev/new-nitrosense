//go:build !linux

package core

import (
	"fmt"
	"time"
)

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
