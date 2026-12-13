//go:build linux

package core

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
)

func (s *service) Diagnose() ([]Check, error) {
	var cs []Check
	cs = append(cs, s.fanAndThermalChecks()...)
	cs = append(cs, s.gpuChecks()...)
	cs = append(cs, batteryChecks()...)
	cs = append(cs, linuxStorageChecks()...)
	cs = append(cs, linuxMemoryChecks())
	cs = append(cs, linuxDriverChecks()...)
	return cs, nil
}

func linuxStorageChecks() []Check {
	var cs []Check
	devs, _ := filepath.Glob("/sys/class/nvme/nvme*")
	for _, d := range devs {
		model := readTrim(filepath.Join(d, "model"))
		if model == "" {
			model = filepath.Base(d)
		}
		state := readTrim(filepath.Join(d, "state"))
		st := ok
		if state != "live" && state != "" {
			st = warn
		}
		cs = append(cs, chk("storage", model, st, "NVMe state: %s", state))
	}
	if len(devs) == 0 {
		cs = append(cs, chk("storage", "NVMe devices", skip, "none reported"))
	}
	var stat syscall.Statfs_t
	if err := syscall.Statfs("/", &stat); err == nil && stat.Blocks > 0 {
		freeBytes := float64(stat.Bavail) * float64(stat.Bsize)
		totalBytes := float64(stat.Blocks) * float64(stat.Bsize)
		freePct := 100 * freeBytes / totalBytes
		st := ok
		switch {
		case freePct < 5:
			st = fail
		case freePct < 10:
			st = warn
		}
		cs = append(cs, chk("storage", "Root filesystem space", st, "%.0f%% free (%.0f GB)", freePct, freeBytes/1e9))
	}
	return cs
}

func linuxMemoryChecks() Check {
	b, err := os.ReadFile("/proc/meminfo")
	if err != nil {
		return chk("memory", "RAM", skip, "not reported")
	}
	var totalKB, availKB float64
	for _, line := range strings.Split(string(b), "\n") {
		f := strings.Fields(line)
		if len(f) < 2 {
			continue
		}
		v, _ := strconv.ParseFloat(f[1], 64)
		switch f[0] {
		case "MemTotal:":
			totalKB = v
		case "MemAvailable:":
			availKB = v
		}
	}
	if totalKB == 0 {
		return chk("memory", "RAM", skip, "not reported")
	}
	free := 100 * availKB / totalKB
	st := ok
	if free < 10 {
		st = warn
	}
	return chk("memory", "RAM", st, "%.1f GB total, %.0f%% available", totalKB/1048576, free)
}

func linuxDriverChecks() []Check {
	var cs []Check
	hw := findAcerHwmon()
	if hw == "" {
		cs = append(cs, chk("drivers", "acer_wmi hwmon", fail, "not loaded; configure /etc/modprobe.d/acer-wmi.conf with predator_v4=1 force_caps=0x1C26"))
	} else {
		pwmPath := filepath.Join(hw, "pwm1_enable")
		if f, err := os.OpenFile(pwmPath, os.O_WRONLY, 0); err == nil {
			f.Close()
			cs = append(cs, chk("drivers", "acer_wmi fan control", ok, "%s writable", hw))
		} else if os.IsPermission(err) {
			cs = append(cs, chk("drivers", "acer_wmi fan control", warn, "%s needs write permission (install udev rule via scripts/install-linux.sh)", pwmPath))
		} else {
			cs = append(cs, chk("drivers", "acer_wmi fan control", warn, "%s missing (%v); pass force_caps=0x1C26 to acer_wmi", pwmPath, err))
		}
	}
	if choices, err := os.ReadFile(platformProfileChoicesPath); err != nil {
		cs = append(cs, chk("drivers", "ACPI platform_profile", warn, "unavailable; pass predator_v4=1 to acer_wmi"))
	} else if f, err := os.OpenFile(platformProfilePath, os.O_WRONLY, 0); err == nil {
		f.Close()
		cs = append(cs, chk("drivers", "ACPI platform_profile", ok, "writable (%s)", strings.TrimSpace(string(choices))))
	} else {
		cs = append(cs, chk("drivers", "ACPI platform_profile", warn, "readable (%s), needs udev write permission for unprivileged mode switching", strings.TrimSpace(string(choices))))
	}
	return cs
}
