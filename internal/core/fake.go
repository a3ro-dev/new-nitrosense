package core

import (
	"fmt"
	"math"
	"slices"
	"sync"
	"time"

	"github.com/a3ro-dev/new-nitrosense/internal/curve"
)

// Fake is a Service with plausible moving numbers, for GUI work and tests
// without touching hardware. It is only reachable through nitro-app's --dev-fake flag.
type Fake struct {
	mu           sync.Mutex
	mode, opMode string
	pct          int
	pts          []curve.Point
	toggles      []Toggle
}

func NewFake() *Fake {
	return &Fake{mode: FanCurve, opMode: "balanced", pct: 35, pts: slices.Clone(curve.Default), toggles: []Toggle{
		{"backlight_30s", "Keyboard backlight timeout", "Turn the keyboard light off after 30 seconds without input.", true},
		{"win_key", "Windows key", "Off disables the Windows key, so it can't interrupt a game.", true},
		{"sticky_key", "Sticky keys shortcut", "Pressing Shift five times opens the Sticky Keys prompt.", false},
	}}
}

func (f *Fake) FanCurve() ([]curve.Point, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.pts), nil
}

func (f *Fake) SetFanCurve(pts []curve.Point) error {
	if err := curve.Validate(pts); err != nil {
		return err
	}
	f.mu.Lock()
	f.pts = curve.Sorted(pts)
	f.mu.Unlock()
	return nil
}

func (f *Fake) Toggles() ([]Toggle, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.toggles), nil
}

func (f *Fake) SetToggle(id string, on bool) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	for i := range f.toggles {
		if f.toggles[i].ID == id {
			f.toggles[i].On = on
			return nil
		}
	}
	return fmt.Errorf("unknown setting %q", id)
}

func (f *Fake) Battery() (Battery, error) {
	return Battery{Present: true, Percent: 74, ACOnline: false, RateW: -21.5, VoltageV: 15.6, RemainingWh: 26.5, FullWh: 35.8,
		DesignWh: 57.7, HealthPct: 62, Cycles: 718, MinutesLeft: 74}, nil
}

func (f *Fake) GPUAwake() (bool, error) { return true, nil }

func (f *Fake) Snapshot() (Snapshot, error) {
	t := float64(time.Now().UnixMilli()) / 4000
	f.mu.Lock()
	defer f.mu.Unlock()
	return Snapshot{
		Time: time.Now(), CPUTemp: 55 + 12*math.Sin(t), CPUTempValid: true, SysTempValid: true, CPUCoreTemps: []float64{54, 56, 53, 55, 58, 57}, CPUPowerW: 18 + 10*math.Sin(t), GPUTemp: 48 + 8*math.Sin(t/2), SysTemp: 40,
		CPUFanRPM: 3000 + int(800*math.Sin(t)), GPUFanRPM: 2800 + int(700*math.Sin(t)),
		CPUUsage: 30 + 20*math.Sin(t), GPUUsage: 10, RAMUsage: 62,
		FanMode: f.mode, FanPct: f.pct, OperatingMode: f.opMode,
	}, nil
}

func (f *Fake) SetFanMode(mode string, cpu, _ int) error {
	f.mu.Lock()
	f.mode, f.pct = mode, cpu
	f.mu.Unlock()
	return nil
}
func (f *Fake) OperatingModes() ([]string, error) {
	return []string{"whisper", "eco", "quiet", "balanced", "performance", "ultimate"}, nil
}
func (f *Fake) SetOperatingMode(m string) error {
	f.mu.Lock()
	f.opMode = m
	f.mu.Unlock()
	return nil
}
func (f *Fake) GPU() (GPUStatus, error) {
	return GPUStatus{Name: "NVIDIA GeForce RTX 4050 Laptop GPU", Driver: "581.57", Awake: true, TempC: 48,
		PowerW: 12, PowerLimitW: 115, MinLimitW: 5, MaxLimitW: 140, CoreMHz: 1200, MemMHz: 8000,
		VRAMUsedMB: 600, VRAMTotalMB: 6144, PState: "P5", GPUMode: "hybrid",
		Processes: []GPUProcess{{PID: 4242, Name: "chrome.exe", VRAMMB: 180}}}, nil
}
func (f *Fake) SetGPUPowerLimit(float64) error  { return nil }
func (f *Fake) LockGPUClocks(int, int) error    { return nil }
func (f *Fake) ResetGPUClocks() error           { return nil }
func (f *Fake) SetGPUMode(string) error         { return nil }
func (f *Fake) KillGPUProcess(int) error        { return nil }
func (f *Fake) DeviceInfo() (DeviceInfo, error) {
	return DeviceInfo{Model: "Nitro ANV15-51", Serial: "FAKE-SERIAL-0000", SNID: "00000000000",
		BIOS: "V1.00", CPU: "Intel Core i5-13420H", GPU: "RTX 4050 Laptop", RAMMB: 16384, OS: "Windows 11"}, nil
}
func (f *Fake) Diagnose() ([]Check, error) {
	return []Check{{"fans", "CPU fan tach", "ok", "responds 0-8000 rpm"}, {"battery", "Wear", "warn", "82% of design"}}, nil
}
func (f *Fake) Close() error { return nil }

var _ Service = (*Fake)(nil)
