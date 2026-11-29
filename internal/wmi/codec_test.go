package wmi

import (
	"errors"
	"testing"
)

func TestSysInfo(t *testing.T) {
	for _, c := range []struct {
		sensor uint8
		want   uint32
	}{{SensorCPUTemp, 0x101}, {SensorCPUFan, 0x201}, {SensorSysTemp, 0x301}, {SensorGPUFan, 0x601}, {SensorGPUTemp, 0xA01}} {
		if got := SysInfoInput(c.sensor); got != c.want {
			t.Errorf("SysInfoInput(%#x) = %#x, want %#x", c.sensor, got, c.want)
		}
	}
	if v, err := DecodeSysInfo(0x2200); err != nil || v != 34 {
		t.Errorf("DecodeSysInfo(0x2200) = %d, %v", v, err)
	}
	if v, err := DecodeSysInfo(0x101A00); err != nil || v != 0x101A { // 16-bit reading
		t.Errorf("DecodeSysInfo 16-bit = %d, %v", v, err)
	}
	if _, err := DecodeSysInfo(0x2201); !errors.Is(err, ErrStatus) {
		t.Errorf("want ErrStatus, got %v", err)
	}
}

func TestFanBehaviorSet(t *testing.T) {
	for _, c := range []struct {
		m        Mode
		cpu, gpu bool
		want     uint64
	}{
		{ModeAuto, true, true, 0x410009},
		{ModeMax, true, true, 0x820009},
		{ModeCustom, true, true, 0xC30009},
		{ModeCustom, true, false, 0x30001},
		{ModeAuto, false, true, 0x400008},
	} {
		if got := FanBehaviorSetInput(c.m, c.cpu, c.gpu); got != c.want {
			t.Errorf("FanBehaviorSetInput(%v,%v,%v) = %#x, want %#x", c.m, c.cpu, c.gpu, got, c.want)
		}
	}
	if got := FanBehaviorGetInput(true, true); got != 0x9 {
		t.Errorf("FanBehaviorGetInput = %#x", got)
	}
}

func TestFanBehaviorGet(t *testing.T) {
	cpu, gpu, err := DecodeFanBehavior(3<<8 | 1<<14)
	if err != nil || cpu != ModeCustom || gpu != ModeAuto {
		t.Errorf("got %v %v %v", cpu, gpu, err)
	}
	if _, _, err := DecodeFanBehavior(1); !errors.Is(err, ErrStatus) {
		t.Errorf("want ErrStatus, got %v", err)
	}
}

func TestFanSpeed(t *testing.T) {
	if in, err := FanSpeedSetInput(FanGPU, 50); err != nil || in != 0x3204 {
		t.Errorf("FanSpeedSetInput = %#x, %v", in, err)
	}
	if in, _ := FanSpeedSetInput(FanCPU, 100); in != 0x6401 {
		t.Errorf("cpu 100%% = %#x", in)
	}
	if _, err := FanSpeedSetInput(FanCPU, 101); err == nil {
		t.Error("want range error")
	}
	if v, err := DecodeFanSpeed(0x3200); err != nil || v != 50 {
		t.Errorf("DecodeFanSpeed = %d, %v", v, err)
	}
}

type call struct {
	method string
	in     uint64
}

type fake struct {
	calls []call
	out   map[string]uint64
}

func (f *fake) Call(m string, in uint64) (uint64, error) {
	f.calls = append(f.calls, call{m, in})
	return f.out[m], nil
}
func (f *fake) Close() {}

func TestSetFansSequence(t *testing.T) {
	f := &fake{}
	if err := (&Client{c: f}).SetFans(ModeCustom, 40, 60); err != nil {
		t.Fatal(err)
	}
	want := []call{{MethodSetFanBehavior, 0xC30009}, {MethodSetFanSpeed, 0x2801}, {MethodSetFanSpeed, 0x3C04}}
	if len(f.calls) != len(want) {
		t.Fatalf("calls = %v", f.calls)
	}
	for i := range want {
		if f.calls[i] != want[i] {
			t.Errorf("call %d = %v, want %v", i, f.calls[i], want[i])
		}
	}
	f = &fake{}
	if err := (&Client{c: f}).SetFans(ModeAuto, 0, 0); err != nil || len(f.calls) != 1 || f.calls[0].in != 0x410009 {
		t.Errorf("auto: %v %v", f.calls, err)
	}
	f = &fake{}
	if err := (&Client{c: f}).SetFans(ModeCustom, 40, 101); err == nil || len(f.calls) != 0 {
		t.Errorf("bad percent must fail before touching the EC: %v %v", f.calls, err)
	}
}

func TestRead(t *testing.T) {
	f := &fake{out: map[string]uint64{MethodGetFanBehavior: 1<<8 | 1<<14}}
	s, err := (&Client{c: f}).Read()
	if err != nil || s.CPUMode != ModeAuto || s.GPUMode != ModeAuto {
		t.Errorf("Read = %+v, %v", s, err)
	}
}
