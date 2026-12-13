//go:build !linux

package core

import (
	"encoding/json"
	"strings"
	"time"
)

const sysScript = `$ErrorActionPreference='SilentlyContinue'
$os=Get-CimInstance Win32_OperatingSystem
$disks=@(Get-PhysicalDisk|ForEach-Object{[pscustomobject]@{name=$_.FriendlyName;health="$($_.HealthStatus)";op="$($_.OperationalStatus)"}})
$rel=@(Get-PhysicalDisk|Get-StorageReliabilityCounter|ForEach-Object{[pscustomobject]@{wear=$_.Wear;temp=$_.Temperature;rerr=$_.ReadErrorsTotal;werr=$_.WriteErrorsTotal}})
$svc=@(Get-Service|Where-Object{$_.Name -match '^(Acer|AAS|ASM|Predator)' -or $_.DisplayName -match 'Acer|Predator'}|ForEach-Object{[pscustomobject]@{name=$_.Name;status="$($_.Status)";start="$($_.StartType)"}})
$bad=@(Get-CimInstance Win32_PnPEntity|Where-Object{$_.ConfigManagerErrorCode -ne 0}|ForEach-Object{[pscustomobject]@{name=$_.Name;code=$_.ConfigManagerErrorCode}})
$c=Get-CimInstance Win32_LogicalDisk -Filter "DeviceID='$($env:SystemDrive)'"
[pscustomobject]@{freeKB=$os.FreePhysicalMemory;totalKB=$os.TotalVisibleMemorySize;disks=$disks;rel=$rel;svc=$svc;bad=$bad;cFree=$c.FreeSpace;cSize=$c.Size}|ConvertTo-Json -Compress -Depth 4`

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
