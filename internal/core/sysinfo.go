package core

import (
	"errors"
	"regexp"
	"strconv"
)

// snidFromSerial derives Acer's SNID: characters 11-21 of the 22-character serial number.
// No SNID value exists in HKLM\SOFTWARE\OEM or the SMBIOS strings on the ANV15-51 (checked), so this is derived, not read.
func snidFromSerial(serial string) string {
	if len(serial) == 22 {
		return serial[10:21]
	}
	return ""
}

type battery struct{ Design, Full, Cycles int }

var (
	reDesign = regexp.MustCompile(`<DesignCapacity>(\d+)`)
	reFull   = regexp.MustCompile(`<FullChargeCapacity>(\d+)`)
	reCycles = regexp.MustCompile(`<CycleCount>(\d+)`)
)

func atoiFirst(re *regexp.Regexp, s string) int {
	if m := re.FindStringSubmatch(s); m != nil {
		n, _ := strconv.Atoi(m[1])
		return n
	}
	return 0
}

// parseBatteryReport reads the first battery from `powercfg /batteryreport /xml`.
func parseBatteryReport(xml string) (battery, error) {
	b := battery{atoiFirst(reDesign, xml), atoiFirst(reFull, xml), atoiFirst(reCycles, xml)}
	if b.Design == 0 {
		return b, errors.New("no battery in the report")
	}
	return b, nil
}
