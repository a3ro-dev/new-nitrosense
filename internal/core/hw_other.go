//go:build !windows && !linux

package core

import "errors"

var errWindowsOnly = errors.New("only on Windows")

type CPUMonitor struct{}

func NewCPUMonitor() (*CPUMonitor, error)     { return nil, errWindowsOnly }
func (*CPUMonitor) Read(int) (CPULive, error) { return CPULive{}, errWindowsOnly }
func ReadCPUTopology() (CPUTopology, error)   { return CPUTopology{}, errWindowsOnly }
func ReadDisplays() ([]Display, error)        { return nil, errWindowsOnly }
func ReadPanels() ([]Panel, error)            { return nil, errWindowsOnly }
func ReadPorts() ([]Port, error)              { return nil, errWindowsOnly }
func ReadAudio() (AudioStatus, error)         { return AudioStatus{}, errWindowsOnly }
func OpenDTS(string) error                    { return errWindowsOnly }
func RestoreAudio() error                       { return errWindowsOnly }

type GPULoad struct {
	Name        string             `json:"name"`
	Util        float64            `json:"util"`
	Engines     map[string]float64 `json:"engines"`
	SharedMB    float64            `json:"shared_mb"`
	DedicatedMB float64            `json:"dedicated_mb"`
}

func (*CPUMonitor) ReadGPUs() []GPULoad { return nil }

func SetRefreshRate(string, int) error { return errWindowsOnly }
