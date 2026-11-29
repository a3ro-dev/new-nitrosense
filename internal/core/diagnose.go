package core

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/a3ro-dev/new-nitrosense/internal/ades"
)

const (
	ok   = "ok"
	warn = "warn"
	fail = "fail"
	skip = "skip"
)

func chk(area, name, status, format string, a ...any) Check {
	return Check{Area: area, Name: name, Status: status, Detail: fmt.Sprintf(format, a...)}
}

const sysScript = `$ErrorActionPreference='SilentlyContinue'
$os=Get-CimInstance Win32_OperatingSystem
$disks=@(Get-PhysicalDisk|ForEach-Object{[pscustomobject]@{name=$_.FriendlyName;health="$($_.HealthStatus)";op="$($_.OperationalStatus)"}})
$rel=@(Get-PhysicalDisk|Get-StorageReliabilityCounter|ForEach-Object{[pscustomobject]@{wear=$_.Wear;temp=$_.Temperature;rerr=$_.ReadErrorsTotal;werr=$_.WriteErrorsTotal}})
$svc=@(Get-Service|Where-Object{$_.Name -match '^(Acer|AAS|ASM|Predator)' -or $_.DisplayName -match 'Acer|Predator'}|ForEach-Object{[pscustomobject]@{name=$_.Name;status="$($_.Status)";start="$($_.StartType)"}})
$bad=@(Get-CimInstance Win32_PnPEntity|Where-Object{$_.ConfigManagerErrorCode -ne 0}|ForEach-Object{[pscustomobject]@{name=$_.Name;code=$_.ConfigManagerErrorCode}})
$c=Get-CimInstance Win32_LogicalDisk -Filter "DeviceID='$($env:SystemDrive)'"
[pscustomobject]@{freeKB=$os.FreePhysicalMemory;totalKB=$os.TotalVisibleMemorySize;disks=$disks;rel=$rel;svc=$svc;bad=$bad;cFree=$c.FreeSpace;cSize=$c.Size}|ConvertTo-Json -Compress -Depth 4`

type sysData struct {
	FreeKB, TotalKB float64
	Disks           []struct{ Name, Health, Op string }
	Rel             []struct {
		Wear         *float64
		Temp         *float64
		Rerr, Werr   *float64
	}
	Svc []struct{ Name, Status, Start string }
	Bad []struct {
		Name string
		Code int
	}
	CFree, CSize float64
}

func (s *service) Diagnose() ([]Check, error) {
	var cs []Check
	cs = append(cs, s.fanAndThermalChecks()...)
	cs = append(cs, s.gpuChecks()...)
	cs = append(cs, batteryChecks()...)

	out, err := powershell(60*time.Second, sysScript)
	var d sysData
	if err == nil {
		err = json.Unmarshal([]byte(strings.TrimSpace(out)), &d)
	}
	if err != nil {
		for _, a := range []string{"storage", "memory", "drivers", "acer-services"} {
			cs = append(cs, chk(a, "system query", skip, "PowerShell query failed: %v", err))
		}
	} else {
		cs = append(cs, storageChecks(d)...)
		cs = append(cs, memoryChecks(d)...)
		cs = append(cs, driverChecks(d)...)
		cs = append(cs, s.serviceChecks(d)...)
	}
	return cs, nil
}

// fanAndThermalChecks samples the EC three times, one second apart, to catch stuck sensors.
func (s *service) fanAndThermalChecks() []Check {
	var rs []reading
	var rerr error
	for i := 0; i < 3; i++ {
		r, err := s.be.read()
		if err != nil {
			rerr = err
			break
		}
		rs = append(rs, r)
		if i < 2 {
			time.Sleep(time.Second)
		}
	}
	if len(rs) == 0 {
		return []Check{chk("fans", "EC readable", fail, "cannot read the EC: %v", rerr), chk("thermals", "sensors", skip, "no EC reading")}
	}
	cs := fanChecks(rs[len(rs)-1], s.fanLabel())
	if e, _ := s.ctlErr.Load().(string); e != "" {
		cs = append(cs, chk("fans", "Software controller", warn, "%s", e))
	}
	cs = append(cs, thermalChecks(rs, s.cpuNow(rs[len(rs)-1]))...)
	return append(cs, s.cpuSourceCheck(rs[len(rs)-1]))
}

func (s *service) fanLabel() string {
	l, _ := s.modeLabel.Load().(string)
	return l
}

func fanChecks(r reading, label string) []Check {
	cs := []Check{}
	if r.Mode < 0 || r.Mode > 2 {
		cs = append(cs, chk("fans", "Fan mode", warn, "the EC reported an unknown fan mode (%d)", r.Mode))
	} else {
		cs = append(cs, chk("fans", "Fan mode", ok, "readable: %s", fanModeName(r.Mode)))
	}
	for _, f := range []struct {
		name string
		rpm  int
	}{{"CPU fan tach", r.CPUFanRPM}, {"GPU fan tach", r.GPUFanRPM}} {
		switch {
		case f.rpm < 0 || f.rpm > 12000:
			cs = append(cs, chk("fans", f.name, fail, "implausible reading %d rpm", f.rpm))
		case f.rpm == 0 && (r.Mode == ades.FanMax || r.Mode == ades.FanCustom || label != ""):
			cs = append(cs, chk("fans", f.name, fail, "reads 0 rpm while the fans are commanded on (mode %s): fan stalled or tach dead", cmp2(label, fanModeName(r.Mode))))
		case f.rpm == 0:
			cs = append(cs, chk("fans", f.name, ok, "0 rpm in EC auto: the EC fan-stop zone, normal at idle"))
		default:
			cs = append(cs, chk("fans", f.name, ok, "%d rpm", f.rpm))
		}
	}
	return cs
}

func cmp2(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

// cpu is the trusted CPU reading (real package temp via PawnIO, or the EC value if it demonstrably moves).
func thermalChecks(rs []reading, cpu cpuInfo) []Check {
	r := rs[len(rs)-1]
	if !cpu.valid {
		cpu.temp = 0 // the EC's frozen value would pass as "ok"; report it as unavailable instead
	}
	cs := []Check{}
	for _, t := range []struct {
		name string
		v    float64
	}{{"CPU temp", cpu.temp}, {"GPU temp", r.GPUTemp}, {"System temp", r.SysTemp}} {
		switch {
		case t.v <= 0:
			cs = append(cs, chk("thermals", t.name, skip, "sensor not available"))
		case t.v >= 95:
			cs = append(cs, chk("thermals", t.name, fail, "%.0f°C, at the throttle limit (95°C)", t.v))
		case t.v >= 85:
			cs = append(cs, chk("thermals", t.name, warn, "%.0f°C, hot (warn at 85°C, fail at 95°C)", t.v))
		default:
			cs = append(cs, chk("thermals", t.name, ok, "%.0f°C (warn at 85°C, fail at 95°C)", t.v))
		}
	}
	if !cpu.valid { // with a real sensor the EC's stuck value no longer matters
		cs = append(cs, cpuSensorSanity(rs))
	}
	return cs
}

// cpuSensorSanity flags a CPU temperature that never moves; the ANV15-51's service sensor reads 25°C forever.
func cpuSensorSanity(rs []reading) Check {
	first := rs[0].CPUTemp
	same := true
	for _, r := range rs {
		same = same && r.CPUTemp == first
	}
	last := rs[len(rs)-1]
	switch {
	case first == 0:
		return chk("thermals", "CPU temp sensor", warn, "reads 0°C: sensor missing; fan control uses the hottest other sensor")
	case same && first == 25 && (last.GPUTemp > 30 || last.SysTemp > 30):
		return chk("thermals", "CPU temp sensor", warn, "stuck at 25°C while other sensors read %.0f/%.0f°C (known on the ANV15-51 service backend); see the CPU temp source check below for the real CPU temperature", last.GPUTemp, last.SysTemp)
	}
	return chk("thermals", "CPU temp sensor", ok, "reads %.0f°C and is not obviously stuck", last.CPUTemp)
}

// gpuIgnored are throttle reasons that are normal operation, not a problem.
var gpuIgnored = []string{"gpu_idle", "applications_clocks_setting", "display_clock_setting", "sync_boost"}

func (s *service) gpuChecks() []Check {
	g, err := s.GPU()
	if err != nil {
		return []Check{chk("gpu", "dGPU", skip, "%v", err)}
	}
	cs := []Check{chk("gpu", "Driver", ok, "%s %s", g.Name, g.Driver)}
	if !g.Awake {
		return append(cs, chk("gpu", "Power state", ok, "asleep (D3); not queried so it stays asleep"))
	}
	cs = append(cs, chk("gpu", "Power state", ok, "awake, %s, %.0f°C, %.0f W", g.PState, g.TempC, g.PowerW))
	var bad, soft []string
	for _, r := range g.ThrottleReasons {
		switch {
		case slices.Contains(gpuIgnored, r):
		case strings.HasPrefix(r, "hw_"):
			bad = append(bad, r)
		default:
			soft = append(soft, r)
		}
	}
	switch {
	case len(bad) > 0:
		cs = append(cs, chk("gpu", "Throttling", fail, "hardware slowdown active: %s", strings.Join(bad, ", ")))
	case len(soft) > 0:
		cs = append(cs, chk("gpu", "Throttling", warn, "active: %s", strings.Join(soft, ", ")))
	default:
		cs = append(cs, chk("gpu", "Throttling", ok, "no throttling (reasons: %s)", strings.Join(g.ThrottleReasons, ", ")))
	}
	return cs
}

func batteryChecks() []Check {
	b, err := readBattery()
	if err != nil {
		return []Check{chk("battery", "Battery health", skip, "no battery report: %v", err)}
	}
	return batteryHealth(b)
}

func batteryHealth(b battery) []Check {
	pct := 100 * float64(b.Full) / float64(b.Design)
	st := ok
	switch {
	case pct < 50:
		st = fail
	case pct < 80:
		st = warn
	}
	cs := []Check{chk("battery", "Capacity", st, "%.0f%% of design (%d of %d mWh)", pct, b.Full, b.Design)}
	switch {
	case b.Cycles == 0:
		cs = append(cs, chk("battery", "Cycle count", skip, "not reported"))
	case b.Cycles > 1000:
		cs = append(cs, chk("battery", "Cycle count", warn, "%d cycles, past the typical ~1000 rated life", b.Cycles))
	default:
		cs = append(cs, chk("battery", "Cycle count", ok, "%d cycles", b.Cycles))
	}
	return cs
}

func storageChecks(d sysData) []Check {
	cs := []Check{}
	for _, disk := range d.Disks {
		st := ok
		if disk.Health != "Healthy" {
			st = fail
		}
		cs = append(cs, chk("storage", disk.Name, st, "health %s, status %s", disk.Health, disk.Op))
	}
	if len(d.Disks) == 0 {
		cs = append(cs, chk("storage", "Physical disks", skip, "none reported"))
	}
	if len(d.Rel) == 0 {
		cs = append(cs, chk("storage", "Reliability counters", skip, "unavailable (need an elevated process)"))
	}
	for _, r := range d.Rel {
		switch {
		case r.Wear != nil && *r.Wear >= 90:
			cs = append(cs, chk("storage", "SSD wear", fail, "%.0f%% worn", *r.Wear))
		case r.Wear != nil && *r.Wear >= 70:
			cs = append(cs, chk("storage", "SSD wear", warn, "%.0f%% worn", *r.Wear))
		case r.Wear != nil:
			cs = append(cs, chk("storage", "SSD wear", ok, "%.0f%% worn", *r.Wear))
		}
		if r.Rerr != nil && r.Werr != nil && *r.Rerr+*r.Werr > 0 {
			cs = append(cs, chk("storage", "I/O errors", warn, "%.0f read, %.0f write errors", *r.Rerr, *r.Werr))
		}
	}
	if d.CSize > 0 {
		free := 100 * d.CFree / d.CSize
		st := ok
		switch {
		case free < 5:
			st = fail
		case free < 10:
			st = warn
		}
		cs = append(cs, chk("storage", "System drive space", st, "%.0f%% free (%.0f GB)", free, d.CFree/1e9))
	}
	return cs
}

func memoryChecks(d sysData) []Check {
	if d.TotalKB == 0 {
		return []Check{chk("memory", "RAM", skip, "not reported")}
	}
	free := 100 * d.FreeKB / d.TotalKB
	st := ok
	if free < 10 {
		st = warn
	}
	return []Check{chk("memory", "RAM", st, "%.1f GB total, %.0f%% free", d.TotalKB/1048576, free)}
}

func driverChecks(d sysData) []Check {
	if len(d.Bad) == 0 {
		return []Check{chk("drivers", "Device problems", ok, "no devices report a driver error")}
	}
	var names []string
	for _, b := range d.Bad {
		names = append(names, fmt.Sprintf("%s (code %d)", b.Name, b.Code))
	}
	return []Check{chk("drivers", "Device problems", warn, "%d device(s) with a problem: %s", len(d.Bad), strings.Join(names, "; "))}
}

func (s *service) serviceChecks(d sysData) []Check {
	cs := []Check{}
	if v, err := s.ades.Version(); err != nil {
		cs = append(cs, chk("acer-services", "AcerAgentService", fail, "TCP channel not reachable: %v", err))
	} else {
		cs = append(cs, chk("acer-services", "AcerAgentService", ok, "answering on %s, version %s", s.ades.Addr, v))
	}
	running, stopped := 0, []string{}
	for _, v := range d.Svc {
		switch {
		case v.Status == "Running":
			running++
		case v.Start == "Automatic":
			stopped = append(stopped, v.Name)
		}
	}
	switch {
	case len(d.Svc) == 0:
		cs = append(cs, chk("acer-services", "Acer services", warn, "no Acer services installed"))
	case len(stopped) > 0:
		cs = append(cs, chk("acer-services", "Acer services", warn, "%d running; automatic but stopped: %s", running, strings.Join(stopped, ", ")))
	default:
		cs = append(cs, chk("acer-services", "Acer services", ok, "%d running, none stopped that should run", running))
	}
	return cs
}
