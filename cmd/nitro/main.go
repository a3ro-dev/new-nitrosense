// nitro: a tiny NitroSense replacement CLI, on top of internal/core.
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"time"

	"github.com/a3ro-dev/new-nitrosense/internal/core"
	"github.com/a3ro-dev/new-nitrosense/internal/mcpserver"
)

const usage = `usage: nitro [--backend wmi|ades] <command>   (default ades; wmi needs an elevated terminal)
  nitro status                 temps, fan RPM, fan mode, operating mode
  nitro watch                  status every 2s
  nitro fan auto|max           EC modes (auto stops fans at idle)
  nitro fan custom CPU% [GPU%] fixed speed
  nitro curve                  software curve with a 25% floor (Ctrl+C restores auto)
  nitro smart                  curve + load feed-forward + temperature-trend pre-ramp
  nitro mode [NAME]            show or set the performance mode (whisper, eco, quiet, balanced, performance, ultimate)
  nitro gpu                    dGPU status as JSON (does not wake a sleeping GPU)
  nitro info                   device info as JSON
  nitro diagnose               health checks
  nitro mcp [--allow-write]    MCP server on stdio for AI agents (see docs/mcp.md)`

func main() {
	name, args := splitBackend(os.Args[1:])
	if len(args) == 0 {
		args = []string{"status"}
	}
	switch args[0] {
	case "status", "watch", "fan", "curve", "smart", "mode", "gpu", "info", "diagnose", "mcp":
	default:
		fmt.Println(usage)
		os.Exit(2)
	}
	svc, err := core.New(name)
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
	switch args[0] {
	case "status":
		err = status(svc)
	case "watch":
		for err == nil {
			err = status(svc)
			time.Sleep(2 * time.Second)
		}
	case "fan":
		err = fan(svc, args[1:])
	case "curve":
		err = runController(svc, core.FanCurve)
	case "smart":
		err = runController(svc, core.FanSmart)
	case "mode":
		err = opMode(svc, args[1:])
	case "gpu":
		err = printJSON(svc.GPU())
	case "info":
		err = printJSON(svc.DeviceInfo())
	case "diagnose":
		err = diagnose(svc)
	case "mcp":
		err = mcpserver.Run(svc, len(args) > 1 && args[1] == "--allow-write")
	}
	svc.Close()
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

// splitBackend pulls --backend X / --backend=X out of args (anywhere) and defaults to ades.
func splitBackend(in []string) (string, []string) {
	name, out := core.BackendADES, []string{}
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

func status(s core.Service) error {
	m, err := s.Snapshot()
	if err != nil {
		return err
	}
	mode := m.FanMode
	if m.FanPct > 0 {
		mode = fmt.Sprintf("%s %d%%", mode, m.FanPct)
	}
	cpu := " n/a " // the EC's CPU temperature is a frozen 25°C on this model; only show a real one
	if m.CPUTempValid {
		cpu = fmt.Sprintf("%3.0f°C", m.CPUTemp)
		if m.CPUPowerW > 0 {
			cpu += fmt.Sprintf(" %.1f W", m.CPUPowerW)
		}
	}
	fmt.Printf("%s  CPU %s %5d rpm | GPU %3.0f°C %5d rpm | SYS %3.0f°C | fan %s | op %s\n",
		m.Time.Format("15:04:05"), cpu, m.CPUFanRPM, m.GPUTemp, m.GPUFanRPM, m.SysTemp, mode, m.OperatingMode)
	return nil
}

func fan(s core.Service, a []string) error {
	if len(a) == 0 {
		return fmt.Errorf("fan needs auto|max|custom")
	}
	switch a[0] {
	case core.FanAuto, core.FanMax:
		return s.SetFanMode(a[0], 0, 0)
	case core.FanCustom:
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
		return s.SetFanMode(core.FanCustom, cpu, gpu)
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

// runController starts curve or smart and prints a line every 2s until Ctrl+C; Close then restores EC auto.
func runController(s core.Service, mode string) error {
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt)
	if err := s.SetFanMode(mode, 0, 0); err != nil {
		return err
	}
	for {
		if err := status(s); err != nil {
			return err
		}
		select {
		case <-stop:
			return nil // main calls Close, which hands the fans back to the EC
		case <-time.After(2 * time.Second):
		}
	}
}

func opMode(s core.Service, a []string) error {
	modes, err := s.OperatingModes()
	if err != nil {
		return err
	}
	if len(a) == 0 {
		m, err := s.Snapshot()
		if err != nil {
			return err
		}
		fmt.Printf("current: %s   supported: %s\n", m.OperatingMode, strings.Join(modes, ", "))
		return nil
	}
	return s.SetOperatingMode(a[0])
}

func printJSON(v any, err error) error {
	if err != nil {
		return err
	}
	b, _ := json.MarshalIndent(v, "", "  ")
	fmt.Println(string(b))
	return nil
}

func diagnose(s core.Service) error {
	cs, err := s.Diagnose()
	if err != nil {
		return err
	}
	for _, c := range cs {
		fmt.Printf("%-5s %-14s %-22s %s\n", strings.ToUpper(c.Status), c.Area, c.Name, c.Detail)
	}
	return nil
}
