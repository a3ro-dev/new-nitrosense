//go:build windows

package core

import (
	"encoding/binary"
	"errors"
	"strings"
	"syscall"
	"unicode/utf16"
	"unsafe"

	"golang.org/x/sys/windows"
)

// The dGPU's PnP power state is read from the devnode in the PnP manager's memory.
// Unlike nvidia-smi this never wakes a sleeping (D3) Optimus GPU.
var (
	cfgmgr             = windows.NewLazySystemDLL("cfgmgr32.dll")
	cmGetIDListSize    = cfgmgr.NewProc("CM_Get_Device_ID_List_SizeW")
	cmGetIDList        = cfgmgr.NewProc("CM_Get_Device_ID_ListW")
	cmLocateDevNode    = cfgmgr.NewProc("CM_Locate_DevNodeW")
	cmGetDevNodeProp   = cfgmgr.NewProc("CM_Get_DevNode_PropertyW")
	cmGetDevNodeRegist = cfgmgr.NewProc("CM_Get_DevNode_Registry_PropertyW")
)

type devPropKey struct {
	guid windows.GUID
	pid  uint32
}

var (
	keyPowerData    = devPropKey{windows.GUID{Data1: 0xa45c254e, Data2: 0xdf1c, Data3: 0x4efd, Data4: [8]byte{0x80, 0x20, 0x67, 0xd1, 0x46, 0xa8, 0x50, 0xe0}}, 32}
	keyDriverVer    = devPropKey{windows.GUID{Data1: 0xa8b865dd, Data2: 0x2e3d, Data3: 0x4094, Data4: [8]byte{0xad, 0x97, 0xe5, 0x93, 0xa7, 0x0c, 0x75, 0xd6}}, 3}
	cmDrpDeviceDesc = uintptr(0x1)
	cmDrpClass      = uintptr(0x8)
	cmFilterEnum    = uintptr(0x1) // CM_GETIDLIST_FILTER_ENUMERATOR
)

// dGPUNode finds the NVIDIA display function on the PCI bus.
func dGPUNode() (uint32, error) {
	filter, _ := syscall.UTF16PtrFromString("PCI")
	var n uint32
	if r, _, _ := cmGetIDListSize.Call(uintptr(unsafe.Pointer(&n)), uintptr(unsafe.Pointer(filter)), cmFilterEnum); r != 0 {
		return 0, errors.New("cannot list PCI devices")
	}
	if n < 2 {
		return 0, errors.New("no PCI devices")
	}
	buf := make([]uint16, n)
	if r, _, _ := cmGetIDList.Call(uintptr(unsafe.Pointer(filter)), uintptr(unsafe.Pointer(&buf[0])), uintptr(n), cmFilterEnum); r != 0 {
		return 0, errors.New("cannot list PCI devices")
	}
	for _, id := range strings.Split(string(utf16.Decode(buf)), "\x00") {
		if !strings.HasPrefix(id, `PCI\VEN_10DE&`) {
			continue
		}
		p, _ := syscall.UTF16PtrFromString(id)
		var inst uint32
		if r, _, _ := cmLocateDevNode.Call(uintptr(unsafe.Pointer(&inst)), uintptr(unsafe.Pointer(p)), 0); r != 0 {
			continue
		}
		if regString(inst, cmDrpClass) == "Display" { // skips the GPU's HD-audio function
			return inst, nil
		}
	}
	return 0, errors.New("no NVIDIA display device found")
}

func regString(inst uint32, prop uintptr) string {
	buf := make([]uint16, 256)
	size := uint32(len(buf) * 2)
	var typ uint32
	if r, _, _ := cmGetDevNodeRegist.Call(uintptr(inst), prop, uintptr(unsafe.Pointer(&typ)), uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&size)), 0); r != 0 {
		return ""
	}
	return windows.UTF16ToString(buf)
}

func devProp(inst uint32, key devPropKey) ([]byte, error) {
	buf := make([]byte, 512)
	size := uint32(len(buf))
	var typ uint32
	if r, _, _ := cmGetDevNodeProp.Call(uintptr(inst), uintptr(unsafe.Pointer(&key)), uintptr(unsafe.Pointer(&typ)), uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&size)), 0); r != 0 {
		return nil, errors.New("property not available")
	}
	return buf[:size], nil
}

// gpuPnP returns the D-state (1..4 = D0..D3, 0 unknown) plus name and driver version, all without touching the GPU.
func gpuPnP() (dstate int, name, driver string, err error) {
	inst, err := dGPUNode()
	if err != nil {
		return 0, "", "", err
	}
	name = regString(inst, cmDrpDeviceDesc)
	if b, err := devProp(inst, keyDriverVer); err == nil && len(b) >= 2 {
		u := make([]uint16, len(b)/2)
		for i := range u {
			u[i] = binary.LittleEndian.Uint16(b[2*i:])
		}
		driver = windows.UTF16ToString(u)
	}
	// CM_POWER_DATA: u32 size, u32 DEVICE_POWER_STATE most recent (PowerDeviceD0 = 1 ... D3 = 4)
	b, err := devProp(inst, keyPowerData)
	if err != nil || len(b) < 8 {
		return 0, name, driver, errors.New("dGPU power state unreadable")
	}
	return int(binary.LittleEndian.Uint32(b[4:])), name, driver, nil
}
