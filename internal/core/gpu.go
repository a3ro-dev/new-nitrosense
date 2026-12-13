package core

import (
	"encoding/csv"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

const (
	dstateD3 = 4 // PowerDeviceD3
	smiTime  = 15 * time.Second
)

// smiPath finds nvidia-smi, which is not always on PATH for a GUI process.
func smiPath() (string, error) {
	if p, err := exec.LookPath("nvidia-smi"); err == nil {
		return p, nil
	}
	for _, p := range []string{`C:\Windows\System32\nvidia-smi.exe`, `C:\Program Files\NVIDIA Corporation\NVSMI\nvidia-smi.exe`} {
		if _, err := os.Stat(p); err == nil {
			return p, nil
		}
	}
	return "", errors.New("nvidia-smi not found (is the NVIDIA driver installed?)")
}

const gpuQueryFields = "name,driver_version,temperature.gpu,power.draw,enforced.power.limit,power.min_limit,power.max_limit," +
	"clocks.gr,clocks.mem,utilization.gpu,memory.used,memory.total,pstate,clocks_throttle_reasons.active,power.limit"

// throttleBits are NVML's clocksEventReason bitmask values.
var throttleBits = []struct {
	bit  uint64
	name string
}{
	{0x1, "gpu_idle"}, {0x2, "applications_clocks_setting"}, {0x4, "sw_power_cap"}, {0x8, "hw_slowdown"},
	{0x10, "sync_boost"}, {0x20, "sw_thermal_slowdown"}, {0x40, "hw_thermal_slowdown"},
	{0x80, "hw_power_brake_slowdown"}, {0x100, "display_clock_setting"},
}

func throttleReasons(mask uint64) []string {
	r := []string{}
	for _, b := range throttleBits {
		if mask&b.bit != 0 {
			r = append(r, b.name)
		}
	}
	return r
}

// num parses nvidia-smi numbers; "[N/A]" and friends become 0.
func num(s string) float64 {
	f, _ := strconv.ParseFloat(strings.TrimSpace(s), 64)
	return f
}

func parseGPUQuery(out string) (GPUStatus, error) {
	r := csv.NewReader(strings.NewReader(strings.TrimSpace(out)))
	r.TrimLeadingSpace = true
	rec, err := r.Read()
	if err != nil || len(rec) < 15 {
		return GPUStatus{}, fmt.Errorf("unexpected nvidia-smi output %q", strings.TrimSpace(out))
	}
	mask, _ := strconv.ParseUint(strings.TrimPrefix(strings.TrimSpace(rec[13]), "0x"), 16, 64)
	g := GPUStatus{Name: rec[0], Driver: rec[1], Awake: true, TempC: num(rec[2]), PowerW: num(rec[3]), PowerLimitW: num(rec[4]),
		MinLimitW: num(rec[5]), MaxLimitW: num(rec[6]), CoreMHz: int(num(rec[7])), MemMHz: int(num(rec[8])), UtilPct: num(rec[9]),
		VRAMUsedMB: int(num(rec[10])), VRAMTotalMB: int(num(rec[11])), PState: strings.TrimSpace(rec[12]), ThrottleReasons: throttleReasons(mask)}
	if g.PowerLimitW == 0 { // this laptop reports power.limit as [N/A] but has an enforced limit
		g.PowerLimitW = num(rec[14])
	}
	return g, nil
}

// procBase is the file name of a Windows or Unix path.
func procBase(p string) string {
	if i := strings.LastIndexAny(p, `\/`); i >= 0 {
		return p[i+1:]
	}
	return p
}

// parseProcs merges --query-compute-apps (pid, path, MiB) with `pmon` rows, which also list graphics (G) clients.
// WDDM hides per-process VRAM, so VRAMMB is usually 0.
func parseProcs(compute, pmon string) []GPUProcess {
	procs := []GPUProcess{}
	seen := map[int]bool{}
	cr := csv.NewReader(strings.NewReader(strings.TrimSpace(compute)))
	cr.TrimLeadingSpace = true
	cr.FieldsPerRecord = -1
	if recs, err := cr.ReadAll(); err == nil {
		for _, r := range recs {
			if len(r) < 3 {
				continue
			}
			if pid, err := strconv.Atoi(strings.TrimSpace(r[0])); err == nil && !seen[pid] {
				seen[pid] = true
				procs = append(procs, GPUProcess{PID: pid, Name: procBase(strings.TrimSpace(r[1])), VRAMMB: int(num(r[2]))})
			}
		}
	}
	for _, line := range strings.Split(pmon, "\n") {
		f := strings.Fields(line)
		if len(f) < 3 || strings.HasPrefix(f[0], "#") {
			continue
		}
		if pid, err := strconv.Atoi(f[1]); err == nil && !seen[pid] {
			seen[pid] = true
			name := ""
			if len(f) >= 10 {
				name = strings.Join(f[9:], " ")
			}
			procs = append(procs, GPUProcess{PID: pid, Name: name})
		}
	}
	return procs
}

// smiStatus queries the GPU (this wakes a sleeping dGPU).
func smiStatus() (GPUStatus, string, error) {
	smi, err := smiPath()
	if err != nil {
		return GPUStatus{}, "", err
	}
	out, err := run(smiTime, smi, "--query-gpu="+gpuQueryFields, "--format=csv,noheader,nounits")
	if err != nil {
		return GPUStatus{}, smi, fmt.Errorf("nvidia-smi: %w", err)
	}
	g, err := parseGPUQuery(out)
	return g, smi, err
}

func smiProcs(smi string) []GPUProcess {
	compute, _ := run(smiTime, smi, "--query-compute-apps=pid,process_name,used_memory", "--format=csv,noheader,nounits")
	pmon, _ := run(smiTime, smi, "pmon", "-c", "1")
	return parseProcs(compute, pmon)
}

// gpuModeSupported asks the service once whether this model has a MUX switch.
func (s *service) gpuModeSupported() bool {
	if s.ades == nil {
		return false
	}
	s.gpuMu.Lock()
	defer s.gpuMu.Unlock()
	if s.gpuMux == 0 {
		if ok, err := s.ades.SupportsGPUMode(); err != nil {
			return false // service unreachable: ask again next time
		} else if ok {
			s.gpuMux = 1
		} else {
			s.gpuMux = -1
		}
	}
	return s.gpuMux == 1
}

func (s *service) gpuModeName() string {
	if s.gpuModeSupported() {
		if m, err := s.ades.GPUMode(); err == nil && m != 0 {
			return "discrete"
		}
	}
	return "hybrid" // Optimus without a MUX: the iGPU always drives the panel
}

func (s *service) GPU() (GPUStatus, error) {
	dstate, name, pnpDriver, perr := gpuPnP()
	if perr != nil && name == "" {
		return GPUStatus{}, fmt.Errorf("no NVIDIA dGPU: %w", perr)
	}
	mode := s.gpuModeName()
	if perr == nil && dstate == dstateD3 {
		// Asleep: report from PnP only. nvidia-smi would wake the GPU and burn battery.
		s.gpuMu.Lock()
		drv := s.gpuDriver
		s.gpuMu.Unlock()
		if drv == "" {
			drv = pnpDriver
		}
		return GPUStatus{Name: name, Driver: drv, Awake: false, PState: "D3", ThrottleReasons: []string{}, Processes: []GPUProcess{}, GPUMode: mode}, nil
	}
	g, smi, err := smiStatus()
	if err != nil {
		return GPUStatus{}, err
	}
	s.gpuMu.Lock()
	s.gpuDriver = g.Driver
	s.gpuMu.Unlock()
	g.Processes = smiProcs(smi)
	g.GPUMode = mode
	return g, nil
}

// GPUAwake reads the PnP power state only, so it never wakes a sleeping dGPU.
func (s *service) GPUAwake() (bool, error) {
	d, _, _, err := gpuPnP()
	if err != nil {
		return false, err
	}
	return d != dstateD3, nil
}

// smiWrite runs one nvidia-smi write and turns its output into a clear error.
func smiWrite(args ...string) error {
	smi, err := smiPath()
	if err != nil {
		return err
	}
	out, err := run(smiTime, smi, args...)
	if err != nil {
		return fmt.Errorf("nvidia-smi %s: %w", strings.Join(args, " "), err)
	}
	if strings.Contains(strings.ToLower(out), "not supported") {
		return fmt.Errorf("nvidia-smi %s: %s", strings.Join(args, " "), strings.TrimSpace(out))
	}
	return nil
}

func (s *service) SetGPUPowerLimit(watts float64) error {
	if err := needAdmin("setting the GPU power limit"); err != nil {
		return err
	}
	g, _, err := smiStatus() // wakes the dGPU, which a write does anyway
	if err != nil {
		return err
	}
	if g.MaxLimitW > 0 && (watts < g.MinLimitW || watts > g.MaxLimitW) {
		return fmt.Errorf("power limit %.0f W outside this GPU's range %.0f-%.0f W", watts, g.MinLimitW, g.MaxLimitW)
	}
	return smiWrite("-pl", strconv.FormatFloat(watts, 'f', -1, 64))
}

func (s *service) LockGPUClocks(minMHz, maxMHz int) error {
	if minMHz <= 0 || maxMHz < minMHz {
		return fmt.Errorf("clock range %d-%d MHz is invalid", minMHz, maxMHz)
	}
	if err := needAdmin("locking GPU clocks"); err != nil {
		return err
	}
	return smiWrite("-lgc", fmt.Sprintf("%d,%d", minMHz, maxMHz))
}

func (s *service) ResetGPUClocks() error {
	if err := needAdmin("resetting GPU clocks"); err != nil {
		return err
	}
	return smiWrite("-rgc")
}

func (s *service) SetGPUMode(mode string) error {
	var v int
	switch mode {
	case "hybrid":
	case "discrete":
		v = 1
	default:
		return fmt.Errorf("GPU mode must be hybrid or discrete, got %q", mode)
	}
	if !s.gpuModeSupported() {
		return errors.New("this model has no switchable GPU mode (the service reports SUPPORT_GPU_MODE=0)")
	}
	return s.ades.SetGPUMode(v)
}

// protected processes are never killed, whatever their GPU use.
var protected = map[string]bool{
	"system": true, "csrss.exe": true, "wininit.exe": true, "winlogon.exe": true,
	"services.exe": true, "lsass.exe": true, "dwm.exe": true, "smss.exe": true,
	"systemd": true, "init": true, "xorg": true, "xwayland": true,
	"hyprland": true, "kwin_wayland": true, "gnome-shell": true, "sway": true,
}

func (s *service) KillGPUProcess(pid int) error {
	g, err := s.GPU()
	if err != nil {
		return err
	}
	if !g.Awake {
		return errors.New("the dGPU is asleep: nothing is using it")
	}
	for _, p := range g.Processes {
		if p.PID != pid {
			continue
		}
		if pid <= 4 || pid == os.Getpid() || protected[strings.ToLower(p.Name)] {
			return fmt.Errorf("refusing to kill %s (pid %d)", p.Name, pid)
		}
		proc, err := os.FindProcess(pid)
		if err != nil {
			return err
		}
		return proc.Kill()
	}
	return fmt.Errorf("pid %d is not using the dGPU", pid)
}
