package main

import (
	"fmt"

	"github.com/a3ro-dev/new-nitrosense/internal/ades"
	"github.com/a3ro-dev/new-nitrosense/internal/wmi"
)

// reading is what status and curve need, whichever backend produced it.
type reading struct {
	CPUTemp, GPUTemp, SysTemp float64
	CPUFanRPM, GPUFanRPM      int
	Mode                      ades.FanMode
}

type backend interface {
	read() (reading, error)
	setFans(mode ades.FanMode, cpu, gpu int) error
}

func newBackend(name string) (backend, error) {
	switch name {
	case "ades":
		return adesBackend{ades.New()}, nil
	case "wmi":
		c, err := wmi.New()
		if err != nil {
			return nil, err
		}
		return wmiBackend{c}, nil
	}
	return nil, fmt.Errorf("unknown backend %q (want wmi or ades)", name)
}

type adesBackend struct{ c *ades.Client }

func (b adesBackend) read() (reading, error) {
	m, err := b.c.Monitor()
	if err != nil {
		return reading{}, err
	}
	f, err := b.c.FanControl()
	if err != nil {
		return reading{}, err
	}
	return reading{m.CPUTemp, m.GPUTemp, m.SysTemp, m.CPUFanRPM, m.GPUFanRPM, f.Mode}, nil
}

func (b adesBackend) setFans(mode ades.FanMode, cpu, gpu int) error {
	return b.c.SetFans(mode, cpu, gpu)
}

type wmiBackend struct{ c *wmi.Client }

func (b wmiBackend) read() (reading, error) {
	s, err := b.c.Read()
	if err != nil {
		return reading{}, err
	}
	// ades numbers modes 0 auto, 1 max, 2 custom; the EC uses 1, 2, 3.
	return reading{float64(s.CPUTemp), float64(s.GPUTemp), float64(s.SysTemp), s.CPUFanRPM, s.GPUFanRPM, ades.FanMode(s.CPUMode - 1)}, nil
}

func (b wmiBackend) setFans(mode ades.FanMode, cpu, gpu int) error {
	return b.c.SetFans(wmi.Mode(mode+1), cpu, gpu)
}
