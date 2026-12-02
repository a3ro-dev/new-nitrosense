//go:build windows

package core

import (
	_ "embed"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"math/bits"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	kernel32         = windows.NewLazySystemDLL("kernel32.dll")
	procGLPIEx       = kernel32.NewProc("GetLogicalProcessorInformationEx")
	user32           = windows.NewLazySystemDLL("user32.dll")
	procEnumDevices  = user32.NewProc("EnumDisplayDevicesW")
	procEnumSettings = user32.NewProc("EnumDisplaySettingsExW")
	pdh              = windows.NewLazySystemDLL("pdh.dll")
	procPdhOpen      = pdh.NewProc("PdhOpenQueryW")
	procPdhAdd       = pdh.NewProc("PdhAddEnglishCounterW")
	procPdhCollect   = pdh.NewProc("PdhCollectQueryData")
	procPdhArray     = pdh.NewProc("PdhGetFormattedCounterArrayW")
	gdi32            = windows.NewLazySystemDLL("gdi32.dll")
	procKmtEnum      = gdi32.NewProc("D3DKMTEnumAdapters2")
	procKmtQuery     = gdi32.NewProc("D3DKMTQueryAdapterInfo")
	procKmtClose     = gdi32.NewProc("D3DKMTCloseAdapter")
)

// ---- CPU topology ----

const (
	relationProcessorCore = 0
	relationCache         = 2
	relationAll           = 0xffff
)

func maskCPUs(m uint64) []int {
	var out []int
	for m != 0 {
		i := bits.TrailingZeros64(m)
		out = append(out, i)
		m &^= 1 << i
	}
	return out
}

// parseTopology walks SYSTEM_LOGICAL_PROCESSOR_INFORMATION_EX records (group 0 only: one socket, under 64 threads).
func parseTopology(b []byte) (cores []CPUCore, caches []CPUCache) {
	var effMax byte
	type raw struct {
		eff  byte
		mask uint64
	}
	var rc []raw
	for off := 0; off+8 <= len(b); {
		rel := binary.LittleEndian.Uint32(b[off:])
		size := int(binary.LittleEndian.Uint32(b[off+4:]))
		if size <= 0 || off+size > len(b) {
			break
		}
		r := b[off : off+size]
		switch rel {
		case relationProcessorCore: // PROCESSOR_RELATIONSHIP: EfficiencyClass @9, GroupMask[0].Mask @32
			if len(r) >= 40 {
				rc = append(rc, raw{r[9], binary.LittleEndian.Uint64(r[32:])})
				effMax = max(effMax, r[9])
			}
		case relationCache: // CACHE_RELATIONSHIP: Level @8, Ways @9, Line @10, Size @12, Type @16, GroupMask.Mask @40
			if len(r) >= 48 {
				t := [...]string{"unified", "instruction", "data", "trace"}[min(binary.LittleEndian.Uint32(r[16:]), 3)]
				caches = append(caches, CPUCache{Level: int(r[8]), Ways: int(r[9]), Line: int(binary.LittleEndian.Uint16(r[10:])),
					SizeKB: int(binary.LittleEndian.Uint32(r[12:]) / 1024), Type: t, Shared: maskCPUs(binary.LittleEndian.Uint64(r[40:]))})
			}
		}
		off += size
	}
	for _, c := range rc {
		k := "P"
		if effMax > 0 && c.eff < effMax { // the highest class is the performance cores; all equal means not hybrid
			k = "E"
		}
		cores = append(cores, CPUCore{Kind: k, Logical: maskCPUs(c.mask)})
	}
	sort.SliceStable(cores, func(i, j int) bool { return cores[i].Logical[0] < cores[j].Logical[0] })
	return cores, caches
}

var (
	topoOnce sync.Once
	topo     CPUTopology
	topoErr  error
)

func ReadCPUTopology() (CPUTopology, error) {
	topoOnce.Do(func() {
		var n uint32
		procGLPIEx.Call(relationAll, 0, uintptr(unsafe.Pointer(&n)))
		if n == 0 {
			topoErr = errors.New("GetLogicalProcessorInformationEx returned nothing")
			return
		}
		b := make([]byte, n)
		if r, _, err := procGLPIEx.Call(relationAll, uintptr(unsafe.Pointer(&b[0])), uintptr(unsafe.Pointer(&n))); r == 0 {
			topoErr = fmt.Errorf("GetLogicalProcessorInformationEx: %v", err)
			return
		}
		topo.Cores, topo.Caches = parseTopology(b[:n])
		for _, c := range topo.Cores {
			topo.Threads += len(c.Logical)
		}
		if out, err := powershell(15*time.Second, "(Get-CimInstance Win32_Processor | Select-Object -First 1).Name"); err == nil {
			topo.Name = strings.TrimSpace(out)
		}
	})
	return topo, topoErr
}

// ---- live per-core load (PDH, the counters Task Manager uses) ----

// CPUMonitor keeps one PDH query open; rate counters need two collections, so the first Read primes it.
type CPUMonitor struct {
	mu                sync.Mutex
	q                 uintptr
	util, perf, nomin uintptr

	gpuEng, gpuShared, gpuDedic uintptr
	gpuNames                    map[string]string // luid -> adapter name
}

func NewCPUMonitor() (*CPUMonitor, error) {
	m := &CPUMonitor{}
	if r, _, _ := procPdhOpen.Call(0, 0, uintptr(unsafe.Pointer(&m.q))); r != 0 {
		return nil, fmt.Errorf("PdhOpenQuery: %#x", r)
	}
	for path, dst := range map[string]*uintptr{
		`\Processor Information(*)\% Processor Utility`:     &m.util,
		`\Processor Information(*)\% Processor Performance`: &m.perf,
		`\Processor Information(*)\Processor Frequency`:     &m.nomin,
		`\GPU Engine(*)\Utilization Percentage`:             &m.gpuEng,
		`\GPU Adapter Memory(*)\Shared Usage`:               &m.gpuShared,
		`\GPU Adapter Memory(*)\Dedicated Usage`:            &m.gpuDedic,
	} {
		p, _ := windows.UTF16PtrFromString(path)
		if r, _, _ := procPdhAdd.Call(m.q, uintptr(unsafe.Pointer(p)), 0, uintptr(unsafe.Pointer(dst))); r != 0 {
			return nil, fmt.Errorf("adding %s: %#x", path, r)
		}
	}
	procPdhCollect.Call(m.q)
	return m, nil
}

const (
	pdhFmtDouble   = 0x00000200
	pdhFmtNoCap100 = 0x00008000
	pdhMoreData    = 0x800007D2
)

// counterItems returns every instance of one counter, summed by instance name.
func counterItems(c uintptr) map[string]float64 {
	var size, count uint32
	procPdhArray.Call(c, pdhFmtDouble|pdhFmtNoCap100, uintptr(unsafe.Pointer(&size)), uintptr(unsafe.Pointer(&count)), 0)
	if size == 0 {
		return nil
	}
	buf := make([]byte, size)
	if r, _, _ := procPdhArray.Call(c, pdhFmtDouble|pdhFmtNoCap100, uintptr(unsafe.Pointer(&size)), uintptr(unsafe.Pointer(&count)), uintptr(unsafe.Pointer(&buf[0]))); r != 0 {
		return nil
	}
	out := make(map[string]float64, count)
	// PDH_FMT_COUNTERVALUE_ITEM_W: name pointer (8), CStatus (4), pad (4), double (8)
	for i := 0; i < int(count); i++ {
		item := buf[i*24:]
		out[windows.UTF16PtrToString(*(**uint16)(unsafe.Pointer(&item[0])))] += *(*float64)(unsafe.Pointer(&item[16]))
	}
	return out
}

// counterArray returns one counter by logical processor ("0,5" instances; totals skipped).
func counterArray(c uintptr, n int) []float64 {
	items := counterItems(c)
	if items == nil {
		return nil
	}
	out := make([]float64, n)
	for name, v := range items {
		_, num, ok := strings.Cut(name, ",")
		idx, err := strconv.Atoi(num)
		if ok && err == nil && idx >= 0 && idx < n {
			out[idx] = v
		}
	}
	return out
}

func (m *CPUMonitor) Read(threads int) (CPULive, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if r, _, _ := procPdhCollect.Call(m.q); r != 0 {
		return CPULive{}, fmt.Errorf("PdhCollectQueryData: %#x", r)
	}
	util, perf, nom := counterArray(m.util, threads), counterArray(m.perf, threads), counterArray(m.nomin, threads)
	if util == nil || perf == nil || nom == nil {
		return CPULive{}, errors.New("the processor counters returned nothing")
	}
	live := CPULive{Util: util, MHz: make([]float64, threads)}
	for i := range live.Util {
		live.Util[i] = min(live.Util[i], 100)
		live.MHz[i] = nom[i] * perf[i] / 100
	}
	return live, nil
}

// ---- displays ----

type displayDevice struct {
	cb           uint32
	DeviceName   [32]uint16
	DeviceString [128]uint16
	StateFlags   uint32
	DeviceID     [128]uint16
	DeviceKey    [128]uint16
}

// devMode is DEVMODEW (220 bytes) with the display branch of its union.
type devMode struct {
	DeviceName    [32]uint16
	SpecVersion   uint16
	DriverVersion uint16
	Size          uint16
	DriverExtra   uint16
	Fields        uint32
	PosX, PosY    int32
	Orientation   uint32
	FixedOutput   uint32
	Color         int16
	Duplex        int16
	YResolution   int16
	TTOption      int16
	Collate       int16
	FormName      [32]uint16
	LogPixels     uint16
	BitsPerPel    uint32
	PelsWidth     uint32
	PelsHeight    uint32
	DisplayFlags  uint32
	Frequency     uint32
	_             [8]uint32
}

const (
	ddAttached  = 0x1
	ddPrimary   = 0x4
	enumCurrent = 0xFFFFFFFF
)

func ReadDisplays() ([]Display, error) {
	var out []Display
	for i := uint32(0); i < 16; i++ {
		var a displayDevice
		a.cb = uint32(unsafe.Sizeof(a))
		if r, _, _ := procEnumDevices.Call(0, uintptr(i), uintptr(unsafe.Pointer(&a)), 0); r == 0 {
			break
		}
		if a.StateFlags&ddAttached == 0 {
			continue
		}
		d := Display{Device: windows.UTF16ToString(a.DeviceName[:]), Adapter: windows.UTF16ToString(a.DeviceString[:]), Primary: a.StateFlags&ddPrimary != 0}
		var mon displayDevice
		mon.cb = uint32(unsafe.Sizeof(mon))
		if r, _, _ := procEnumDevices.Call(uintptr(unsafe.Pointer(&a.DeviceName[0])), 0, uintptr(unsafe.Pointer(&mon)), 0); r != 0 {
			d.Monitor = windows.UTF16ToString(mon.DeviceString[:])
		}
		var dm devMode
		dm.Size = uint16(unsafe.Sizeof(dm))
		if r, _, _ := procEnumSettings.Call(uintptr(unsafe.Pointer(&a.DeviceName[0])), enumCurrent, uintptr(unsafe.Pointer(&dm)), 0); r != 0 {
			d.Current = DisplayMode{int(dm.PelsWidth), int(dm.PelsHeight), int(dm.Frequency)}
			d.Bits, d.PosX, d.PosY = int(dm.BitsPerPel), int(dm.PosX), int(dm.PosY)
		}
		seen := map[DisplayMode]bool{}
		for j := uint32(0); j < 4096; j++ {
			var m devMode
			m.Size = uint16(unsafe.Sizeof(m))
			if r, _, _ := procEnumSettings.Call(uintptr(unsafe.Pointer(&a.DeviceName[0])), uintptr(j), uintptr(unsafe.Pointer(&m)), 0); r == 0 {
				break
			}
			k := DisplayMode{int(m.PelsWidth), int(m.PelsHeight), int(m.Frequency)}
			if !seen[k] && k.Hz > 1 {
				seen[k] = true
				d.Modes = append(d.Modes, k)
				d.MaxHz = max(d.MaxHz, k.Hz)
			}
		}
		sort.Slice(d.Modes, func(i, j int) bool {
			x, y := d.Modes[i], d.Modes[j]
			if x.W*x.H != y.W*y.H {
				return x.W*x.H > y.W*y.H
			}
			return x.Hz > y.Hz
		})
		out = append(out, d)
	}
	if len(out) == 0 {
		return nil, errors.New("no active display found")
	}
	return out, nil
}

const panelScript = `$ErrorActionPreference='SilentlyContinue'
$s = { param($a) (($a | Where-Object { $_ -ne 0 } | ForEach-Object { [char]$_ }) -join '').Trim() }
$con = @{}; Get-CimInstance -Namespace root\wmi WmiMonitorConnectionParams | ForEach-Object { $con[$_.InstanceName] = [uint32]$_.VideoOutputTechnology }
$siz = @{}; Get-CimInstance -Namespace root\wmi WmiMonitorBasicDisplayParams | ForEach-Object { $siz[$_.InstanceName] = $_ }
$bri = @{}; Get-CimInstance -Namespace root\wmi WmiMonitorBrightness | ForEach-Object { $bri[$_.InstanceName] = [int]$_.CurrentBrightness }
@(Get-CimInstance -Namespace root\wmi WmiMonitorID | ForEach-Object {
  $i = $_.InstanceName
  [pscustomobject]@{ name = (& $s $_.UserFriendlyName); maker = (& $s $_.ManufacturerName); product = (& $s $_.ProductCodeID)
    serial = (& $s $_.SerialNumberID); year = [int]$_.YearOfManufacture; tech = $con[$i]
    w = [int]$siz[$i].MaxHorizontalImageSize; h = [int]$siz[$i].MaxVerticalImageSize
    bri = $(if ($bri.ContainsKey($i)) { $bri[$i] } else { -1 }) }
}) | ConvertTo-Json -Compress`

// D3DKMDT_VIDEO_OUTPUT_TECHNOLOGY values.
func outputTech(v uint32) string {
	switch v {
	case 0x80000000:
		return "internal"
	case 4:
		return "DVI"
	case 5:
		return "HDMI"
	case 10, 11:
		return "DisplayPort"
	case 15:
		return "Miracast"
	case 0:
		return "VGA"
	}
	return fmt.Sprintf("other (%d)", v)
}

func ReadPanels() ([]Panel, error) {
	out, err := powershell(20*time.Second, panelScript)
	if err != nil {
		return nil, err
	}
	var raw []struct {
		Name, Maker, Product, Serial string
		Year, W, H, Bri              int
		Tech                         uint32
	}
	if err := json.Unmarshal(jsonList(out), &raw); err != nil {
		return nil, fmt.Errorf("reading the panels: %w", err)
	}
	ps := make([]Panel, 0, len(raw))
	for _, r := range raw {
		name := strings.Trim(r.Name, "\x00 ")
		if name == "" {
			name = strings.TrimSpace(r.Maker + " " + r.Product) // laptop panels often carry no friendly name
		}
		ps = append(ps, Panel{Name: name, Maker: r.Maker, Product: r.Product, Serial: r.Serial, Year: r.Year,
			WidthCm: r.W, HeightCm: r.H, Connection: outputTech(r.Tech), Brightness: r.Bri})
	}
	return ps, nil
}

// jsonList makes ConvertTo-Json's single object (or nothing) into a list.
func jsonList(s string) []byte {
	s = strings.TrimSpace(s)
	if s == "" {
		return []byte("[]")
	}
	if s[0] == '{' {
		return []byte("[" + s + "]")
	}
	return []byte(s)
}

// ---- ports ----

const portScript = `$ErrorActionPreference='SilentlyContinue'
$o = [Collections.Generic.List[object]]::new()
function add($g, $n, $s, $d) { $o.Add([pscustomobject]@{group=$g; name=$n; status=$s; detail=$d}) }
$pnp = Get-PnpDevice -PresentOnly
$pnp | Where-Object { $_.Class -eq 'USB' -and $_.FriendlyName -match 'Host Controller|USB4|Thunderbolt' } | ForEach-Object { add 'usb' $_.FriendlyName $_.Status 'controller' }
$hubs = @($pnp | Where-Object { $_.FriendlyName -match 'Root Hub' }).Count
if ($hubs) { add 'usb' 'Root hubs' 'OK' "$hubs" }
$pnp | Where-Object { $_.InstanceId -match '^USB\\VID_[0-9A-F]{4}&PID_[0-9A-F]{4}\\' } | ForEach-Object {
  $id = $_.InstanceId -replace '^USB\\VID_([0-9A-F]{4})&PID_([0-9A-F]{4}).*','$1:$2'
  add 'usb-device' $_.FriendlyName $_.Status $id }
$pnp | Where-Object { $_.Class -eq 'UCM' -or $_.FriendlyName -match 'UCSI|USB Connector Manager|Type-C' } | ForEach-Object { add 'type-c' $_.FriendlyName $_.Status '' }
Get-NetAdapter -Physical | ForEach-Object { add 'network' $_.InterfaceDescription $_.Status ("$($_.Name)|$($_.LinkSpeed)|$($_.MacAddress)") }
Get-CimInstance -Namespace root\wmi WmiMonitorConnectionParams | ForEach-Object { add 'display' $_.InstanceName 'OK' "$([uint32]$_.VideoOutputTechnology)" }
$pnp | Where-Object { $_.Class -eq 'Bluetooth' -and $_.FriendlyName -match 'Wireless Bluetooth|Bluetooth Radio|Adapter' } | ForEach-Object { add 'bluetooth' $_.FriendlyName $_.Status '' }
Get-PhysicalDisk | ForEach-Object { add 'storage' $_.FriendlyName $_.HealthStatus ("$($_.BusType)|$([math]::Round($_.Size/1e9))") }
$pnp | Where-Object { $_.Status -eq 'Error' } | ForEach-Object { add 'problem' $_.FriendlyName 'Error' ("$($_.Class)|$($_.InstanceId)") }
$o | ConvertTo-Json -Compress`

func ReadPorts() ([]Port, error) {
	out, err := powershell(40*time.Second, portScript)
	if err != nil {
		return nil, err
	}
	var raw []struct{ Group, Name, Status, Detail string }
	if err := json.Unmarshal(jsonList(out), &raw); err != nil {
		return nil, fmt.Errorf("reading the ports: %w", err)
	}
	ports := make([]Port, 0, len(raw))
	for _, r := range raw {
		p := Port{Group: r.Group, Name: r.Name, Detail: r.Detail, Status: portStatus(r.Status)}
		switch r.Group {
		case "display":
			n, _ := strconv.ParseUint(r.Detail, 10, 32)
			p.Name, p.Detail = outputTech(uint32(n)), r.Name
			if p.Name == "internal" {
				p.Name = "Built-in panel"
			}
		case "network":
			parts := strings.SplitN(r.Detail, "|", 3)
			if len(parts) == 3 {
				p.Detail = parts[0] + " · " + parts[2]
				if p.Status == "ok" {
					p.Detail = parts[0] + " · " + parts[1] + " · " + parts[2]
				}
			}
		case "storage":
			if bus, gb, ok := strings.Cut(r.Detail, "|"); ok {
				p.Detail = bus + " · " + gb + " GB"
			}
		}
		ports = append(ports, p)
	}
	return ports, nil
}

func portStatus(s string) string {
	switch strings.ToLower(s) {
	case "ok", "up", "healthy":
		return "ok"
	case "error", "unhealthy":
		return "fail"
	case "warning", "degraded":
		return "warn"
	}
	return "idle" // disconnected, not present, unknown
}

// ---- audio and DTS ----

const audioScript = `$ErrorActionPreference='SilentlyContinue'
$ep = @(Get-PnpDevice -Class AudioEndpoint -PresentOnly | ForEach-Object {
  [pscustomobject]@{ name=$_.FriendlyName; status=$_.Status; kind=$(if ($_.InstanceId -match '0\.0\.1\.') { 'capture' } else { 'render' }) } })
$codec = Get-PnpDevice -PresentOnly | Where-Object { $_.FriendlyName -eq 'Realtek(R) Audio' } | Select-Object -First 1
$oed = Get-PnpDevice -PresentOnly | Where-Object { $_.FriendlyName -match 'Smart Sound Technology OED' } | Select-Object -First 1
$app = Get-AppxPackage DTSInc.DTSXUltra | Select-Object -First 1
$appid = ''; if ($app) { $appid = $app.PackageFamilyName + '!' + (($app | Get-AppxPackageManifest).Package.Applications.Application | Select-Object -First 1).Id }
$bc = @("$env:ProgramFiles\NVIDIA Corporation\NVIDIA Broadcast\NVIDIA Broadcast UI.exe") | Where-Object { Test-Path $_ } | Select-Object -First 1
[pscustomobject]@{ endpoints=$ep; codec=$codec.InstanceId; oed=$oed.Status; appid=$appid
  components=@(Get-PnpDevice -PresentOnly -Class SoftwareComponent | Where-Object FriendlyName -match 'DTS').Count
  vbcable=[bool](Get-PnpDevice -Class AudioEndpoint -PresentOnly | Where-Object FriendlyName -match 'VB-Audio|CABLE'); broadcast="$bc" } | ConvertTo-Json -Compress -Depth 4`

func ReadAudio() (AudioStatus, error) {
	out, err := powershell(40*time.Second, audioScript)
	if err != nil {
		return AudioStatus{}, err
	}
	var r struct {
		Endpoints                    json.RawMessage
		Codec, Oed, AppID, Broadcast string
		Components                   int
		VBCable                      bool
	}
	if err := json.Unmarshal([]byte(strings.TrimSpace(out)), &r); err != nil {
		return AudioStatus{}, fmt.Errorf("reading audio: %w", err)
	}
	a := AudioStatus{VBCable: r.VBCable, Broadcast: r.Broadcast}
	json.Unmarshal(jsonList(string(r.Endpoints)), &a.Endpoints)
	for i := range a.Endpoints {
		a.Endpoints[i].Status = portStatus(a.Endpoints[i].Status)
	}
	a.DTS = DTSStatus{AppInstalled: r.AppID != "", AppID: r.AppID, Components: r.Components, Codec: r.Codec,
		OnDSP: strings.HasPrefix(strings.ToUpper(r.Codec), "INTELAUDIO"), DSPStatus: portStatus(r.Oed)}
	a.DTS.Active = a.DTS.Components > 0
	return a, nil
}

// OpenDTS starts the DTS:X Ultra app.
func OpenDTS(appID string) error {
	if appID == "" || strings.ContainsAny(appID, `"&|<>^`) {
		return errors.New("DTS:X Ultra is not installed")
	}
	_, err := run(10*time.Second, "explorer.exe", `shell:AppsFolder\`+appID)
	if err != nil && strings.Contains(err.Error(), "exit status 1") {
		return nil // explorer exits 1 after handing the launch over
	}
	return err
}

//go:embed fix-audio.ps1
var fixAudio []byte

// RestoreAudio runs fix-audio.ps1 elevated in a window the user can watch; Windows asks for consent first.
func RestoreAudio() error {
	dir := filepath.Join(os.TempDir(), "new-nitrosense")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	p := filepath.Join(dir, "fix-audio.ps1")
	if err := os.WriteFile(p, fixAudio, 0o644); err != nil {
		return err
	}
	args := fmt.Sprintf(`-NoProfile -NoExit -ExecutionPolicy Bypass -File "%s"`, p)
	verb, _ := windows.UTF16PtrFromString("runas")
	exe, _ := windows.UTF16PtrFromString("powershell.exe")
	arg, _ := windows.UTF16PtrFromString(args)
	if err := windows.ShellExecute(0, verb, exe, arg, nil, windows.SW_SHOWNORMAL); err != nil {
		if errors.Is(err, windows.ERROR_CANCELLED) {
			return errors.New("Windows didn't get permission to install the drivers")
		}
		return err
	}
	return nil
}

// ---- live GPU load (the per-engine counters Task Manager reads; they don't wake the dGPU) ----

// GPULoad is one adapter: Util is its busiest engine type (Task Manager's number), memory in MB.
type GPULoad struct {
	Name        string             `json:"name"`
	Util        float64            `json:"util"`
	Engines     map[string]float64 `json:"engines"` // 3D, Copy, VideoDecode, VideoEncode, Compute...
	SharedMB    float64            `json:"shared_mb"`
	DedicatedMB float64            `json:"dedicated_mb"`
}

var reGPUInst = regexp.MustCompile(`luid_(0x[0-9a-fA-F]+_0x[0-9a-fA-F]+)_phys_\d+(?:_eng_\d+_engtype_(\w+))?`)

// adapterNames maps LUIDs ("0x00000000_0x0000d1c5") to adapter names through D3DKMT, which doesn't power GPUs up.
func adapterNames() map[string]string {
	type adapterInfo struct {
		h        uint32
		luidLow  uint32
		luidHigh int32
		sources  uint32
		precise  uint32
	}
	var list [16]adapterInfo
	req := struct {
		n   uint32
		_   uint32
		ptr *adapterInfo
	}{n: uint32(len(list)), ptr: &list[0]}
	out := map[string]string{}
	if r, _, _ := procKmtEnum.Call(uintptr(unsafe.Pointer(&req))); r != 0 {
		return out
	}
	for _, a := range list[:req.n] {
		var reg [4 * 260]uint16 // D3DKMT_ADAPTERREGISTRYINFO, AdapterString first
		q := struct {
			h    uint32
			typ  uint32
			data unsafe.Pointer
			size uint32
			_    uint32
		}{h: a.h, typ: 8, data: unsafe.Pointer(&reg[0]), size: uint32(len(reg) * 2)} // KMTQAITYPE_ADAPTERREGISTRYINFO
		if r, _, _ := procKmtQuery.Call(uintptr(unsafe.Pointer(&q))); r == 0 {
			if n := windows.UTF16ToString(reg[:260]); n != "" {
				out[fmt.Sprintf("0x%08x_0x%08x", uint32(a.luidHigh), a.luidLow)] = n
			}
		}
		h := a.h
		procKmtClose.Call(uintptr(unsafe.Pointer(&h)))
	}
	return out
}

// ReadGPUs reads the adapter counters the last Read collected.
func (m *CPUMonitor) ReadGPUs() []GPULoad {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.gpuNames == nil {
		m.gpuNames = adapterNames()
	}
	by := map[string]*GPULoad{}
	get := func(inst string) (*GPULoad, string) {
		sm := reGPUInst.FindStringSubmatch(inst)
		if sm == nil {
			return nil, ""
		}
		luid := strings.ToLower(sm[1])
		name := m.gpuNames[luid]
		if name == "" || strings.Contains(name, "Basic Render") {
			return nil, ""
		}
		g := by[luid]
		if g == nil {
			g = &GPULoad{Name: name, Engines: map[string]float64{}}
			by[luid] = g
		}
		return g, sm[2]
	}
	for inst, v := range counterItems(m.gpuEng) {
		if g, eng := get(inst); g != nil && eng != "" {
			g.Engines[eng] = min(g.Engines[eng]+v, 100)
		}
	}
	for inst, v := range counterItems(m.gpuShared) {
		if g, _ := get(inst); g != nil {
			g.SharedMB += v / (1 << 20)
		}
	}
	for inst, v := range counterItems(m.gpuDedic) {
		if g, _ := get(inst); g != nil {
			g.DedicatedMB += v / (1 << 20)
		}
	}
	out := make([]GPULoad, 0, len(by))
	for _, g := range by {
		for _, v := range g.Engines {
			g.Util = max(g.Util, v)
		}
		out = append(out, *g)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

var procChangeSettings = user32.NewProc("ChangeDisplaySettingsExW")

// SetRefreshRate switches one display to hz at its current resolution, and keeps it across restarts.
func SetRefreshRate(device string, hz int) error {
	ds, err := ReadDisplays()
	if err != nil {
		return err
	}
	for _, d := range ds {
		if d.Device != device {
			continue
		}
		ok := false
		for _, m := range d.Modes {
			ok = ok || (m.W == d.Current.W && m.H == d.Current.H && m.Hz == hz)
		}
		if !ok {
			return fmt.Errorf("%s has no %d Hz mode at %dx%d", device, hz, d.Current.W, d.Current.H)
		}
		name, _ := windows.UTF16PtrFromString(device)
		var dm devMode
		dm.Size = uint16(unsafe.Sizeof(dm))
		if r, _, _ := procEnumSettings.Call(uintptr(unsafe.Pointer(name)), enumCurrent, uintptr(unsafe.Pointer(&dm)), 0); r == 0 {
			return errors.New("reading the current display mode failed")
		}
		dm.Frequency = uint32(hz)
		dm.Fields = 0x400000 // DM_DISPLAYFREQUENCY
		if r, _, _ := procChangeSettings.Call(uintptr(unsafe.Pointer(name)), uintptr(unsafe.Pointer(&dm)), 0, 1 /* CDS_UPDATEREGISTRY */, 0); r != 0 {
			return fmt.Errorf("Windows refused %d Hz (code %d)", hz, int32(r))
		}
		return nil
	}
	return fmt.Errorf("no display %s", device)
}
