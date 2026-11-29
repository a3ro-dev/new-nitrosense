// Package wmi talks to the EC through root\WMI AcerGamingFunction, the same
// calls AcerHardwareService.exe makes for NitroSense. This file is the pure,
// OS-independent encode/decode layer; every layout is derived in
// docs/reverse-engineering.md (section "WMI encodings").
package wmi

import (
	"errors"
	"fmt"
)

// Method names on AcerGamingFunction. Get* take gmInput uint32 and return gmOutput uint64;
// Set* take gmInput uint64 and return gmOutput uint32.
const (
	MethodGetSysInfo     = "GetGamingSysInfo"
	MethodSetFanBehavior = "SetGamingFanBehavior"
	MethodGetFanBehavior = "GetGamingFanBehavior"
	MethodSetFanSpeed    = "SetGamingFanSpeed"
	MethodGetFanSpeed    = "GetGamingFanSpeed"
)

// GetGamingSysInfo sensor ids (input = 0x01 | id<<8).
const (
	SensorCPUTemp  uint8 = 0x01
	SensorCPUFan   uint8 = 0x02
	SensorSysTemp  uint8 = 0x03
	SensorGPUFan   uint8 = 0x06
	SensorGPUTemp  uint8 = 0x0A
	SensorGPU2Fan  uint8 = 0x09
	SensorGPU2Temp uint8 = 0x0B
)

// Fan ids for Get/SetGamingFanSpeed.
const (
	FanCPU uint8 = 1
	FanGPU uint8 = 4
)

// Mode is the 2-bit EC fan mode.
type Mode uint8

const (
	ModeAuto   Mode = 1
	ModeMax    Mode = 2
	ModeCustom Mode = 3
)

// Fan-group select bits (low 16 bits of SetGamingFanBehavior / GetGamingFanBehavior input).
const (
	groupCPU uint32 = 0x1
	groupGPU uint32 = 0x8
)

func (m Mode) String() string {
	switch m {
	case ModeAuto:
		return "auto"
	case ModeMax:
		return "max"
	case ModeCustom:
		return "custom"
	}
	return fmt.Sprintf("mode(%d)", uint8(m))
}

// ErrStatus is returned when the EC reports a non-zero status byte.
var ErrStatus = errors.New("wmi: EC returned non-zero status")

func status(out uint64) error {
	if s := uint8(out); s != 0 {
		return fmt.Errorf("%w (0x%02X)", ErrStatus, s)
	}
	return nil
}

// SysInfoInput builds the GetGamingSysInfo input that reads one sensor.
func SysInfoInput(sensor uint8) uint32 { return 0x01 | uint32(sensor)<<8 }

// DecodeSysInfo returns the sensor value (°C or RPM) from a GetGamingSysInfo sensor read.
func DecodeSysInfo(out uint64) (int, error) {
	if err := status(out); err != nil {
		return 0, err
	}
	return int(out >> 8 & 0xFFFF), nil
}

// FanBehaviorSetInput builds the SetGamingFanBehavior input: select bits in
// the low 16 bits, one 2-bit mode per selected fan above bit 16 (CPU at 16, GPU at 22).
func FanBehaviorSetInput(m Mode, cpu, gpu bool) uint64 {
	var sel, modes uint64
	if cpu {
		sel |= uint64(groupCPU)
		modes |= uint64(m)
	}
	if gpu {
		sel |= uint64(groupGPU)
		modes |= uint64(m) << 6
	}
	return modes<<16 | sel
}

// FanBehaviorGetInput builds the GetGamingFanBehavior input (select bits only).
func FanBehaviorGetInput(cpu, gpu bool) uint32 {
	var sel uint32
	if cpu {
		sel |= groupCPU
	}
	if gpu {
		sel |= groupGPU
	}
	return sel
}

// DecodeFanBehavior extracts the CPU (bits 8-9) and GPU (bits 14-15) modes from GetGamingFanBehavior.
func DecodeFanBehavior(out uint64) (cpu, gpu Mode, err error) {
	if err = status(out); err != nil {
		return
	}
	return Mode(out >> 8 & 3), Mode(out >> 14 & 3), nil
}

// FanSpeedSetInput builds the SetGamingFanSpeed input: fan | percent<<8.
func FanSpeedSetInput(fan uint8, pct int) (uint64, error) {
	if pct < 0 || pct > 100 {
		return 0, fmt.Errorf("wmi: fan percent %d out of range 0-100", pct)
	}
	return uint64(fan) | uint64(pct)<<8, nil
}

// FanSpeedGetInput builds the GetGamingFanSpeed input (the fan id).
func FanSpeedGetInput(fan uint8) uint32 { return uint32(fan) }

// DecodeFanSpeed returns the commanded fan percent from GetGamingFanSpeed.
func DecodeFanSpeed(out uint64) (int, error) {
	if err := status(out); err != nil {
		return 0, err
	}
	return int(out >> 8 & 0xFF), nil
}

// CheckSet validates the gmOutput of a Set* call (low byte 0 = success).
func CheckSet(out uint64) error { return status(out) }
