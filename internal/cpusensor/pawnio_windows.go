//go:build windows

package cpusensor

import (
	_ "embed"
	"encoding/binary"
	"errors"
	"fmt"
	"math/bits"
	"runtime"
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"
)

// IntelMSR.bin is the signed PawnIO.Modules 0.2.12 module, unmodified (LGPL-2.1, see README.md).
// Its ABI is `ioctl_read_msr(in[0]=msr) -> out[0]`, which reads on the CPU the calling thread runs on.
//
//go:embed IntelMSR.bin
var intelMSR []byte

// PawnIO device and IOCTLs, from PawnIO's pawnio_um.h: CTL_CODE(41394, fn, METHOD_BUFFERED, FILE_ANY_ACCESS).
// Talking to the device directly (as LibreHardwareMonitor does) avoids needing PawnIOLib.dll.
const (
	devicePath = `\\?\GLOBALROOT\Device\PawnIO`
	ioctlLoad  = 41394<<16 | 0x821<<2
	ioctlExec  = 41394<<16 | 0x841<<2
	fnNameLen  = 32 // function name field in front of the u64 inputs
)

var (
	kernel32         = windows.NewLazySystemDLL("kernel32.dll")
	procSetAffinity  = kernel32.NewProc("SetThreadAffinityMask")
	procLogicalProcs = kernel32.NewProc("GetLogicalProcessorInformationEx")
)

type pawn struct {
	mu    sync.Mutex // one thread at a time owns the affinity dance
	h     windows.Handle
	cores []int
}

// Open connects to PawnIO and loads the IntelMSR module. Needs an elevated process and the driver installed.
func Open() (*Sensor, error) {
	path, _ := windows.UTF16PtrFromString(devicePath)
	h, err := windows.CreateFile(path, windows.GENERIC_READ|windows.GENERIC_WRITE,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE, nil, windows.OPEN_EXISTING, windows.FILE_ATTRIBUTE_NORMAL, 0)
	switch {
	case errors.Is(err, windows.ERROR_FILE_NOT_FOUND), errors.Is(err, windows.ERROR_PATH_NOT_FOUND):
		return nil, fmt.Errorf("%w: PawnIO driver not installed or not running", ErrUnavailable)
	case errors.Is(err, windows.ERROR_ACCESS_DENIED):
		return nil, fmt.Errorf("%w: access denied to PawnIO (run elevated)", ErrUnavailable)
	case err != nil:
		return nil, fmt.Errorf("%w: opening PawnIO: %v", ErrUnavailable, err)
	}
	var n uint32
	if err := windows.DeviceIoControl(h, ioctlLoad, &intelMSR[0], uint32(len(intelMSR)), nil, 0, &n, nil); err != nil {
		windows.CloseHandle(h)
		return nil, fmt.Errorf("%w: loading IntelMSR module (not an Intel CPU?): %v", ErrUnavailable, err)
	}
	p := &pawn{h: h, cores: physicalCores()}
	s, err := newSensor(p)
	if err != nil {
		p.Close()
		return nil, err
	}
	return s, nil
}

func (p *pawn) Cores() []int { return p.cores }

func (p *pawn) Close() error { return windows.CloseHandle(p.h) }

func (p *pawn) ReadMSR(cpu int, msr uint32) (uint64, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	runtime.LockOSThread() // the module reads on whatever CPU this thread runs on
	defer runtime.UnlockOSThread()
	th := uintptr(windows.CurrentThread())
	prev, _, err := procSetAffinity.Call(th, uintptr(1)<<uint(cpu))
	if prev == 0 {
		return 0, fmt.Errorf("pinning to CPU %d: %w", cpu, err)
	}
	defer procSetAffinity.Call(th, prev)

	var in [fnNameLen + 8]byte
	copy(in[:], "ioctl_read_msr")
	binary.LittleEndian.PutUint64(in[fnNameLen:], uint64(msr))
	var out [8]byte
	var n uint32
	if err := windows.DeviceIoControl(p.h, ioctlExec, &in[0], uint32(len(in)), &out[0], uint32(len(out)), &n, nil); err != nil {
		return 0, fmt.Errorf("read MSR %#x on CPU %d: %w", msr, cpu, err)
	}
	if n != uint32(len(out)) {
		return 0, fmt.Errorf("read MSR %#x: short reply (%d bytes)", msr, n)
	}
	return binary.LittleEndian.Uint64(out[:]), nil
}

// physicalCores returns one logical CPU (the lowest) per physical core in processor group 0. If the
// topology query fails it falls back to every logical CPU, which only makes sibling threads repeat a value.
func physicalCores() []int {
	var n uint32
	procLogicalProcs.Call(0 /* RelationProcessorCore */, 0, uintptr(unsafe.Pointer(&n)))
	if n == 0 {
		return allCPUs()
	}
	buf := make([]byte, n)
	if r, _, _ := procLogicalProcs.Call(0, uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&n))); r == 0 {
		return allCPUs()
	}
	var cores []int
	// SYSTEM_LOGICAL_PROCESSOR_INFORMATION_EX: {u32 relationship, u32 size, PROCESSOR_RELATIONSHIP...};
	// the first GROUP_AFFINITY (u64 mask, u16 group) sits at offset 32.
	for off := 0; off+48 <= int(n); {
		size := int(binary.LittleEndian.Uint32(buf[off+4:]))
		mask := binary.LittleEndian.Uint64(buf[off+32:])
		if binary.LittleEndian.Uint16(buf[off+40:]) == 0 && mask != 0 {
			cores = append(cores, bits.TrailingZeros64(mask))
		}
		if size == 0 {
			break
		}
		off += size
	}
	if len(cores) == 0 {
		return allCPUs()
	}
	return cores
}

func allCPUs() []int {
	c := make([]int, min(runtime.NumCPU(), 64))
	for i := range c {
		c[i] = i
	}
	return c
}
