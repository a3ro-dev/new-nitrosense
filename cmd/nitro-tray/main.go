// nitro-tray: system-tray front end for the NitroSense fan page.
// Tooltip shows live temps and RPM; the menu switches fan modes.
package main

import (
	"fmt"
	"time"

	"fyne.io/systray"
	"github.com/a3ro-dev/new-nitrosense/internal/ades"
	"github.com/a3ro-dev/new-nitrosense/internal/curve"
)

type mode struct {
	label string
	fan   ades.FanMode
	pct   int  // fixed percent (ignored by the EC for auto/max)
	curve bool // pct comes from the software curve instead
	item  *systray.MenuItem
}

type setting struct {
	fan ades.FanMode
	pct int
}

var c = ades.New()

func main() { systray.Run(onReady, onExit) }

// onExit hands control back to the EC so the fans never stay pinned at a custom speed.
func onExit() { c.SetFans(ades.FanAuto, 50, 50) }

func onReady() {
	systray.SetIcon(icon())
	systray.SetTooltip("NitroSense tray")
	modes := []*mode{
		{label: "Auto", fan: ades.FanAuto, pct: 50},
		{label: "Max", fan: ades.FanMax, pct: 100},
		{label: "Curve", fan: ades.FanCustom, curve: true},
	}
	for _, p := range []int{30, 50, 70, 100} {
		modes = append(modes, &mode{label: fmt.Sprintf("Custom %d%%", p), fan: ades.FanCustom, pct: p})
	}
	picked := make(chan *mode)
	for _, m := range modes {
		m.item = systray.AddMenuItemCheckbox(m.label, "", false)
		go func() {
			for range m.item.ClickedCh {
				picked <- m
			}
		}()
		if m.curve {
			systray.AddSeparator()
		}
	}
	systray.AddSeparator()
	quit := systray.AddMenuItem("Quit", "restores EC auto mode")

	go func() {
		cur := modes[2] // curve is the default: EC auto stops the fans at idle
		sent := setting{fan: -1}
		step := func() {
			m, err := c.Monitor()
			if err != nil {
				systray.SetTooltip("Acer service unreachable")
				return
			}
			want, label := setting{cur.fan, cur.pct}, cur.label
			if cur.curve {
				// CPU_TEMPERATURE from the service is stuck at 25 on the ANV15-51, so use the hottest sensor.
				hot, prev := max(m.CPUTemp, m.GPUTemp, m.SysTemp), -1
				if sent.fan == ades.FanCustom {
					prev = sent.pct
				}
				want.pct = curve.Hysteresis(prev, curve.Pct(curve.Default, hot), 5)
				label = fmt.Sprintf("Curve %d%%", want.pct)
			}
			if want != sent {
				if err := c.SetFans(want.fan, want.pct, want.pct); err != nil {
					label = "set failed"
				} else {
					sent = want
				}
			}
			// Windows tooltips cap at 127 chars.
			systray.SetTooltip(fmt.Sprintf("%s | CPU %.0f°C %d rpm | GPU %.0f°C %d rpm | SYS %.0f°C",
				label, m.CPUTemp, m.CPUFanRPM, m.GPUTemp, m.GPUFanRPM, m.SysTemp))
		}
		pick := func(m *mode) {
			cur = m
			for _, o := range modes {
				if o == m {
					o.item.Check()
				} else {
					o.item.Uncheck()
				}
			}
			step()
		}
		pick(cur)
		tick := time.NewTicker(2 * time.Second)
		defer tick.Stop()
		for {
			select {
			case m := <-picked:
				pick(m)
			case <-tick.C:
				step()
			case <-quit.ClickedCh:
				systray.Quit() // onExit restores auto once this loop is no longer touching the fans
				return
			}
		}
	}()
}
