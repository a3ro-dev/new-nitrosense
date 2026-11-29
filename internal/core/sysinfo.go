package core

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const infoScript = `$ErrorActionPreference='SilentlyContinue'
$cs=Get-CimInstance Win32_ComputerSystem; $b=Get-CimInstance Win32_BIOS; $o=Get-CimInstance Win32_OperatingSystem
[pscustomobject]@{model=$cs.Model;serial=$b.SerialNumber;bios=$b.SMBIOSBIOSVersion;
 cpu=(Get-CimInstance Win32_Processor|Select-Object -First 1).Name;ram=[int64]$cs.TotalPhysicalMemory;
 gpu=(Get-CimInstance Win32_VideoController|Where-Object{$_.Name -match 'NVIDIA'}|Select-Object -First 1).Name;
 os=($o.Caption+' '+$o.Version)} | ConvertTo-Json -Compress`

// snidFromSerial derives Acer's SNID: characters 11-21 of the 22-character serial number.
// No SNID value exists in HKLM\SOFTWARE\OEM or the SMBIOS strings on the ANV15-51 (checked), so this is derived, not read.
func snidFromSerial(serial string) string {
	if len(serial) == 22 {
		return serial[10:21]
	}
	return ""
}

func (s *service) DeviceInfo() (DeviceInfo, error) {
	s.infoMu.Lock()
	defer s.infoMu.Unlock()
	if s.info != nil {
		return *s.info, nil
	}
	out, err := powershell(30*time.Second, infoScript)
	if err != nil {
		return DeviceInfo{}, fmt.Errorf("reading device info: %w", err)
	}
	var j struct {
		Model, Serial, BIOS, CPU, GPU, OS string
		RAM                                int64
	}
	if err := json.Unmarshal([]byte(strings.TrimSpace(out)), &j); err != nil {
		return DeviceInfo{}, fmt.Errorf("reading device info: %w", err)
	}
	d := DeviceInfo{Model: j.Model, Serial: j.Serial, SNID: snidFromSerial(j.Serial), BIOS: j.BIOS, CPU: strings.TrimSpace(j.CPU),
		GPU: j.GPU, RAMMB: int(j.RAM >> 20), OS: j.OS}
	if _, name, _, err := gpuPnP(); err == nil && name != "" {
		d.GPU = name // PnP name without touching the GPU
	}
	s.info = &d
	return d, nil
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

func readBattery() (battery, error) {
	f, err := os.CreateTemp("", "nitro-battery-*.xml")
	if err != nil {
		return battery{}, err
	}
	f.Close()
	defer os.Remove(f.Name())
	if _, err := run(30*time.Second, "powercfg", "/batteryreport", "/output", f.Name(), "/xml"); err != nil {
		return battery{}, err
	}
	data, err := os.ReadFile(f.Name())
	if err != nil {
		return battery{}, err
	}
	// the report is UTF-8 here, but dropping NULs also makes a UTF-16 one parse
	return parseBatteryReport(strings.ReplaceAll(string(data), "\x00", ""))
}
