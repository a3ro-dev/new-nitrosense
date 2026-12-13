//go:build linux

package core

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
)

// gpuPnP reads the NVIDIA dGPU's PCI power state and model/driver from sysfs/procfs
// without waking a sleeping (D3cold/D3hot) GPU.
func gpuPnP() (dstate int, name, driver string, err error) {
	devs, _ := filepath.Glob("/sys/bus/pci/devices/*/vendor")
	for _, vp := range devs {
		vb, err := os.ReadFile(vp)
		if err != nil || strings.TrimSpace(string(vb)) != "0x10de" {
			continue
		}
		dir := filepath.Dir(vp)
		cb, err := os.ReadFile(filepath.Join(dir, "class"))
		if err != nil {
			continue
		}
		cls := strings.TrimSpace(string(cb))
		if !strings.HasPrefix(cls, "0x0300") && !strings.HasPrefix(cls, "0x0302") {
			continue
		}
		ps, err := os.ReadFile(filepath.Join(dir, "power_state"))
		if err != nil {
			return 0, "", "", err
		}
		state := strings.TrimSpace(string(ps))
		dstate = 1 // D0
		if strings.HasPrefix(state, "D3") {
			dstate = dstateD3
		}
		slot := filepath.Base(dir)
		name = nvidiaProcModel(slot)
		if name == "" {
			name = "NVIDIA GPU (" + slot + ")"
		}
		if db, err := os.ReadFile("/sys/module/nvidia/version"); err == nil {
			driver = strings.TrimSpace(strings.SplitN(string(db), "\n", 2)[0])
		}
		return dstate, name, driver, nil
	}
	return 0, "", "", errors.New("no NVIDIA display adapter found in /sys/bus/pci/devices")
}

func nvidiaProcModel(slot string) string {
	infos, _ := filepath.Glob("/proc/driver/nvidia/gpus/*/information")
	for _, p := range infos {
		b, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		txt := string(b)
		if slot != "" && !strings.Contains(txt, slot) && len(infos) > 1 {
			continue
		}
		for _, line := range strings.Split(txt, "\n") {
			if k, v, ok := strings.Cut(line, ":"); ok && strings.TrimSpace(k) == "Model" {
				return strings.TrimSpace(v)
			}
		}
	}
	return ""
}
