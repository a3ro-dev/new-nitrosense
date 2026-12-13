package core

import (
	"fmt"

	"github.com/a3ro-dev/new-nitrosense/internal/ades"
	"github.com/a3ro-dev/new-nitrosense/internal/wmi"
)

// Backend names accepted by New.
const (
	BackendADES  = "ades"  // Acer's AcerAgentService over local TCP; no admin needed (default on Windows)
	BackendWMI   = "wmi"   // root\WMI AcerGamingFunction directly; needs an elevated process
	BackendLinux = "linux" // Linux acer_wmi hwmon + platform_profile sysfs (default on Linux)
)

// reading is what the fan logic and Snapshot need, whichever backend produced it.
type reading struct {
	CPUTemp, GPUTemp, SysTemp float64
	CPUFanRPM, GPUFanRPM      int
	Mode                      ades.FanMode // outside 0..2 when the EC reported a mode we do not know
	CPUPct                    int          // commanded custom percent, 0 when unknown
	CPUUsage, GPUUsage        float64      // only the ades/linux backends have them
	RAMUsage                  float64
	HaveUsage                 bool
	OpMode                    string // Linux backend supplies operating mode directly
}

type backend interface {
	read() (reading, error)
	setFans(mode ades.FanMode, cpu, gpu int) error
	close()
}

func newBackend(name string) (backend, error) {
	if name == "" {
		name = defaultBackend()
	}
	switch name {
	case BackendADES:
		return adesBackend{ades.New()}, nil
	case BackendWMI:
		return newWMIBackend()
	case BackendLinux:
		return newLinuxBackend()
	}
	return nil, fmt.Errorf("unknown backend %q (want %s, %s or %s)", name, BackendWMI, BackendADES, BackendLinux)
}

type adesBackend struct{ c *ades.Client }

func (b adesBackend) close() {}

func (b adesBackend) read() (reading, error) {
	m, err := b.c.Monitor()
	if err != nil {
		return reading{}, err
	}
	f, err := b.c.FanControl()
	if err != nil {
		return reading{}, err
	}
	r := reading{CPUTemp: m.CPUTemp, GPUTemp: m.GPUTemp, SysTemp: m.SysTemp, CPUFanRPM: m.CPUFanRPM, GPUFanRPM: m.GPUFanRPM,
		Mode: f.Mode, CPUUsage: m.CPUUsage, GPUUsage: m.GPUUsage, RAMUsage: m.RAMUsage, HaveUsage: true}
	if f.Mode == ades.FanCustom && len(f.Custom) > 0 {
		r.CPUPct = f.Custom[0].Speed
	}
	return r, nil
}

func (b adesBackend) setFans(mode ades.FanMode, cpu, gpu int) error { return b.c.SetFans(mode, cpu, gpu) }

// wmiBackend owns the COM client on one locked OS thread (go-ole is apartment-bound)
// and runs every call there, so any goroutine can use it.
type wmiBackend struct{ calls chan func(*wmi.Client) }

func newWMIBackend() (backend, error) {
	b := wmiBackend{make(chan func(*wmi.Client))}
	ready := make(chan error, 1)
	go func() {
		c, err := wmi.New() // locks this goroutine to its thread
		ready <- err
		if err != nil {
			return
		}
		defer c.Close()
		for f := range b.calls {
			f(c)
		}
	}()
	if err := <-ready; err != nil {
		return nil, err
	}
	return b, nil
}

func (b wmiBackend) do(f func(*wmi.Client) error) error {
	done := make(chan error, 1)
	b.calls <- func(c *wmi.Client) { done <- f(c) }
	return <-done
}

func (b wmiBackend) close() { close(b.calls) }

func (b wmiBackend) read() (r reading, err error) {
	err = b.do(func(c *wmi.Client) error {
		s, err := c.Read()
		if err != nil {
			return err
		}
		// ades numbers modes 0 auto, 1 max, 2 custom; the EC uses 1, 2, 3.
		r = reading{CPUTemp: float64(s.CPUTemp), GPUTemp: float64(s.GPUTemp), SysTemp: float64(s.SysTemp),
			CPUFanRPM: s.CPUFanRPM, GPUFanRPM: s.GPUFanRPM, Mode: ades.FanMode(s.CPUMode - 1)}
		return nil
	})
	return
}

func (b wmiBackend) setFans(mode ades.FanMode, cpu, gpu int) error {
	return b.do(func(c *wmi.Client) error { return c.SetFans(wmi.Mode(mode+1), cpu, gpu) })
}
