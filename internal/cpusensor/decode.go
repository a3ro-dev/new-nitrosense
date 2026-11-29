// Package cpusensor reads the real CPU temperature and package power from Intel MSRs through the
// PawnIO driver (https://pawnio.eu). Needed because the ANV15-51 firmware reports a frozen 25°C
// to Windows. Read only: no MSR is ever written. The bit math here is OS independent.
package cpusensor

import "time"

// MSRs read (Intel SDM vol. 4).
const (
	msrThermStatus    = 0x19C // IA32_THERM_STATUS, per core
	msrTempTarget     = 0x1A2 // MSR_TEMPERATURE_TARGET
	msrPkgThermStatus = 0x1B1 // IA32_PACKAGE_THERM_STATUS
	msrRAPLUnit       = 0x606 // MSR_RAPL_POWER_UNIT
	msrPkgEnergy      = 0x611 // MSR_PKG_ENERGY_STATUS
)

// TjMax is the throttle temperature in °C, MSR_TEMPERATURE_TARGET bits 23:16.
func TjMax(target uint64) float64 { return float64(target >> 16 & 0xFF) }

// ThermTemp decodes IA32_(PACKAGE_)THERM_STATUS: bit 31 says the reading is valid, bits 22:16 are
// the distance below TjMax in °C.
func ThermTemp(tjmax float64, status uint64) (float64, bool) {
	if status>>31&1 == 0 {
		return 0, false
	}
	return tjmax - float64(status>>16&0x7F), true
}

// EnergyUnitJ is the RAPL energy unit in joules, MSR_RAPL_POWER_UNIT bits 12:8 as 1/2^n.
func EnergyUnitJ(powerUnit uint64) float64 { return 1 / float64(uint64(1)<<(powerUnit>>8&0x1F)) }

// Watts is the average package power between two MSR_PKG_ENERGY_STATUS samples. The counter is
// 32 bits and wraps; unsigned subtraction handles one wrap.
func Watts(prev, cur uint32, unitJ float64, dt time.Duration) float64 {
	if dt <= 0 {
		return 0
	}
	return float64(cur-prev) * unitJ / dt.Seconds()
}
