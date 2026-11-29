// nitro: a tiny NitroSense replacement CLI.
package main

import (
	"fmt"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"time"

	"github.com/a3ro-dev/new-nitrosense/internal/ades"
	"github.com/a3ro-dev/new-nitrosense/internal/curve"
)

const usage = `usage: nitro [--backend wmi|ades] <command>   (default ades; wmi needs an elevated terminal)
  nitro status                 temps, fan RPM, fan mode
  nitro watch                  status every 2s
  nitro fan auto|max           EC modes (auto stops fans at idle)
  nitro fan custom CPU% [GPU%] fixed speed
  nitro curve                  software curve with a 25% floor (Ctrl+C restores auto)`

func main() {
	name, args := splitBackend(os.Args[1:])
	c, err := newBackend(name)
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
	if len(args) == 0 {
		args = []string{"status"}
	}
	switch args[0] {
	case "status":
		err = status(c)
	case "watch":
		for err == nil {
			err = status(c)
			time.Sleep(2 * time.Second)
		}
	case "fan":
		err = fan(c, args[1:])
	case "curve":
		err = runCurve(c)
	default:
		fmt.Println(usage)
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

// splitBackend pulls --backend X / --backend=X out of args (anywhere) and defaults to ades.
func splitBackend(in []string) (string, []string) {
	name, out := "ades", []string{}
	for i := 0; i < len(in); i++ {
		switch a := in[i]; {
		case a == "--backend" && i+1 < len(in):
			name = in[i+1]
			i++
		case strings.HasPrefix(a, "--backend="):
			name = strings.TrimPrefix(a, "--backend=")
		default:
			out = append(out, a)
		}
	}
	return name, out
}

func status(c backend) error {
	m, err := c.read()
	if err != nil {
		return err
	}
	fmt.Printf("%s  CPU %3.0f°C %5d rpm | GPU %3.0f°C %5d rpm | SYS %3.0f°C | mode %s\n",
		time.Now().Format("15:04:05"), m.CPUTemp, m.CPUFanRPM, m.GPUTemp, m.GPUFanRPM, m.SysTemp, modeName(m.Mode))
	return nil
}

func modeName(m ades.FanMode) string {
	if m < 0 || m > 2 { // the wmi backend maps an unknown EC mode 0 to -1
		return fmt.Sprintf("unknown(%d)", m)
	}
	return [...]string{"auto", "max", "custom"}[m]
}

func fan(c backend, a []string) error {
	if len(a) == 0 {
		return fmt.Errorf("fan needs auto|max|custom")
	}
	switch a[0] {
	case "auto":
		return c.setFans(ades.FanAuto, 50, 50)
	case "max":
		return c.setFans(ades.FanMax, 100, 100)
	case "custom":
		if len(a) < 2 {
			return fmt.Errorf("fan custom needs CPU%%")
		}
		cpu, err := pct(a[1])
		if err != nil {
			return err
		}
		gpu := cpu
		if len(a) > 2 {
			if gpu, err = pct(a[2]); err != nil {
				return err
			}
		}
		return c.setFans(ades.FanCustom, cpu, gpu)
	}
	return fmt.Errorf("unknown fan mode %q", a[0])
}

func pct(s string) (int, error) {
	n, err := strconv.Atoi(s)
	if err != nil || n < 0 || n > 100 {
		return 0, fmt.Errorf("percent must be 0-100, got %q", s)
	}
	return n, nil
}

func runCurve(c backend) error {
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt)
	defer c.setFans(ades.FanAuto, 50, 50) // hand control back to the EC on exit
	cur := -1
	for {
		m, err := c.read()
		if err != nil {
			return err
		}
		// CPU_TEMPERATURE from the service is stuck at 25 on the ANV15-51, so take the hottest sensor.
		t := max(m.CPUTemp, m.GPUTemp, m.SysTemp)
		if next := curve.Hysteresis(cur, curve.Pct(curve.Default, t), 5); next != cur {
			if err := c.setFans(ades.FanCustom, next, next); err != nil {
				return err
			}
			cur = next
		}
		fmt.Printf("%s  hottest %3.0f°C -> %3d%%  (CPU %d / GPU %d rpm)\n",
			time.Now().Format("15:04:05"), t, cur, m.CPUFanRPM, m.GPUFanRPM)
		select {
		case <-stop:
			return nil
		case <-time.After(2 * time.Second):
		}
	}
}
