//go:build linux

package core

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"

	"github.com/a3ro-dev/new-nitrosense/internal/ades"
)

type linuxBackend struct {
	hwmonDir string

	mu        sync.Mutex
	prevIdle  uint64
	prevTotal uint64
	hasCPU    bool
}

func findAcerHwmon() string {
	dirs, _ := filepath.Glob("/sys/class/hwmon/hwmon*")
	for _, d := range dirs {
		b, err := os.ReadFile(filepath.Join(d, "name"))
		if err == nil && strings.TrimSpace(string(b)) == "acer" {
			return d
		}
	}
	return ""
}

func newLinuxBackend() (backend, error) {
	dir := findAcerHwmon()
	if dir == "" {
		return nil, errors.New("acer hwmon device not found; load acer_wmi with predator_v4=1 force_caps=0x1C26 (or run scripts/install-linux.sh)")
	}
	if _, err := os.Stat(filepath.Join(dir, "pwm1_enable")); err != nil {
		return nil, fmt.Errorf("acer fan control (%s/pwm1_enable) missing; load acer_wmi with predator_v4=1 force_caps=0x1C26", dir)
	}
	return &linuxBackend{hwmonDir: dir}, nil
}

func (b *linuxBackend) close() {}

func readSysfsInt(path string) (int, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return 0, err
	}
	return strconv.Atoi(strings.TrimSpace(string(raw)))
}

func (b *linuxBackend) read() (reading, error) {
	cpuTemp, err := readSysfsInt(filepath.Join(b.hwmonDir, "temp1_input"))
	if err != nil {
		return reading{}, fmt.Errorf("reading %s: %w", b.hwmonDir, err)
	}
	gpuTemp, _ := readSysfsInt(filepath.Join(b.hwmonDir, "temp2_input"))
	sysTemp, _ := readSysfsInt(filepath.Join(b.hwmonDir, "temp3_input"))
	cpuRPM, _ := readSysfsInt(filepath.Join(b.hwmonDir, "fan1_input"))
	gpuRPM, _ := readSysfsInt(filepath.Join(b.hwmonDir, "fan2_input"))

	mode := ades.FanMode(-1)
	if en, err := readSysfsInt(filepath.Join(b.hwmonDir, "pwm1_enable")); err == nil {
		switch en {
		case 2:
			mode = ades.FanAuto
		case 0:
			mode = ades.FanMax
		case 1:
			mode = ades.FanCustom
		}
	}
	var pct int
	if mode == ades.FanCustom {
		if pwm, err := readSysfsInt(filepath.Join(b.hwmonDir, "pwm1")); err == nil {
			pct = (pwm * 100) / 255
		}
	}

	cpuUse, ramUse := b.readUsage()
	op := ""
	if p, err := currentLinuxProfile(); err == nil {
		op = p
	}
	return reading{
		CPUTemp:   float64(cpuTemp) / 1000.0,
		GPUTemp:   float64(gpuTemp) / 1000.0,
		SysTemp:   float64(sysTemp) / 1000.0,
		CPUFanRPM: cpuRPM,
		GPUFanRPM: gpuRPM,
		Mode:      mode,
		CPUPct:    pct,
		CPUUsage:  cpuUse,
		RAMUsage:  ramUse,
		HaveUsage: true,
		OpMode:    op,
	}, nil
}

// pctToPWM converts 0..100% into 0..255 so that acer_wmi's `(val * 100) / 255` recovers pct exactly.
func pctToPWM(pct int) int {
	if pct <= 0 {
		return 0
	}
	if pct >= 100 {
		return 255
	}
	return (pct*255 + 99) / 100
}

func writeSysfs(path, val string) error {
	if err := os.WriteFile(path, []byte(val+"\n"), 0o644); err != nil {
		if os.IsPermission(err) {
			return fmt.Errorf("permission denied writing %s (install udev rule via scripts/install-linux.sh or run with sudo)", path)
		}
		return err
	}
	return nil
}

func (b *linuxBackend) setFans(mode ades.FanMode, cpu, gpu int) error {
	en := "2"
	switch mode {
	case ades.FanAuto:
		en = "2"
	case ades.FanMax:
		en = "0"
	case ades.FanCustom:
		en = "1"
	default:
		return fmt.Errorf("unsupported fan mode %d", mode)
	}
	if err := writeSysfs(filepath.Join(b.hwmonDir, "pwm1_enable"), en); err != nil {
		return err
	}
	// Some single-fan models omit pwm2; ignore missing pwm2 but report permission/I/O errors.
	if _, err := os.Stat(filepath.Join(b.hwmonDir, "pwm2_enable")); err == nil {
		if err := writeSysfs(filepath.Join(b.hwmonDir, "pwm2_enable"), en); err != nil {
			return err
		}
	}
	if mode != ades.FanCustom {
		return nil
	}
	if err := writeSysfs(filepath.Join(b.hwmonDir, "pwm1"), strconv.Itoa(pctToPWM(cpu))); err != nil {
		return err
	}
	if _, err := os.Stat(filepath.Join(b.hwmonDir, "pwm2")); err == nil {
		if err := writeSysfs(filepath.Join(b.hwmonDir, "pwm2"), strconv.Itoa(pctToPWM(gpu))); err != nil {
			return err
		}
	}
	return nil
}

func (b *linuxBackend) readUsage() (cpuPct, ramPct float64) {
	if raw, err := os.ReadFile("/proc/stat"); err == nil {
		for _, line := range strings.Split(string(raw), "\n") {
			if !strings.HasPrefix(line, "cpu ") {
				continue
			}
			fields := strings.Fields(line)[1:]
			var total, idle uint64
			for i, f := range fields {
				v, _ := strconv.ParseUint(f, 10, 64)
				total += v
				if i == 3 || i == 4 { // idle + iowait
					idle += v
				}
			}
			b.mu.Lock()
			if b.hasCPU && total > b.prevTotal {
				dt := float64(total - b.prevTotal)
				di := float64(idle - b.prevIdle)
				cpuPct = max(0, min(100, (1.0-di/dt)*100.0))
			}
			b.prevIdle, b.prevTotal, b.hasCPU = idle, total, true
			b.mu.Unlock()
			break
		}
	}
	if raw, err := os.ReadFile("/proc/meminfo"); err == nil {
		var total, avail float64
		for _, line := range strings.Split(string(raw), "\n") {
			f := strings.Fields(line)
			if len(f) < 2 {
				continue
			}
			v, _ := strconv.ParseFloat(f[1], 64)
			switch f[0] {
			case "MemTotal:":
				total = v
			case "MemAvailable:":
				avail = v
			}
		}
		if total > 0 {
			ramPct = max(0, min(100, (total-avail)/total*100.0))
		}
	}
	return cpuPct, ramPct
}
