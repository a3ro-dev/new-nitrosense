//go:build linux

package core

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// parseCPUList parses Linux CPU range lists like "0-1,4-5" or "0-11".
func parseCPUList(s string) []int {
	var out []int
	for _, part := range strings.Split(strings.TrimSpace(s), ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		if a, b, ok := strings.Cut(part, "-"); ok {
			lo, err1 := strconv.Atoi(a)
			hi, err2 := strconv.Atoi(b)
			if err1 == nil && err2 == nil {
				for i := lo; i <= hi; i++ {
					out = append(out, i)
				}
			}
			continue
		}
		if v, err := strconv.Atoi(part); err == nil {
			out = append(out, v)
		}
	}
	return out
}

func parseCacheSizeKB(s string) int {
	s = strings.TrimSpace(s)
	if strings.HasSuffix(s, "K") {
		v, _ := strconv.Atoi(strings.TrimSuffix(s, "K"))
		return v
	}
	if strings.HasSuffix(s, "M") {
		v, _ := strconv.Atoi(strings.TrimSuffix(s, "M"))
		return v * 1024
	}
	v, _ := strconv.Atoi(s)
	return v / 1024
}

var (
	topoOnce sync.Once
	topo     CPUTopology
	topoErr  error
)

func ReadCPUTopology() (CPUTopology, error) {
	topoOnce.Do(func() {
		cpus, _ := filepath.Glob("/sys/devices/system/cpu/cpu[0-9]*")
		if len(cpus) == 0 {
			topoErr = errors.New("no CPUs found in /sys/devices/system/cpu")
			return
		}
		type rawCore struct {
			logical []int
			maxFreq int
		}
		seen := map[string]bool{}
		var raw []rawCore
		maxSib, maxFreq := 0, 0
		for _, d := range cpus {
			idx, err := strconv.Atoi(strings.TrimPrefix(filepath.Base(d), "cpu"))
			if err != nil {
				continue
			}
			sibStr := readTrim(filepath.Join(d, "topology", "thread_siblings_list"))
			sibs := parseCPUList(sibStr)
			if len(sibs) == 0 {
				sibs = []int{idx}
			}
			sort.Ints(sibs)
			key := fmt.Sprint(sibs)
			if seen[key] {
				continue
			}
			seen[key] = true
			freq, _ := strconv.Atoi(readTrim(filepath.Join(d, "cpufreq", "cpuinfo_max_freq")))
			maxSib = max(maxSib, len(sibs))
			maxFreq = max(maxFreq, freq)
			raw = append(raw, rawCore{logical: sibs, maxFreq: freq})
		}
		for _, c := range raw {
			kind := "P"
			if (maxSib > 1 && len(c.logical) < maxSib) || (maxFreq > 0 && c.maxFreq > 0 && c.maxFreq < maxFreq) {
				kind = "E"
			}
			topo.Cores = append(topo.Cores, CPUCore{Kind: kind, Logical: c.logical})
			topo.Threads += len(c.logical)
		}
		sort.SliceStable(topo.Cores, func(i, j int) bool { return topo.Cores[i].Logical[0] < topo.Cores[j].Logical[0] })

		// Collect unique cache instances across CPUs (deduped by level, type, shared list).
		cacheSeen := map[string]bool{}
		for _, d := range cpus {
			idxs, _ := filepath.Glob(filepath.Join(d, "cache", "index*"))
			for _, id := range idxs {
				lvl, _ := strconv.Atoi(readTrim(filepath.Join(id, "level")))
				typ := strings.ToLower(readTrim(filepath.Join(id, "type")))
				shared := parseCPUList(readTrim(filepath.Join(id, "shared_cpu_list")))
				if lvl == 0 || len(shared) == 0 {
					continue
				}
				ck := fmt.Sprintf("%d:%s:%v", lvl, typ, shared)
				if cacheSeen[ck] {
					continue
				}
				cacheSeen[ck] = true
				ways, _ := strconv.Atoi(readTrim(filepath.Join(id, "ways_of_associativity")))
				line, _ := strconv.Atoi(readTrim(filepath.Join(id, "coherency_line_size")))
				sizeKB := parseCacheSizeKB(readTrim(filepath.Join(id, "size")))
				topo.Caches = append(topo.Caches, CPUCache{Level: lvl, Type: typ, SizeKB: sizeKB, Ways: ways, Line: line, Shared: shared})
			}
		}
		sort.Slice(topo.Caches, func(i, j int) bool {
			if topo.Caches[i].Level != topo.Caches[j].Level {
				return topo.Caches[i].Level < topo.Caches[j].Level
			}
			return topo.Caches[i].Shared[0] < topo.Caches[j].Shared[0]
		})
		topo.Name = linuxCPUModel()
	})
	return topo, topoErr
}

// ---- live per-core load (/proc/stat + cpufreq) ----

type cpuTick struct {
	idle, total uint64
}

type CPUMonitor struct {
	mu   sync.Mutex
	prev map[int]cpuTick
}

func NewCPUMonitor() (*CPUMonitor, error) {
	m := &CPUMonitor{prev: map[int]cpuTick{}}
	m.readStat()
	return m, nil
}

func (m *CPUMonitor) readStat() map[int]cpuTick {
	out := map[int]cpuTick{}
	b, err := os.ReadFile("/proc/stat")
	if err != nil {
		return out
	}
	for _, line := range strings.Split(string(b), "\n") {
		if !strings.HasPrefix(line, "cpu") || strings.HasPrefix(line, "cpu ") {
			continue
		}
		f := strings.Fields(line)
		idx, err := strconv.Atoi(strings.TrimPrefix(f[0], "cpu"))
		if err != nil {
			continue
		}
		var total, idle uint64
		for i, v := range f[1:] {
			n, _ := strconv.ParseUint(v, 10, 64)
			total += n
			if i == 3 || i == 4 {
				idle += n
			}
		}
		out[idx] = cpuTick{idle: idle, total: total}
	}
	return out
}

func (m *CPUMonitor) Read(threads int) (CPULive, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	cur := m.readStat()
	live := CPULive{Util: make([]float64, threads), MHz: make([]float64, threads)}
	for i := 0; i < threads; i++ {
		if c, ok := cur[i]; ok {
			if p, had := m.prev[i]; had && c.total > p.total {
				dt := float64(c.total - p.total)
				di := float64(c.idle - p.idle)
				live.Util[i] = max(0, min(100, (1.0-di/dt)*100.0))
			}
		}
		if khz, err := strconv.ParseFloat(readTrim(fmt.Sprintf("/sys/devices/system/cpu/cpu%d/cpufreq/scaling_cur_freq", i)), 64); err == nil {
			live.MHz[i] = khz / 1000.0
		}
	}
	m.prev = cur
	return live, nil
}

// ---- displays & panels ----

func drmOutputTech(connector string) string {
	switch {
	case strings.HasPrefix(connector, "eDP"):
		return "internal"
	case strings.HasPrefix(connector, "HDMI"):
		return "HDMI"
	case strings.HasPrefix(connector, "DP"):
		return "DisplayPort"
	case strings.HasPrefix(connector, "DVI"):
		return "DVI"
	case strings.HasPrefix(connector, "VGA"):
		return "VGA"
	}
	return "other"
}

var reHyprMode = regexp.MustCompile(`^(\d+)x(\d+)@([\d.]+)Hz$`)

type hyprMonitor struct {
	Name           string   `json:"name"`
	Description    string   `json:"description"`
	Make           string   `json:"make"`
	Model          string   `json:"model"`
	Serial         string   `json:"serial"`
	Width          int      `json:"width"`
	Height         int      `json:"height"`
	PhysicalWidth  int      `json:"physicalWidth"`
	PhysicalHeight int      `json:"physicalHeight"`
	RefreshRate    float64  `json:"refreshRate"`
	X              int      `json:"x"`
	Y              int      `json:"y"`
	Focused        bool     `json:"focused"`
	Scale          float64  `json:"scale"`
	CurrentFormat  string   `json:"currentFormat"`
	AvailableModes []string `json:"availableModes"`
}

func readHyprMonitors() ([]hyprMonitor, error) {
	out, err := run(3*time.Second, "hyprctl", "monitors", "-j")
	if err != nil {
		return nil, err
	}
	var ms []hyprMonitor
	if err := json.Unmarshal([]byte(out), &ms); err != nil {
		return nil, err
	}
	return ms, nil
}

func ReadDisplays() ([]Display, error) {
	if ms, err := readHyprMonitors(); err == nil && len(ms) > 0 {
		out := make([]Display, 0, len(ms))
		for i, m := range ms {
			hz := int(math.Round(m.RefreshRate))
			d := Display{
				Device:  m.Name,
				Adapter: drmAdapterForConnector(m.Name),
				Monitor: strings.TrimSpace(m.Description),
				Primary: i == 0 || m.Focused,
				Current: DisplayMode{W: m.Width, H: m.Height, Hz: hz},
				Bits:    24,
				PosX:    m.X,
				PosY:    m.Y,
			}
			if strings.Contains(m.CurrentFormat, "101010") {
				d.Bits = 30
			}
			seen := map[DisplayMode]bool{}
			for _, am := range m.AvailableModes {
				if sm := reHyprMode.FindStringSubmatch(am); sm != nil {
					w, _ := strconv.Atoi(sm[1])
					h, _ := strconv.Atoi(sm[2])
					rf, _ := strconv.ParseFloat(sm[3], 64)
					dm := DisplayMode{W: w, H: h, Hz: int(math.Round(rf))}
					if !seen[dm] && dm.Hz > 1 {
						seen[dm] = true
						d.Modes = append(d.Modes, dm)
						d.MaxHz = max(d.MaxHz, dm.Hz)
					}
				}
			}
			sortModes(d.Modes)
			out = append(out, d)
		}
		return out, nil
	}

	// Fallback: DRM sysfs connectors.
	conns, _ := filepath.Glob("/sys/class/drm/card*-*")
	var out []Display
	for _, c := range conns {
		if readTrim(filepath.Join(c, "status")) != "connected" {
			continue
		}
		base := filepath.Base(c)
		_, name, _ := strings.Cut(base, "-")
		modesRaw := readTrim(filepath.Join(c, "modes"))
		var modes []DisplayMode
		for _, line := range strings.Split(modesRaw, "\n") {
			wStr, hStr, ok := strings.Cut(strings.TrimSpace(line), "x")
			if !ok {
				continue
			}
			w, _ := strconv.Atoi(wStr)
			h, _ := strconv.Atoi(hStr)
			if w > 0 && h > 0 {
				modes = append(modes, DisplayMode{W: w, H: h, Hz: 60})
			}
		}
		cur := DisplayMode{}
		if len(modes) > 0 {
			cur = modes[0]
		}
		out = append(out, Display{
			Device:  name,
			Adapter: drmAdapterForConnector(name),
			Monitor: drmOutputTech(name),
			Primary: strings.HasPrefix(name, "eDP"),
			Current: cur,
			Bits:    24,
			Modes:   modes,
			MaxHz:   cur.Hz,
		})
	}
	if len(out) == 0 {
		return nil, errors.New("no active display found")
	}
	return out, nil
}

func sortModes(modes []DisplayMode) {
	sort.Slice(modes, func(i, j int) bool {
		x, y := modes[i], modes[j]
		if x.W*x.H != y.W*y.H {
			return x.W*x.H > y.W*y.H
		}
		return x.Hz > y.Hz
	})
}

func drmAdapterForConnector(conn string) string {
	matches, _ := filepath.Glob("/sys/class/drm/card*-" + conn)
	for _, m := range matches {
		card := strings.SplitN(filepath.Base(m), "-", 2)[0]
		vendor := readTrim(filepath.Join("/sys/class/drm", card, "device", "vendor"))
		switch vendor {
		case "0x8086":
			return "Intel Graphics"
		case "0x10de":
			return "NVIDIA Graphics"
		case "0x1002":
			return "AMD Graphics"
		}
	}
	return ""
}

func currentBrightness() int {
	dirs, _ := filepath.Glob("/sys/class/backlight/*")
	for _, d := range dirs {
		cur, err1 := strconv.ParseFloat(readTrim(filepath.Join(d, "actual_brightness")), 64)
		mx, err2 := strconv.ParseFloat(readTrim(filepath.Join(d, "max_brightness")), 64)
		if err1 == nil && err2 == nil && mx > 0 {
			return int(math.Round(cur / mx * 100))
		}
	}
	return -1
}

func ReadPanels() ([]Panel, error) {
	if ms, err := readHyprMonitors(); err == nil && len(ms) > 0 {
		ps := make([]Panel, 0, len(ms))
		bri := currentBrightness()
		for _, m := range ms {
			b := -1
			if strings.HasPrefix(m.Name, "eDP") {
				b = bri
			}
			name := strings.TrimSpace(m.Description)
			if name == "" {
				name = strings.TrimSpace(m.Make + " " + m.Model)
			}
			ps = append(ps, Panel{
				Name:       name,
				Maker:      m.Make,
				Product:    m.Model,
				Serial:     m.Serial,
				WidthCm:    m.PhysicalWidth / 10,
				HeightCm:   m.PhysicalHeight / 10,
				Connection: drmOutputTech(m.Name),
				Brightness: b,
			})
		}
		return ps, nil
	}
	conns, _ := filepath.Glob("/sys/class/drm/card*-*")
	var ps []Panel
	bri := currentBrightness()
	for _, c := range conns {
		if readTrim(filepath.Join(c, "status")) != "connected" {
			continue
		}
		_, name, _ := strings.Cut(filepath.Base(c), "-")
		b := -1
		if strings.HasPrefix(name, "eDP") {
			b = bri
		}
		ps = append(ps, Panel{Name: name, Connection: drmOutputTech(name), Brightness: b})
	}
	return ps, nil
}

func SetRefreshRate(device string, hz int) error {
	ms, err := readHyprMonitors()
	if err != nil {
		return fmt.Errorf("refresh rate switching requires Hyprland (hyprctl): %w", err)
	}
	for _, m := range ms {
		if m.Name != device {
			continue
		}
		scale := m.Scale
		if scale <= 0 {
			scale = 1
		}
		spec := fmt.Sprintf("%s,%dx%d@%d,%dx%d,%g", m.Name, m.Width, m.Height, hz, m.X, m.Y, scale)
		_, err := run(5*time.Second, "hyprctl", "keyword", "monitor", spec)
		return err
	}
	return fmt.Errorf("no display %s", device)
}

// ---- ports ----

func ReadPorts() ([]Port, error) {
	var ports []Port

	// USB controllers and attached devices.
	usbDevs, _ := filepath.Glob("/sys/bus/usb/devices/*")
	hubs := 0
	for _, d := range usbDevs {
		base := filepath.Base(d)
		if strings.Contains(base, ":") {
			continue // USB interface, not device
		}
		prod := readTrim(filepath.Join(d, "product"))
		vid := readTrim(filepath.Join(d, "idVendor"))
		pid := readTrim(filepath.Join(d, "idProduct"))
		if strings.HasPrefix(base, "usb") {
			hubs++
			if prod != "" {
				ports = append(ports, Port{Group: "usb", Name: prod, Status: "ok", Detail: base})
			}
			continue
		}
		if vid != "" && pid != "" {
			if strings.Contains(strings.ToLower(prod), "hub") {
				hubs++
			}
			name := prod
			if name == "" {
				name = fmt.Sprintf("USB %s:%s", vid, pid)
			}
			ports = append(ports, Port{Group: "usb-device", Name: name, Status: "ok", Detail: vid + ":" + pid})
		}
	}
	if hubs > 0 {
		ports = append(ports, Port{Group: "usb", Name: "Root hubs", Status: "ok", Detail: strconv.Itoa(hubs)})
	}

	// USB Type-C ports.
	typecs, _ := filepath.Glob("/sys/class/typec/port*")
	for _, tc := range typecs {
		name := filepath.Base(tc)
		role := readTrim(filepath.Join(tc, "power_role"))
		if role == "" {
			role = readTrim(filepath.Join(tc, "data_role"))
		}
		ports = append(ports, Port{Group: "type-c", Name: "Type-C " + name, Status: "ok", Detail: role})
	}

	// Network interfaces (exclude lo / virtual).
	nets, _ := filepath.Glob("/sys/class/net/*")
	for _, n := range nets {
		if _, err := os.Stat(filepath.Join(n, "device")); err != nil {
			continue
		}
		name := filepath.Base(n)
		oper := readTrim(filepath.Join(n, "operstate"))
		mac := readTrim(filepath.Join(n, "address"))
		st := "idle"
		if oper == "up" {
			st = "ok"
		}
		detail := name + " · " + mac
		if speed := readTrim(filepath.Join(n, "speed")); speed != "" && speed != "-1" && st == "ok" {
			detail = name + " · " + speed + " Mbps · " + mac
		}
		ports = append(ports, Port{Group: "network", Name: name, Status: st, Detail: detail})
	}

	// Connected display outputs.
	conns, _ := filepath.Glob("/sys/class/drm/card*-*")
	for _, c := range conns {
		if readTrim(filepath.Join(c, "status")) != "connected" {
			continue
		}
		_, name, _ := strings.Cut(filepath.Base(c), "-")
		tech := drmOutputTech(name)
		if tech == "internal" {
			tech = "Built-in panel"
		}
		ports = append(ports, Port{Group: "display", Name: tech, Status: "ok", Detail: name})
	}

	// Bluetooth adapters.
	bts, _ := filepath.Glob("/sys/class/bluetooth/hci*")
	for _, bt := range bts {
		name := readTrim(filepath.Join(bt, "name"))
		if name == "" {
			name = filepath.Base(bt)
		}
		ports = append(ports, Port{Group: "bluetooth", Name: name, Status: "ok", Detail: readTrim(filepath.Join(bt, "address"))})
	}

	// NVMe storage devices.
	for _, nv := range readNVMeHealth() {
		st := "ok"
		if nv.State != "live" && nv.State != "" {
			st = "warn"
		}
		if nv.HasSMART {
			switch {
			case len(nv.CriticalWarn) > 0 || nv.PercentUsed >= 90 || (nv.SpareThresh > 0 && nv.AvailSpare <= nv.SpareThresh):
				st = "fail"
			case nv.PercentUsed >= 70 || nv.MediaErrors > 0:
				st = "warn"
			}
		}
		ports = append(ports, Port{ID: nv.Device, Group: "storage", Name: nv.Model, Status: st, Detail: formatNVMePortDetail(nv)})
	}

	return ports, nil
}

// ---- audio (ALSA / PipeWire) ----

func ReadAudio() (AudioStatus, error) {
	var a AudioStatus
	if out, err := run(4*time.Second, "pactl", "-f", "json", "list", "sinks"); err == nil {
		var sinks []struct {
			Name        string `json:"name"`
			Description string `json:"description"`
			State       string `json:"state"`
		}
		if json.Unmarshal([]byte(out), &sinks) == nil {
			for _, sk := range sinks {
				name := sk.Description
				if name == "" {
					name = sk.Name
				}
				st := "ok"
				if strings.EqualFold(sk.State, "SUSPENDED") {
					st = "idle"
				}
				a.Endpoints = append(a.Endpoints, AudioEndpoint{Name: name, Kind: "render", Status: st})
			}
		}
	}
	if out, err := run(4*time.Second, "pactl", "-f", "json", "list", "sources"); err == nil {
		var srcs []struct {
			Name        string `json:"name"`
			Description string `json:"description"`
			State       string `json:"state"`
		}
		if json.Unmarshal([]byte(out), &srcs) == nil {
			for _, sc := range srcs {
				if strings.HasSuffix(sc.Name, ".monitor") {
					continue
				}
				name := sc.Description
				if name == "" {
					name = sc.Name
				}
				st := "ok"
				if strings.EqualFold(sc.State, "SUSPENDED") {
					st = "idle"
				}
				a.Endpoints = append(a.Endpoints, AudioEndpoint{Name: name, Kind: "capture", Status: st})
			}
		}
	}
	if cards, err := os.ReadFile("/proc/asound/cards"); err == nil && len(a.Endpoints) == 0 {
		for _, line := range strings.Split(string(cards), "\n") {
			line = strings.TrimSpace(line)
			if line != "" && line[0] >= '0' && line[0] <= '9' {
				a.Endpoints = append(a.Endpoints, AudioEndpoint{Name: line, Kind: "render", Status: "ok"})
			}
		}
	}
	if codecs, _ := filepath.Glob("/proc/asound/card*/codec#*"); len(codecs) > 0 {
		if b, err := os.ReadFile(codecs[0]); err == nil {
			if first, _, ok := strings.Cut(string(b), "\n"); ok {
				a.DTS.Codec = strings.TrimSpace(strings.TrimPrefix(first, "Codec:"))
			}
		}
	}
	return a, nil
}

func OpenDTS(string) error { return errors.New("DTS:X Ultra is only available on Windows") }
func RestoreAudio() error  { return errors.New("Intel SST driver restore is only available on Windows") }

// ---- live GPU load (sysfs, never wakes sleeping dGPU) ----

type GPULoad struct {
	Name        string             `json:"name"`
	Util        float64            `json:"util"`
	Engines     map[string]float64 `json:"engines"`
	SharedMB    float64            `json:"shared_mb"`
	DedicatedMB float64            `json:"dedicated_mb"`
}

func (m *CPUMonitor) ReadGPUs() []GPULoad {
	var out []GPULoad
	cards, _ := filepath.Glob("/sys/class/drm/card[0-9]*")
	for _, c := range cards {
		if strings.Contains(filepath.Base(c), "-") {
			continue
		}
		dev := filepath.Join(c, "device")
		vendor := readTrim(filepath.Join(dev, "vendor"))
		switch vendor {
		case "0x8086":
			g := GPULoad{Name: "Intel Graphics", Engines: map[string]float64{}}
			if cur, err := strconv.ParseFloat(readTrim(filepath.Join(c, "gt_act_freq_mhz")), 64); err == nil {
				if mx, err := strconv.ParseFloat(readTrim(filepath.Join(c, "gt_max_freq_mhz")), 64); err == nil && mx > 0 {
					g.Util = min(100, cur/mx*100)
				}
			}
			out = append(out, g)
		case "0x10de":
			ps := readTrim(filepath.Join(dev, "power_state"))
			slot := filepath.Base(func() string { p, _ := filepath.EvalSymlinks(dev); return p }())
			name := nvidiaProcModel(slot)
			if name == "" {
				name = "NVIDIA dGPU"
			}
			g := GPULoad{Name: name, Engines: map[string]float64{}}
			if ps == "D0" {
				if smi, err := smiPath(); err == nil {
					if res, err := run(smiTime, smi, "--query-gpu=utilization.gpu,memory.used", "--format=csv,noheader,nounits"); err == nil {
						parts := strings.Split(strings.TrimSpace(res), ",")
						if len(parts) >= 2 {
							g.Util = num(parts[0])
							g.DedicatedMB = num(parts[1])
						}
					}
				}
			}
			out = append(out, g)
		}
	}
	return out
}
