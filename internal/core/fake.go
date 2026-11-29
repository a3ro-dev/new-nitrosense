package core

import (
	"math"
	"time"
)

// Fake is a Service with plausible moving numbers, for GUI work and tests
// without touching hardware. Start the GUI with --fake to use it.
type Fake struct {
	mode, opMode string
	pct          int
}

func NewFake() *Fake { return &Fake{mode: FanCurve, opMode: "balanced", pct: 35} }

func (f *Fake) Snapshot() (Snapshot, error) {
	t := float64(time.Now().UnixMilli()) / 4000
	return Snapshot{
		Time: time.Now(), CPUTemp: 55 + 12*math.Sin(t), CPUTempValid: true, CPUPowerW: 18 + 10*math.Sin(t), GPUTemp: 48 + 8*math.Sin(t/2), SysTemp: 40,
		CPUFanRPM: 3000 + int(800*math.Sin(t)), GPUFanRPM: 2800 + int(700*math.Sin(t)),
		CPUUsage: 30 + 20*math.Sin(t), GPUUsage: 10, RAMUsage: 62,
		FanMode: f.mode, FanPct: f.pct, OperatingMode: f.opMode,
	}, nil
}

func (f *Fake) SetFanMode(mode string, cpu, _ int) error { f.mode, f.pct = mode, cpu; return nil }
func (f *Fake) OperatingModes() ([]string, error) {
	return []string{"quiet", "balanced", "performance", "turbo"}, nil
}
func (f *Fake) SetOperatingMode(m string) error { f.opMode = m; return nil }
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
