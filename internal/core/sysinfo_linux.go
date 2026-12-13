//go:build linux

package core

import (
	"os"
	"strconv"
	"strings"
)

func readTrim(path string) string {
	b, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

func linuxCPUModel() string {
	b, err := os.ReadFile("/proc/cpuinfo")
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(string(b), "\n") {
		if k, v, ok := strings.Cut(line, ":"); ok && strings.TrimSpace(k) == "model name" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

func linuxRAMMB() int {
	b, err := os.ReadFile("/proc/meminfo")
	if err != nil {
		return 0
	}
	for _, line := range strings.Split(string(b), "\n") {
		if strings.HasPrefix(line, "MemTotal:") {
			f := strings.Fields(line)
			if len(f) >= 2 {
				kb, _ := strconv.Atoi(f[1])
				return kb / 1024
			}
		}
	}
	return 0
}

func linuxOSName() string {
	b, err := os.ReadFile("/etc/os-release")
	var pretty, name string
	if err == nil {
		for _, line := range strings.Split(string(b), "\n") {
			if k, v, ok := strings.Cut(line, "="); ok {
				v = strings.Trim(v, `"`)
				switch k {
				case "PRETTY_NAME":
					pretty = v
				case "NAME":
					name = v
				}
			}
		}
	}
	if pretty == "" {
		pretty = name
	}
	if rel := readTrim("/proc/sys/kernel/osrelease"); rel != "" {
		if pretty != "" {
			return pretty + " (" + rel + ")"
		}
		return "Linux " + rel
	}
	return pretty
}

func (s *service) DeviceInfo() (DeviceInfo, error) {
	s.infoMu.Lock()
	defer s.infoMu.Unlock()
	if s.info != nil {
		return *s.info, nil
	}
	serial := readTrim("/sys/class/dmi/id/product_serial")
	d := DeviceInfo{
		Model:  readTrim("/sys/class/dmi/id/product_name"),
		Serial: serial,
		SNID:   snidFromSerial(serial),
		BIOS:   readTrim("/sys/class/dmi/id/bios_version"),
		CPU:    linuxCPUModel(),
		RAMMB:  linuxRAMMB(),
		OS:     linuxOSName(),
	}
	if _, name, _, err := gpuPnP(); err == nil && name != "" {
		d.GPU = name
	}
	s.info = &d
	return d, nil
}
