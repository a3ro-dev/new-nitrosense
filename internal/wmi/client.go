package wmi

import "errors"

// ErrAccessDenied means the process is not elevated: root\WMI AcerGamingFunction is admin-only.
var ErrAccessDenied = errors.New("wmi: access denied, run from an elevated (Administrator) terminal")

// caller invokes one AcerGamingFunction method. Get* methods send in as uint32, Set* as uint64.
type caller interface {
	Call(method string, in uint64) (uint64, error)
	Close()
}

// Client is the high-level API over a caller. Obtain one with New (Windows only).
type Client struct{ c caller }

// Status is a snapshot of the sensors and fan modes.
type Status struct {
	CPUTemp, GPUTemp, SysTemp int // °C; SysTemp is 0 if the sensor is unavailable
	CPUFanRPM, GPUFanRPM      int
	CPUMode, GPUMode          Mode
}

func (c *Client) Close() { c.c.Close() }

func (c *Client) sensor(id uint8) (int, error) {
	out, err := c.c.Call(MethodGetSysInfo, uint64(SysInfoInput(id)))
	if err != nil {
		return 0, err
	}
	return DecodeSysInfo(out)
}

// Read reads temps, fan RPM and fan modes. Sensor 3 (system temp) is best-effort.
func (c *Client) Read() (s Status, err error) {
	for _, r := range []struct {
		id  uint8
		dst *int
	}{{SensorCPUTemp, &s.CPUTemp}, {SensorGPUTemp, &s.GPUTemp}, {SensorCPUFan, &s.CPUFanRPM}, {SensorGPUFan, &s.GPUFanRPM}} {
		if *r.dst, err = c.sensor(r.id); err != nil {
			return s, err
		}
	}
	s.SysTemp, _ = c.sensor(SensorSysTemp)
	out, err := c.c.Call(MethodGetFanBehavior, uint64(FanBehaviorGetInput(true, true)))
	if err != nil {
		return s, err
	}
	s.CPUMode, s.GPUMode, err = DecodeFanBehavior(out)
	return s, err
}

// SetFans sets the mode for the CPU and GPU fans; cpu/gpu percent only matter for ModeCustom.
// Order matches Acer's: behavior first, then per-fan speed.
func (c *Client) SetFans(m Mode, cpu, gpu int) error {
	var speeds []uint64
	if m == ModeCustom {
		for _, f := range []struct {
			id  uint8
			pct int
		}{{FanCPU, cpu}, {FanGPU, gpu}} {
			in, err := FanSpeedSetInput(f.id, f.pct)
			if err != nil {
				return err
			}
			speeds = append(speeds, in)
		}
	}
	out, err := c.c.Call(MethodSetFanBehavior, FanBehaviorSetInput(m, true, true))
	if err == nil {
		err = CheckSet(out)
	}
	for _, in := range speeds {
		if err != nil {
			break
		}
		if out, err = c.c.Call(MethodSetFanSpeed, in); err == nil {
			err = CheckSet(out)
		}
	}
	return err
}
