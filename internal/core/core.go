// Package core is the one API every front end uses: CLI, tray, GUI and MCP server.
// Front ends never talk to ades/wmi/nvidia-smi directly.
package core

import (
	"errors"
	"time"

	"github.com/a3ro-dev/new-nitrosense/internal/curve"
)

var ErrNotImplemented = errors.New("not implemented yet")

// Fan modes. auto/max/custom are the EC's own; curve and smart are software
// controllers that run in this process and drive the EC in custom mode.
const (
	FanAuto   = "auto"
	FanMax    = "max"
	FanCustom = "custom"
	FanCurve  = "curve"
	FanSmart  = "smart" // adaptive: load feed-forward + temperature trend
)

type Snapshot struct {
	Time          time.Time `json:"time"`
	CPUTemp       float64   `json:"cpu_temp"`
	// CPUTempValid is false when no real CPU sensor is readable: the ANV15-51 firmware reports a frozen
	// 25°C everywhere (EC, ACPI zone), so UIs must not plot CPUTemp unless this is true.
	CPUTempValid  bool      `json:"cpu_temp_valid"`
	CPUCoreTemps  []float64 `json:"cpu_core_temps,omitempty"` // per core, from MSRs via PawnIO
	CPUPowerW     float64   `json:"cpu_power_w"`              // package power (RAPL), 0 when unknown
	GPUTemp       float64   `json:"gpu_temp"`
	SysTemp       float64   `json:"sys_temp"`
	SysTempValid  bool      `json:"sys_temp_valid"` // false while the EC's system sensor has never moved (reads 38°C forever here)
	CPUFanRPM     int       `json:"cpu_fan_rpm"`
	GPUFanRPM     int       `json:"gpu_fan_rpm"`
	CPUUsage      float64   `json:"cpu_usage"`
	GPUUsage      float64   `json:"gpu_usage"`
	RAMUsage      float64   `json:"ram_usage"`
	FanMode       string    `json:"fan_mode"`
	FanPct        int       `json:"fan_pct"` // commanded percent in custom/curve/smart, else 0
	OperatingMode string    `json:"operating_mode"`
}

type GPUProcess struct {
	PID    int    `json:"pid"`
	Name   string `json:"name"`
	VRAMMB int    `json:"vram_mb"`
}

type GPUStatus struct {
	Name            string       `json:"name"`
	Driver          string       `json:"driver"`
	Awake           bool         `json:"awake"` // false when the dGPU is powered down (Optimus idle)
	TempC           float64      `json:"temp_c"`
	PowerW          float64      `json:"power_w"`
	PowerLimitW     float64      `json:"power_limit_w"`
	MinLimitW       float64      `json:"min_limit_w"`
	MaxLimitW       float64      `json:"max_limit_w"`
	CoreMHz         int          `json:"core_mhz"`
	MemMHz          int          `json:"mem_mhz"`
	UtilPct         float64      `json:"util_pct"`
	VRAMUsedMB      int          `json:"vram_used_mb"`
	VRAMTotalMB     int          `json:"vram_total_mb"`
	PState          string       `json:"pstate"`
	ThrottleReasons []string     `json:"throttle_reasons"`
	Processes       []GPUProcess `json:"processes"`
	GPUMode         string       `json:"gpu_mode"` // hybrid / discrete (MUX), if the model supports it
}

type DeviceInfo struct {
	Model  string `json:"model"`
	Serial string `json:"serial"`
	SNID   string `json:"snid"`
	BIOS   string `json:"bios"`
	CPU    string `json:"cpu"`
	GPU    string `json:"gpu"`
	RAMMB  int    `json:"ram_mb"`
	OS     string `json:"os"`
}

// Toggle is one on/off setting NitroSense's service exposes. Only toggles this model answers are listed.
type Toggle struct {
	ID     string `json:"id"`
	Label  string `json:"label"`
	Detail string `json:"detail"`
	On     bool   `json:"on"`
}

// Battery is the live state of the first battery. Rates are watts: positive charging, negative discharging.
type Battery struct {
	Present     bool    `json:"present"`
	Percent     float64 `json:"percent"`
	ACOnline    bool    `json:"ac_online"`
	Charging    bool    `json:"charging"`
	RateW       float64 `json:"rate_w"`
	VoltageV    float64 `json:"voltage_v"`
	RemainingWh float64 `json:"remaining_wh"`
	FullWh      float64 `json:"full_wh"`   // capacity when full, today
	DesignWh    float64 `json:"design_wh"` // capacity when new, 0 when unknown
	HealthPct   float64 `json:"health_pct"`
	Cycles      int     `json:"cycles"`
	MinutesLeft int     `json:"minutes_left"` // until empty on battery, until full on AC while charging; -1 unknown
}

type Check struct {
	Area   string `json:"area"`   // fans, thermals, battery, storage, gpu, memory, drivers, acer-services
	Name   string `json:"name"`
	Status string `json:"status"` // ok, warn, fail, skip
	Detail string `json:"detail"`
}

type Service interface {
	Snapshot() (Snapshot, error)
	// SetFanMode takes one of the Fan* constants; pct only matters for FanCustom.
	SetFanMode(mode string, cpuPct, gpuPct int) error

	OperatingModes() ([]string, error) // e.g. quiet, balanced, performance, turbo
	SetOperatingMode(mode string) error

	// FanCurve is the temperature to fan percent curve the curve and smart modes follow.
	FanCurve() ([]curve.Point, error)
	// SetFanCurve replaces it (see curve.Validate for the rules). A running controller applies it on its next tick.
	SetFanCurve(pts []curve.Point) error

	Toggles() ([]Toggle, error)
	SetToggle(id string, on bool) error

	Battery() (Battery, error)

	GPU() (GPUStatus, error)
	// GPUAwake reports whether the dGPU is powered up, without waking it.
	GPUAwake() (bool, error)
	SetGPUPowerLimit(watts float64) error
	LockGPUClocks(minMHz, maxMHz int) error
	ResetGPUClocks() error
	SetGPUMode(mode string) error // hybrid / discrete; takes effect after reboot
	KillGPUProcess(pid int) error // lets the dGPU sleep

	DeviceInfo() (DeviceInfo, error)
	Diagnose() ([]Check, error)

	Close() error
}
