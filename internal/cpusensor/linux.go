//go:build linux

package cpusensor

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

type linuxSource struct {
	hwmonDir string
	raplFile string
	raplMax  uint64

	mu       sync.Mutex
	lastE    uint64
	lastET   time.Time
	last     Reading
	lastRead time.Time
}

// Open finds the Linux coretemp (or k10temp) hwmon device and optional Intel RAPL counter.
func Open() (*Sensor, error) {
	hwmonDir := findCPUTempHwmon()
	if hwmonDir == "" {
		return nil, fmt.Errorf("%w: no coretemp/k10temp hwmon device found", ErrUnavailable)
	}
	s := &linuxSource{hwmonDir: hwmonDir}
	if p, maxE, curE, ok := findRAPL(); ok {
		s.raplFile, s.raplMax, s.lastE, s.lastET = p, maxE, curE, time.Now()
	}
	if _, err := s.sample(); err != nil {
		return nil, err
	}
	s.lastRead = time.Time{}
	return &Sensor{src: s}, nil
}

func findCPUTempHwmon() string {
	dirs, _ := filepath.Glob("/sys/class/hwmon/hwmon*")
	for _, want := range []string{"coretemp", "k10temp", "zenpower"} {
		for _, d := range dirs {
			b, err := os.ReadFile(filepath.Join(d, "name"))
			if err == nil && strings.TrimSpace(string(b)) == want {
				return d
			}
		}
	}
	return ""
}

func findRAPL() (path string, maxE, curE uint64, ok bool) {
	p := "/sys/class/powercap/intel-rapl/intel-rapl:0/energy_uj"
	b, err := os.ReadFile(p)
	if err != nil {
		return "", 0, 0, false
	}
	cur, err := strconv.ParseUint(strings.TrimSpace(string(b)), 10, 64)
	if err != nil {
		return "", 0, 0, false
	}
	var maxVal uint64
	if mb, err := os.ReadFile("/sys/class/powercap/intel-rapl/intel-rapl:0/max_energy_range_uj"); err == nil {
		maxVal, _ = strconv.ParseUint(strings.TrimSpace(string(mb)), 10, 64)
	}
	return p, maxVal, cur, true
}

func (s *linuxSource) Read() (Reading, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.lastRead.IsZero() && time.Since(s.lastRead) < minInterval {
		return s.copy(), nil
	}
	if !s.lastET.IsZero() {
		if w := minWindow - time.Since(s.lastET); w > 0 {
			time.Sleep(w)
		}
	}
	return s.sample()
}

func (s *linuxSource) copy() Reading {
	r := s.last
	r.CoreC = slices.Clone(r.CoreC)
	return r
}

func (s *linuxSource) sample() (Reading, error) {
	inputs, _ := filepath.Glob(filepath.Join(s.hwmonDir, "temp*_input"))
	type item struct {
		idx   int
		label string
		temp  float64
	}
	var items []item
	for _, p := range inputs {
		base := strings.TrimSuffix(filepath.Base(p), "_input")
		idx, _ := strconv.Atoi(strings.TrimPrefix(base, "temp"))
		tb, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		mv, err := strconv.ParseFloat(strings.TrimSpace(string(tb)), 64)
		if err != nil {
			continue
		}
		lb, _ := os.ReadFile(filepath.Join(s.hwmonDir, base+"_label"))
		items = append(items, item{idx: idx, label: strings.TrimSpace(string(lb)), temp: mv / 1000.0})
	}
	sort.Slice(items, func(i, j int) bool { return items[i].idx < items[j].idx })

	var r Reading
	for _, it := range items {
		switch {
		case strings.HasPrefix(it.label, "Package") || strings.HasPrefix(it.label, "Tctl") || strings.HasPrefix(it.label, "Tdie"):
			r.PackageC = it.temp
		case strings.HasPrefix(it.label, "Core"):
			r.CoreC = append(r.CoreC, it.temp)
		}
	}
	if r.PackageC == 0 && len(r.CoreC) > 0 {
		r.PackageC = slices.Max(r.CoreC)
	}
	if r.PackageC == 0 && len(items) > 0 {
		r.PackageC = items[0].temp
	}
	if r.PackageC == 0 {
		return Reading{}, fmt.Errorf("%w: no readable temperature in %s", ErrUnavailable, s.hwmonDir)
	}
	if s.raplFile != "" {
		if b, err := os.ReadFile(s.raplFile); err == nil {
			if cur, err := strconv.ParseUint(strings.TrimSpace(string(b)), 10, 64); err == nil {
				now := time.Now()
				dt := now.Sub(s.lastET).Seconds()
				if dt > 0 {
					var diff uint64
					if cur >= s.lastE {
						diff = cur - s.lastE
					} else if s.raplMax > s.lastE {
						diff = (s.raplMax - s.lastE) + cur
					}
					r.PowerW = float64(diff) / 1e6 / dt
				}
				s.lastE, s.lastET = cur, now
			}
		}
	}
	s.last, s.lastRead = r, time.Now()
	return s.copy(), nil
}

func (s *linuxSource) Close() error { return nil }
