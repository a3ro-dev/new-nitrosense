//go:build !windows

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
func RestoreDTS() error                       { return errWindowsOnly }
