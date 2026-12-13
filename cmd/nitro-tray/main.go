// nitro-tray: system-tray front end for Nitro fan control.
// Tooltip shows live temps and RPM; the menu switches fan modes.
package main

import (
	"fmt"
	"os"
	"runtime"
	"time"

	"fyne.io/systray"
	"github.com/a3ro-dev/new-nitrosense/internal/core"
)

type mode struct {
	label string
	fan   string
	pct   int
	item  *systray.MenuItem
}

var svc core.Service

func main() {
	var err error
	svc, err = core.New("")
	if err != nil {
		fmt.Fprintln(os.Stderr, "nitro-tray:", err)
		os.Exit(1)
	}
	systray.Run(onReady, onExit)
}

// onExit restores EC Auto (including from fixed Max/Custom modes) and closes the service.
func onExit() {
	if svc != nil {
		_ = svc.SetFanMode(core.FanAuto, 0, 0)
		_ = svc.Close()
	}
}

func onReady() {
	if runtime.GOOS == "linux" {
		systray.SetIcon(iconPNG)
	} else {
		systray.SetIcon(icon())
	}
	systray.SetTooltip("NitroSense tray")
	modes := []*mode{
		{label: "Auto", fan: core.FanAuto},
		{label: "Max", fan: core.FanMax},
		{label: "Curve", fan: core.FanCurve},
	}
	for _, p := range []int{30, 50, 70, 100} {
		modes = append(modes, &mode{label: fmt.Sprintf("Custom %d%%", p), fan: core.FanCustom, pct: p})
	}
	picked := make(chan *mode)
	for _, m := range modes {
		m.item = systray.AddMenuItemCheckbox(m.label, "", false)
		go func() {
			for range m.item.ClickedCh {
				picked <- m
			}
		}()
		if m.fan == core.FanCurve {
			systray.AddSeparator()
		}
	}
	systray.AddSeparator()
	quit := systray.AddMenuItem("Quit", "restores EC auto mode")

	go func() {
		cur := modes[2] // curve is the default: EC auto stops the fans at idle
		refresh := func() {
			s, err := svc.Snapshot()
			if err != nil {
				systray.SetTooltip("Hardware backend unreachable")
				return
			}
			label := s.FanMode
			if s.FanPct > 0 {
				label = fmt.Sprintf("%s %d%%", s.FanMode, s.FanPct)
			}
			cpu := "n/a"
			if s.CPUTempValid {
				cpu = fmt.Sprintf("%.0f°C", s.CPUTemp)
			}
			// Windows tooltips cap at 127 chars.
			systray.SetTooltip(fmt.Sprintf("%s | CPU %s %d rpm | GPU %.0f°C %d rpm | SYS %.0f°C",
				label, cpu, s.CPUFanRPM, s.GPUTemp, s.GPUFanRPM, s.SysTemp))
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
			if err := svc.SetFanMode(cur.fan, cur.pct, cur.pct); err != nil {
				systray.SetTooltip("set failed: " + err.Error())
				return
			}
			refresh()
		}
		pick(cur)
		tick := time.NewTicker(2 * time.Second)
		defer tick.Stop()
		for {
			select {
			case m := <-picked:
				pick(m)
			case <-tick.C:
				refresh()
			case <-quit.ClickedCh:
				systray.Quit()
				return
			}
		}
	}()
}
